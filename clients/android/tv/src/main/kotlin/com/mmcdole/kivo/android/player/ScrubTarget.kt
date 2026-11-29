package com.mmcdole.kivo.android.player

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/**
 * Where a remote's Left and Right have moved the scrub bar. The first step
 * pauses playback, and nothing seeks until [commit], which seeks to the
 * target; [cancel] drops it where playback stands. Either plays on if it
 * played before the scrub.
 */
@Stable
class ScrubTarget(
    private val pause: () -> Unit,
    private val resume: () -> Unit,
    private val seek: (Long) -> Unit,
) {
    /** The target, or null with no scrub pending. */
    var targetMs by mutableStateOf<Long?>(null)
        private set

    /** Whether playback went on as the scrub began. */
    private var wasPlaying = false

    /** Moves the target [deltaMs] from itself, or from [positionMs] to begin, within the video's [durationMs]. */
    fun move(deltaMs: Long, positionMs: Long, durationMs: Long, playing: Boolean) {
        val from = targetMs ?: positionMs.also {
            wasPlaying = playing
            if (playing) pause()
        }
        targetMs = (from + deltaMs).coerceIn(0, durationMs)
    }

    /** Seeks to the target and plays on if [play]; whether there was one. */
    fun commit(play: Boolean = wasPlaying): Boolean {
        val target = targetMs ?: return false
        targetMs = null
        seek(target)
        if (play) resume()
        return true
    }

    /** Drops the target without seeking, playing on if it played before; whether there was one. */
    fun cancel(): Boolean {
        targetMs ?: return false
        targetMs = null
        if (wasPlaying) resume()
        return true
    }
}
