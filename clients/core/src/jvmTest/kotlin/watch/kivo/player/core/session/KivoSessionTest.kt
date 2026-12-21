package watch.kivo.player.core.session

import watch.kivo.player.core.server.compatibility
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import app.cash.sqldelight.driver.jdbc.sqlite.JdbcSqliteDriver
import watch.kivo.player.api.models.CastToken
import watch.kivo.player.api.models.ClientPlatform
import watch.kivo.player.api.models.CurrentUser
import watch.kivo.player.api.models.DeviceCode
import watch.kivo.player.api.models.DownloadEstimateItem
import watch.kivo.player.api.models.DownloadEstimateList
import watch.kivo.player.api.models.DownloadEstimateRequest
import watch.kivo.player.api.models.Home
import watch.kivo.player.api.models.HomeRow
import watch.kivo.player.api.models.HomeRowKind
import watch.kivo.player.api.models.ListKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkLists
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.LibraryList
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.PlaybackPreferences
import watch.kivo.player.api.models.QualityRequest
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.api.models.ServerInfo
import watch.kivo.player.api.models.Session
import watch.kivo.player.api.models.SessionKind
import watch.kivo.player.api.models.SubtitleMode
import watch.kivo.player.api.models.UserLimits
import watch.kivo.player.api.models.SubtitleResult
import watch.kivo.player.api.models.SubtitleResultList
import watch.kivo.player.api.models.SubtitleTrackInfo
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.VersionPart
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.core.server.Compatibility
import watch.kivo.player.core.Done
import watch.kivo.player.core.Load
import watch.kivo.player.core.server.MIN_SERVER_VERSION
import watch.kivo.player.core.MemoryPreferences
import watch.kivo.player.core.MemoryStore
import watch.kivo.player.core.ProblemCode
import watch.kivo.player.core.SERVER_KEY
import watch.kivo.player.core.server.ClientIdentity
import watch.kivo.player.core.server.SavedServer
import watch.kivo.player.core.caps.AudioSink
import watch.kivo.player.core.caps.CapabilityProbe
import watch.kivo.player.core.caps.Measured
import watch.kivo.player.core.server.FoundServer
import watch.kivo.player.core.downloads.DownloadDisk
import watch.kivo.player.core.downloads.DownloadTransport
import watch.kivo.player.core.downloads.TransferRequest
import watch.kivo.player.core.downloads.db.DownloadDatabase
import watch.kivo.player.core.empty
import watch.kivo.player.core.json
import watch.kivo.player.core.kivoJson
import watch.kivo.player.core.server.SignedInUser
import watch.kivo.player.core.player.FakeEngine
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.Autoplay
import watch.kivo.player.core.player.UpNextPhase
import watch.kivo.player.core.problem
import watch.kivo.player.core.proofOf
import watch.kivo.player.core.settings.Quality
import watch.kivo.player.core.settings.VolumeBoost
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.MockRequestHandleScope
import io.ktor.client.request.HttpRequestData
import io.ktor.client.request.HttpResponseData
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.OutgoingContent
import io.ktor.server.application.install
import io.ktor.server.cio.CIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.server.websocket.WebSockets
import io.ktor.server.websocket.webSocket
import io.ktor.websocket.CloseReason
import io.ktor.websocket.Frame
import io.ktor.websocket.close
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File
import java.io.IOException
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlin.io.path.createTempDirectory
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

// The session graph as the apps get it from KivoClient: opening a saved
// server, signing in and out, moving to another server, and the plays it
// starts with this device's settings, against servers answered by Ktor's
// mock engine by host.

internal val ladder = listOf(QualityRung(20_000_000, 1080), QualityRung(8_000_000, 720))

internal fun info(id: String, name: String = id, localUrls: List<String>? = null) =
    ServerInfo(id, name, "1.0", localUrls = localUrls, qualityLadder = ladder)

/** A server at [version] that supports apps from [minAppVersion]. */
internal fun release(version: String, minAppVersion: String? = "0.3.0") =
    ServerInfo("server-1", "Basement", version, minAppVersion = minAppVersion)

internal val home = SavedServer("server-1", "Basement", listOf("http://home.test"))

internal val anna = CurrentUser("u1", "anna", admin = false, limits = UserLimits(), playback = PlaybackPreferences(SubtitleMode.Smart, true, true, 1.0))

/** Servers by host: what each answers, by method and path, and every request they saw as "host METHOD path". */
internal class Servers {
    val seen: MutableList<String> = CopyOnWriteArrayList()

    /** Each request's app and app version headers, in order. */
    val clients: MutableList<String?> = CopyOnWriteArrayList()
    private val routes = mutableMapOf<String, suspend MockRequestHandleScope.(HttpRequestData) -> HttpResponseData>()

    val engine = MockEngine { request ->
        val key = "${request.url.host} ${request.method.value} ${request.url.encodedPath}"
        seen += key
        clients += request.headers["Kivo-App"]?.let { "$it ${request.headers["Kivo-App-Version"]}" }
        routes[key]?.invoke(this, request) ?: problem(HttpStatusCode.NotFound, "notFound")
    }

    fun on(host: String, method: String, path: String, answer: suspend MockRequestHandleScope.(HttpRequestData) -> HttpResponseData) {
        routes["$host $method $path"] = answer
    }

