package watch.kivo.player.core.session

import watch.kivo.player.api.models.PlaybackCapabilities
import watch.kivo.player.api.models.FileCapabilities
import watch.kivo.player.api.models.Chapter
import watch.kivo.player.api.models.CurrentUser
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.PlayDelivery
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayPart
import watch.kivo.player.api.models.PlaybackPreferences
import watch.kivo.player.api.models.PlaybackPreferencesUpdate
import watch.kivo.player.api.models.SubtitleMode
import watch.kivo.player.api.models.UserLimits
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkUserState
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.core.FakeServer
import watch.kivo.player.core.books.BookProgress
import watch.kivo.player.core.books.SleepChoice
import watch.kivo.player.core.books.SleepState
import watch.kivo.player.core.empty
import watch.kivo.player.core.json
import watch.kivo.player.core.player.Autoplay
import watch.kivo.player.core.player.FakeEngine
import watch.kivo.player.core.player.PlayerStatus
import watch.kivo.player.core.settings.VolumeBoost
import io.ktor.http.HttpStatusCode
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.double
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

private const val START = "/api/v1/plays"

// A book of two 10-minute files, its second chapter running across them.
private val chapters = listOf(Chapter(0, 300_000, "One"), Chapter(300_000, 900_000, "Two"), Chapter(900_000, 1_200_000, "Three"))

private fun play(id: String, startMs: Int) = PlayStarted(
    id = id,
    workId = "b1",
    versionId = "v1",
    startMs = startMs,
    durationMs = 1_200_000,
    local = true,
    delivery = PlayDelivery.File,
    url = "plays/$id/media",
    tracks = emptyList(),
    parts = listOf(PlayPart(600_000, "plays/$id/parts/0"), PlayPart(600_000, "plays/$id/parts/1")),
    chapters = chapters,
)

private val book = WorkDetail(
    id = "b1", kind = WorkKind.Book, title = "Project Hail Mary", matchState = MatchState.Matched, available = true,
    images = WorkImages(), genres = emptyList(), studios = emptyList(), credits = emptyList(), externalIds = emptyList(),
    versions = emptyList(), extras = emptyList(), collections = emptyList(),
)

private val capabilities = PlaybackCapabilities(
    video = emptyList(),
    audio = emptyList(),
    subtitles = emptyList(),
    file = FileCapabilities(containers = listOf("mp4")),
)

private class FakeAudio : BookAudio {
    val speeds = mutableListOf<Double>()
    val boosts = mutableListOf<VolumeBoost>()
    val fades = mutableListOf<Long>()
    var restores = 0

    override fun setSpeed(speed: Double) {
        speeds += speed
    }

    override fun setVolumeBoost(boost: VolumeBoost) {
        boosts += boost
    }

    override fun fadeOut(durationMs: Long) {
        fades += durationMs
    }

    override fun restoreVolume() {
        restores++
    }
}

private class BookHarness(val scope: TestScope, startMs: Int = 0) {
    val server = FakeServer(StandardTestDispatcher(scope.testScheduler))
    val engine = FakeEngine()
    val audio = FakeAudio()
    val connection = server.connection()

    /** Whether opening the book fails, as when the server can't be reached. */
    var unopenable = false
    var openedBook = book
    val savedBoost = MutableStateFlow(VolumeBoost.Off)
    val account = SessionAccount(connection, Autoplay(), {}, scope.backgroundScope)
    val model = BookPlayerModel(
        engine = engine,
        audio = audio,
        open = { check(!unopenable) { "unreachable" }; BookSource(openedBook, ServerPlays(connection.plays, connection.reachability), downloaded = false) },
        capabilities = { capabilities },
        readSpeed = { account.currentUser().playback.bookSpeed },
        saveSpeed = { account.updatePlayback(PlaybackPreferencesUpdate(bookSpeed = it)) },
        volumeBoost = savedBoost,
        saveVolumeBoost = { savedBoost.value = it },
        scope = scope.backgroundScope,
        now = { scope.testScheduler.currentTime },
    )

    init {
        server.on("GET", "/api/v1/users/me") { json(CurrentUser.serializer(), CurrentUser("u1", "anna", false, UserLimits(), PlaybackPreferences(SubtitleMode.Smart, true, true, 1.25))) }
        server.on("PATCH", "/api/v1/users/me") { json(CurrentUser.serializer(), CurrentUser("u1", "anna", false, UserLimits(), PlaybackPreferences(SubtitleMode.Smart, true, true, 1.5))) }
        server.on("POST", START) { json(PlayStarted.serializer(), play("s1", startMs), HttpStatusCode.Created) }
        server.on("PATCH", "$START/s1") { empty() }
        server.on("POST", "$START/s1/stop") { empty() }
    }

