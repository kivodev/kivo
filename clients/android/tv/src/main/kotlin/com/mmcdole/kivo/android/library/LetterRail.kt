package com.mmcdole.kivo.android.library

import android.view.KeyEvent
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.nativeKeyCode
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.Lit
import com.mmcdole.kivo.android.ui.SafeTop
import watch.kivo.player.core.session.GridPages.Companion.RAIL_LETTERS

/**
 * The letter rail: Up and Down move through the letters, OK jumps; the top
 * row's letter is marked. One focusable element draws every letter, the
 * highlighted one in a lit pill while the rail has focus; it takes focus at
 * the marked letter. Up from the first letter leaves it, and so does Left:
 * [onLeft] says it took focus back to the grid itself, else the nearest card does.
 */
@Composable
internal fun LetterRail(current: String?, onEnter: () -> Unit, onJump: (String) -> Unit, onLeft: () -> Boolean, modifier: Modifier = Modifier) {
    val colors = Kivo.colors
    val style = TvType.smallStrong.copy(lineHeight = TvType.small.fontSize)
    val measurer = rememberTextMeasurer(cacheSize = 0)
    val layouts = remember(measurer, style) { RAIL_LETTERS.map { measurer.measure(it, style) } }
    var focused by remember { mutableStateOf(false) }
    var highlighted by remember { mutableIntStateOf(0) }
    val letter = RAIL_LETTERS[highlighted]
    // The letters share the rail's height, down to the overscan.
    Box(
        modifier
            .width(LetterRailWidth)
            .fillMaxHeight()
            .padding(bottom = SafeTop)
            .testTag("letters")
            .semantics { contentDescription = letter }
            .onFocusChanged {
                if (it.isFocused && !focused) {
                    highlighted = RAIL_LETTERS.indexOf(current).coerceAtLeast(0)
                    onEnter()
                }
                focused = it.isFocused
            }
            .onKeyEvent { event ->
                val down = event.type == KeyEventType.KeyDown
                when (event.key.nativeKeyCode) {
                    KeyEvent.KEYCODE_DPAD_UP -> {
                        if (highlighted == 0) return@onKeyEvent false
                        if (down) highlighted--
                        true
                    }
                    KeyEvent.KEYCODE_DPAD_DOWN -> {
                        if (down && highlighted < RAIL_LETTERS.lastIndex) highlighted++
                        true
                    }
                    KeyEvent.KEYCODE_DPAD_LEFT -> down && onLeft()
                    KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER -> {
                        if (event.type == KeyEventType.KeyUp) onJump(RAIL_LETTERS[highlighted])
                        true
                    }
                    else -> false
                }
            }
            .focusable()
            .drawBehind {
                val slot = size.height / RAIL_LETTERS.size
                RAIL_LETTERS.indices.forEach { i ->
                    val top = slot * i
                    val layout = layouts[i]
                    val origin = Offset((size.width - layout.size.width) / 2, top + (slot - layout.size.height) / 2)
                    if (focused && i == highlighted) {
                        val pill = LetterPillWidth.toPx()
                        drawRoundRect(Lit.container, Offset((size.width - pill) / 2, top), Size(pill, slot), CornerRadius(slot / 2))
                        drawText(layout, Lit.content, origin)
                    } else {
                        drawText(layout, if (RAIL_LETTERS[i] == current) colors.accent else colors.textMuted, origin)
                    }
                }
            },
    )
}

/** How wide the focused letter's pill is. */
private val LetterPillWidth = 35.dp
