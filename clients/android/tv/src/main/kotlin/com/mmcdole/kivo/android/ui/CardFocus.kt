package com.mmcdole.kivo.android.ui

import android.view.KeyEvent as AndroidKeyEvent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.State
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.dropShadow
import androidx.compose.ui.draw.innerShadow
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.shadow.Shadow
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.nativeKeyCode
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.launch

/**
 * How much of a focused card's light shows, from 0 to 1. A screen whose
 * focus a held key moves turns it off until focus rests, then fades it
 * back: a Chromecast with Google TV can't draw a card's blurs at a held
 * key's pace, and a layer with no alpha isn't drawn at all.
 */
val LocalCardLight = staticCompositionLocalOf<State<Float>> { mutableFloatStateOf(1f) }

/** How long focus stays on a card before it counts as resting. */
private const val FOCUS_REST_MS = 300L

/**
 * A [LocalCardLight] for a list of cards, whose [focused] card it follows: it goes out at once as focus moves on
 * before resting, as with a held key, and fades in as focus rests. Read only to place the light, so it recomposes
 * nothing as it moves.
 */
@Composable
fun rememberCardLight(focused: () -> Any?): State<Float> {
    val follow = rememberUpdatedState(focused)
    val browsing = remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        var resting = true
        // The first card to take focus isn't a move.
        snapshotFlow { follow.value() }.filterNotNull().drop(1).collectLatest {
            if (!resting) browsing.value = true
            resting = false
            delay(FOCUS_REST_MS)
            browsing.value = false
            resting = true
        }
    }
    val light = remember { Animatable(1f) }
    LaunchedEffect(Unit) {
        snapshotFlow { browsing.value }.collectLatest { if (it) light.snapTo(0f) else light.animateTo(1f, fadeSpec()) }
    }
    return remember { light.asState() }
}

/** A card's corners. */
private val CardCorners = RoundedCornerShape(KivoTokens.Radius.md)

/**
 * A card's focus, which its face and its caption share: how far its light
 * has come on, from 0 to 1, which the glow, the sheen and the caption's
 * shift follow, and its scale, which an OK press dips. Both ease as the
 * web TV's do and are read only as the card is drawn, so focus moving
 * recomposes nothing.
 */
@Stable
class CardFocus internal constructor(private val scope: CoroutineScope, private val rests: () -> Boolean = { false }) {
    internal val light = Animatable(0f)
    internal val scale = Animatable(1f)
    private var focused = false

    /** Whether OK went down on this card while it had focus, so an orphaned release doesn't click it. */
    internal var pressed = false

    /** Whether OK held on the card long-clicked, so its release doesn't click as well. */
    internal var longPressed = false

    internal fun focus(on: Boolean) {
        if (on == focused) return
        focused = on
        if (!on) {
            pressed = false
            longPressed = false
        }
        settle()
    }

    /** Eases to how the card looks now: lit and grown with focus, unless it [rests] with focus on a stop of its own. */
    internal fun settle() {
        val lit = focused && !rests()
        ease(light, if (lit) 1f else 0f)
        scaleTo(if (lit) KivoTokens.Tv.cardFocusScale else 1f)
    }

    /** Back up from an OK press's dip, to the size it has with focus. */
    internal fun scaleUp() = scaleTo(if (rests()) 1f else KivoTokens.Tv.cardFocusScale)

    internal fun scaleTo(target: Float, millis: Int = KivoTokens.Duration.fadeMs) = ease(scale, target, millis)

    private fun ease(value: Animatable<Float, AnimationVector1D>, target: Float, millis: Int = KivoTokens.Duration.fadeMs) {
        scope.launch { value.animateTo(target, tween(millis, easing = KivoTokens.Ease.out)) }
    }
}

@Composable
fun rememberCardFocus(): CardFocus {
    val scope = rememberCoroutineScope()
    return remember { CardFocus(scope) }
}

/** A card's focus for a card with a second stop: while [rests], focus leaves its face as it is without focus. */
@Composable
internal fun rememberCardFocus(rests: () -> Boolean): CardFocus {
    val scope = rememberCoroutineScope()
    return remember { CardFocus(scope, rests) }
}

