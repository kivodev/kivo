package watch.kivo.player.core.session

import watch.kivo.player.core.server.Bandwidth
import watch.kivo.player.api.models.ServerInfo
import watch.kivo.player.api.result
import watch.kivo.player.core.server.Compatibility
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.Done
import watch.kivo.player.core.done
import watch.kivo.player.core.downloads.DownloadStorage
import watch.kivo.player.core.server.compatibility
import watch.kivo.player.core.server.ClientId
import watch.kivo.player.core.server.LinkState
import watch.kivo.player.core.server.NetworkEpoch
import watch.kivo.player.core.server.isLinkLocal
import watch.kivo.player.core.server.probeClient
import watch.kivo.player.core.server.SavedServer
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.server.ServerList
import watch.kivo.player.core.server.SignIn
import watch.kivo.player.core.caps.CapabilityReport
import watch.kivo.player.core.server.Discovery
import watch.kivo.player.core.server.FoundAddress
import watch.kivo.player.core.server.FoundServer
import watch.kivo.player.core.server.serviceUrl
import watch.kivo.player.core.downloads.Downloads
import watch.kivo.player.core.downloads.NetworkPath
import watch.kivo.player.core.downloads.TransferEvent
import watch.kivo.player.core.downloads.db.DownloadDatabase
import watch.kivo.player.core.player.Autoplay
import watch.kivo.player.core.quietly
import watch.kivo.player.core.settings.DeviceSettings
import watch.kivo.player.core.settings.DeviceSettingsStore
import watch.kivo.player.core.settings.DownloadQuality
import watch.kivo.player.core.settings.Quality
import watch.kivo.player.core.settings.VolumeBoost
import io.ktor.client.engine.HttpClientEngine
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.Job
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.launch
import kotlin.coroutines.CoroutineContext
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.time.Duration.Companion.milliseconds

/**
 * The core as an app holds it, one for the app's life, on the [device] it
 * runs on: where the app is ([state]), the servers it has signed in to and
 * signing in to one, this device's settings, and its downloads. Each server
 * it opens is a [KivoSession].
 *
 * What it gives the apps keeps to what SKIE bridges safely: every suspend
 * function declares `@Throws`, so a failure reaches Swift as an error rather
 * than ending the app; a change the user makes answers with its failure
 * ([watch.kivo.player.core.Done]) and throws only when cancelled; and no Flow
 * an app collects can fail, since a failure escaping a Flow ends a Swift app.
 *
 * Its work runs on the main thread, for the app's life ([scope]); a test
 * gives its own scope, an HTTP [engine] in place of the platform's, and a
 * [clock] for the video player's waits, such as a test dispatcher's virtual
 * time, in place of the main thread's.
 */
