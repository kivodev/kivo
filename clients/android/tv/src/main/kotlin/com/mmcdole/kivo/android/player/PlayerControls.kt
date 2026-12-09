package com.mmcdole.kivo.android.player

import android.view.KeyEvent
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.wrapContentSize
import androidx.compose.ui.geometry.isSpecified
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import coil3.compose.rememberAsyncImagePainter
import coil3.request.ImageRequest
import watch.kivo.player.core.player.chapterAt
import watch.kivo.player.core.player.SpriteFrame
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.nativeKeyCode
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.tv.material3.ClickableSurfaceDefaults
import androidx.tv.material3.Surface
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.Artwork
import com.mmcdole.kivo.android.ui.endsAt
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.size
import com.mmcdole.kivo.android.ui.KivoButton
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.SafeEdge
import com.mmcdole.kivo.android.ui.SafeTop
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.OkKeys
import com.mmcdole.kivo.android.ui.focusRing
import com.mmcdole.kivo.android.ui.Lit
import watch.kivo.player.api.models.Chapter
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.core.player.MarkerKind
import watch.kivo.player.core.player.SkipMarker
import watch.kivo.player.core.player.UpNext
import watch.kivo.player.core.player.UpNextPhase
import watch.kivo.player.core.player.PlayerState

/**
 * The title and the transport, inside the margins of a TV that crops its
 * edges, over gradients that run to the screen's. The menus rise from the
 * buttons' row, whose place [anchors] keeps. While a panel [covered]s
 * them they aren't drawn, but stay in place, so focus goes back to the button
 * that opened it.
 */
@Composable
internal fun Controls(
    title: String,
    state: PlayerState,
    play: PlayStarted?,
    speed: Float,
    hasEpisodes: Boolean,
    hasPrevious: Boolean,
    hasNext: Boolean,
    scrubTarget: Long?,
    scrubBar: FocusRequester,
    playButton: FocusRequester,
    tracksButton: FocusRequester,
    hasTracks: Boolean,
    preview: (Long) -> SpriteFrame?,
    onToggle: () -> Unit,
    onBack: () -> Unit,
    onForward: () -> Unit,
    onScrub: (direction: Int, repeatCount: Int) -> Unit,
    onCommitScrub: () -> Boolean,
    onPrevious: () -> Unit,
    onNext: () -> Unit,
    onMenu: (PlayerMenu) -> Unit,
    anchors: MenuAnchors,
    covered: Boolean,
) {
    val colors = Kivo.colors
    val live = state.live
    Box(Modifier.fillMaxSize().drawWithContent { if (!covered) drawContent() }) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(colors.playerScrim, Color.Transparent)))
                .padding(horizontal = SafeEdge, vertical = SafeTop),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(title, style = TvType.large, color = colors.onPlayer, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
        }
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Transparent, colors.playerScrim)))
                .padding(start = SafeEdge, end = SafeEdge, top = 28.dp, bottom = SafeTop),
            verticalArrangement = Arrangement.spacedBy(7.dp),
        ) {
            // The time played and the time left either side of the bar, and under the time left when
            // the video ends at the speed it plays at, from the position.
            val duration = play?.durationMs?.toLong() ?: 0
            ScrubBar(
                positionMs = state.positionMs,
                target = scrubTarget,
                durationMs = duration,
                endsAt = if (duration > 0) endsAt(((duration - state.positionMs) / speed).toLong()) else null,
                chapters = play?.chapters.orEmpty(),
                live = live,
                preview = preview,
                modifier = Modifier.focusRequester(scrubBar).focusProperties { down = playButton },
                onScrub = onScrub,
                // Once the video has ended, OK on the bar doesn't start it over.
                onOk = { if (!onCommitScrub() && !state.ended) onToggle() },
            )
            // The transport in the middle; Audio & Subtitles and Playback Settings at the right.
            Box(Modifier.fillMaxWidth().onGloballyPositioned { anchors.rowTop = it.boundsInWindow().top }) {
                Row(
                    Modifier.align(Alignment.Center),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(7.dp),
                ) {
                    if (hasEpisodes) PlayerButton(KivoIcon.Previous, stringResource(R.string.previous_episode), onPrevious, enabled = hasPrevious)
                    PlayerButton(KivoIcon.Replay, stringResource(R.string.back_10), onBack, enabled = live)
                    PlayerButton(
                        if (state.paused) KivoIcon.Play else KivoIcon.Pause,
                        stringResource(if (state.paused) R.string.play else R.string.pause),
                        onToggle,
                        Modifier.focusRequester(playButton),
                        enabled = live,
                        size = 49.dp,
                    )
                    PlayerButton(KivoIcon.Forward, stringResource(R.string.forward_30), onForward, enabled = live)
                    if (hasEpisodes) PlayerButton(KivoIcon.Next, stringResource(R.string.next_episode), onNext, enabled = hasNext)
                }
                if (play != null) {
                    Row(Modifier.align(Alignment.CenterEnd), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                        // Down from hidden controls lands on Audio & Subtitles, or on the gear without it.
                        if (hasTracks) {
                            PlayerButton(
                                KivoIcon.SpeechBubble,
                                stringResource(R.string.audio_and_subtitles),
                                { onMenu(PlayerMenu.Tracks) },
                                Modifier.focusRequester(tracksButton).onGloballyPositioned { anchors.tracksEnd = it.boundsInWindow().right },
                            )
                        }
                        PlayerButton(
                            KivoIcon.Settings,
                            stringResource(R.string.playback_settings),
                            { onMenu(PlayerMenu.Settings) },
                            (if (hasTracks) Modifier else Modifier.focusRequester(tracksButton)).onGloballyPositioned { anchors.settingsEnd = it.boundsInWindow().right },
                        )
                    }
                }
            }
        }
    }
}