/** A card's caption, which moves down clear of the focused card's grown artwork, at its own size so it stays sharp. */
fun Modifier.cardCaption(focus: CardFocus): Modifier = graphicsLayer {
    translationY = KivoTokens.Tv.cardCaptionShift.toPx() * focus.light.value
}

/**
 * A card's face, as the web TV's cards behave: focus grows it, lit by a
 * glow around it over a deep shadow and a sheen across its top; OK clicks
 * it as it comes up, and holding OK long-clicks it instead. Its content is
 * clipped to [shape], over the placeholder colour. Give the card's whole
 * column [raisedOnFocus], so the glow lies over its neighbours, and its
 * caption [cardCaption] with the same [focus].
 */
@Composable
internal fun CardSurface(
    onClick: () -> Unit,
    onLongClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    shape: Shape = CardCorners,
    focus: CardFocus = rememberCardFocus(),
    content: @Composable BoxScope.() -> Unit,
) {
    val colors = Kivo.colors
    Box(
        modifier
            .onFocusChanged { focus.focus(it.isFocused) }
            .onKeyEvent { event ->
                if (event.key.nativeKeyCode !in OkKeys) return@onKeyEvent false
                val key = event.nativeKeyEvent
                when {
                    key.action == AndroidKeyEvent.ACTION_DOWN && key.repeatCount == 0 -> {
                        // A long press's release goes to the menu it opened, so each press starts afresh.
                        focus.pressed = true
                        focus.longPressed = false
                        focus.scaleTo(1f, PressMs)
                    }
                    key.action == AndroidKeyEvent.ACTION_DOWN && key.repeatCount == 1 && focus.pressed && onLongClick != null -> {
                        focus.longPressed = true
                        focus.scaleUp()
                        onLongClick()
                    }
                    key.action == AndroidKeyEvent.ACTION_UP -> {
                        if (focus.pressed && !focus.longPressed) {
                            focus.scaleUp()
                            onClick()
                        }
                        focus.pressed = false
                        focus.longPressed = false
                    }
                }
                true
            }
            .semantics(mergeDescendants = true) {
                role = Role.Button
                onClick { onClick(); true }
                if (onLongClick != null) onLongClick { onLongClick(); true }
            }
            .focusable()
            .graphicsLayer {
                scaleX = focus.scale.value
                scaleY = focus.scale.value
            },
    ) {
        // The light is drawn once, each blur rendered to a bitmap Compose keeps for the card's size and shape, and
        // fades on its layer's alpha alone, so it costs the GPU a few bitmap draws and the main thread nothing.
        val light = LocalCardLight.current
        Box(Modifier.matchParentSize().cardLight(focus, light).dropShadows(shape, CardGlow))
        Box(Modifier.fillMaxSize().clip(shape).background(colors.placeholder), contentAlignment = Alignment.Center, content = content)
        Box(Modifier.matchParentSize().cardLight(focus, light).innerShadows(shape, KivoTokens.Tv.CardFocus.sheen))
    }
}

/** The web TV's glow and deep shadow behind a focused card, the glow's alpha 0.38 to its 0.32. */
private val CardGlow = KivoTokens.Tv.CardFocus.glow.let { (glow, shadow) ->
    listOf(Shadow(radius = glow.radius, color = glow.color.copy(alpha = 0.38f), spread = glow.spread, offset = glow.offset), shadow)
}

/** How long an OK press takes to dip a card. */
private const val PressMs = 120

/**
 * A layer of a card's light, as on as the card's focus and as the screen's [light] allows. Its alpha falls on each
 * shadow drawn, not on a buffer of them all.
 */
private fun Modifier.cardLight(focus: CardFocus, light: State<Float>): Modifier = graphicsLayer {
    alpha = focus.light.value * light.value
    compositingStrategy = CompositingStrategy.ModulateAlpha
}

/** [shadows] behind this, the first on top. */
private fun Modifier.dropShadows(shape: Shape, shadows: List<Shadow>): Modifier =
    shadows.asReversed().fold(this) { modifier, shadow -> modifier.dropShadow(shape, shadow) }

/** [shadows] inside this, the first on top. */
private fun Modifier.innerShadows(shape: Shape, shadows: List<Shadow>): Modifier =
    shadows.asReversed().fold(this) { modifier, shadow -> modifier.innerShadow(shape, shadow) }
