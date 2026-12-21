package watch.kivo.player.core.player

import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.models.PlaybackCapabilities
import watch.kivo.player.api.models.PlayFallbackRequest
import watch.kivo.player.api.models.PlaySettings
import watch.kivo.player.api.models.PlayHeartbeat
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayCreate
import watch.kivo.player.api.models.PlayStop
import watch.kivo.player.api.models.QualityRequest
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.core.quietly
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource

/**
 * The play behind the player, a port of the web player's controller: it
 * starts plays with the capability report, loads their media into the
 * [engine], shows each track chosen as the play's tracks say (at once, and
 * reported in the heartbeats, or by a new play at the position),
 * heartbeats every 10 seconds and on pause, seek and end, loads the media
 * again where it was once the server answers when it got no
 * answer, retries as a transcode through the fallback request, up to
 * [MAX_FALLBACKS] times, when media fails otherwise (never for a book, [canFallBack] false), starts
 * again at the position when the server has forgotten the play (a 404),
 * and stops the play when the player goes away. Every start, fallback and teardown bumps a generation, so late
 * answers to earlier ones are dropped. Its [plays] are the server's, or for a
 * download the app's own, which keep the position in the progress outbox.
 *
 * Call it, and let the engine report, on one thread; [scope] runs there
 * (the main thread in the apps) and should outlive the player screen, so
 * the stop sent as it closes isn't cancelled with it.
 */
