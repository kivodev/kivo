package watch.kivo.player.core.session

import watch.kivo.player.api.models.Capabilities
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.result
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.quietly
import watch.kivo.player.core.books.BookChapters
import watch.kivo.player.core.books.BookProgress
import watch.kivo.player.core.books.SLEEP_RESTART_WINDOW_MS
import watch.kivo.player.core.books.SleepChoice
import watch.kivo.player.core.books.SleepCommand
import watch.kivo.player.core.books.SleepState
import watch.kivo.player.core.books.SleepTimer
import watch.kivo.player.core.downloads.Downloads
import watch.kivo.player.core.player.SKIP_BACK_MS
import watch.kivo.player.core.player.SKIP_FORWARD_MS
import watch.kivo.player.core.player.PlayerEngine
import watch.kivo.player.core.player.PlayRequest
import watch.kivo.player.core.player.PlayController
import watch.kivo.player.core.player.PlaySource
import watch.kivo.player.core.player.PlayerFailure
import watch.kivo.player.core.player.PlayerState
import watch.kivo.player.core.player.PlayerStatus
import watch.kivo.player.core.player.failureOf
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlin.time.TimeSource

/**
 * The book player: one per signed-in server, a [PlayController] for each book
 * it plays, over the platform's [engine], so it keeps playing while the app
 * browses. It opens a book through [open], from a download or the server, and
 * keeps what the mini player, Now Playing and the lock screen show: the
 * chapter playing and where in it, the whole book's progress and time left,
 * the user's speed and the sleep timer. Its commands are theirs: play and
 * pause, 10 seconds back and 30 forward, a seek within the chapter, previous
 * chapter with the 3-second rule, next chapter, a chapter from the list, the
 * speed, which it saves for the user on every device, the sleep timer, and
 * stop, which saves the place, as a video starting does. A play within 15
 * seconds of the sleep timer pausing the book starts the timer again; a play
 * of a book that failed tries it again.
 *
 * Call it on one thread, [scope]'s, as the controller.
 */