    /** Plays the book and lets the engine start it. */
    fun start(positionMs: Long? = null) {
        model.play("b1", positionMs)
        scope.runCurrent()
        engine.current.onReady()
        scope.runCurrent()
    }

    /** The engine played to [positionMs]. */
    fun at(positionMs: Long) {
        engine.positionMs = positionMs
        engine.current.onTime()
    }
}

private fun body(text: String) = Json.parseToJsonElement(text).jsonObject

class BookPlayerModelTest {
    @Test
    fun restoringAndSeekingDoNotStartPlaybackUntilPlay() = runTest {
        val h = BookHarness(this)
        h.model.restore { book }
        runCurrent()
        assertEquals(book, h.model.state.value.work)
        h.model.skipForward()
        assertTrue(h.engine.loads.isEmpty())
        assertTrue(h.server.to("POST", START).isEmpty())
        h.model.resume()
        runCurrent()
        assertEquals(30_000, body(h.server.to("POST", START).single().body)["positionMs"]?.jsonPrimitive?.int)
    }

    @Test
    fun skipsBeforePlaybackUseThePositionAvailableWhenTheBookOpens() = runTest {
        val h = BookHarness(this)
        h.model.restore { book.copy(userState = WorkUserState(played = false, positionMs = 60_000)) }
        runCurrent()
        h.model.skipBack()
        assertEquals(50_000L, h.model.state.value.player.positionMs)
        h.openedBook = book.copy(userState = WorkUserState(played = false, positionMs = 900_000))
        h.model.resume()
        h.model.skipBack()
        runCurrent()
        assertEquals(880_000, body(h.server.to("POST", START).single().body)["positionMs"]?.jsonPrimitive?.int)
    }

    @Test
    fun aChapterChosenWhileStartingTakesPrecedenceOverResume() = runTest {
        val h = BookHarness(this)
        val gate = CompletableDeferred<Unit>()
        h.server.on("POST", START) {
            gate.await()
            json(PlayStarted.serializer(), play("s1", 600_000), HttpStatusCode.Created)
        }
        h.model.play("b1")
        runCurrent()
        assertEquals(1, h.server.to("POST", START).size)
        h.model.play("b1", positionMs = 300_000)
        gate.complete(Unit)
        runCurrent()
        h.engine.current.onReady()
        runCurrent()
        assertEquals(300_000L, h.engine.positionMs)
        assertEquals(1, h.engine.loads.size)
    }

    @Test
    fun playRetriesAPlaybackFailure() = runTest {
        val h = BookHarness(this)
        h.start()
        h.engine.fail()
        runCurrent()
        assertEquals(PlayerStatus.Error, h.model.state.value.player.status)
        h.model.resume()
        runCurrent()
        h.engine.current.onReady()
        runCurrent()
        assertTrue(h.model.state.value.playing)
        assertNull(h.model.state.value.failure)
    }

    @Test
    fun speedOnlyChangesListeningTime() = runTest {
        val h = BookHarness(this)
        h.start()
        val progress = assertIs<BookProgress>(h.model.state.value.progress)
        assertEquals(600_000, progress.listeningTimeMs(2.0))
        assertEquals(1_200_000, progress.remainingMs)
    }