internal class PlayController(
    private val plays: PlaySource,
    private val engine: PlayerEngine,
    /** The capability report; with `external` false, without subtitle files. */
    private val capabilities: suspend (external: Boolean) -> PlaybackCapabilities,
    private val scope: CoroutineScope,
    private val canFallBack: Boolean = true,
    private val onEnded: () -> Unit = {},
) {
    private val mutableState = MutableStateFlow(PlayerState())
    val state: StateFlow<PlayerState> = mutableState.asStateFlow()

    /** The play that's playing, or being loaded. */
    var current: PlayStarted? = null
        private set

    private var request: PlayRequest? = null
    private var loaded = false
    private var generation = 0
    private var heartbeat: Job? = null
    private var reconnecting: Job? = null
    private var seekStartedAt: TimeSource.Monotonic.ValueTimeMark? = null
    private var waiting = false
    private var lastPositionMs: Long? = null
    private var stoppedOnExit = false

    /** The fallbacks since the play started: a failure after the last one shows the error. */
    private var fallbacks = 0

    /** A subtitle shown without a new play, a track's ID or `off`, for the heartbeats. */
    private var shownSubtitle: String? = null

    /** An audio track of the file played without a new play, for the heartbeats. */
    private var shownAudio: String? = null

    /** Whether plays ask for subtitle files, which the app can draw over the video. */
    private var askExternal = true

    /** Whether the current play was asked for without subtitle files. */
    private var playWithoutExternal = false

    /** A reconnect or a pause during loading can suppress autoplay for this load. */
    private var startPaused = false

    /** Allow one reconnect until the player is ready again. */
    private var reconnected = false

    /** The position on the version's timeline. */
    fun positionMs(): Long {
        if (loaded) lastPositionMs = engine.positionMs
        return lastPositionMs ?: 0L
    }

    /**
     * Starts a play, ending the current one first. Its media stays in the
     * engine, paused, until the new play's replaces it, so the picture never
     * goes empty between them.
     */
    fun play(request: PlayRequest, saveForSeries: List<String>? = null, paused: Boolean = false) {
        val generation = end(keepMedia = true)
        stoppedOnExit = false
        startPaused = paused
        this.request = request
        shownSubtitle = null
        shownAudio = null
        playWithoutExternal = !askExternal
        fallbacks = 0
        reconnected = false
        lastPositionMs = request.positionMs
        dispatch(PlayerAction.Start)
        scope.launch {
            try {
                val body = PlayCreate(
                    workId = request.workId,
                    capabilities = capabilities(!playWithoutExternal),
                    versionId = request.versionId,
                    audioTrackId = request.audioTrackId,
                    subtitleTrackId = request.subtitleTrackId,
                    settings = request.settings(),
                    positionMs = request.positionMs?.toInt(),
                    dialogueBoost = request.dialogueBoost,
                    saveForSeries = saveForSeries,
                )
                val play = plays.start(body)
                if (generation != this@PlayController.generation) {
                    // Superseded while starting.
                    stop(play.id, play.startMs.toLong())
                    return@launch
                }
                load(play, generation)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (generation == this@PlayController.generation) {
                    release()
                    dispatch(PlayerAction.Fail(failureOf(e)))
                }
            }
        }
    }

    /** Plays the current request again from the current position, with [change] applied, such as another audio track. */
    fun switchTo(saveForSeries: List<String> = emptyList(), change: (PlayRequest) -> PlayRequest = { it }) {
        val last = request ?: return
        play(change(last.copy(positionMs = if (loaded) positionMs() else lastPositionMs)), saveForSeries)
    }

    /** Plays other tracks from the current position, with [change] applied, on the play's version: a track belongs to one version. */
    private fun switchTracks(saveForSeries: List<String> = emptyList(), change: (PlayRequest) -> PlayRequest) =
        switchTo(saveForSeries) { change(it).copy(versionId = current?.versionId ?: it.versionId) }

    /** Plays on from the current position with the dialogue boost switched [on], which the server applies to a new play. */
    fun boostDialogue(on: Boolean) = switchTracks { it.copy(dialogueBoost = on) }

    /**
     * Shows a subtitle track, or [SUBTITLES_OFF], as the play's tracks say:
     * at once where it has a delivery, the heartbeats reporting it so the
     * server remembers it as a choice and a later switch or retry keeps it;
     * else by a new play at the position, with the audio playing.
     */
    fun chooseSubtitle(trackId: String) {
        val play = current ?: return
        if (trackId == state.value.subtitleTrackId) return
        val show = PlayTracks.show(play, trackId)
        if (show == null) {
            switchTracks(listOf("subtitle")) { it.copy(subtitleTrackId = trackId, audioTrackId = state.value.audioTrackId ?: it.audioTrackId) }
            return
        }
        shownSubtitle = trackId
        request = request?.copy(subtitleTrackId = trackId)
        dispatch(PlayerAction.Shown(state.value.audioTrackId, trackId, show))
        if (loaded) engine.showSubtitle(show)
        beat(saveForSeries = listOf("subtitle"))
    }

    /**
     * Plays an audio track as the play's tracks say: one in the file at
     * once, the heartbeats reporting it as [chooseSubtitle] does; else by a
     * new play at the position, with the subtitle showing.
     */
    fun chooseAudio(trackId: String) {
        val play = current ?: return
        if (trackId == state.value.audioTrackId) return
        val show = PlayTracks.show(play, trackId)
        if (show !is TrackShow.File) {
            switchTracks(listOf("audio")) { it.copy(audioTrackId = trackId, subtitleTrackId = state.value.subtitleTrackId) }
            return
        }
        shownAudio = trackId
        request = request?.copy(audioTrackId = trackId)
        dispatch(PlayerAction.Shown(trackId, state.value.subtitleTrackId, state.value.subtitle))
        if (loaded) engine.selectAudio(show.index)
        beat(saveForSeries = listOf("audio"))
    }

    /**
     * Whether the app can draw over the video: not in picture-in-picture or
     * on an AirPlay device, where only the video goes. While it can't,
     * plays ask for no subtitle files; a subtitle file showing as it goes
     * there plays again from the position without one, and coming back, a
     * subtitle the play started there burned in plays again as before.
     */
    fun setOverlayVisible(visible: Boolean) {
        if (visible == askExternal) return
        askExternal = visible
        val play = current ?: return
        val trackId = state.value.subtitleTrackId
        val delivery = PlayTracks.delivery(play, trackId)
        val newPlay = if (visible) playWithoutExternal && delivery == TrackDelivery.Burn else delivery == TrackDelivery.External
        if (newPlay) switchTracks { it.copy(subtitleTrackId = trackId) }
    }

    /** Tries the last request again after a failure, from where it stopped. */
    fun retry() = switchTo()

    fun seek(positionMs: Long) {
        val duration = current?.durationMs ?: return
        if (!loaded) return
        val target = positionMs.coerceIn(0, duration.toLong())
        seekStartedAt = TimeSource.Monotonic.markNow()
        dispatch(PlayerAction.Seek(target))
        engine.seek(target)
    }

    fun skip(deltaMs: Long) = seek(positionMs() + deltaMs)

    fun resolveProgress(useSaved: Boolean, onFinished: () -> Unit) {
        val conflict = state.value.progressConflict ?: return
        val play = current ?: return
        scope.launch {
            plays.resolve(conflict, useSaved)
            if (current !== play) return@launch
            if (useSaved && conflict.finished) onFinished()
            else if (useSaved) seek(conflict.positionMs)
            else beat()
        }
    }

    fun togglePlay() = if (engine.paused) resume() else pause()

    fun resume() {
        if (!loaded) return
        startPaused = false
        if (state.value.ended) seek(0)
        engine.play()
    }

    fun pause() {
        if (!loaded) return
        startPaused = true
        engine.pause()
    }

    /**
     * A play ended elsewhere, from the live events' `playEnded`:
     * if it's this one (an admin or another client stopped it, or it
     * expired), the player stops without a stop request and says so,
     * with the admin's [message] if there is one.
     */
    fun playEnded(playId: String, message: String? = null) {
        if (current?.id != playId) return
        stoppedOnExit = false
        generation++
        release()
        current = null
        dispatch(PlayerAction.Fail(PlayerFailure.Ended(message)))
    }

    /**
     * The app is leaving the player or going to the background: stop the
     * play, keeping the request. A play still starting is stopped as its
     * answer comes.
     */
    fun stopOnExit() {
        val status = state.value.status
        stoppedOnExit = request != null && status != PlayerStatus.Error && status != PlayerStatus.Idle
        end()
    }

    /** The app came back after [stopOnExit]: start again where it was. */
    fun restore() {
        if (stoppedOnExit) {
            stoppedOnExit = false
            retry()
        }
    }

    /** Stops the play and releases everything. */
    fun dispose() {
        stoppedOnExit = false
        end()
    }

    /**
     * Stops the play and releases everything but the engine's media, which
     * stays, paused, for the next controller on the engine to replace with
     * its play's.
     */
    fun handOver() {
        stoppedOnExit = false
        end(keepMedia = true)
    }

    /** Ends the current play, if any, and returns the next generation. */
    private fun end(keepMedia: Boolean = false): Int {
        current?.let { stop(it.id, positionMs()) }
        current = null
        generation++
        release(keepMedia)
        return generation
    }

    /**
     * Releases the heartbeat, keeping the play, and the engine's media, even
     * media an earlier controller handed over, unless [keepMedia] keeps it paused.
     */
    private fun release(keepMedia: Boolean = false) {
        positionMs()
        heartbeat?.cancel()
        heartbeat = null
        reconnecting?.cancel()
        reconnecting = null
        if (!keepMedia) engine.unload() else if (loaded) engine.pause()
        loaded = false
        startPaused = false
        seekStartedAt = null
        waiting = false
    }

    private fun load(play: PlayStarted, generation: Int) {
        this.current = play
        lastPositionMs = play.startMs.toLong()
        dispatch(PlayerAction.Started(play))
        engine.load(play, events(generation))
        loaded = true
        showTracks(play)
        heartbeat = scope.launch {
            launch {
                plays.conflicts.collect { conflict ->
                    if (generation == this@PlayController.generation) {
                        mutableState.value = state.value.copy(progressConflict = conflict)
                    }
                }
            }
            while (true) {
                delay(HEARTBEAT_INTERVAL)
                beat()
            }
        }
    }

    /**
     * Shows [play]'s tracks: its own, or those shown at once since, which
     * a play loaded again where it was keeps. An audio track of a file is
     * selected by its index, as it may not be the file's default.
     */
    private fun showTracks(play: PlayStarted) {
        val subtitle = shownSubtitle ?: PlayTracks.selected(play, TrackType.Subtitle) ?: SUBTITLES_OFF
        val audio = shownAudio ?: PlayTracks.selected(play, TrackType.Audio)
        val show = PlayTracks.show(play, subtitle) ?: TrackShow.Off
        dispatch(PlayerAction.Shown(audio, subtitle, show))
        engine.showSubtitle(show)
        val audioShow = audio?.let { PlayTracks.show(play, it) }
        if (audioShow is TrackShow.File) engine.selectAudio(audioShow.index)
    }

    /** The engine's reports for the load of [generation], dropped once it's past. */
    private fun events(generation: Int) = object : PlayerEngine.Events {
        private val latest get() = generation == this@PlayController.generation
        private var wasPaused = false

        override fun onReady() {
            if (!latest) return
            reconnected = false
            dispatch(PlayerAction.Ready)
            if (startPaused) dispatch(PlayerAction.Pause) else engine.play()
        }

        override fun onPlay() {
            if (!latest) return
            dispatch(PlayerAction.Play)
            if (wasPaused) beat("playing")
            wasPaused = false
        }

        override fun onPause() {
            if (!latest) return
            wasPaused = true
            dispatch(PlayerAction.Pause)
            beat("paused")
        }

        override fun onWaiting() {
            if (!latest) return
            waiting = true
            dispatch(PlayerAction.Waiting)
        }

        override fun onPlaying() {
            if (!latest) return
            waiting = false
            dispatch(PlayerAction.Playing)
        }

        override fun onSeeked() {
            if (!latest) return
            val started = seekStartedAt ?: return
            seekStartedAt = null
            dispatch(PlayerAction.Seeked)
            beat(seekToFirstFrameMs = started.elapsedNow().inWholeMilliseconds.toInt())
        }

        override fun onTime() {
            if (latest) dispatch(PlayerAction.Time(positionMs()))
        }

        override fun onEnded() {
            if (!latest) return
            dispatch(PlayerAction.Ended)
            beat("ended")
            this@PlayController.onEnded()
        }

        override fun onFailure(failure: PlayerError) {
            if (!latest) return
            val play = current ?: return
            if (failure.code == NETWORK_ERROR) reconnect(play, failure) else fallBack(play, failure)
        }
    }

    /** Check the existing play at the server's current address, then reload it once. */
    private fun reconnect(play: PlayStarted, failure: PlayerError) {
        if (reconnected) return fail("network", failure)
        reconnected = true
        reconnecting = recover(play, PlayerAction.Waiting) { positionMs ->
            val update = PlayHeartbeat(
                positionMs,
                if (startPaused) "paused" else "buffering",
                subtitleTrackId = shownSubtitle,
                audioTrackId = shownAudio,
            )
            plays.reconnect(play.id, update)
            play.copy(startMs = positionMs)
        }
    }

    private fun fallBack(play: PlayStarted, failure: PlayerError) {
        if (!canFallBack) return fail("notPlayable", failure)
        if (fallbacks >= MAX_FALLBACKS) return fail("noFallback", failure)
        fallbacks++
        // Let this request finish even after a switch so we can stop the replacement.
        recover(play, PlayerAction.Fallback(failure.detail)) { positionMs ->
            plays.fallback(play.id, PlayFallbackRequest(positionMs, failure.code, failure.detail.take(1000)))
        }
    }

    private fun fail(code: String, failure: PlayerError) {
        end()
        dispatch(PlayerAction.Fail(PlayerFailure.Problem(code), failure.detail))
    }

    /** Keep the last frame and pause state while the server answers. */
    private fun recover(play: PlayStarted, action: PlayerAction, request: suspend (Int) -> PlayStarted): Job {
        val positionMs = positionMs()
        val paused = startPaused || (state.value.live && state.value.paused)
        val generation = ++generation
        release(keepMedia = true)
        startPaused = paused
        dispatch(action)
        return scope.launch {
            if (generation != this@PlayController.generation) return@launch
            try {
                val next = request(positionMs.toInt())
                if (generation != this@PlayController.generation) {
                    if (next.id != play.id) stop(next.id, next.startMs.toLong())
                    return@launch
                }
                // A replacement play includes the tracks reported by heartbeat.
                if (next.id != play.id) {
                    shownSubtitle = null
                    shownAudio = null
                }
                load(next, generation)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (generation != this@PlayController.generation) return@launch
                if (isGone(e)) {
                    restartExpired(play, positionMs, paused)
                    return@launch
                }
                end()
                dispatch(PlayerAction.Fail(failureOf(e)))
            }
        }
    }

    private fun restartExpired(expired: PlayStarted, positionMs: Long, paused: Boolean) {
        val last = request ?: return
        current = null
        play(last.copy(versionId = expired.versionId, positionMs = positionMs), emptyList(), paused)
    }

    private fun beat(state: String? = null, seekToFirstFrameMs: Int? = null, saveForSeries: List<String>? = null) {
        val play = current ?: return
        if (!loaded) return
        val body = PlayHeartbeat(
            positionMs = positionMs().toInt(),
            state = state ?: when {
                engine.paused -> "paused"
                waiting -> "buffering"
                else -> "playing"
            },
            saveForSeries = saveForSeries,
            seekToFirstFrameMs = seekToFirstFrameMs,
            bandwidthBps = engine.bandwidthBps,
            subtitleTrackId = shownSubtitle,
            audioTrackId = shownAudio,
        )
        val sentGeneration = generation
        scope.launch {
            try {
                plays.heartbeat(play.id, body)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                // An unknown play means the server restarted: start again at the saved position.
                if (isGone(e) && sentGeneration == generation) {
                    restartExpired(play, body.positionMs.toLong(), body.state == "paused")
                }
            }
        }
    }

    /** Saves the position and ends a play, without waiting or minding failure. */
    private fun stop(id: String, positionMs: Long) {
        scope.launch { quietly { plays.stop(id, PlayStop(positionMs.toInt())) } }
    }

    private fun dispatch(action: PlayerAction) {
        mutableState.value = mutableState.value.reduce(action)
    }
}