    /** A server at [host] that says it's [info], and who the session is for. */
    fun server(host: String, info: ServerInfo) {
        on(host, "GET", "/api/v1/server") { json(ServerInfo.serializer(), info.copy(proof = proofOf(it, info.id))) }
        on(host, "GET", "/api/v1/users/me") { json(CurrentUser.serializer(), anna) }
    }
}

internal class Probe : CapabilityProbe {
    override suspend fun measure() = Measured(containers = listOf("mp4"), hls = true, video = emptyList(), audio = emptyList(), subtitles = emptyList())

    override fun audioSink() = AudioSink()
}

internal class Transport : DownloadTransport {
    override fun start(request: TransferRequest) = Unit

    override fun stop(id: String) = Unit

    override fun cancel(id: String) = Unit

    override fun running() = emptyList<String>()
}

internal class Disk(override val folder: String) : DownloadDisk {
    override fun freeBytes() = Long.MAX_VALUE

    override fun sha256(path: String) = ""
}

internal class Identity(override val appVersion: String) : ClientIdentity {
    override val app = "kivo-android"
    override val platform = ClientPlatform.AndroidTv
    override val osVersion = "14"
    override val deviceModel = "SHIELD Android TV"
}

internal class TestDevice(withDownloads: Boolean, appVersion: String = "1.0") : Device {
    override val name = "Living Room"
    override val identity = Identity(appVersion)
    override val preferences = MemoryPreferences()
    override val secureStore = MemoryStore()
    override val capabilities = Probe()
    override val downloads: DownloadDevice? = if (!withDownloads) {
        null
    } else {
        val dir = createTempDirectory("kivo-session").toFile()
        val driver = JdbcSqliteDriver("jdbc:sqlite:${File(dir, "downloads.db").path}").also { DownloadDatabase.Schema.create(it) }
        DownloadDevice(driver, Disk(File(dir, "downloads").path), Transport())
    }

    /** Holds a session token for [serverId] and the server's key, as an app signed in before does. */
    fun signedInTo(serverId: String, token: String = java.util.Base64.getUrlEncoder().withoutPadding().encodeToString("token-$serverId".toByteArray())) {
        secureStore.values["kivo.token.$serverId"] = token
        runBlocking {
            preferences.edit {
                it[stringPreferencesKey("kivo.serverKey.$serverId")] = SERVER_KEY.encoded
                if (downloads != null) it[stringPreferencesKey("kivo.user.$serverId")] = kivoJson.encodeToString(SignedInUser.serializer(), SignedInUser(anna))
            }
        }
    }
}

internal class Harness(scope: TestScope, withDownloads: Boolean = false, appVersion: String = "1.0") {
    val servers = Servers()
    val device = TestDevice(withDownloads, appVersion)
    val core = KivoClient(device, servers.engine, scope.backgroundScope)
}

class KivoSessionTest {
    @Test
    fun restoringOpensTheSavedServerWhereItAnswersAndKeepsItsAddresses() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Basement", localUrls = listOf("http://home.test")))
        h.device.signedInTo("server-1")
        val saved = SavedServer("server-1", "Basement", listOf("http://gone.test", "http://home.test"))

        val session = h.core.restore(saved)

