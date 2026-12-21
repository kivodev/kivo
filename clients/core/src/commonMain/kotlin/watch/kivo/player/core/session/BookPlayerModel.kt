package watch.kivo.player.core.session

import watch.kivo.player.api.models.PlaybackCapabilities
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.result
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.quietly
import watch.kivo.player.core.books.BookChapters
import watch.kivo.player.core.books.BookProgress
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
import watch.kivo.player.core.settings.VolumeBoost
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOf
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
 * stop, which saves the place, as a video starting does.
 *
 * Call it on one thread, [scope]'s, as the controller.
 */
class BookPlayerModel internal constructor(
    private val engine: PlayerEngine,
    private val audio: BookAudio,
    private val open: suspend (workId: String) -> BookSource,
    private val capabilities: suspend () -> PlaybackCapabilities,
    private val readSpeed: suspend () -> Double,
    private val saveSpeed: suspend (Double) -> Unit,
    private val volumeBoost: Flow<VolumeBoost> = flowOf(VolumeBoost.Off),
    private val saveVolumeBoost: suspend (VolumeBoost) -> Unit = {},
    private val scope: CoroutineScope,
    private val remember: suspend (String?) -> Unit = {},
    private val now: () -> Long = TimeSource.Monotonic.markNow().let { start -> { start.elapsedNow().inWholeMilliseconds } },
) {
    private val mutableState = MutableStateFlow(BookPlayerState())
    val state: StateFlow<BookPlayerState> = mutableState.asStateFlow()

    private var controller: PlayController? = null
    /** Skips made before playback is ready are relative to the latest resume point. */
    private val pendingSeeks = mutableListOf<(Long, BookChapters?) -> Long?>()
    private var loading: Job? = null
    private var chaptersOf: String? = null
    private val sleep = SleepTimer(now)
    private var sleeping: Job? = null

    /** Where End of chapter pauses: the end of the chapter playing when it was set or last moved. */
    private var chapterEndMs = 0L
    private var speedRead: Job? = null
    private var savingSpeed: Job? = null
    private var savingBoost: Job? = null

    init {
        scope.launch {
            volumeBoost.distinctUntilChanged().collect { boost ->
                if (savingBoost?.isActive == true) return@collect
                mutableState.update { it.copy(volumeBoost = boost) }
                audio.setVolumeBoost(boost)
            }
        }
    }

    /** Restore only the book card. Play opens a fresh source at the latest saved position. */
    internal fun restore(lastBook: suspend () -> WorkDetail?) {
        loading = scope.launch {
            val work = quietly { lastBook() } ?: return@launch
            val chapters = work.versions.firstOrNull()?.let { BookChapters(it) }
            val position = work.userState?.positionMs?.toLong() ?: 0L
            mutableState.update { s ->
                BookPlayerState(
                    workId = work.id,
                    work = work,
                    player = PlayerState(positionMs = position),
                    chapters = chapters,
                    progress = chapters?.progress(position),
                    speed = s.speed,
                    volumeBoost = s.volumeBoost,
                )
            }
        }
    }

    /** The last sleep timer chosen, which the menu offers first. */
    val lastSleep: SleepChoice? get() = sleep.last

    /**
     * Plays a book: from where the user left it, or from [positionMs] on
     * its timeline, such as a chapter's start. The book already loaded
     * seeks there and plays on.
     */
    fun play(workId: String, positionMs: Long? = null) {
        val sameBook = state.value.workId == workId
        if (sameBook && controller?.current != null) {
            positionMs?.let { seek(it) }
            resume()
            return
        }
        if (sameBook && state.value.player.status == PlayerStatus.Loading) {
            positionMs?.let { seek(it) }
            return
        }
        val restored = sameBook && controller == null
        if (!restored) close()
        if (positionMs != null) {
            pendingSeeks.clear()
            pendingSeeks.add { _, _ -> positionMs }
        }
        val initial = if (restored) state.value else BookPlayerState(workId = workId, speed = state.value.speed, volumeBoost = state.value.volumeBoost)
        mutableState.value = initial.copy(
            player = PlayerState(status = PlayerStatus.Loading, positionMs = positionMs ?: initial.player.positionMs),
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
            scope.launch { quietly { remember(workId) } }
            val version = source.work.versions.firstOrNull()
            val chapters = version?.let { BookChapters(it) }
            val resume = source.work.userState?.positionMs?.toLong() ?: 0L
            val requested = takePendingSeek(resume, chapters)
            val position = requested ?: resume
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
                onEnded = ::stopSleep,
            )
            this@BookPlayerModel.controller = controller
            audio.setSpeed(state.value.speed)
            audio.setVolumeBoost(state.value.volumeBoost)
            controller.play(PlayRequest(workId, positionMs = requested))
            controller.state.collect(::follow)
        }
    }

    fun togglePlay() {
        if (engine.paused || state.value.failure != null) resume() else pause()
    }

    /** Play from a screen, headphones or the lock screen. */
    fun resume() {
        val current = controller
        if (current == null) {
            val s = state.value
            if (s.player.status != PlayerStatus.Loading) s.workId?.let { play(it) }
            return
        }
        if (current.state.value.status == PlayerStatus.Error) {
            current.retry()
            return
        }
        if (sleep.state is SleepState.Expired) {
            val choice = sleep.restartChoice()
            if (choice == null) stopSleep() else setSleep(choice)
        }
        current.resume()
    }

    fun pause() {
        controller?.pause()
    }

    fun skipBack() = move { at, _ -> at - SKIP_BACK_MS }

    fun skipForward() = move { at, _ -> at + SKIP_FORWARD_MS }

    /** Moves to a position on the book's timeline. */
    fun seek(positionMs: Long) {
        pendingSeeks.clear()
        move { _, _ -> positionMs }
    }

    private fun clamp(positionMs: Long, chapters: BookChapters?): Long =
        positionMs.coerceIn(0, chapters?.durationMs ?: Long.MAX_VALUE)

    private fun takePendingSeek(startMs: Long, chapters: BookChapters?): Long? {
        if (pendingSeeks.isEmpty()) return null
        val position = pendingSeeks.fold(startMs) { at, seek -> clamp(seek(at, chapters) ?: at, chapters) }
        pendingSeeks.clear()
        return position
    }

    private fun move(target: (Long, BookChapters?) -> Long?) {
        val s = state.value
        val clamped = clamp(target(position(), s.chapters) ?: return, s.chapters)
        if (s.workId != null && !s.player.live) {
            pendingSeeks.add(target)
            mutableState.value = s.copy(player = s.player.copy(positionMs = clamped), progress = s.chapters?.progress(clamped))
        } else {
            controller?.seek(clamped)
        }
        aimSleep(clamped)
    }

    /** The seek bar's seek on release, [offsetMs] into the chapter at [index], the one it spanned. */
    fun seekInChapter(index: Int, offsetMs: Long) {
        val chapters = state.value.chapters ?: return
        val start = chapters.startMs(index)
        seek(start + offsetMs.coerceIn(0, (chapters.endMs(index) - start).coerceAtLeast(0)))
    }

    /** Back to the chapter's start, or to the chapter before's within 3 seconds of it. */
    fun previousChapter() {
        move { at, chapters -> chapters?.previousMs(at) }
    }

    /** To the next chapter's start; none in the last. */
    fun nextChapter() {
        move { at, chapters -> chapters?.nextMs(at) }
    }

    /** Plays a chapter from the list, from its start. */
    fun playChapter(index: Int) {
        val chapters = state.value.chapters ?: return
        seek(chapters.startMs(index))
        resume()
    }

    /** Sets the speed here at once and for the user on every device, shared with the web. */
    fun setSpeed(speed: Double) {
        speedRead?.cancel()
        mutableState.update { it.copy(speed = speed) }
        audio.setSpeed(speed)
        val previous = savingSpeed
        savingSpeed = scope.launch {
            previous?.join()
            quietly { saveSpeed(speed) }
        }
    }

    /** Sets the volume boost here at once and keeps it on this device. */
    fun setVolumeBoost(boost: VolumeBoost) {
        mutableState.update { it.copy(volumeBoost = boost) }
        audio.setVolumeBoost(boost)
        val previous = savingBoost
        savingBoost = scope.launch {
            previous?.join()
            quietly { saveVolumeBoost(boost) }
        }
    }

    /** Starts the sleep timer afresh. */
    fun setSleep(choice: SleepChoice) {
        val position = position()
        aimSleep(position, choice)
        apply(sleep.set(choice, chapterEndMs - position, state.value.speed))
        publishSleep()
        sleeping?.cancel()
        sleeping = scope.launch {
            var last = now()
            while (sleep.state != SleepState.Off) {
                delay(SLEEP_TICK_MS)
                val at = now()
                val s = state.value
                val playing = s.playing && s.player.status == PlayerStatus.Playing
                apply(sleep.tick(at - last, playing, chapterEndMs - position(), s.speed))
                publishSleep()
                last = at
            }
        }
    }

    /** Turns the sleep timer off. */
    fun stopSleep() {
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
        scope.launch { quietly { remember(null) } }
        mutableState.value = BookPlayerState(speed = state.value.speed, volumeBoost = state.value.volumeBoost)
    }

    private fun close() {
        pendingSeeks.clear()
        speedRead?.cancel()
        loading?.cancel()
        loading = null
        controller?.dispose()
        controller = null
        chaptersOf = null
        chapterEndMs = 0L
        apply(sleep.off())
        sleeping?.cancel()
        sleeping = null
    }

    private fun position(): Long {
        if (!state.value.player.live) return state.value.player.positionMs
        val current = controller ?: return state.value.player.positionMs
        val player = current.state.value
        return if (player.status == PlayerStatus.Seeking) player.positionMs else current.positionMs()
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
        // A seek can also arrive after the play request was sent, before the engine is ready.
        if (player.live) takePendingSeek(player.positionMs, state.value.chapters)?.let(::seek)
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
                val expired = sleep.state as? SleepState.Expired
                if (expired?.choice == SleepChoice.EndOfChapter && chapterEndMs < (state.value.chapters?.durationMs ?: 0)) {
                    controller?.seek(chapterEndMs)
                }
                audio.restoreVolume()
            }
            null -> Unit
        }
    }

    private fun publishSleep() {
        mutableState.update { it.copy(sleep = sleep.state) }
    }

    /** Refresh between books without overwriting a choice made during the read. */
    private fun loadSpeed() {
        if (savingSpeed?.isActive == true) return
        speedRead = scope.launch {
            val speed = quietly { readSpeed() } ?: return@launch
            mutableState.update { it.copy(speed = speed) }
            if (controller != null) audio.setSpeed(speed)
        }
    }

    companion object {
        /** The speeds a book plays at, 1 being normal. */
        val SPEEDS: List<Double> = listOf(0.5, 0.75, 0.8, 0.9, 1.0, 1.1, 1.2, 1.25, 1.3, 1.4, 1.5, 1.6, 1.75, 2.0, 2.25, 2.5, 2.75, 3.0)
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
    /** How much the player boosts quiet speech on this device. */
    val volumeBoost: VolumeBoost = VolumeBoost.Off,
    val sleep: SleepState = SleepState.Off,
    /** Why it isn't playing: the play's failure, or the book couldn't be opened. */
    val failure: PlayerFailure? = null,
) {
    val playing: Boolean get() = !player.paused
}

/**
 * What the book player needs of the platform's audio beyond [PlayerEngine]:
 * the speed keeping the pitch, volume boost, and the sleep timer's fade.
 */
interface BookAudio {
    fun setSpeed(speed: Double)

    fun setVolumeBoost(boost: VolumeBoost)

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