/**
 * The scrub bar: chapter marks as ticks, and [endsAt] under the time left;
 * with focus, Left and Right go to [onScrub] and OK, as it's released, to
 * [onOk]; a [target] shows above the bar with its preview frame (once the
 * play's previews are ready), time and chapter.
 */
@Composable
private fun ScrubBar(
    positionMs: Long,
    target: Long?,
    durationMs: Long,
    endsAt: String?,
    chapters: List<Chapter>,
    live: Boolean,
    preview: (Long) -> SpriteFrame?,
    modifier: Modifier = Modifier,
    onScrub: (direction: Int, repeatCount: Int) -> Unit,
    onOk: () -> Unit,
) {
    val colors = Kivo.colors
    var focused by remember { mutableStateOf(false) }
    val shown = target ?: positionMs
    val fraction = if (durationMs > 0) (shown.toFloat() / durationMs).coerceIn(0f, 1f) else 0f
    // The times' room depends only on the duration, so the bar's length holds as they tick.
    val hours = if (durationMs >= HOUR_MS) TimeHoursWidth else 0.dp
    val playedWidth = PlayedWidth + hours
    val leftWidth = LeftWidth + hours
    Column {
        BoxWithConstraints(Modifier.fillMaxWidth().padding(start = playedWidth, end = leftWidth).height(28.dp)) {
            val scrubbing = target
            if (scrubbing != null) {
                val chapter = chapterAt(chapters, scrubbing)?.title
                val frame = preview(scrubbing)
                val density = LocalDensity.current
                // Above the bar at the target, kept on screen; floating, so the controls don't move.
                val frameWidth = with(density) { (frame?.width ?: 0).toDp() }
                val x = (maxWidth * fraction - frameWidth / 2).coerceIn(0.dp, (maxWidth - frameWidth).coerceAtLeast(0.dp))
                Column(
                    Modifier
                        .align(Alignment.BottomStart)
                        .wrapContentSize(Alignment.BottomStart, unbounded = true)
                        .offset(x = x),
                    verticalArrangement = Arrangement.spacedBy(Kivo.space(1)),
                ) {
                    if (frame != null) PreviewFrame(frame)
                    Text(
                        listOfNotNull(Display.clock(scrubbing), chapter).joinToString(" · "),
                        style = TvType.smallStrong,
                        color = colors.onPlayer,
                    )
                }
            }
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(Display.clock(shown), style = TvType.body, color = colors.onPlayer, maxLines = 1, modifier = Modifier.width(playedWidth))
            Box(
                modifier
                    .weight(1f)
                    .height(21.dp)
                    .testTag("scrub")
                    .onFocusChanged { focused = it.isFocused }
                    .onKeyEvent { event ->
                        if (!live) return@onKeyEvent false
                        val down = event.type == KeyEventType.KeyDown
                        when (event.key.nativeKeyCode) {
                            KeyEvent.KEYCODE_DPAD_LEFT -> { if (down) onScrub(-1, event.nativeKeyEvent.repeatCount); true }
                            KeyEvent.KEYCODE_DPAD_RIGHT -> { if (down) onScrub(1, event.nativeKeyEvent.repeatCount); true }
                            in OkKeys -> { if (!down) onOk(); true }
                            else -> false
                        }
                    }
                    .focusable(enabled = live),
                contentAlignment = Alignment.CenterStart,
            ) {
                val height = if (focused) 8.dp else 4.dp
                Box(Modifier.fillMaxWidth().height(height).clip(RoundedCornerShape(KivoTokens.Radius.full)).background(colors.playerTrack))
                Box(Modifier.fillMaxWidth(fraction).height(height).clip(RoundedCornerShape(KivoTokens.Radius.full)).background(colors.progress))
                if (durationMs > 0) {
                    Box(Modifier.fillMaxWidth()) {
                        for (chapter in chapters.drop(1)) {
                            val at = chapter.startMs.toFloat() / durationMs
                            if (at <= 0f || at >= 1f) continue
                            Box(Modifier.fillMaxWidth(at).height(height), contentAlignment = Alignment.CenterEnd) {
                                Box(Modifier.width(2.dp).height(height).background(colors.onPlayerMuted))
                            }
                        }
                    }
                    Box(Modifier.fillMaxWidth(fraction), contentAlignment = Alignment.CenterEnd) {
                        Box(
                            Modifier
                                .offset(x = 8.dp)
                                .size(if (focused) 16.dp else 12.dp)
                                .clip(RoundedCornerShape(KivoTokens.Radius.full))
                                .background(if (focused) colors.focus else colors.onPlayer),
                        )
                    }
                }
            }
            Text(
                "−" + Display.clock(durationMs - shown),
                style = TvType.body,
                color = colors.onPlayer,
                textAlign = TextAlign.End,
                maxLines = 1,
                modifier = Modifier.width(leftWidth),
            )
        }
        if (endsAt != null) {
            Text(endsAt, style = TvType.small, color = colors.onPlayerMuted, maxLines = 1, modifier = Modifier.align(Alignment.End))
        }
    }
}

