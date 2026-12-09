package com.mmcdole.kivo.android.player

import androidx.media3.common.Player
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * The player the phone's media session controls: the video's or the
 * book's, whichever offered itself last. The app's playback service follows
 * [current], so the notification, the lock screen, audio focus and
 * background playback reach it. A player withdrawn stays current for
 * [GRACE_MS], so a play's next player, as a fallback or a new play at the
 * position builds, takes its place without the notification going.
 *
 * Call it on the main thread, [scope]'s.
 */
class SessionPlayers(private val scope: CoroutineScope) {
    private val mutableCurrent = MutableStateFlow<Player?>(null)
    val current: StateFlow<Player?> = mutableCurrent.asStateFlow()

    private var leaving: Job? = null
    private var pendingRelease: (() -> Unit)? = null
    private var listener: ((Player?) -> Unit)? = null

    /** Follows [current] synchronously on the main thread so MediaSession detaches before a player is released. */
    fun attach(onCurrent: (Player?) -> Unit): () -> Unit {
        listener = onCurrent
        onCurrent(mutableCurrent.value)
        return { if (listener === onCurrent) listener = null }
    }

    private fun setCurrent(player: Player?) {
        mutableCurrent.value = player
        listener?.invoke(player)
    }

    /**
     * Makes [player] the session's; returns what withdraws it, which runs [onRelease]
     * once another player takes its place or [GRACE_MS] elapses so the MediaSession
     * never holds a released player.
     */
    fun offer(player: Player, onRelease: () -> Unit = {}): () -> Unit {
        leaving?.cancel()
        leaving = null
        val previousRelease = pendingRelease
        pendingRelease = null
        setCurrent(player)
        previousRelease?.invoke()
        var released = false
        val releaseOnce = {
            if (!released) {
                released = true
                onRelease()
            }
        }
        return { withdraw(player, releaseOnce) }
    }

    private fun withdraw(player: Player, releaseOnce: () -> Unit) {
        if (mutableCurrent.value !== player) {
            releaseOnce()
            return
        }
        leaving?.cancel()
        pendingRelease = releaseOnce
        leaving = scope.launch {
            delay(GRACE_MS)
            if (mutableCurrent.value === player) {
                pendingRelease = null
                setCurrent(null)
                releaseOnce()
            }
            leaving = null
        }
    }

    companion object {
        /** How long a withdrawn player stays the session's, waiting for the next. */
        const val GRACE_MS = 1_500L
    }
}