/** The failure of media that got no answer, in the fallback request's codes. */
private const val NETWORK_ERROR = "networkError"

/** How many times a play falls back: direct play to a transcode on an accelerator, then to one on the CPU. */
private const val MAX_FALLBACKS = 2

/** How often a play reports its position while playing. */
internal val HEARTBEAT_INTERVAL = 10.seconds

/** What to play: the screen's choices, or the player's own on a switch. */
internal data class PlayRequest(
    val workId: String,
    val versionId: String? = null,
    val audioTrackId: String? = null,
    /** A subtitle track's ID, or `off`. */
    val subtitleTrackId: String? = null,
    /** The quality on the server's local networks. */
    val localQuality: QualityRequest? = null,
    /** The quality anywhere else, when it differs: the server picks between the two. */
    val remoteQuality: QualityRequest? = null,
    /** Where to start on the version's timeline; the resume position when null. */
    val positionMs: Long? = null,
    /** Whether to boost dialogue: this device's setting, or the switch in the player. */
    val dialogueBoost: Boolean = false,
    /** False to stream even a compatible file, null for the server default. */
    val directPlay: Boolean? = null,
) {
    fun settings(): PlaySettings? {
        if (localQuality == null && remoteQuality == null && directPlay == null) return null
        return PlaySettings(localQuality = localQuality, remoteQuality = remoteQuality, directPlay = directPlay)
    }
}

private fun isGone(error: Exception) = error is ProblemException && error.status == 404