    @Test
    fun offClearsTheRestartOffer() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSleep(SleepChoice.Minutes(5))
        advanceTimeBy(300_001)
        h.model.stopSleep()
        h.model.resume()
        assertEquals(SleepState.Off, h.model.state.value.sleep)
    }

    @Test
    fun playAfterTheBookFailedToOpenOpensItAgain() = runTest {
        val h = BookHarness(this)
        h.unopenable = true
        h.model.play("b1")
        runCurrent()
        assertEquals(PlayerStatus.Error, h.model.state.value.player.status)

        h.unopenable = false
        h.model.togglePlay()
        runCurrent()
        h.engine.current.onReady()
        runCurrent()

        assertEquals(PlayerStatus.Playing, h.model.state.value.player.status)
        assertEquals("b1", h.model.state.value.workId)
    }

    @Test
    fun streamsThroughThePlayAtTheUsersSpeed() = runTest {
        val h = BookHarness(this, startMs = 420_000)
        h.start()

        val state = h.model.state.value
        assertEquals("b1", state.workId)
        assertEquals(book, state.work)
        assertEquals(PlayerStatus.Playing, state.player.status)
        assertEquals(false, state.player.paused)
        assertEquals(1.25, state.speed, "the user's speed")
        assertEquals(1.25, h.audio.speeds.last())
        val progress = assertIs<BookProgress>(state.progress)
        assertEquals(1, progress.chapterIndex, "the play's chapters")
        assertEquals("Two", progress.chapterTitle)
        assertEquals(120_000, progress.chapterElapsedMs)
        assertEquals(780_000, progress.remainingMs)
        assertEquals(1, h.server.to("POST", START).size)
    }

    @Test
    fun chaptersMoveByThePreviousRuleAndNextAcrossParts() = runTest {
        val h = BookHarness(this)
        h.start()

        h.at(450_000)
        h.model.nextChapter()
        assertEquals(900_000, h.engine.seeks.last(), "into the second file")
        h.model.nextChapter()
        assertEquals(1, h.engine.seeks.size, "none after the last")

        h.engine.current.onSeeked()
        h.at(902_000)
        h.model.previousChapter()
        assertEquals(300_000, h.engine.seeks.last(), "within 3 s of a start: the chapter before")
        h.engine.current.onSeeked()
        h.at(320_000)
        h.model.previousChapter()
        assertEquals(300_000, h.engine.seeks.last(), "later: its own start")

        h.engine.current.onSeeked()
        h.at(320_000)
        h.model.seekInChapter(1, 500_000)
        assertEquals(800_000, h.engine.seeks.last(), "the seek bar spans the chapter")
        h.model.seekInChapter(1, 10_000_000)
        assertEquals(900_000, h.engine.seeks.last(), "and no further")

        h.model.skipBack()
        assertEquals(890_000, h.engine.seeks.last())
        h.model.playChapter(0)
        assertEquals(0, h.engine.seeks.last())
    }

    @Test
    fun skipsMoveTenBackAndThirtyForwardAcrossChaptersAndNowPlayingFollows() = runTest {
        val h = BookHarness(this)
        h.start()

        h.at(290_000)
        h.model.skipForward()
        assertEquals(320_000, h.engine.seeks.last(), "30 s on, into the next chapter")
        runCurrent()
        var progress = assertIs<BookProgress>(h.model.state.value.progress)
        assertEquals(1, progress.chapterIndex, "the chapter at once, before the engine plays there")
        assertEquals(20_000, progress.chapterElapsedMs)
        assertEquals(600_000, progress.chapterDurationMs)

        h.engine.current.onSeeked()
        h.at(305_000)
        h.model.skipBack()
        assertEquals(295_000, h.engine.seeks.last(), "10 s back, into the chapter before")
        runCurrent()
        progress = assertIs<BookProgress>(h.model.state.value.progress)
        assertEquals(0, progress.chapterIndex)
        assertEquals(295_000, progress.chapterElapsedMs)

        h.engine.current.onSeeked()
        h.at(5_000)
        h.model.skipBack()
        assertEquals(0, h.engine.seeks.last(), "no further back than the start")
        h.engine.current.onSeeked()
        h.at(1_190_000)
        h.model.skipForward()
        assertEquals(1_200_000, h.engine.seeks.last(), "nor on than the end")
    }

    @Test
    fun aChoiceOfSpeedIsKeptForTheUser() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSpeed(1.5)
        runCurrent()

        assertEquals(1.5, h.model.state.value.speed)
        assertEquals(1.5, h.audio.speeds.last())
        val patch = body(h.server.to("PATCH", "/api/v1/users/me").single().body)
        assertEquals(1.5, patch["playback"]?.jsonObject?.get("bookSpeed")?.jsonPrimitive?.double)
    }

    @Test
    fun volumeBoostAppliesLiveAndFollowsDeviceSettings() = runTest {
        val h = BookHarness(this)
        h.savedBoost.value = VolumeBoost.Medium
        h.start()

        assertEquals(VolumeBoost.Medium, h.model.state.value.volumeBoost)
        assertEquals(VolumeBoost.Medium, h.audio.boosts.last())

        h.model.setVolumeBoost(VolumeBoost.High)
        runCurrent()
        assertEquals(VolumeBoost.High, h.model.state.value.volumeBoost)
        assertEquals(VolumeBoost.High, h.audio.boosts.last())
        assertEquals(VolumeBoost.High, h.savedBoost.value)

        // A change made from Settings reaches the playing book live.
        h.savedBoost.value = VolumeBoost.Low
        runCurrent()
        assertEquals(VolumeBoost.Low, h.model.state.value.volumeBoost)
        assertEquals(VolumeBoost.Low, h.audio.boosts.last())

        h.model.stop()
        runCurrent()
        assertEquals(VolumeBoost.Low, h.model.state.value.volumeBoost)
    }

    @Test
    fun theSleepTimerFadesOverTheLastTenSecondsThenPauses() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSleep(SleepChoice.Minutes(5))
        assertEquals(SleepState.Running(SleepChoice.Minutes(5), 300_000, fading = false), h.model.state.value.sleep)

        advanceTimeBy(290_001)
        assertEquals(listOf(10_000L), h.audio.fades)
        assertEquals(SleepState.Running(SleepChoice.Minutes(5), 10_000, fading = true), h.model.state.value.sleep)
        assertEquals(false, h.engine.paused)

        advanceTimeBy(10_000)
        assertTrue(h.engine.paused, "paused at the end")
        assertEquals(1, h.audio.restores, "with the volume back for next time")
        assertIs<SleepState.Expired>(h.model.state.value.sleep)
        advanceTimeBy(59_000)
        h.model.togglePlay()
        assertEquals(SleepState.Running(SleepChoice.Minutes(5), 300_000, false), h.model.state.value.sleep)
        assertTrue(!h.engine.paused)
    }

    @Test
    fun aPausedBookDoesntSpendTheTimerAndOffUndoesTheFade() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSleep(SleepChoice.Minutes(10))
        h.model.pause()
        advanceTimeBy(600_000)
        assertEquals(SleepState.Running(SleepChoice.Minutes(10), 600_000, fading = false), h.model.state.value.sleep)

        h.model.resume()
        advanceTimeBy(595_001)
        assertEquals(listOf(10_000L), h.audio.fades)
        h.model.stopSleep()
        assertEquals(1, h.audio.restores)
        assertEquals(SleepState.Off, h.model.state.value.sleep)
        advanceTimeBy(60_000)
        assertEquals(false, h.engine.paused, "cancelled: it plays on")
    }

    @Test
    fun endOfChapterPausesAtTheChaptersEndAndFollowsAChapterMove() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSpeed(1.0)
        h.at(100_000)
        h.model.setSleep(SleepChoice.EndOfChapter)
        assertEquals(200_000, (h.model.state.value.sleep as SleepState.Running).remainingMs)

        // Moved to the second chapter: it ends at 15:00 now.
        h.model.nextChapter()
        h.engine.current.onSeeked()
        h.at(892_000)
        advanceTimeBy(251)
        assertEquals(listOf(8_000L), h.audio.fades)

        h.at(900_200)
        advanceTimeBy(250)
        assertTrue(h.engine.paused)
        assertEquals(900_000, h.engine.seeks.last(), "kept at the chapter's end, the next one's start")
        assertIs<SleepState.Expired>(h.model.state.value.sleep)
        h.engine.positionMs = 899_999
        h.model.resume()
        assertEquals(300_000, assertIs<SleepState.Running>(h.model.state.value.sleep).remainingMs)
    }

    @Test
    fun aLatePlayDoesNotRearmTheTimer() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSleep(SleepChoice.Minutes(5))
        advanceTimeBy(360_001)
        assertEquals(SleepState.Off, h.model.state.value.sleep)
        h.model.resume()
        assertEquals(SleepState.Off, h.model.state.value.sleep)
        assertTrue(!h.engine.paused)
    }

    @Test
    fun changingBooksDuringTheRestartWindowClearsTheOffer() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.setSleep(SleepChoice.Minutes(5))
        advanceTimeBy(300_001)
        assertIs<SleepState.Expired>(h.model.state.value.sleep)
        h.model.play("b2")
        runCurrent()
        assertEquals(SleepState.Off, h.model.state.value.sleep)
    }

    @Test
    fun quickSkipsUseThePendingPosition() = runTest {
        val h = BookHarness(this)
        h.start(0)
        h.model.skipForward()
        h.engine.positionMs = 0
        h.model.skipForward()
        assertEquals(60_000, h.engine.seeks.last())
    }

    @Test
    fun stopSavesThePlaceAndUnloadsTheBook() = runTest {
        val h = BookHarness(this)
        h.start()
        h.at(450_000)
        h.model.stop()
        runCurrent()

        assertEquals(450_000, body(h.server.to("POST", "$START/s1/stop").single().body)["positionMs"]?.jsonPrimitive?.int)
        assertNull(h.model.state.value.workId, "the mini player goes")
        assertEquals(1, h.engine.unloads)
    }

    @Test
    fun theSameBookSeeksRatherThanStartingAgain() = runTest {
        val h = BookHarness(this)
        h.start()
        h.model.pause()
        h.model.play("b1", positionMs = 900_000)
        runCurrent()

        assertEquals(1, h.server.to("POST", START).size)
        assertEquals(900_000, h.engine.seeks.last())
        assertEquals(false, h.engine.paused)
    }
}