class KivoClient internal constructor(
    internal val device: Device,
    private val engine: HttpClientEngine?,
    internal val scope: CoroutineScope,
    internal val clock: CoroutineContext = EmptyCoroutineContext,
) {
    /** The core on [device], over the platform's HTTP client. */
    constructor(device: Device) : this(device, null, MainScope())

    /** The core on [device] over [engine], as tests give Ktor's mock engine. */
    constructor(device: Device, engine: HttpClientEngine) : this(device, engine, MainScope())

    /** The core on [device] over [engine], with the video player's waits on [clock], as UI tests give a test dispatcher. */
    constructor(device: Device, engine: HttpClientEngine, clock: CoroutineContext) : this(device, engine, MainScope(), clock)

    /** Up next's run of episodes played on without input, across the app's players. */
    internal val autoplay = Autoplay()

    private val preferences = device.preferences
    private val serverList = ServerList(preferences)
    private val deviceSettings = DeviceSettingsStore(preferences, DownloadQuality.defaultOn(device.platform))
    private val clientIds = ClientId(preferences)

    /** Asks addresses who's there, for finding servers and every connection's probes, for the app's life. */
    private val probes = probeClient(engine, device.identity)
    private val discovery = Discovery(probes)

    internal val report = CapabilityReport(device.capabilities) { settingsNow().audio }

    /** Each library's grid as this device last left it, read as a server opens. */
    internal val savedGrids = SavedGrids(preferences, scope)

    /** The download rate Auto quality goes by. */
    internal val bandwidth = Bandwidth(preferences)

    /** The device's downloads, of whichever server is signed in; null on a device without them. */
    internal val downloads: Downloads? = device.downloads?.let {
        Downloads(DownloadDatabase(it.driver), it.disk, it.transport, ::settingsNow, scope)
    }

    /** Aggregate storage only, available even when no account can sign in. */
    @Throws(Exception::class)
    suspend fun downloadStorage(): DownloadStorage? = downloads?.storage()

    /** Explicit device-wide cleanup. Keep pending progress for each account. */
    @Throws(CancellationException::class)
    suspend fun clearDeviceDownloads(): Done<Unit> = done { checkNotNull(downloads).clearDevice() }

    /** The servers this app has signed in to, the last signed in to last. */
    val servers: Flow<List<SavedServer>> = serverList.servers.catch { emit(emptyList()) }

    /** This device's settings ("This device" in Settings), defaults where unset. */
    val settings: Flow<DeviceSettings> = deviceSettings.values.catch { emit(DeviceSettings()) }

    internal suspend fun settingsNow(): DeviceSettings = settings.first()

    internal suspend fun clientId(): String = clientIds.get()

    /** From the platform's background transfers: how a transfer is going. Any thread. */
    fun transferChanged(event: TransferEvent) {
        downloads?.transferred(event)
    }

    /** The device's network attachments: a plain-HTTP address is trusted with a session only on the one it was proven on. */
    internal val network = NetworkEpoch()

    /** The device's network changed, and it has one: the open session picks its server's address again. */
    internal val networkChanges = MutableSharedFlow<Unit>(extraBufferCapacity = 1, onBufferOverflow = BufferOverflow.DROP_OLDEST)

    /**
     * From the platform, each time the device's network changes, as to
     * another Wi-Fi or a VPN: whether the device has a network, and whether
     * it's cellular or another expensive one. Any thread.
     */
    fun networkChanged(online: Boolean, expensive: Boolean) {
        // First, so no request after this carries a token to an address proven on the network before.
        network.changed()
        downloads?.network(NetworkPath(online, expensive))
        if (online) networkChanges.tryEmit(Unit)
    }

    /**
     * A server the platform's DNS-SD browser resolved: at the first of
     * [hosts] on [port] whose `GET /api/v1/server` answers with the [id] its
     * TXT record names, over HTTPS when [tls], under [path]; null when none
     * does.
     */
    @Throws(Exception::class)
    suspend fun confirmDiscovered(id: String, hosts: List<String>, port: Int, tls: Boolean, path: String): FoundServer? =
        discovery.confirm(FoundAddress(id, hosts.map { serviceUrl(it, port, tls, path) }))

    /** The server at a typed address, such as `192.168.1.20` or `https://kivo.example.com`. */
    @Throws(Exception::class)
    suspend fun serverAt(address: String): FoundServer = discovery.serverAt(address)

    /** A saved server at a local address that answers as it, else a public one; null when none does. */
    @Throws(Exception::class)
    suspend fun reach(server: SavedServer): FoundServer? = discovery.reach(server)

    /**
     * Whether this app and the server that says [info] of itself work
     * together: what an app asks of a server it found before it offers
     * sign-in, and again as the person tries again.
     */
    fun compatibility(info: ServerInfo): Compatibility =
        compatibility(info.version, info.minAppVersion, device.identity.appVersion)

    private val mutableState = MutableStateFlow<AppState>(AppState.Starting)

    /**
     * Where the app is, which its root shows. [start] opens the server last
     * signed in to; a sign-in the app made shows through [signedIn]; a
     * session that ends, by the user, a `401` or the live events closing
     * with 4401, goes back to signing in to its server.
     */
    val state: StateFlow<AppState> = mutableState.asStateFlow()

    private val foreground = MutableStateFlow(false)
    private var started = false

    /** The server being opened, which leaving for sign-in or another server ends. */
    private var opening: Job? = null

    /**
     * Opens the last server signed in to that this device still holds a
     * session on, else signs in. Once, as the app starts, when the platform
     * is ready for the downloads to go on.
     */
    fun start() {
        if (started) return
        started = true
        open {
            val saved = quietly { lastSignedIn() }
            if (saved == null) mutableState.value = AppState.SignedOut(null) else enter(saved)
        }
    }

    /** Tries the server that couldn't be reached again. */
    fun retry() {
        val server = (state.value as? AppState.Unreachable)?.server ?: return
        mutableState.value = AppState.Starting
        open { enter(server) }
    }

    /** The app signed in, as [session]: its server shows, in place of the one open, until it's signed out. */
    fun signedIn(session: KivoSession) {
        opening?.cancel()
        show(session)
    }

    /**
     * Leaves the server for sign-in, to choose a server again. The device
     * stays signed in to it, and keeps its downloads.
     */
    fun changeServer() {
        opening?.cancel()
        (state.value as? AppState.SignedIn)?.session?.close()
        autoplay.enabled = true
        autoplay.reset()
        mutableState.value = AppState.SignedOut(null)
    }

    /**
     * From the platform, as the app comes to the foreground and as it
     * leaves it. While it's there, the signed-in server's live events run
     * ([KivoSession.runLiveEvents]), and its downloads are brought up to
     * date as it comes. A server that couldn't be reached is tried again as
     * the app comes, as it may have been tried while the app was in the
     * background, where the network may be held back.
     */
    fun setForeground(active: Boolean) {
        foreground.value = active
        if (active) retry()
    }

    private fun open(work: suspend () -> Unit) {
        opening?.cancel()
        opening = scope.launch { work() }
    }

    /**
     * Opens [server] at the first of its addresses that answers as it:
     * signed in, signing in again when its session has ended, or
     * unreachable. One that doesn't answer still opens signed in, at once,
     * when the device keeps downloads of it, which play without it; its
     * reads ask until it answers.
     */
    private suspend fun enter(server: SavedServer) {
        val session = quietly { restore(server, retries = REACH_RETRIES) } ?: run {
            mutableState.value = AppState.SignedOut(server)
            return
        }
        when {
            !session.isSignedIn -> {
                session.close()
                mutableState.value = AppState.SignedOut(server)
            }
            session.unreachable.value && downloads?.has(session.connection) != true -> {
                session.close()
                mutableState.value = AppState.Unreachable(server)
            }
            else -> show(session)
        }
    }

    /** Signed in: shows [session]'s server until it's signed out, then signs in to it again. */
    private fun show(session: KivoSession) {
        (state.value as? AppState.SignedIn)?.session?.takeIf { it !== session }?.close()
        autoplay.enabled = true
        autoplay.reset()
        mutableState.value = AppState.SignedIn(session)
        // Who the app is signed in as, read as the server opens, or once it answers; the stored user shows until then.
        session.scope.launch { quietly { session.awaitReachable() } }
        session.scope.launch {
            session.awaitSignOut()
            autoplay.enabled = true
            autoplay.reset()
            mutableState.value = AppState.SignedOut(session.savedServer.value)
            session.close()
        }
    }

    init {
        scope.launch {
            combine(state, foreground) { state, active -> (state as? AppState.SignedIn)?.session?.takeIf { active } }
                .distinctUntilChanged()
                .collectLatest { session ->
                    if (session == null) return@collectLatest
                    // On the session rather than here, so a sync under way goes on as the app leaves the foreground.
                    session.scope.launch { quietly { session.downloads?.sync() } }
                    quietly { session.runLiveEvents() }
                }
        }
        // A server that couldn't be reached is tried again whenever the device gets a network.
        scope.launch {
            @OptIn(FlowPreview::class)
            networkChanges.debounce(NETWORK_SETTLE).collect { retry() }
        }
    }

    /** [servers] as they are now. */
    @Throws(Exception::class)
    suspend fun savedServers(): List<SavedServer> = servers.first()

    /** The last server signed in to that this device still holds a session for; null when there's none. */
    internal suspend fun lastSignedIn(): SavedServer? =
        savedServers().lastOrNull { ServerConnection.holdsSession(device.secureStore, it.id) }

    /**
     * A saved server, with this device's session on it restored when one is
     * held ([KivoSession.isSignedIn]). It's opened at the address [reach]
     * would pick, a plain-HTTP one only when it proves itself with the
     * server's key, and kept with the addresses it gives now; else at its
     * first, as [KivoSession.unreachable].
     */
    @Throws(Exception::class)
    suspend fun restore(server: SavedServer): KivoSession = restore(server, retries = 0)

    private suspend fun restore(server: SavedServer, retries: Int): KivoSession {
        val addresses = server.addresses.filterNot(::isLinkLocal).ifEmpty { server.addresses }
        val connection = connection(server.id, addresses.first(), addresses)
        return try {
            connection.restore()
            var found = connection.reach()?.let { (at, info) -> FoundServer(at, info) }
            // The network may still be waking as the app starts, so retry before declaring it unreachable.
            if (found == null && retries > 0 && connection.signedIn.value && downloads?.has(connection) != true) {
                repeat(retries) {
                    if (found == null) {
                        delay(REACH_RETRY)
                        found = connection.reach()?.let { (at, info) -> FoundServer(at, info) }
                    }
                }
            }
            val saved = if (found != null && connection.signedIn.value) save(connection, found.info) else server
            savedGrids.load()
            KivoSession(saved, connection, this, found?.info).also {
                if (found == null) connection.reachability.unanswered()
            }
        } catch (t: Throwable) {
            connection.close()
            throw t
        }
    }

    /**
     * Signs in to [found] with a password, as a session named [name], and
     * saves the server; a wrong password is a [RequestProblem.Refused].
     */
    @Throws(Exception::class)
    suspend fun signIn(found: FoundServer, username: String, password: String, name: String): KivoSession {
        val connection = connection(found.info.id, found.baseUrl)
        return try {
            SignIn(connection, name, clientId()).withPassword(username, password)
            session(found, connection)
        } catch (t: Throwable) {
            connection.close()
            throw t
        }
    }

    /**
     * Signs in to [found] by linking, as a session named [name]: the
     * code to show while it waits, replaced by a new one when it expires or
     * is declined ([LinkProgress.Waiting.declined] after a decline), then
     * the signed-in session, with the server saved as [signIn] saves it.
     * Collecting again starts a new code. It never fails: a failure is
     * [LinkProgress.Failed].
     */
    fun signInByLink(found: FoundServer, name: String): Flow<LinkProgress> = flow {
        val connection = connection(found.info.id, found.baseUrl)
        var handedOff = false
        try {
            val signIn = SignIn(connection, name, clientId())
            var declined = false
            var again = true
            while (again) {
                again = false
                signIn.link().collect { state ->
                    when (state) {
                        is LinkState.Waiting -> emit(LinkProgress.Waiting(state.code, state.linkUrl, declined))
                        is LinkState.SignedIn -> {
                            val session = session(found, connection)
                            handedOff = true
                            emit(LinkProgress.SignedIn(session))
                        }
                        LinkState.Denied -> {
                            declined = true
                            again = true
                        }
                        LinkState.Expired -> {
                            declined = false
                            again = true
                        }
                    }
                }
            }
        } finally {
            if (!handedOff) connection.close()
        }
    }.catch { e ->
        if (e is CancellationException) throw e
        emit(LinkProgress.Failed(RequestProblem.of(e)))
    }

    private fun connection(serverId: String, baseUrl: String, addresses: List<String> = listOf(baseUrl)) =
        ServerConnection(
            serverId, baseUrl, device.secureStore, preferences, engine,
            addresses = addresses, network = network, identity = device.identity, probes = probes,
        )

    /** The session [connection] just signed in as, with its server saved ([save]); as [found] said it is when it doesn't answer again. */
    private suspend fun session(found: FoundServer, connection: ServerConnection): KivoSession {
        savedGrids.load()
        val saved = save(connection, found.info)
        currentCoroutineContext().ensureActive()
        return KivoSession(saved, connection, this, found.info)
    }

    /**
     * Saves the server at [connection] as the server last signed in to, with
     * the addresses it gives a signed-in app: its local URLs, the address it
     * answered at, then its public URL. When it doesn't answer, as
     * [otherwise] says it is.
     */
    private suspend fun save(connection: ServerConnection, otherwise: ServerInfo): SavedServer {
        val info = quietly { connection.setup.getServer().result() } ?: otherwise
        val saved = SavedServer(info, connection.baseUrl)
        serverList.save(saved)
        connection.address.remember(saved.addresses)
        return saved
    }

    /** Saves [server] again, as its session hears it's changed. */
    internal suspend fun resave(server: SavedServer) = serverList.save(server)

    /** Saves [transform] of this device's settings; downloads under way go on under the new ones at once. */
    @Throws(Exception::class)
    suspend fun updateDeviceSettings(transform: (DeviceSettings) -> DeviceSettings) {
        deviceSettings.update(transform)
        downloads?.settingsChanged()
    }

    @Throws(Exception::class)
    suspend fun setLocalQuality(quality: Quality) = updateDeviceSettings { it.copy(localQuality = quality) }

    @Throws(Exception::class)
    suspend fun setRemoteQuality(quality: Quality) = updateDeviceSettings { it.copy(remoteQuality = quality) }

    @Throws(Exception::class)
    suspend fun setAllowDirectPlay(allowed: Boolean) = updateDeviceSettings { it.copy(allowDirectPlay = allowed) }

    /** Maximum audio channels: 2, 6 or 8, or 0 for Auto. */
    @Throws(Exception::class)
    suspend fun setMaxAudioChannels(channels: Int) =
        updateDeviceSettings { it.copy(audio = it.audio.copy(maxChannels = channels.takeIf { n -> n > 0 })) }

    @Throws(Exception::class)
    suspend fun setDialogueBoost(on: Boolean) = updateDeviceSettings { it.copy(dialogueBoost = on) }

    @Throws(Exception::class)
    suspend fun setBookVolumeBoost(boost: VolumeBoost) = updateDeviceSettings { it.copy(bookVolumeBoost = boost) }


    @Throws(Exception::class)
    suspend fun setDownloadQuality(quality: DownloadQuality) = updateDeviceSettings { it.copy(downloadQuality = quality) }

    /** Allows cellular downloads or no longer does; the downloads under way go on under the new rule at once. */
    @Throws(Exception::class)
    suspend fun setCellularDownloads(allowed: Boolean) = updateDeviceSettings { it.copy(cellularDownloads = allowed) }
}

/** How many more times opening a server tries before saying it can't be reached, and how long it waits between. */
private const val REACH_RETRIES = 2
private val REACH_RETRY = 1500.milliseconds

/** Where signing in by linking is ([KivoClient.signInByLink]). */
sealed interface LinkProgress {
    /**
     * Show [code], as [groupedCode], and [linkUrl] as a QR code, until
     * someone answers it; [declined] when it replaces a code declined on
     * the other device.
     */
    data class Waiting(val code: String, val linkUrl: String, val declined: Boolean = false) : LinkProgress {
        /** The code as people read it across a room: two groups of three, "K7Q-2M9". */
        val groupedCode: String get() = if (code.length == 6) code.take(3) + "-" + code.drop(3) else code
    }

    /** Approved: the app is signed in, as [session]. */
    data class SignedIn(val session: KivoSession) : LinkProgress

    /** The link couldn't be started or followed, for [problem]. */
    data class Failed(val problem: RequestProblem) : LinkProgress
}
