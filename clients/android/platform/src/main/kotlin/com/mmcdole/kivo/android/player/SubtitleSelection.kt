package com.mmcdole.kivo.android.player

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import watch.kivo.player.core.player.TrackShow

/** A decoder can start playing while the chosen ASS track waits for its fonts. */
internal class SubtitleSelection(
    private val scope: CoroutineScope,
    private val font: suspend (String) -> ByteArray?,
    private val addFont: (String, ByteArray) -> Unit,
    private val apply: () -> Unit,
) {
    private val installed = mutableSetOf<String>()
    private var loading: Job? = null
    var active: TrackShow = TrackShow.Off
        private set

    fun select(show: TrackShow) {
        cancel()
        val fonts = if (show is TrackShow.External && show.codec == "ass") show.fonts else emptyList()
        if (fonts.all { it in installed }) {
            active = show
            apply()
            return
        }

        // Never leave the previous track visible while switching languages.
        active = TrackShow.Off
        apply()
        loading = scope.launch {
            for (url in fonts) {
                if (url in installed) continue
                val bytes = font(url) ?: continue
                ensureActive()
                addFont(url.substringAfterLast('/'), bytes)
                installed.add(url)
            }
            ensureActive()
            active = show
            apply()
        }
    }

    fun cancel() {
        loading?.cancel()
        loading = null
    }
}