        assertTrue(session.isSignedIn)
        assertFalse(session.unreachable.value)
        assertEquals("http://home.test", session.baseUrl)
        assertEquals(listOf(SavedServer("server-1", "Basement", listOf("http://home.test"))), h.core.servers.first())
    }

    @Test
    fun aRenamedServerIsShownAndSavedUnderItsNewName() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Kivo"))
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "Kivo", listOf("http://home.test")))
        assertEquals("Kivo", session.savedServer.value.name)

        // The owner renames it while the app is open.
        h.servers.server("home.test", info("server-1", "Den"))
        session.serverInfo()

        assertEquals(SavedServer("server-1", "Den", listOf("http://home.test")), session.savedServer.value)
        assertEquals("Den", session.savedServer.value.name)
        assertEquals(listOf(SavedServer("server-1", "Den", listOf("http://home.test"))), h.core.servers.first())
    }

    @Test
    fun aServerRenamedWhileTheAppWasClosedOpensUnderItsNewName() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Den"))
        h.device.signedInTo("server-1")

        val session = h.core.restore(SavedServer("server-1", "Kivo", listOf("http://home.test")))

        assertEquals("Den", session.savedServer.value.name)
        assertEquals("Den", session.savedServer.value.name)
        assertEquals(listOf(SavedServer("server-1", "Den", listOf("http://home.test"))), h.core.servers.first())
    }

    @Test
    fun aRenamedServerThatDoesntAnswerAsTheAppOpensShowsItsNewNameOnceItDoes() = runTest {
        val h = Harness(this)
        // The owner renamed it while the app was closed; as the app opens, no address answers its probe.
        h.servers.on("home.test", "GET", "/api/v1/server") { throw IOException("no route to host") }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "Kivo", listOf("http://home.test")))
        assertTrue(session.unreachable.value)
        assertEquals("Kivo", session.savedServer.value.name)

        // Then it answers, as Home reads it.
        h.servers.server("home.test", info("server-1", "Den"))
        session.awaitReachable()

        val renamed = withContext(Dispatchers.Default) { withTimeoutOrNull(5.seconds) { session.savedServer.first { it.name != "Kivo" } } }
        assertEquals("Den", renamed?.name)
        assertEquals(listOf(SavedServer("server-1", "Den", listOf("http://home.test"))), h.core.servers.first())
    }

    @Test
    fun comingToTheForegroundReadsTheServersNameAgain() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Kivo"))
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "Kivo", listOf("http://home.test")))
        h.servers.server("home.test", info("server-1", "Den"))

        val foreground = backgroundScope.launch { session.runLiveEvents() }

        assertEquals("Den", session.savedServer.first { it.name != "Kivo" }.name)
        assertEquals("Den", h.core.servers.first { all -> all.single().name != "Kivo" }.single().name)
        foreground.cancel()
    }

    @Test
    fun aServerFoundBeforeSignInIsCheckedAgainstTheApp() = runTest {
        val h = Harness(this, appVersion = "0.5.0")

        assertEquals(Compatibility.Compatible, h.core.compatibility(release(MIN_SERVER_VERSION)))
        assertEquals(Compatibility.Compatible, h.core.compatibility(release("0.9.0", minAppVersion = null)))
        assertEquals(Compatibility.Compatible, h.core.compatibility(release("dev", minAppVersion = "dev")))
        assertEquals(
            Compatibility.ServerTooOld(serverVersion = "0.2.0", minServerVersion = MIN_SERVER_VERSION, appVersion = "0.5.0"),
            h.core.compatibility(release("0.2.0")),
        )
        assertEquals(
            Compatibility.AppTooOld(appVersion = "0.5.0", minAppVersion = "0.6.0"),
            h.core.compatibility(release("0.6.0", minAppVersion = "0.6.0")),
        )
    }

    @Test
    fun aSavedServerOpensAsItStandsWithTheAppAndIsCheckedAgainOnTryAgain() = runTest {
        val h = Harness(this, appVersion = "0.5.0")
        h.servers.server("home.test", release("0.2.0"))
        h.device.signedInTo("server-1")

        val session = h.core.restore(home)

        // Too old, and still signed in: nothing of the session is given up.
        assertEquals(Compatibility.ServerTooOld("0.2.0", MIN_SERVER_VERSION, "0.5.0"), session.compatibility.value)
        assertTrue(session.isSignedIn)

        // Its owner updates it, to a release that no longer supports this app.
        h.servers.server("home.test", release("0.9.0", minAppVersion = "0.6.0"))
        session.serverInfo()
        assertEquals(Compatibility.AppTooOld("0.5.0", "0.6.0"), session.compatibility.value)

        // Tried again against one that does, the app goes on.
        h.servers.server("home.test", release("0.9.0", minAppVersion = "0.5.0"))
        session.serverInfo()
        assertEquals(Compatibility.Compatible, session.compatibility.value)
    }

    @Test
    fun aSavedServerThatDoesntAnswerIsCompatibleUntilItDoes() = runTest {
        val h = Harness(this, appVersion = "0.5.0")
        h.servers.on("home.test", "GET", "/api/v1/server") { throw IOException("no route to host") }
        h.device.signedInTo("server-1")
        val session = h.core.restore(home)
        assertTrue(session.unreachable.value)
        assertEquals(Compatibility.Compatible, session.compatibility.value)

        // It answers again, on a release this app is too old for.
        h.servers.server("home.test", release("0.9.0", minAppVersion = "0.6.0"))
        session.awaitReachable()

        val found = withContext(Dispatchers.Default) { withTimeoutOrNull(5.seconds) { session.compatibility.first { it != Compatibility.Compatible } } }
        assertEquals(Compatibility.AppTooOld("0.5.0", "0.6.0"), found)
    }

    @Test
    fun comingToTheForegroundChecksTheServerAgain() = runTest {
        val h = Harness(this, appVersion = "0.5.0")
        h.servers.server("home.test", release(MIN_SERVER_VERSION))
        h.device.signedInTo("server-1")
        val session = h.core.restore(home)
        assertEquals(Compatibility.Compatible, session.compatibility.value)
        h.servers.server("home.test", release("0.9.0", minAppVersion = "0.6.0"))

        val foreground = backgroundScope.launch { session.runLiveEvents() }

        assertEquals(Compatibility.AppTooOld("0.5.0", "0.6.0"), session.compatibility.first { it != Compatibility.Compatible })
        foreground.cancel()
    }

    @Test
    fun aServerThatRestartsOnAnotherVersionIsCheckedAsTheLiveEventsReconnect() = runBlocking {
        val version = AtomicReference(MIN_SERVER_VERSION)
        val sockets = AtomicInteger()
        val opened = CompletableDeferred<Unit>()
        val restart = CompletableDeferred<Unit>()
        val server = embeddedServer(CIO, port = 0) {
            install(WebSockets)
            routing {
                get("/api/v1/server") {
                    val q = call.request.queryParameters
                    val proof = proofOf(q["challenge"], call.request.headers[HttpHeaders.Host].orEmpty(), "server-1")
                    val info = release(version.get(), minAppVersion = "0.3.0").copy(proof = proof)
                    call.respondText(kivoJson.encodeToString(ServerInfo.serializer(), info), ContentType.Application.Json)
                }
                webSocket("/api/v1/events") {
                    send(Frame.Text("""{"type":"snapshot","serverVersion":"${version.get()}"}"""))
                    if (sockets.getAndIncrement() > 0) awaitCancellation()
                    opened.complete(Unit)
                    restart.await()
                    close(CloseReason(CloseReason.Codes.GOING_AWAY, "stopping"))
                }
            }
        }
        server.startSuspend()
        val scope = CoroutineScope(SupervisorJob())
        try {
            val device = TestDevice(withDownloads = false, appVersion = "0.5.0")
            device.signedInTo("server-1", "tok")
            val core = KivoClient(device, null, scope)
            val url = "http://127.0.0.1:${server.engine.resolvedConnectors().first().port}"
            val session = core.restore(SavedServer("server-1", "Basement", listOf(url)))
            assertTrue(session.isSignedIn)
            assertEquals(Compatibility.Compatible, session.compatibility.value)

            val foreground = scope.launch { session.runLiveEvents() }
            withTimeout(10.seconds) { opened.await() }
            // The read as the app came to the foreground is over; only the reconnect reads again.
            delay(500)
            assertEquals(Compatibility.Compatible, session.compatibility.value)
            version.set("0.2.0")
            restart.complete(Unit)

            val found = withTimeout(20.seconds) { session.compatibility.first { it != Compatibility.Compatible } }
            assertEquals(Compatibility.ServerTooOld("0.2.0", MIN_SERVER_VERSION, "0.5.0"), found)
            assertEquals(2, sockets.get())
            foreground.cancel()
        } finally {
            scope.cancel()
            server.stop(0, 0)
        }
    }

    @Test
    fun aSignedOutSessionLeavesTheSavedServerAsItIs() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Den"))
        val session = h.core.restore(SavedServer("server-1", "Kivo", listOf("http://home.test")))

        session.serverInfo()

        assertEquals("Kivo", session.savedServer.value.name)
        assertEquals(emptyList(), h.core.servers.first())
    }

    @Test
    fun aSavedServerThatDoesntAnswerOpensUnreachableAtItsFirstAddress() = runTest {
        val h = Harness(this)
        h.device.signedInTo("server-1")
        val saved = SavedServer("server-1", "Basement", listOf("http://gone.test", "http://away.test"))

        val session = h.core.restore(saved)

        assertTrue(session.isSignedIn)
        assertTrue(session.unreachable.value)
        assertEquals("http://gone.test", session.baseUrl)
        assertEquals(emptyList(), h.core.servers.first(), "a server that didn't answer isn't saved again")
    }

    @Test
    fun aNetworkChangePicksTheServersAddressAgainAndRequestsFollow() = runTest {
        val h = Harness(this)
        val home = info("server-1", "Basement", localUrls = listOf("http://192.168.1.20:8484")).copy(publicUrl = "https://kivo.example.com")
        h.servers.server("192.168.1.20", home)
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "Basement", listOf("http://192.168.1.20:8484")))
        assertEquals("http://192.168.1.20:8484", session.baseUrl)
        assertEquals(listOf("http://192.168.1.20:8484", "https://kivo.example.com"), h.core.servers.first().single().addresses)

        // The phone leaves home: only the public address answers.
        h.servers.on("192.168.1.20", "GET", "/api/v1/server") { throw IOException("no route to host") }
        h.servers.server("kivo.example.com", home)
        testScheduler.runCurrent()
        h.core.networkChanged(online = true, expensive = true)

        assertEquals("https://kivo.example.com", session.address.first { it != "http://192.168.1.20:8484" })
        assertEquals("https://kivo.example.com/api/v1/images/i1?width=480", session.imageUrl("i1", 480))
        session.account.currentUser()
        assertTrue("kivo.example.com GET /api/v1/users/me" in h.servers.seen)
    }

    @Test
    fun aWrongCurrentPasswordFailsAsWrongPasswordHoweverTheServerSaysIt() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        h.device.signedInTo("server-1")
        val session = h.core.restore(home)
        var answer = "invalidCredentials"
        h.servers.on("home.test", "POST", "/api/v1/users/me/change-password") { problem(HttpStatusCode.BadRequest, answer) }

        val wrong = assertIs<Done.Failed>(session.account.changePassword("wrong", "a new password", signOutOthers = true))
        assertEquals(ProblemCode.WrongPassword, wrong.problem.knownCode)

        answer = "weakPassword"
        val other = assertIs<Done.Failed>(session.account.changePassword("right", "a new password", signOutOthers = true))
        assertEquals("weakPassword", other.problem.code, "any other refusal is as the server said it")
    }

    @Test
    fun aSavedServerOpensAtALocalAddressThatAnswersBeforeAPublicOne() = runTest {
        val h = Harness(this)
        val home = info("server-1", "Basement", localUrls = listOf("http://192.168.1.20:8484")).copy(publicUrl = "https://kivo.example.com")
        h.servers.server("kivo.example.com", home)
        h.servers.server("192.168.1.20", home)
        h.device.signedInTo("server-1")

        val session = h.core.restore(SavedServer("server-1", "Basement", listOf("https://kivo.example.com", "http://192.168.1.20:8484")))

        assertEquals("http://192.168.1.20:8484", session.baseUrl)
    }

    @Test
    fun restoringWithoutASessionIsSignedOut() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))

        val session = h.core.restore(SavedServer("server-1", "Basement", listOf("http://home.test")))

        assertFalse(session.isSignedIn)
        assertNull(session.downloads, "a device without downloads has none")
    }

    @Test
    fun theServerToOpenIsTheLastSignedInToThatStillHasASession() = runTest {
        val h = Harness(this)
        h.servers.server("a.test", info("a"))
        h.servers.server("b.test", info("b"))
        h.device.signedInTo("a")
        h.device.signedInTo("b")
        h.core.restore(SavedServer("a", "a", listOf("http://a.test")))
        h.core.restore(SavedServer("b", "b", listOf("http://b.test")))
        assertEquals("b", h.core.lastSignedIn()?.id)

        h.device.secureStore.values.remove("kivo.token.b")

        assertEquals("a", h.core.lastSignedIn()?.id)
    }

    @Test
    fun signingInWithAPasswordSavesTheServerAndOpensItsSession() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Basement", localUrls = listOf("http://192.168.1.2:8484")))
        val at = Instant.fromEpochMilliseconds(0)
        h.servers.on("home.test", "POST", "/api/v1/sessions") {
            json(Session.serializer(), Session("s1", SessionKind.App, "Living Room", at, at, current = true, token = "tok", serverKey = SERVER_KEY.encoded), HttpStatusCode.Created)
        }

        val session = h.core.signIn(FoundServer("http://home.test", info("server-1", "Basement")), "anna", "secret", "Living Room")

        assertTrue(session.isSignedIn)
        assertEquals("anna", session.user.value?.username)
        assertEquals(listOf("http://192.168.1.2:8484", "http://home.test"), h.core.servers.first().single().addresses)
        assertEquals("server-1", h.core.lastSignedIn()?.id)
        val signIn = h.servers.clients[h.servers.seen.indexOf("home.test POST /api/v1/sessions")]
        assertEquals("kivo-android 1.0", signIn, "the app says who it is as it signs in")
        assertTrue(h.servers.clients.all { it == signIn }, "on every request")
    }

    @Test
    fun signingInByLinkReplacesADeclinedOrExpiredCodeUntilOneIsApproved() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1", "Basement"))
        val at = Instant.fromEpochMilliseconds(0)
        val codes = AtomicInteger()
        h.servers.on("home.test", "POST", "/api/v1/device-codes") {
            val n = codes.incrementAndGet()
            json(DeviceCode.serializer(), DeviceCode("ABC23$n", "secret-$n", at, 2, "http://home.test/link?code=ABC23$n"), HttpStatusCode.Created)
        }
        val polls = AtomicInteger()
        h.servers.on("home.test", "POST", "/api/v1/device-codes/poll") {
            when (polls.incrementAndGet()) {
                1 -> problem(HttpStatusCode.Forbidden, "denied")
                2 -> problem(HttpStatusCode.Gone, "expired")
                else -> json(Session.serializer(), Session("s1", SessionKind.App, "Living Room", at, at, current = true, token = "tok", serverKey = SERVER_KEY.encoded), HttpStatusCode.Created)
            }
        }

        val progress = h.core.signInByLink(FoundServer("http://home.test", info("server-1", "Basement")), "Living Room").toList()

        assertEquals(
            listOf(
                LinkProgress.Waiting("ABC231", "http://home.test/link?code=ABC231"),
                LinkProgress.Waiting("ABC232", "http://home.test/link?code=ABC232", declined = true),
                LinkProgress.Waiting("ABC233", "http://home.test/link?code=ABC233", declined = false),
            ),
            progress.dropLast(1),
            "a declined code says so over its replacement, and an expired one doesn't",
        )
        assertTrue(assertIs<LinkProgress.SignedIn>(progress.last()).session.isSignedIn)
        assertEquals("ABC-231", LinkProgress.Waiting("ABC231", "").groupedCode)
    }

    @Test
    fun signingInByLinkOverUntrustedPlainHttpFailsInsteadOfRotatingCodes() = runTest {
        val h = Harness(this)
        val serverInfo = info("server-1", "Basement")
        h.servers.server("home.test", serverInfo)
        // Server answers probes without a local proof (e.g., VPN range outside Local Networks).
        h.servers.on("home.test", "GET", "/api/v1/server") { json(ServerInfo.serializer(), serverInfo) }
        val at = Instant.fromEpochMilliseconds(0)
        val codes = AtomicInteger()
        h.servers.on("home.test", "POST", "/api/v1/device-codes") {
            val n = codes.incrementAndGet()
            json(DeviceCode.serializer(), DeviceCode("ABC23$n", "secret-$n", at, 2, "http://home.test/link?code=ABC23$n"), HttpStatusCode.Created)
        }
        val polls = AtomicInteger()
        h.servers.on("home.test", "POST", "/api/v1/device-codes/poll") {
            if (polls.incrementAndGet() == 1) {
                json(Session.serializer(), Session("s1", SessionKind.App, "Living Room", at, at, current = true, token = "tok", serverKey = SERVER_KEY.encoded), HttpStatusCode.Created)
            } else {
                problem(HttpStatusCode.Gone, "expired")
            }
        }

        val progress = h.core.signInByLink(FoundServer("http://home.test", serverInfo), "Living Room").toList()

        assertEquals(
            listOf(
                LinkProgress.Waiting("ABC231", "http://home.test/link?code=ABC231"),
                LinkProgress.Failed(watch.kivo.player.core.RequestProblem.Untrusted),
            ),
            progress,
        )
        assertEquals(1, codes.get(), "does not silently rotate to a new device code")
        assertEquals(1, polls.get(), "does not poll the consumed secret again")
        assertNull(h.core.lastSignedIn())
    }

    @Test
    fun signingOutEndsTheSessionOnTheServerAndHere() = runTest {
        val h = Harness(this, withDownloads = true)
        h.servers.server("home.test", info("server-1"))
        h.servers.on("home.test", "DELETE", "/api/v1/sessions/current") { empty() }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        assertNotNull(session.downloads)

        session.signOut()
        session.awaitSignOut()

        assertFalse(session.isSignedIn)
        assertNull(session.user.value)
        assertNull(h.core.lastSignedIn())
        assertTrue("home.test DELETE /api/v1/sessions/current" in h.servers.seen)
        assertEquals(emptyList(), session.downloads.items.first())
    }

    @Test
    fun signingOutKeepsPendingOfflineProgress() = runTest {
        val h = Harness(this, withDownloads = true)
        h.servers.server("a.test", info("a"))
        h.servers.server("b.test", info("b"))
        h.device.signedInTo("a")
        h.device.signedInTo("b")
        val store = DownloadDatabase(h.device.downloads!!.driver).downloadsQueries
        store.record("a", "u", "w", "v", 1, 2)
        store.record("b", "u", "w", "v", 1, 2)
        val a = h.core.restore(SavedServer("a", "a", listOf("http://a.test")))

        a.close()
        val b = h.core.restore(SavedServer("b", "b", listOf("http://b.test")))
        b.connection.signOut()
        b.close()
        testScheduler.runCurrent()

        assertEquals(1, store.outbox("a", "u").executeAsList().size)
        assertEquals(1, store.outbox("b", "u").executeAsList().size)
    }

    @Test
    fun theDownloadsFollowTheServerOpenedLastAndAClosedSessionStops() = runTest {
        val h = Harness(this, withDownloads = true)
        h.servers.server("a.test", info("a"))
        h.servers.server("b.test", info("b"))
        h.servers.on("b.test", "POST", "/api/v1/downloads/estimate") { json(DownloadEstimateList.serializer(), DownloadEstimateList(emptyList())) }
        h.device.signedInTo("a")
        h.device.signedInTo("b")
        val a = h.core.restore(SavedServer("a", "a", listOf("http://a.test")))

        val b = h.core.restore(SavedServer("b", "b", listOf("http://b.test")))
        a.close()
        b.downloads!!.estimates(listOf(PlayChoice("w1")))

        assertTrue("b.test POST /api/v1/downloads/estimate" in h.servers.seen)
        assertFalse(a.scope.isActive)
        assertFalse(a.http.isActive, "its connections are let go")
        assertTrue(b.scope.isActive)
        assertTrue(b.isSignedIn, "leaving a server doesn't sign the next out")
    }

    @Test
    fun anEstimateAsksForEachWorkWithItsOwnChoices() = runTest {
        val h = Harness(this, withDownloads = true)
        h.servers.server("home.test", info("server-1"))
        var asked = ""
        h.servers.on("home.test", "POST", "/api/v1/downloads/estimate") {
            asked = (it.body as OutgoingContent.ByteArrayContent).bytes().decodeToString()
            json(DownloadEstimateList.serializer(), DownloadEstimateList(emptyList()))
        }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))

        session.downloads!!.estimates(listOf(PlayChoice("w1", "v1", "a1", "s1"), PlayChoice("w2")))

        val items = kivoJson.decodeFromString(DownloadEstimateRequest.serializer(), asked).items
        assertEquals(
            listOf(DownloadEstimateItem("w1", versionId = "v1", audioTrackId = "a1", subtitleTrackId = "s1"), DownloadEstimateItem("w2")),
            items,
        )
    }

    @Test
    fun theSavedServersAreReadOnce() = runTest {
        val h = Harness(this)
        assertEquals(emptyList(), h.core.savedServers())
        h.servers.server("home.test", info("server-1", "Basement"))
        h.device.signedInTo("server-1")

        h.core.restore(home)

        assertEquals(listOf(home), h.core.savedServers())
    }

    @Test
    fun aPlayStartsWithThisDevicesSettingsOnTheServersLadder() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        h.device.signedInTo("server-1")
        h.core.updateDeviceSettings { it.copy(localQuality = Quality.Limit(8_000_000), remoteQuality = Quality.Limit(3_000_000), dialogueBoost = true) }
        h.core.bandwidth.remember(5_000_000)
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        val player = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)

        val request = player.request(PlayChoice("w1", "v1", "a1", "s1"))

        assertEquals(QualityRequest("limit", maxBitrateBps = 8_000_000), request.localQuality)
        assertEquals(QualityRequest("auto", bandwidthBps = 5_000_000), request.remoteQuality, "a rung the server doesn't have is Auto")
        assertTrue(request.dialogueBoost)
        assertEquals("v1", request.versionId)
        assertEquals("a1", request.audioTrackId)
        assertEquals("s1", request.subtitleTrackId)
        assertNull(request.positionMs)
        assertEquals(0, player.request(PlayChoice("w1"), 0).positionMs)
        assertEquals(42_000, player.request(PlayChoice("w1"), 42_000).positionMs)
        player.dispose()
    }

    @Test
    fun onlyTurningOffDirectPlayAsksTheServerToSkipTheOriginalFile() = runTest {
        val h = Harness(this)
        h.device.signedInTo("server-1")
        val session = h.core.restore(home)
        val choice = PlayChoice("w1")
        val player = session.playback.videoPlayer(FakeEngine(), choice, hideControlsAfterMs = 3_000)

        assertNull(player.request(choice).settings()?.directPlay)
        h.core.setAllowDirectPlay(false)
        assertEquals(false, player.request(choice).settings()?.directPlay)
        h.core.setAllowDirectPlay(true)
        assertNull(player.request(choice).settings()?.directPlay)
        player.dispose()
    }

    @Test
    fun aPlayWithoutTheLadderGoesBySettingsAsTheyAre() = runTest {
        val h = Harness(this)
        h.device.signedInTo("server-1")
        h.core.updateDeviceSettings { it.copy(localQuality = Quality.Original, remoteQuality = Quality.Limit(3_000_000)) }
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        val player = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)

        val request = player.request(PlayChoice("w1"))

        assertNull(request.versionId)
        assertNull(request.audioTrackId)
        assertNull(request.subtitleTrackId)
        assertEquals(QualityRequest("original"), request.localQuality)
        assertEquals(QualityRequest("limit", maxBitrateBps = 3_000_000), request.remoteQuality)
        assertFalse(request.dialogueBoost)
        player.dispose()
    }

    @Test
    fun bookVolumeBoostFollowsThisDeviceUntilTheSessionCloses() = runTest {
        val h = Harness(this)
        h.device.signedInTo("server-1")
        h.core.setBookVolumeBoost(VolumeBoost.Medium)
        val session = h.core.restore(home)
        val audio = FakeAudio()
        val player = session.playback.bookPlayer(FakeEngine(), audio)
        testScheduler.runCurrent()
        assertEquals(VolumeBoost.Medium, audio.boosts.last())

        player.setVolumeBoost(VolumeBoost.High)
        testScheduler.runCurrent()
        assertEquals(VolumeBoost.High, h.core.settings.first().bookVolumeBoost)
        assertEquals(VolumeBoost.High, audio.boosts.last())

        h.core.setBookVolumeBoost(VolumeBoost.Low)
        testScheduler.runCurrent()
        player.stop()
        assertEquals(VolumeBoost.Low, player.state.value.volumeBoost)
        assertEquals(VolumeBoost.Low, audio.boosts.last())

        session.close()
        h.core.setBookVolumeBoost(VolumeBoost.Off)
        testScheduler.runCurrent()
        assertEquals(VolumeBoost.Low, audio.boosts.last())
    }

    @Test
    fun theDialogueBoostSwitchedInThePlayerIsKeptForLaterPlays() = runTest {
        val h = Harness(this)
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        val player = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)

        player.boostDialogue(true)
        testScheduler.runCurrent()

        assertTrue(h.core.settings.first().dialogueBoost)
        player.dispose()
    }

    @Test
    fun theRunOfEpisodesPlayedOnIsTheAppsAcrossPlayersAndACastCarriesIt() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        h.servers.on("home.test", "POST", "/api/v1/cast-tokens") {
            json(
                CastToken.serializer(),
                CastToken("cast-secret", Instant.parse("2026-10-19T12:00:00Z"), "server-1", listOf("http://home.test")),
                HttpStatusCode.Created,
            )
        }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        val first = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)
        repeat(2) { h.core.autoplay.playedOnItsOwn() }
        first.dispose()

        val second = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)
        assertEquals(2, h.core.autoplay.count, "a new player keeps the run")
        val load = session.cast.load("Living Room", PlayChoice("w1"))
        assertTrue("\"autoplayCount\":2" in load.customData)
        assertNull(load.currentTimeSec, "a cast without a position resumes")
        assertFalse("versionId" in load.customData, "and leaves the version and tracks to the server")

        val chosen = session.cast.load("Living Room", PlayChoice("w1", "v2", "a2", "off"), positionMs = 90_000)
        assertEquals("w1", chosen.contentId)
        assertEquals(90.0, chosen.currentTimeSec)
        assertTrue("\"versionId\":\"v2\"" in chosen.customData)
        assertTrue("\"audioTrackId\":\"a2\"" in chosen.customData)
        assertTrue("\"subtitleTrackId\":\"off\"" in chosen.customData)

        second.userActivity()
        assertEquals(0, h.core.autoplay.count, "input in a player starts it again")
        h.core.autoplay.playedOnItsOwn()
        session.playback.confirmStillWatching()
        assertEquals(0, h.core.autoplay.count, "and so does input elsewhere")
        second.dispose()
    }

    @Test
    fun upNextFollowsTheUsersAutoplayReadAgainForEachEpisodeWithANextOne() = runTest {
        val h = Harness(this)
        var autoplayNext = false
        h.servers.server("home.test", info("server-1"))
        h.servers.on("home.test", "GET", "/api/v1/users/me") {
            json(CurrentUser.serializer(), anna.copy(playback = anna.playback.copy(autoplayNext = autoplayNext)))
        }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        val first = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)
        first.setHasNextEpisode(hasNext = true)
        assertEquals(UpNextPhase.Waiting, h.core.autoplay.await { it.phase == UpNextPhase.Waiting }?.phase, "off on another device")
        first.dispose()

        autoplayNext = true
        val second = session.playback.videoPlayer(FakeEngine(), PlayChoice("w1"), hideControlsAfterMs = 3_000)
        second.setHasNextEpisode(hasNext = true)
        assertEquals(UpNextPhase.CountingDown, h.core.autoplay.await { it.phase == UpNextPhase.CountingDown }?.phase, "on again")
        second.dispose()
    }

    @Test
    fun homeAndListPreviewsShareCardsWithDetailPagesAndWorkActions() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        val movie = WorkSummary("m1", WorkKind.Movie, "Heat", MatchState.Matched, true, WorkImages())
        val other = movie.copy(id = "m2", title = "Charade")
        val feed = Home(listOf(HomeRow("recentlyAdded:l1", HomeRowKind.RecentlyAdded, listOf(movie))))
        val list = WorkList("my", "My List", ListKind.Manual, builtIn = true, previewWorks = listOf(other))
        h.servers.on("home.test", "GET", "/api/v1/home") { json(Home.serializer(), feed) }
        h.servers.on("home.test", "GET", "/api/v1/lists") { json(WorkLists.serializer(), WorkLists(listOf(list))) }
        h.servers.on("home.test", "POST", "/api/v1/works/m1/user-state/dismiss") { empty() }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))

        assertEquals(Load.Loaded(feed), session.home.feed().first())
        assertEquals(Load.Loaded(listOf(list)), session.lists.all(previews = true).first())
        assertEquals(movie, session.library.known("m1"))
        assertEquals(other, session.library.known("m2"))

        assertEquals(Done.Ok(Unit), session.workActions.dismissFromContinue("m1"))
        assertNull(session.library.known("m1"))
        assertEquals(other, session.library.known("m2"))
    }

    @Test
    fun aCardReadInAGridIsKnownAndAWorkReadEarlierShowsAtOnce() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        val summary = WorkSummary("w1", WorkKind.Movie, "Heat", MatchState.Matched, true, WorkImages(), year = 1995, libraryId = "l1")
        val work = WorkDetail(
            "w1", WorkKind.Movie, "Heat", MatchState.Matched, true, WorkImages(), emptyList(), emptyList(), emptyList(), emptyList(), emptyList(),
            emptyList(), emptyList(), year = 1995, overview = "A heist.", libraryId = "l1",
        )
        h.servers.on("home.test", "GET", "/api/v1/libraries") { json(LibraryList.serializer(), LibraryList(listOf(Library("l1", "Movies", true, LibraryKind.Movies, 1)))) }
        h.servers.on("home.test", "POST", "/api/v1/works/query") { json(WorkSummaryPage.serializer(), WorkSummaryPage(listOf(summary), 1)) }
        h.servers.on("home.test", "GET", "/api/v1/works/w1") { json(WorkDetail.serializer(), work) }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))
        assertNull(session.library.known("w1"))

        val grid = session.library.libraryGrid("l1")
        grid.state.value.pager.state.first { it.total != null }
        grid.close()
        assertEquals(summary, session.library.known("w1"))
        assertEquals(Load.Loaded(work), session.library.work("w1").first())

        h.servers.on("home.test", "GET", "/api/v1/works/w1") { throw IOException("offline") }
        assertEquals(Load.Loaded(work), session.library.work("w1").first(), "shown before the server answers")
        assertEquals("Heat", session.library.known("w1")?.title)
    }

    @Test
    fun theLibrariesLastReadShowAtOnceInTheNextSession() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        val libraries = listOf(Library("l1", "Movies", true, LibraryKind.Movies, 3))
        h.servers.on("home.test", "GET", "/api/v1/libraries") { json(LibraryList.serializer(), LibraryList(libraries)) }
        h.device.signedInTo("server-1")
        val saved = SavedServer("server-1", "server-1", listOf("http://home.test"))
        val first = h.core.restore(saved)
        assertEquals(Load.Loaded(libraries), first.library.libraries().first(), "none kept before the user is known")
        first.account.currentUser()
        first.library.libraries().first()
        first.close()

        h.servers.on("home.test", "GET", "/api/v1/libraries") { throw IOException("offline") }
        val next = h.core.restore(saved)
        assertEquals(Load.Loaded(libraries), next.library.libraries().first())
    }

    @Test
    fun subtitleSearchReadsAndAddsForTheVersionsFirstFile() = runTest {
        val h = Harness(this)
        h.servers.server("home.test", info("server-1"))
        val video = Track("t-video", TrackType.Video, "hevc", true, "HEVC", "HEVC")
        val version = Version("v1", true, 1, 1, listOf(VersionPart("f1", "Dune.mkv", 1, 1)), listOf(video), listOf("w1"), "")
        val added = Track("t-new", TrackType.Subtitle, "subrip", false, "English", "English", language = "en", subtitle = SubtitleTrackInfo("downloaded"))
        h.servers.on("home.test", "GET", "/api/v1/files/f1/subtitle-results") {
            json(SubtitleResultList.serializer(), SubtitleResultList(listOf(SubtitleResult("b", "en", 10, true, false, false), SubtitleResult("a", "en", 10, false, false, false))))
        }
        h.servers.on("home.test", "POST", "/api/v1/files/f1/subtitles") { json(Track.serializer(), added) }
        h.device.signedInTo("server-1")
        val session = h.core.restore(SavedServer("server-1", "server-1", listOf("http://home.test")))

        assertEquals(listOf("b", "a"), session.playback.subtitleResults(version).map { it.id })
        assertEquals(added, session.playback.addSubtitle(version, "b"))
    }
}

/** This, once [done] holds of it while the test's tasks run; null after 5 seconds. */
private suspend fun Autoplay.await(done: (Autoplay) -> Boolean): Autoplay? = withContext(Dispatchers.Default) {
    withTimeoutOrNull(5.seconds) {
        while (!done(this@await)) delay(10)
        this@await
    }
}