/** Room for the time played beside the scrub bar, with the gap to it: "59:59" at most. */
private val PlayedWidth = 40.5.dp

/** Room for the time left beside the scrub bar, with the gap to it: "−59:59" at most. */
private val LeftWidth = 48.5.dp

/** More room for each time when a video's an hour or longer: "1:12:03". */
private val TimeHoursWidth = 16.dp

private const val HOUR_MS = 3_600_000L

/** One preview frame, cut from its sprite sheet at the size it was made. */
@Composable
private fun PreviewFrame(frame: SpriteFrame) {
    val session = LocalSession.current
    val density = LocalDensity.current
    val painter = rememberAsyncImagePainter(
        ImageRequest.Builder(LocalContext.current).data(frame.sheetUrl).size(coil3.size.Size.ORIGINAL).build(),
        imageLoader = session.images,
    )
    val sheet = painter.intrinsicSize
    with(density) {
        Box(
            Modifier
                .size(frame.width.toDp(), frame.height.toDp())
                .clip(RoundedCornerShape(KivoTokens.Radius.sm))
                .background(Kivo.colors.player),
        ) {
            if (sheet.isSpecified) {
                Image(
                    painter = painter,
                    contentDescription = null,
                    contentScale = ContentScale.None,
                    alignment = Alignment.TopStart,
                    modifier = Modifier
                        .wrapContentSize(Alignment.TopStart, unbounded = true)
                        .requiredSize(sheet.width.toDp(), sheet.height.toDp())
                        .offset { IntOffset(-frame.x, -frame.y) },
                )
            }
        }
    }
}

