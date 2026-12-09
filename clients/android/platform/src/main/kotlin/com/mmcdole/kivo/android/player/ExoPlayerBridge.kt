package com.mmcdole.kivo.android.player

import androidx.annotation.OptIn
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import watch.kivo.player.core.player.PlayerEngine
import watch.kivo.player.core.player.PlayerError

/**
 * Shared ExoPlayer listener and 250 ms position ticker for [Media3Engine] and
 * [Media3BookEngine], translating Media3's state callbacks into [PlayerEngine.Events].
 */
@OptIn(UnstableApi::class)
internal class ExoPlayerBridge(
    private val onTracks: () -> Unit = {},
) {
    private var events: PlayerEngine.Events? = null
    private var ticker: Job? = null
    private var ready = false
    private var seeking = false
    private var waiting = false
    private var failed = false

    fun attach(events: PlayerEngine.Events) {
        reset()
        this.events = events
    }

    fun markSeeking() {
        seeking = true
    }

    fun startTicker(scope: CoroutineScope, player: Player) {
        ticker?.cancel()
        ticker = scope.launch {
            while (isActive) {
                delay(250)
                if (player.isPlaying) events?.onTime()
            }
        }
    }

    fun reset() {
        ticker?.cancel()
        ticker = null
        events = null
        ready = false
        seeking = false
        waiting = false
        failed = false
    }

    val listener: Player.Listener = object : Player.Listener {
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
                        events.onPlaying()
                    }
                }
                Player.STATE_BUFFERING -> if (ready && !seeking) {
                    waiting = true
                    events.onWaiting()
                }
                Player.STATE_ENDED -> events.onEnded()
                else -> Unit
            }
        }

        override fun onRenderedFirstFrame() {
            if (seeking && ready) {
                seeking = false
                events?.onSeeked()
            }
        }

        override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
            val events = events ?: return
            if (!ready) return
            if (playWhenReady) {
                events.onPlay()
            } else if (reason != Player.PLAY_WHEN_READY_CHANGE_REASON_END_OF_MEDIA_ITEM) {
                events.onPause()
            }
        }

        override fun onIsPlayingChanged(isPlaying: Boolean) {
            if (isPlaying) events?.onPlaying()
        }

        override fun onTracksChanged(tracks: Tracks) {
            onTracks()
        }

        override fun onPlayerError(error: PlaybackException) {
            if (failed) return
            failed = true
            events?.onFailure(PlayerError(failureCode(error.errorCode, error.cause), "${error.errorCodeName}: ${error.message}"))
        }
    }
}
