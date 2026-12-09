package com.mmcdole.kivo.android.player

import android.graphics.Color
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.ui.CaptionStyleCompat
import androidx.media3.ui.PlayerView
import androidx.media3.ui.SubtitleView
import com.mmcdole.kivo.android.settings.SubtitleBackground
import com.mmcdole.kivo.android.settings.SubtitleSize
import io.github.peerless2012.ass.media.widget.AssSubtitleView

private data class SubtitleStyleKey(
    val size: SubtitleSize,
    val background: SubtitleBackground,
    val boxColor: Int,
    val bottomPaddingFraction: Float?,
)

/** Binds [loaded]'s player and libass overlay view onto [PlayerView] when the player instance changes. */
@OptIn(UnstableApi::class)
fun PlayerView.bindKivoPlayer(loaded: LoadedPlayer?) {
    if (player === loaded?.player) return
    player = loaded?.player
    val subtitles = subtitleView ?: return
    for (i in subtitles.childCount - 1 downTo 0) {
        if (subtitles.getChildAt(i) is AssSubtitleView) subtitles.removeViewAt(i)
    }
    loaded?.let { subtitles.addView(AssSubtitleView(context, it.ass)) }
}

/** Applies Kivo's subtitle size, background, and optional overscan padding when any parameter changes. */
@OptIn(UnstableApi::class)
fun SubtitleView.applyKivoSubtitleStyle(
    size: SubtitleSize,
    background: SubtitleBackground,
    boxColor: Int,
    bottomPaddingFraction: Float? = null,
) {
    val key = SubtitleStyleKey(size, background, boxColor, bottomPaddingFraction)
    if (tag == key) return
    tag = key
    if (bottomPaddingFraction != null) setBottomPaddingFraction(bottomPaddingFraction)
    setFractionalTextSize(
        when (size) {
            SubtitleSize.Small -> 0.045f
            SubtitleSize.Large -> 0.07f
            SubtitleSize.Medium -> SubtitleView.DEFAULT_TEXT_SIZE_FRACTION
        },
    )
    setStyle(
        CaptionStyleCompat(
            Color.WHITE,
            if (background == SubtitleBackground.Box) boxColor else Color.TRANSPARENT,
            Color.TRANSPARENT,
            if (background == SubtitleBackground.Shadow) CaptionStyleCompat.EDGE_TYPE_DROP_SHADOW else CaptionStyleCompat.EDGE_TYPE_NONE,
            Color.BLACK,
            null,
        ),
    )
}