class BookPlayerModel internal constructor(
    private val engine: PlayerEngine,
    private val audio: BookAudio,
    private val open: suspend (workId: String) -> BookSource,
    private val capabilities: suspend () -> Capabilities,
    private val readSpeed: suspend () -> Double,
    private val saveSpeed: suspend (Double) -> Boolean,
    private val scope: CoroutineScope,
    private val now: () -> Long = TimeSource.Monotonic.markNow().let { start -> { start.elapsedNow().inWholeMilliseconds } },
) {
    private val mutableState = MutableStateFlow(BookPlayerState())
    val state: StateFlow<BookPlayerState> = mutableState.asStateFlow()

    private var controller: PlayController? = null
    private var loading: Job? = null
    private var chaptersOf: String? = null
    private val sleep = SleepTimer()
    private var sleeping: Job? = null

    /** Where End of chapter pauses: the end of the chapter playing when it was set or last moved. */
    private var chapterEndMs = 0L

    /** When the sleep timer paused the book, on [now]'s clock, while a play starts it again. */
    private var restartOpenedAt = 0L

    /** Where the sleep timer left the book as it paused it: the next chapter's start after End of chapter. */
    private var restartFromMs: Long? = null
    private var restartClosing: Job? = null

    /** A speed chosen here that the server hasn't taken yet: its own isn't read over it. */
    private var speedChosen = false
    private var speedChoices = 0

    /** Whether the book being opened stays paused once it's ready ([load]), until a play. */
    private var opensPaused = false

    /** The last sleep timer chosen, which the menu offers first. */
    val lastSleep: SleepChoice? get() = sleep.last

    /**
     * Plays a book: from where the user left it, or from [positionMs] on
     * its timeline, such as a chapter's start. The book already loaded
     * seeks there and plays on.
     */
    fun play(workId: String, positionMs: Long? = null) {
        val loaded = controller
        if (state.value.workId == workId && loaded?.current != null) {
            positionMs?.let { seek(it) }
            resumeRestartingSleep(positionMs)
            return
        }
        open(workId, positionMs, paused = false)
    }

    /**
     * Opens a book as [play] does and leaves it paused where the user left
     * it, for the mini player and the lock screen to show, as when the app
     * starts again with the book it had: a play plays on. The book already
     * here stays as it is.
     */
    fun load(workId: String) {
        if (state.value.workId != workId) open(workId, null, paused = true)
    }

    private fun open(workId: String, positionMs: Long?, paused: Boolean) {
        close()
        opensPaused = paused
        mutableState.value = BookPlayerState(
            workId = workId,
            player = PlayerState(status = PlayerStatus.Loading, positionMs = positionMs ?: 0),
            speed = state.value.speed,
        )
        loadSpeed()
        loading = scope.launch {
            val source = try {
                open(workId)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                mutableState.update { it.copy(player = it.player.copy(status = PlayerStatus.Error), failure = failureOf(e)) }
                return@launch
            }
            val version = source.work.versions.firstOrNull()
            val position = positionMs ?: source.work.userState?.positionMs?.toLong() ?: 0
            val chapters = version?.let { BookChapters(it) }
            mutableState.update { s ->
                s.copy(work = source.work, downloaded = source.downloaded, chapters = chapters, progress = chapters?.progress(position))
            }
            if (chapters != null) aimSleep(position)
            val controller = PlayController(
                plays = source.plays,
                engine = engine,
                capabilities = { capabilities() },
                scope = scope,
                canFallBack = false,
                onEnded = ::ended,
            )
            this@BookPlayerModel.controller = controller
            audio.setSpeed(state.value.speed)
            controller.play(PlayRequest(workId, positionMs = positionMs), paused = opensPaused)
            controller.state.collect(::follow)
        }
    }

    fun togglePlay() {
        if (controller == null) opensPaused = false
        if (retry()) return
        if (state.value.sleepRestart != null && !state.value.playing) resumeRestartingSleep() else controller?.togglePlay()
    }

    /** Plays on; a book that failed is tried again, as the lock screen's Play asks. */
    fun resume() {
        opensPaused = false
        if (!retry()) resumeRestartingSleep()
    }

    fun pause() {
        controller?.pause()
    }

    fun skipBack() = seek(target() - SKIP_BACK_MS)

    fun skipForward() = seek(target() + SKIP_FORWARD_MS)

    /** Moves to a position on the book's timeline. */
    fun seek(positionMs: Long) {
        val controller = controller ?: return
        controller.seek(positionMs)
        val target = state.value.chapters?.let { positionMs.coerceIn(0, it.durationMs) } ?: positionMs.coerceAtLeast(0)
        aimSleep(target)
        if (state.value.sleepRestart != null) restartFromMs = target
    }

    /** The seek bar's seek on release, [offsetMs] into the chapter at [index], the one it spanned. */
    fun seekInChapter(index: Int, offsetMs: Long) {
        val chapters = state.value.chapters ?: return
        val start = chapters.startMs(index)
        seek(start + offsetMs.coerceIn(0, (chapters.endMs(index) - start).coerceAtLeast(0)))
    }

    /** Back to the chapter's start, or to the chapter before's within 3 seconds of it. */
    fun previousChapter() {
        val chapters = state.value.chapters ?: return
        seek(chapters.previousMs(position()))
    }

    /** To the next chapter's start; none in the last. */
    fun nextChapter() {
        val chapters = state.value.chapters ?: return
        chapters.nextMs(position())?.let(::seek)
    }

    /** Plays a chapter from the list, from its start. */
    fun playChapter(index: Int) {
        val chapters = state.value.chapters ?: return
        seek(chapters.startMs(index))
        resume()
    }

    /** Sets the speed here at once and for the user on every device, shared with the web. */
    fun setSpeed(speed: Double) {
        speedChosen = true
        val choice = ++speedChoices
        mutableState.update { it.copy(speed = speed) }
        audio.setSpeed(speed)
        scope.launch {
            if (quietly { saveSpeed(speed) } == true && choice == speedChoices) speedChosen = false
        }
    }

    /** Starts the sleep timer afresh. */
    fun setSleep(choice: SleepChoice) = startSleep(choice, position())

    /** Starts the sleep timer afresh, for a book at [positionMs]. */
    private fun startSleep(choice: SleepChoice, positionMs: Long) {
        closeSleepRestart()
        aimSleep(positionMs, choice)
        apply(sleep.set(choice, chapterEndMs - positionMs, state.value.speed))
        publishSleep()
        if (sleeping?.isActive != true) {
            sleeping = scope.launch {
                var last = now()
                while (sleep.state is SleepState.Running) {
                    delay(SLEEP_TICK_MS)
                    val at = now()
                    val running = sleep.state as? SleepState.Running ?: break
                    val s = state.value
                    val playing = !s.player.paused && s.player.status == PlayerStatus.Playing
                    val command = sleep.tick(at - last, playing, chapterEndMs - position(), s.speed)
                    last = at
                    if (command == SleepCommand.Pause && running.choice == SleepChoice.EndOfChapter) {
                        controller?.pause()
                        val seeks = chapterEndMs < (s.chapters?.durationMs ?: 0)
                        if (seeks) controller?.seek(chapterEndMs)
                        audio.restoreVolume()
                        openSleepRestart(running.choice, if (seeks) chapterEndMs else null)
                    } else {
                        apply(command)
                        if (command == SleepCommand.Pause) openSleepRestart(running.choice, null)
                    }
                    publishSleep()
                }
            }
        }
    }

    /** Turns the sleep timer off. */
    fun stopSleep() {
        closeSleepRestart()
        apply(sleep.off())
        publishSleep()
    }

    /** A play ended elsewhere (the live events' `playEnded`): if it's the book's, it stops and says so, with the admin's [message] if there is one. */
    internal fun playEnded(playId: String, message: String? = null) {
        controller?.playEnded(playId, message)
    }

    /** Stops the book, saving its place, and unloads it: the mini player goes. A video starting does this. */
    fun stop() {
        close()
        mutableState.value = BookPlayerState(speed = state.value.speed)
    }

    private fun close() {
        loading?.cancel()
        loading = null
        controller?.dispose()
        controller = null
        chaptersOf = null
        chapterEndMs = 0L
        closeSleepRestart()
        apply(sleep.off())
        sleeping?.cancel()
        sleeping = null
    }

    private fun position(): Long = controller?.positionMs() ?: state.value.player.positionMs

    /** Where a skip is from: where a seek under way goes, so skips in quick succession add up. */
    private fun target(): Long = controller?.targetMs() ?: state.value.player.positionMs

    /** Tries a book that failed again: its play, or the book itself when it couldn't be opened, from where the user left it. */
    private fun retry(): Boolean {
        val s = state.value
        if (s.player.status != PlayerStatus.Error) return false
        val controller = controller
        if (controller != null) controller.retry() else play(s.workId ?: return false)
        return true
    }

    /**
     * Plays on, and within [SLEEP_RESTART_WINDOW_MS] of the sleep timer
     * pausing the book starts the timer again as it was set, for a book
     * the play moved to [positionMs] if it did.
     */
    private fun resumeRestartingSleep(positionMs: Long? = null) {
        val choice = state.value.sleepRestart?.takeIf { now() - restartOpenedAt <= SLEEP_RESTART_WINDOW_MS }
        val from = restartFromMs
        closeSleepRestart()
        controller?.resume()
        // The engine may still say where it was before End of chapter's seek to the next one.
        if (choice != null) startSleep(choice, positionMs ?: from ?: position())
    }

    /** The sleep timer paused the book, leaving it at [fromMs] if it moved it: a play soon starts it again. */
    private fun openSleepRestart(choice: SleepChoice, fromMs: Long?) {
        restartClosing?.cancel()
        restartOpenedAt = now()
        restartFromMs = fromMs
        mutableState.update { it.copy(sleepRestart = choice) }
        restartClosing = scope.launch {
            delay(SLEEP_RESTART_WINDOW_MS)
            mutableState.update { it.copy(sleepRestart = null) }
        }
    }

    private fun closeSleepRestart() {
        restartClosing?.cancel()
        restartClosing = null
        if (state.value.sleepRestart != null) mutableState.update { it.copy(sleepRestart = null) }
    }

    private fun follow(player: PlayerState) {
        val hadChapters = mutableState.value.chapters != null
        mutableState.update { s ->
            val play = player.play
            val chapters = if (play != null && play.id != chaptersOf) {
                chaptersOf = play.id
                BookChapters(play)
            } else {
                s.chapters
            }
            s.copy(player = player, chapters = chapters, progress = chapters?.progress(player.positionMs), failure = player.failure)
        }
        if (!hadChapters && mutableState.value.chapters != null) aimSleep(player.positionMs)
    }

    /** The book played to its end: the sleep timer has nothing left to do. */
    private fun ended() {
        closeSleepRestart()
        apply(sleep.off())
        publishSleep()
    }

    /** End of chapter follows the position to the chapter it's moved to. */
    private fun aimSleep(positionMs: Long, choice: SleepChoice? = (sleep.state as? SleepState.Running)?.choice) {
        if (choice != SleepChoice.EndOfChapter) return
        val chapters = state.value.chapters ?: return
        chapterEndMs = chapters.endMs(chapters.indexAt(positionMs))
    }

    private fun apply(command: SleepCommand?) {
        when (command) {
            is SleepCommand.FadeOut -> audio.fadeOut(command.durationMs)
            SleepCommand.RestoreVolume -> audio.restoreVolume()
            SleepCommand.Pause -> {
                controller?.pause()
                audio.restoreVolume()
            }
            null -> Unit
        }
    }

    private fun publishSleep() {
        mutableState.update { it.copy(sleep = sleep.state) }
    }

    /**
     * The user's speed, read as each book opens, so one chosen on another
     * device since is this one's too; not over one chosen here that the
     * server hasn't taken, or chosen while it's read.
     */
    private fun loadSpeed() {
        val choices = speedChoices
        scope.launch {
            val speed = quietly { readSpeed() } ?: return@launch
            if (!speedChosen && choices == speedChoices) {
                mutableState.update { it.copy(speed = speed) }
                if (controller != null) audio.setSpeed(speed)
            }
        }
    }

    companion object {
        /** The speeds a book plays at, 1 being normal. */
        val SPEEDS: List<Double> = listOf(0.5, 0.75, 0.8, 0.9, 1.0, 1.1, 1.2, 1.25, 1.3, 1.4, 1.5, 1.6, 1.75, 2.0, 2.25, 2.5, 2.75, 3.0)

        /** How long [BookPlayerState.sleepRestart] stays set, for the countdown shown with it. */
        const val SLEEP_RESTART_MS: Long = SLEEP_RESTART_WINDOW_MS
    }
}

