package com.mmcdole.kivo.android.detail

import android.os.SystemClock
import android.view.KeyEvent
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.mmcdole.kivo.android.HasAppGraph
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.TestDevice
import com.mmcdole.kivo.android.theme.KivoTheme
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.Navigator
import watch.kivo.player.api.infrastructure.ApiClient
import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.api.models.ImageRef
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.LibraryList
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.SeasonInfo
import watch.kivo.player.api.models.SeriesInfo
import watch.kivo.player.api.models.ServerInfo
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.VersionPart
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryList
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.api.models.WorkUserState
import watch.kivo.player.core.server.SavedServer
import watch.kivo.player.core.session.KivoClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.MockRequestHandleScope
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.KSerializer
import org.junit.After
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File
import java.util.UUID
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.assertFalse
import kotlin.test.assertTrue

// A detail page opened from a card shows what the card had at once, its
// artwork, title and details line, with Play, while the page is read, and
// fills in around them: Play keeps focus throughout.

@RunWith(AndroidJUnit4::class)
class DetailSeedTest {
    @get:Rule
    val compose = createComposeRule()

    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val preferences = File(context.cacheDir, "detail-test-${UUID.randomUUID()}.preferences_pb")

    /** The requests the server saw, as "METHOD /path". */
    private val requests: MutableList<String> = CopyOnWriteArrayList()

    /** Let the server answer for the movie's and the series' pages, which it holds back until then. */
    private val movieAnswers = CompletableDeferred<Unit>()
    private val seriesAnswers = CompletableDeferred<Unit>()

    private val server = MockEngine { request ->
        val path = request.url.encodedPath
        requests += "${request.method.value} $path"
        when (path) {
            "/api/v1/server" -> json(ServerInfo.serializer(), ServerInfo("detail-test", "Detail test", "1.0"))
            "/api/v1/libraries" -> json(LibraryList.serializer(), LibraryList(listOf(Library("library", "Movies", true, LibraryKind.Movies, 3))))
            "/api/v1/works/query" ->
                json(WorkSummaryPage.serializer(), WorkSummaryPage(listOf(card, season, card.copy(id = "gone", title = "Ronin")), 3))
            "/api/v1/works/series/children" -> json(WorkSummaryList.serializer(), WorkSummaryList(listOf(season, season2)))
            "/api/v1/works/season/children" -> json(WorkSummaryList.serializer(), WorkSummaryList(listOf(episode)))
            "/api/v1/works/episode" -> json(WorkDetail.serializer(), episodeDetail)
            "/api/v1/works/movie" -> {
                movieAnswers.await()
                json(WorkDetail.serializer(), movie)
            }
            "/api/v1/works/gone" -> respond(
                """{"status":403,"code":"forbidden","title":"Forbidden"}""",
                HttpStatusCode.Forbidden,
                headersOf(HttpHeaders.ContentType, "application/problem+json"),
            )
            "/api/v1/works/series" -> {
                seriesAnswers.await()
                json(WorkDetail.serializer(), series)
            }
            else -> respond("""{"status":404,"code":"notFound"}""", HttpStatusCode.NotFound, headersOf(HttpHeaders.ContentType, "application/problem+json"))
        }
    }

    @After
    fun close() {
        movieAnswers.complete(Unit)
        seriesAnswers.complete(Unit)
        preferences.delete()
    }

    @Test
    fun aCardsPageShowsAtOnceAndPlayKeepsFocusAsItFillsIn() {
        open("movie")
        waitFor { shows(text("Heat")) && focused(node("play")) }
        assertTrue(shows(text("1995 · ", substring = true)), "the card's details line")
        assertFalse(shows(text("A heist.")), "no overview before the page is read")

        movieAnswers.complete(Unit)
        waitFor { shows(text("A heist.")) }
        assertTrue(shows(text(" · Crime", substring = true)), "genres join the line")
        assertTrue(focused(node("play")), "Play kept focus")
    }

    @Test
    fun aSeasonsCardOpensItsSeriesOnItWithoutReadingTheSeasonFirst() {
        open("season")
        waitFor { shows(text("The Wire")) && focused(node("play")) && shows(text("The Target", substring = true)) }
        assertFalse("GET /api/v1/works/season" in requests, "the season's card says which series")

        seriesAnswers.complete(Unit)
        waitFor { shows(text("Baltimore.")) }
        assertTrue(shows(text("S1 E1 · The Target")))
        assertTrue(shows(text("Play")))
        assertTrue(focused(node("play")), "Play kept focus")
        assertFalse("GET /api/v1/works/season" in requests)

        press(KeyEvent.KEYCODE_DPAD_DOWN)
        waitFor { focused(node("Add to Watchlist")) }
    }

    @Test
    fun anEpisodesActionsAreOnOneLineUnderResumeWithRestartInMore() {
        open("episode")
        waitFor { focused(node("play")) && shows(text(" left", substring = true)) }
        assertFalse(shows(text("Restart")))
        press(KeyEvent.KEYCODE_DPAD_DOWN)
        waitFor { focused(node("Add to Watchlist")) }
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        waitFor { focused(node("Mark as unwatched")) }
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        waitFor { focused(node("Audio & Subtitles")) }
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        waitFor { focused(node("More actions")) }
        press(KeyEvent.KEYCODE_DPAD_CENTER)
        waitFor { shows(text("Restart")) }
        press(KeyEvent.KEYCODE_BACK)
        waitFor { focused(node("More actions")) }
        press(KeyEvent.KEYCODE_DPAD_UP)
        waitFor { focused(node("play")) }
    }

