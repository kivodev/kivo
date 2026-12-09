package com.mmcdole.kivo.android.mobile.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.BoxWithConstraintsScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * A touch seek bar with optional chapter ticks and a floating drag overlay.
 * Dragging holds a local target and commits [onSeek] on release; cancellation
 * clears the target and signals [onScrubbing] false without seeking.
 */
@Composable
internal fun SeekBar(
    positionMs: Long,
    durationMs: Long,
    enabled: Boolean,
    contentDescription: String,
    stateDescription: String,
    trackColor: Color,
    progressColor: Color,
    thumbColor: Color,
    modifier: Modifier = Modifier,
    stepMs: Long = 10_000L,
    tickFractions: List<Float> = emptyList(),
    tickColor: Color = Color.Unspecified,
    growTrackOnDrag: Boolean = false,
    dragKey: Any? = Unit,
    onScrubbing: (Boolean) -> Unit = {},
    onTarget: (Long?) -> Unit = {},
    onSeek: (Long) -> Unit,
    overlay: @Composable BoxWithConstraintsScope.(targetMs: Long, thumbX: Dp) -> Unit = { _, _ -> },
) {
    var target by remember { mutableStateOf<Long?>(null) }
    val shown = target ?: positionMs
    val fraction = if (durationMs > 0) (shown.toFloat() / durationMs).coerceIn(0f, 1f) else 0f
    val scrubbing by rememberUpdatedState(onScrubbing)
    val targetChanged by rememberUpdatedState(onTarget)
    val seek by rememberUpdatedState(onSeek)
    BoxWithConstraints(
        modifier
            .height(48.dp)
            .clearAndSetSemantics {
                this.contentDescription = contentDescription
                this.stateDescription = stateDescription
                if (enabled && durationMs > 0) {
                    progressBarRangeInfo = ProgressBarRangeInfo(
                        shown.toFloat(),
                        0f..durationMs.toFloat(),
                        steps = (durationMs / stepMs).toInt().coerceAtLeast(0),
                    )
                    setProgress { ms ->
                        seek(ms.toLong().coerceIn(0, durationMs))
                        true
                    }
                }
            }
            .pointerInput(dragKey, durationMs, enabled) {
                if (!enabled || durationMs <= 0) return@pointerInput
                fun at(x: Float) = if (size.width <= 0) 0L else (x / size.width * durationMs).toLong().coerceIn(0, durationMs)
                awaitEachGesture {
                    val down = awaitFirstDown()
                    down.consume()
                    var committed = false
                    var current = at(down.position.x)
                    scrubbing(true)
                    target = current
                    targetChanged(current)
                    try {
                        while (true) {
                            val change = awaitPointerEvent().changes.firstOrNull { it.id == down.id } ?: break
                            if (!change.pressed) {
                                committed = true
                                break
                            }
                            change.consume()
                            current = at(change.position.x)
                            target = current
                            targetChanged(current)
                        }
                        if (committed) seek(current)
                    } finally {
                        target = null
                        targetChanged(null)
                        scrubbing(false)
                    }
                }
            },
        contentAlignment = Alignment.CenterStart,
    ) {
        val held = target != null
        val height = if (growTrackOnDrag && held) 6.dp else 4.dp
        Box(Modifier.fillMaxWidth().height(height).clip(CircleShape).background(trackColor))
        Box(Modifier.fillMaxWidth(fraction).height(height).clip(CircleShape).background(progressColor))
        if (durationMs > 0) {
            for (at in tickFractions) {
                if (at <= 0f || at >= 1f) continue
                Box(Modifier.offset(x = maxWidth * at).width(2.dp).height(height).background(tickColor))
            }
            val thumb = if (held) 18.dp else 12.dp
            Box(Modifier.offset(x = maxWidth * fraction - thumb / 2).size(thumb).clip(CircleShape).background(thumbColor))
        }
        target?.let { at -> overlay(at, maxWidth * fraction) }
    }
}
