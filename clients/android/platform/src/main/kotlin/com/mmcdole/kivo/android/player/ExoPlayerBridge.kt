package com.mmcdole.kivo.android.player

import androidx.annotation.OptIn
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import watch.kivo.player.core.player.PlayerEngine
import watch.kivo.player.core.player.PlayerError

/**
 * One load's listener and position ticker. Detach even when the book keeps
 * its player or the session keeps a withdrawn video alive for a while.
 */
@OptIn(UnstableApi::class)
internal class ExoPlayerBridge(
    private val player: Player,
    scope: CoroutineScope,
    events: PlayerEngine.Events,
    private val onTracks: () -> Unit = {},
) : Player.Listener {
    private var events: PlayerEngine.Events? = events
    private var ready = false
    private var seeking = false
    private var waiting = false
    private var failed = false

    private val ticker = scope.launch {
        while (isActive) {
            delay(250)
            if (player.isPlaying) this@ExoPlayerBridge.events?.onTime()
        }
    }

    init {
        player.addListener(this)
    }

    fun detach() {
        events = null
        ticker.cancel()
        player.removeListener(this)
    }

    fun markSeeking() {
        seeking = true
    }

    override fun onPlaybackStateChanged(state: Int) {
        val events = events ?: return
        when (state) {
            Player.STATE_READY -> {
                if (!ready) {
                    ready = true
                    events.onReady()
                } else if (seeking) {
                    seeking = false
                    events.onSeeked()
                }
                if (waiting) {
                    waiting = false
                    this.events?.onPlaying()
                }
            }
            Player.STATE_BUFFERING -> if (ready && !seeking) {
                waiting = true
                events.onWaiting()
            }
            Player.STATE_ENDED -> events.onEnded()
        }
    }

    override fun onRenderedFirstFrame() {
        if (seeking && ready) {
            seeking = false
            events?.onSeeked()
        }
    }

    override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
        if (!ready) return
        if (playWhenReady) {
            events?.onPlay()
        } else if (reason != Player.PLAY_WHEN_READY_CHANGE_REASON_END_OF_MEDIA_ITEM) {
            events?.onPause()
        }
    }

    override fun onIsPlayingChanged(isPlaying: Boolean) {
        if (isPlaying) events?.onPlaying()
    }

    override fun onTracksChanged(tracks: Tracks) {
        if (events != null) onTracks()
    }

    override fun onPlayerError(error: PlaybackException) {
        if (failed) return
        failed = true
        events?.onFailure(PlayerError(failureCode(error.errorCode, error.cause), "${error.errorCodeName}: ${error.message}"))
    }
}