@Composable
private fun PlayerButton(icon: KivoIcon, label: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, size: Dp = 35.dp) {
    val colors = Kivo.colors
    Surface(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.size(size).testTag(label),
        shape = ClickableSurfaceDefaults.shape(RoundedCornerShape(if (size > 35.dp) KivoTokens.Radius.full else KivoTokens.Radius.md)),
        colors = ClickableSurfaceDefaults.colors(
            containerColor = Color.Transparent,
            contentColor = colors.onPlayer,
            focusedContainerColor = Lit.container,
            focusedContentColor = Lit.content,
            disabledContainerColor = Color.Transparent,
            disabledContentColor = colors.onPlayerMuted.copy(alpha = 0.5f),
        ),
        border = ClickableSurfaceDefaults.border(
            focusedDisabledBorder = focusRing(RoundedCornerShape(if (size > 35.dp) KivoTokens.Radius.full else KivoTokens.Radius.md)),
        ),
        scale = ClickableSurfaceDefaults.scale(focusedScale = KivoTokens.Tv.focusScale),
    ) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { KivoIconView(icon, size = size * 0.55f, contentDescription = label) }
    }
}

/** "Skip Intro", "Skip Recap" or "Skip Credits", bottom right; it takes focus as it appears over hidden controls. */
@Composable
internal fun SkipButton(marker: SkipMarker, focus: FocusRequester, onSkip: () -> Unit) {
    KivoButton(
        stringResource(
            when (marker.kind) {
                MarkerKind.Intro -> R.string.skip_intro
                MarkerKind.Recap -> R.string.skip_recap
                MarkerKind.Credits -> R.string.skip_credits
            },
        ),
        onSkip,
        Modifier.focusRequester(focus).testTag("skip"),
        primary = true,
    )
}

/**
 * The next episode, counting down to play; waiting for Play now with the
 * user's autoplay off; or "Still watching?" after three without input.
 */
@Composable
internal fun UpNext(model: PlayerViewModel, upNext: UpNext, play: FocusRequester) {
    val next = model.screen.next ?: return
    val colors = Kivo.colors
    val countsDown = upNext.phase == UpNextPhase.CountingDown
    val asks = upNext.phase == UpNextPhase.StillWatching
    Column(
        Modifier
            .width(KivoTokens.Layout.upNextWidth)
            .clip(RoundedCornerShape(KivoTokens.Radius.md))
            .background(colors.playerPanel)
            .padding(Kivo.space(3)),
        verticalArrangement = Arrangement.spacedBy(Kivo.space(2)),
    ) {
        Artwork(next.images.still ?: next.images.backdrop, next.title, KivoTokens.Aspect.landscape, KivoTokens.Layout.upNextWidth)
        Text(stringResource(if (asks) R.string.still_watching else R.string.up_next).uppercase(), style = TvType.smallStrong, color = colors.onPlayerMuted)
        Text(listOfNotNull(next.episode?.let(Display::episodeCode), next.title).joinToString(" · "), style = TvType.bodyStrong, color = colors.onPlayer, maxLines = 1, overflow = TextOverflow.Ellipsis)
        if (countsDown) Text(stringResource(R.string.playing_in, upNext.secondsLeft), style = TvType.small, color = colors.onPlayerMuted)
        Row(horizontalArrangement = Arrangement.spacedBy(Kivo.space(2))) {
            KivoButton(stringResource(R.string.play_now), model.video::playNext, Modifier.focusRequester(play).testTag("playNow"), primary = true)
            KivoButton(
                stringResource(if (upNext.atCredits) R.string.watch_credits else R.string.hide),
                model.video::hideUpNext,
                Modifier.testTag("hideUpNext"),
            )
        }
    }
}