/** The book player's state: nothing loaded when [workId] is null, and no mini player. */
data class BookPlayerState(
    val workId: String? = null,
    /** The book, once it's known. */
    val work: WorkDetail? = null,
    /** Playing its download here rather than streaming it. */
    val downloaded: Boolean = false,
    val player: PlayerState = PlayerState(),
    /** The chapters, from the play once it starts, from the book's version before. */
    val chapters: BookChapters? = null,
    val progress: BookProgress? = null,
    /** The user's speed for books. */
    val speed: Double = 1.0,
    val sleep: SleepState = SleepState.Off,
    /** The sleep timer's choice while a play starts it again: for 15 seconds after it paused the book. */
    val sleepRestart: SleepChoice? = null,
    /** Why it isn't playing: the play's failure, or the book couldn't be opened. */
    val failure: PlayerFailure? = null,
) {
    val playing: Boolean get() = !player.paused
}

/**
 * What the book player needs of the platform's audio beyond [PlayerEngine]:
 * the speed, keeping the pitch, and the sleep timer's fade.
 */
interface BookAudio {
    fun setSpeed(speed: Double)

    /** Lowers the volume to silence over [durationMs]. */
    fun fadeOut(durationMs: Long)

    /** Full volume again, at once. */
    fun restoreVolume()
}

/** Where a book plays from: the work to show, and its plays, a download's here or the server's. */
internal class BookSource(val work: WorkDetail, val plays: PlaySource, val downloaded: Boolean)

/**
 * A book from its download on this device when one is ready to play
 * ([Downloads.playable]), else streamed through the server's plays,
 * as the web plays it.
 */
internal suspend fun openBook(workId: String, connection: ServerConnection, downloads: Downloads?): BookSource {
    downloads?.playable(workId)?.let { return BookSource(it.work, it.plays, downloaded = true) }
    val work = connection.works.getWork(workId).result()
    return BookSource(work, ServerPlays(connection.plays, connection.reachability), downloaded = false)
}

/** How often the sleep timer is checked while it runs. */
internal const val SLEEP_TICK_MS = 250L