    private fun press(key: Int) {
        compose.waitForIdle()
        InstrumentationRegistry.getInstrumentation().sendKeyDownUpSync(key)
    }

    @Test
    fun aPageThatCantBeReadSaysSoUnderWhatTheCardShowed() {
        open("gone")
        waitFor { shows(text("Ronin")) && shows(text("Try again")) }
        assertTrue(focused(node("play")), "Play still has focus")
    }

    /** Reads the library's grid, as a library screen does, then opens [id]'s page. */
    private fun open(id: String) {
        val graph = (context.applicationContext as HasAppGraph).graph
        val core = KivoClient(TestDevice(context, preferences), server)
        val kivo = runBlocking { core.restore(SavedServer("detail-test", "Detail test", listOf("http://kivo.test"))) }
        runBlocking(Dispatchers.Main) {
            val grid = kivo.library.libraryGrid("library")
            grid.state.value.pager.state.first { it.total != null }
            grid.close()
        }
        val session = ServerSession(graph, kivo)
        val navigator = Navigator()
        compose.setContent {
            KivoTheme {
                CompositionLocalProvider(LocalSession provides session) {
                    DetailScreen(session, id, navigator)
                }
            }
        }
    }

    private fun node(tag: String): SemanticsNodeInteraction = compose.onNodeWithTag(tag)

    private fun text(text: String, substring: Boolean = false): SemanticsMatcher = hasText(text, substring)

    private fun focused(node: SemanticsNodeInteraction): Boolean = runCatching { node.assertIsFocused() }.isSuccess

    private fun shows(matcher: SemanticsMatcher): Boolean = compose.onAllNodes(matcher).fetchSemanticsNodes().isNotEmpty()

    /** Waits for [condition], for up to five seconds. */
    private fun waitFor(condition: () -> Boolean) {
        val until = SystemClock.uptimeMillis() + 5_000
        while (!condition()) {
            check(SystemClock.uptimeMillis() < until) { "timed out" }
            compose.waitForIdle()
            SystemClock.sleep(16)
        }
    }

    private fun <T> MockRequestHandleScope.json(serializer: KSerializer<T>, value: T) =
        respond(ApiClient.JSON_DEFAULT.encodeToString(serializer, value), HttpStatusCode.OK, headersOf(HttpHeaders.ContentType, "application/json"))

    private companion object {
        val backdrop = ImageRef("backdrop", blurhash = "LEHV6nWB2yk8pyo0adR*.7kCMdnj")

        val card = WorkSummary(
            id = "movie", kind = WorkKind.Movie, title = "Heat", matchState = MatchState.Matched, available = true,
            images = WorkImages(backdrop = backdrop), year = 1995, durationMs = 10_200_000, communityRating = 8.3,
            communityVotes = 9000, contentRating = "R", libraryId = "library",
        )

        val movie = WorkDetail(
            id = "movie", kind = WorkKind.Movie, title = "Heat", matchState = MatchState.Matched, available = true,
            images = WorkImages(backdrop = backdrop), genres = listOf("Crime"), studios = emptyList(), credits = emptyList(),
            externalIds = emptyList(),
            versions = listOf(Version("version", true, 10_200_000, 1_000, listOf(VersionPart("file", "heat.mkv", 10_200_000, 1_000)), emptyList(), listOf("movie"), "1080p")),
            extras = emptyList(), collections = emptyList(), year = 1995, durationMs = 10_200_000, communityRating = 8.3,
            communityVotes = 9000, contentRating = "R", overview = "A heist.", libraryId = "library",
        )

        val season = WorkSummary(
            id = "season", kind = WorkKind.Season, title = "Season 1", matchState = MatchState.Matched, available = true,
            images = WorkImages(backdrop = backdrop), season = SeasonInfo(1, "series", "The Wire", 1, episodeCount = 1),
        )

        val season2 = WorkSummary(
            id = "season-2", kind = WorkKind.Season, title = "Season 2", matchState = MatchState.Matched, available = true,
            images = WorkImages(backdrop = backdrop), season = SeasonInfo(2, "series", "The Wire", 0, episodeCount = 1),
        )

        val episode = WorkSummary(
            id = "episode", kind = WorkKind.Episode, title = "The Target", matchState = MatchState.Matched, available = true,
            images = WorkImages(), durationMs = 3_600_000,
            episode = EpisodeInfo(1, 1, "series", "The Wire", seasonId = "season"),
        )

        val episodeDetail = movie.copy(
            id = episode.id, kind = WorkKind.Episode, title = episode.title, episode = episode.episode,
            userState = WorkUserState(played = true, positionMs = 300_000),
            versions = listOf(movie.versions.single().copy(
                workIds = listOf(episode.id),
                tracks = listOf(Track("sub", TrackType.Subtitle, "srt", false, "English", "English")),
            )),
        )

        val series = WorkDetail(
            id = "series", kind = WorkKind.Series, title = "The Wire", matchState = MatchState.Matched, available = true,
            images = WorkImages(backdrop = backdrop), genres = emptyList(), studios = emptyList(), credits = emptyList(),
            externalIds = emptyList(), versions = emptyList(), extras = emptyList(), collections = emptyList(), year = 2002,
            series = SeriesInfo(1, seasonCount = 2, nextUp = episode), overview = "Baltimore.",
        )
    }
}
