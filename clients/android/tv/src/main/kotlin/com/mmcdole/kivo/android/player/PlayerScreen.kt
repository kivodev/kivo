package com.mmcdole.kivo.android.player

import android.graphics.Color as AndroidColor
import android.view.KeyEvent
import android.view.ViewGroup
import androidx.activity.compose.BackHandler
import androidx.activity.compose.LocalActivity
import androidx.annotation.OptIn
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import watch.kivo.player.core.ProblemCode
import watch.kivo.player.core.catalog.SubtitleSearch
import watch.kivo.player.core.player.SKIP_BACK_MS
import watch.kivo.player.core.player.SKIP_FORWARD_MS
import watch.kivo.player.core.player.SpriteFrame
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.media3.common.util.UnstableApi
import androidx.media3.ui.PlayerView
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.labelledTitle
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import androidx.compose.foundation.shape.RoundedCornerShape
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.size
import com.mmcdole.kivo.android.ui.KivoButton
import com.mmcdole.kivo.android.ui.SafeEdge
import com.mmcdole.kivo.android.ui.SafeTop
import com.mmcdole.kivo.android.ui.KeyAction
import com.mmcdole.kivo.android.ui.LocalKeyDispatcher
import com.mmcdole.kivo.android.ui.LocalPanelSurface
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.Screen
import com.mmcdole.kivo.android.ui.rememberKeyDispatcher
import com.mmcdole.kivo.android.ui.focusWhenPlaced
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.core.player.UpNext
import watch.kivo.player.core.player.UpNextPhase
import watch.kivo.player.core.player.PlayerFailure
import watch.kivo.player.core.player.failure
import watch.kivo.player.core.player.PlayerState
import watch.kivo.player.core.player.PlayerStatus
import watch.kivo.player.core.session.PlayerExit
import com.mmcdole.kivo.android.settings.SubtitleBackground
import com.mmcdole.kivo.android.settings.SubtitleSize

/**
 * The player: the video with its subtitles, controls that show on
 * any input and hide after 5 seconds while playing, the remote map,
 * Audio & Subtitles, Playback Settings and the stream info, Skip Intro, Recap and Credits, up next
 * for episodes, and the error with its recovery actions.
 */
@Composable
fun PlayerScreen(session: ServerSession, args: Screen.Player, navigator: Navigator) {
    val model = viewModel { PlayerViewModel(session, args) }
    val state by model.video.playback.collectAsStateWithLifecycle()
    val user by session.session.user.collectAsStateWithLifecycle()
    val current = state.play
    val work = model.screen.work
    val version = work?.versions?.firstOrNull { it.id == current?.versionId }
    val episode = work?.episode
    val live = state.live

    // Where Left and Right have moved the scrub bar; OK or Play seeks there, and Back or anything else that drops it doesn't.
    val scrubTarget = remember { ScrubTarget(model.video::pause, model.video::resume, model.video::seek) }

    // Leaving the app stops the play; coming back starts it again where it was, playing if it played before a scrub.
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) {
        scrubTarget.cancel()
        model.video.stopOnExit()
    }
    LifecycleEventEffect(Lifecycle.Event.ON_START) { model.video.restore() }
    // The screen stays on while the video plays or loads; paused, the screensaver may start.
    val view = LocalView.current
    val awake = when (state.status) {
        PlayerStatus.Loading, PlayerStatus.Buffering, PlayerStatus.Seeking -> true
        PlayerStatus.Playing -> !state.paused
        else -> false
    }
    DisposableEffect(awake) {
        view.keepScreenOn = awake
        onDispose { view.keepScreenOn = false }
    }

    // Frame-rate matching, from the version's video track.
    val activity = LocalActivity.current
    val frameRate = version?.tracks?.firstOrNull { it.type == TrackType.Video }?.video?.frameRate
    val matching = model.screenSettings?.matchesFrameRate == true
    DisposableEffect(activity, frameRate, matching) {
        val matcher = activity?.let(::FrameRateMatcher)
        if (matching && frameRate != null) matcher?.match(frameRate.toFloat())
        onDispose { matcher?.release() }
    }

    // Done, the player goes where the core says: the next episode, the series or back.
    LaunchedEffect(model.screen.exit) {
        when (val exit = model.screen.exit) {
            is PlayerExit.Next -> navigator.replace(Screen.Player(exit.choice))
            is PlayerExit.Series -> navigator.returnTo(Screen.Work(exit.seriesId))
            PlayerExit.Back -> navigator.pop()
            null -> {}
        }
    }
    LaunchedEffect(Unit) {
        for (screen in model.replacements) navigator.replace(screen)
    }

    // The controls, Skip and Up next show by the core's rules, from the inputs given it.
    val video = model.video
    val ui = model.screen.ui
    val visible = ui.controlsShown
    // The menus and panels open over the video, the one showing last: Back goes to the one before it.
    var menus by remember { mutableStateOf(emptyList<PlayerMenu>()) }
    val menu = menus.lastOrNull()
    val anchors = remember { MenuAnchors() }
    val root = remember { FocusRequester() }
    val scrubBar = remember { FocusRequester() }
    val playButton = remember { FocusRequester() }
    val tracksButton = remember { FocusRequester() }
    // Where focus goes as the controls show, when the key that showed them chose; else the scrub bar.
    var revealFocus by remember { mutableStateOf<FocusRequester?>(null) }

    val showUpNext = model.screen.next != null && ui.upNext.shows
    val stillWatching = showUpNext && ui.upNext.phase == UpNextPhase.StillWatching
    val marker = ui.skipMarker
    val progress = state.progressConflict.takeUnless { stillWatching }
    // A menu or panel open holds the controls up and up next's countdown, and drops a scrub.
    LaunchedEffect(menu != null) {
        if (menu != null) scrubTarget.cancel()
        video.setMenuOpen(open = menu != null)
    }

    fun reveal(focus: FocusRequester? = null) {
        if (!video.screen.value.ui.controlsShown) revealFocus = focus
        video.showControls()
    }

    fun moveScrubTarget(deltaMs: Long) {
        reveal()
        val duration = current?.durationMs?.toLong() ?: return
        if (!live) return
        scrubTarget.move(deltaMs, state.positionMs, duration, playing = !state.paused)
    }
    fun scrub(direction: Int, repeatCount: Int) = moveScrubTarget(direction * scrubStepMs(repeatCount))
    val scrubbing = scrubTarget.targetMs != null
    // A pending scrub holds the controls up; controls hidden or a play gone from live under it drop it.
    LaunchedEffect(scrubbing) { video.setScrubbing(held = scrubbing) }
    LaunchedEffect(visible, live) {
        if (!visible || !live) scrubTarget.cancel()
    }

    /** Back 10 or forward 30 seconds: from the scrub target while there is one, else from the position. */
    fun skipBy(deltaMs: Long) {
        if (scrubbing) return moveScrubTarget(deltaMs)
        reveal()
        video.skip(deltaMs)
    }

    /** Plays or pauses; with a scrub pending, seeks to its target and plays. */
    fun togglePlay() {
        if (!scrubTarget.commit(play = true)) video.togglePlay()
    }

    fun perform(command: PlayerCommand, repeatCount: Int) {
        when (command) {
            PlayerCommand.TogglePlay -> { reveal(); togglePlay() }
            PlayerCommand.Play -> { reveal(); if (!scrubTarget.commit(play = true)) video.resume() }
            PlayerCommand.Pause -> { reveal(); if (!scrubTarget.commit(play = false)) video.pause() }
            PlayerCommand.SkipBack -> skipBy(-SKIP_BACK_MS)
            PlayerCommand.SkipForward -> skipBy(SKIP_FORWARD_MS)
            PlayerCommand.ScrubBack -> scrub(-1, repeatCount)
            PlayerCommand.ScrubForward -> scrub(1, repeatCount)
            PlayerCommand.Previous -> model.playPrevious()
            PlayerCommand.Next -> video.playNext()
            PlayerCommand.ShowControls -> reveal()
            PlayerCommand.PauseOrResume -> { reveal(playButton); togglePlay() }
            PlayerCommand.FocusTracks -> reveal(tracksButton)
            PlayerCommand.Skip -> video.skipMarker()
            PlayerCommand.CancelScrub -> { scrubTarget.cancel(); video.hideControls() }
            PlayerCommand.HideControls -> video.hideControls()
            PlayerCommand.CloseMenu -> menus = menus.dropLast(1)
            PlayerCommand.Exit -> navigator.pop()
            PlayerCommand.Info -> {
                reveal()
                menus = if (menu == PlayerMenu.Info) emptyList() else listOf(PlayerMenu.Info)
            }
        }
    }

    val failed = state.status == PlayerStatus.Error && state.failure != null
    val keys = rememberKeyDispatcher { code ->
        // Any input means someone is watching: up next may play on again, and the controls wait again to hide.
        video.userActivity()
        val overlay = when {
            progress != null || showUpNext -> Overlay.Choice
            marker != null -> Overlay.Skip
            else -> Overlay.None
        }
        val command = playerCommand(code, RemoteState(visible, overlay, menuOpen = menu != null, loading = !live, scrubbing = scrubbing))
        // A key the shown controls take keeps them up.
        if (command == null && visible) reveal()
        command?.let { KeyAction { repeatCount -> perform(it, repeatCount) } }
    }

    /**
     * Opens [opened] from its button, or from the row of the menu it opens in:
     * it takes focus, so the press that opened it ends there.
     */
    fun openMenu(opened: PlayerMenu) {
        keys.focusMoved()
        menus = menus + opened
    }

    // A remote's focus: the scrub bar whenever the controls appear, or the media goes live under them, unless the
    // key that showed them chose; Up next or Skip when it appears over hidden controls or they hide under it, and
    // "Still watching?" as it appears, whatever the controls; else the player.
    val skipButton = remember { FocusRequester() }
    val playNow = remember { FocusRequester() }
    val progressButton = remember { FocusRequester() }
    val overlayButton = when {
        progress != null -> progressButton
        showUpNext -> playNow
        marker != null -> skipButton
        else -> null
    }
    val lastShown = remember { LastShown() }
    LaunchedEffect(visible, live, overlayButton, stillWatching) {
        val was = lastShown.focus
        lastShown.focus = RemoteFocus(visible, live, overlayButton, stillWatching)
        val chosen = revealFocus
        revealFocus = null
        val target = when {
            stillWatching && !was.stillWatching -> playNow
            // Until the media is live, the scrub bar can't take focus, and the player keeps it.
            visible && (!was.visible || live && !was.live) -> chosen ?: if (live) scrubBar else root
            // The focused Skip or Up next went away under the controls.
            visible -> scrubBar.takeIf { overlayButton == null && was.overlay != null }
            overlayButton != null -> overlayButton.takeIf { was.visible || was.overlay != overlayButton }
            else -> root
        } ?: return@LaunchedEffect
        keys.focusMoved()
        focusWhenPlaced(target)
    }

    // Back reaches the back dispatcher only when nothing in the player has focus: a whole press, as it's released.
    BackHandler(enabled = !failed) {
        keys.down(KeyEvent.KEYCODE_BACK, repeatCount = 0)
        keys.up(KeyEvent.KEYCODE_BACK)
    }
    Box(
        Modifier
            .fillMaxSize()
            .background(Kivo.colors.player)
            .focusRequester(root)
            .focusable()
            .onPreviewKeyEvent { event -> !failed && keys.dispatch(event.nativeKeyEvent) },
    ) {
        Video(model.player, model.screenSettings?.subtitleSize, model.screenSettings?.subtitleBackground)

        if (state.status == PlayerStatus.Loading || state.status == PlayerStatus.Buffering || state.status == PlayerStatus.Seeking) {
            Spinner(Modifier.align(Alignment.Center))
        }

        if (visible && !failed) {
            Controls(
                title = when {
                    work == null -> ""
                    episode != null -> listOf(episode.seriesTitle, Display.episodeCode(episode), work.title).joinToString(" · ")
                    else -> labelledTitle(work.title, work.movie)
                },
                state = state,
                play = current,
                speed = model.speed,
                hasEpisodes = episode != null,
                hasPrevious = episode?.previousId != null,
                hasNext = episode?.nextId != null,
                scrubTarget = scrubTarget.targetMs,
                scrubBar = scrubBar,
                playButton = playButton,
                tracksButton = tracksButton,
                hasTracks = current?.let { tracksPanelShows(model, it, state) } == true,
                preview = { at -> model.screen.previews?.let { SpriteFrame.atOrNull(it.manifest, it.url, at) } },
                onToggle = ::togglePlay,
                onBack = { skipBy(-SKIP_BACK_MS) },
                onForward = { skipBy(SKIP_FORWARD_MS) },
                onScrub = ::scrub,
                onCommitScrub = { scrubTarget.commit() },
                onPrevious = model::playPrevious,
                onNext = video::playNext,
                onMenu = ::openMenu,
                anchors = anchors,
                covered = (menu == PlayerMenu.Info || menu == PlayerMenu.SubtitleSearch) && current != null,
            )
        }

        progress?.let { conflict ->
            Column(
                Modifier.align(Alignment.TopEnd).padding(end = SafeEdge, top = SafeTop)
                    .background(Kivo.colors.playerPanel, RoundedCornerShape(12.dp)).padding(Kivo.space(4)),
                verticalArrangement = Arrangement.spacedBy(Kivo.space(3)),
            ) {
                Text(
                    if (conflict.finished) stringResource(R.string.progress_finished)
                    else stringResource(R.string.progress_continue, Display.clock(conflict.positionMs)),
                    style = TvType.heading,
                    color = Kivo.colors.onPlayer,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(Kivo.space(3))) {
                    KivoButton(
                        stringResource(if (conflict.finished) R.string.progress_keep_finished else R.string.progress_jump),
                        { video.resolveProgress(true) }, Modifier.focusRequester(progressButton), primary = true,
                    )
                    KivoButton(stringResource(R.string.progress_keep), { video.resolveProgress(false) })
                }
            }
        }

        // Above the scrub bar, in from the screen's cropped edges as the controls are.
        Column(Modifier.align(Alignment.BottomEnd).padding(end = SafeEdge, bottom = SafeTop + 107.dp), horizontalAlignment = Alignment.End) {
            if (showUpNext) {
                UpNext(model, ui.upNext, playNow)
                Spacer(Modifier.height(Kivo.space(3)))
            }
            if (marker != null) SkipButton(marker, skipButton, video::skipMarker)
        }

        if (failed) {
            val other = work?.versions?.firstOrNull { it.available && it.id != (current?.versionId ?: args.choice.versionId) }
            PlayerError(
                state = state,
                admin = user?.admin == true,
                onRetry = { model.video.retry() },
                onPlayOther = other?.let { { model.playVersion(it.id) } },
                onBack = { navigator.pop() },
            )
        }
    }

    // While a choice starts a new play, the state keeps the play it replaces, so the open panel and its focus stay put.
    if (current != null && !failed) {
        // The menus' windows hand their keys to the player's dispatcher, and stand opaque over the video.
        CompositionLocalProvider(LocalKeyDispatcher provides keys, LocalPanelSurface provides Kivo.colors.playerPanel.copy(alpha = 1f)) {
            Menus(model, current, state, menus, anchors, onOpen = ::openMenu, onBack = { menus = menus.dropLast(1) }, onClose = { menus = emptyList() })
        }
    }
}

/** The video and its subtitles: Media3's view, Kivo's text style for plain subtitles, libass over it for styled ones. */
@OptIn(UnstableApi::class)
@Composable
private fun Video(player: LoadedPlayer?, size: SubtitleSize?, background: SubtitleBackground?) {
    val box = Kivo.colors.subtitleBox.toArgb()
    AndroidView(
        modifier = Modifier.fillMaxSize(),
        factory = { context ->
            PlayerView(context).apply {
                useController = false
                isFocusable = false
                descendantFocusability = ViewGroup.FOCUS_BLOCK_DESCENDANTS
                setShutterBackgroundColor(AndroidColor.BLACK)
            }
        },
        update = { view ->
            view.bindKivoPlayer(player)
            view.subtitleView?.applyKivoSubtitleStyle(
                size = size ?: SubtitleSize.Medium,
                background = background ?: SubtitleBackground.Shadow,
                boxColor = box,
                bottomPaddingFraction = 0.1f,
            )
        },
    )
}

/** What a remote's focus last went by: whether the controls showed, the media was live, and the button over the picture. */
private data class RemoteFocus(val visible: Boolean, val live: Boolean, val overlay: FocusRequester?, val stillWatching: Boolean)

/** The [RemoteFocus] the last move went by, kept across moves without drawing anything when it changes. */
private class LastShown {
    var focus = RemoteFocus(visible = false, live = false, overlay = null, stillWatching = false)
}

/** A turning ring over the video while it loads, buffers or seeks. */
@Composable
private fun Spinner(modifier: Modifier = Modifier) {
    val turn = rememberInfiniteTransition(label = "spinner")
        .animateFloat(0f, 360f, infiniteRepeatable(tween(1_000, easing = LinearEasing)), label = "turn")
    val color = Kivo.colors.onPlayer
    Canvas(
        modifier
            .size(48.dp)
            .graphicsLayer { rotationZ = turn.value },
    ) {
        drawArc(color, startAngle = 0f, sweepAngle = 270f, useCenter = false, style = Stroke(4.dp.toPx(), cap = StrokeCap.Round))
    }
}

/**
 * Playback stopped: what failed in a line, the server's reason in words,
 * then Try again, Play another version and Back; under them an admin also
 * sees the problem's code and reason.
 */
@Composable
private fun PlayerError(state: PlayerState, admin: Boolean, onRetry: () -> Unit, onPlayOther: (() -> Unit)?, onBack: () -> Unit) {
    val failure = state.failure ?: return
    val colors = Kivo.colors
    val problem = failure as? PlayerFailure.Problem
    val limit = problem?.knownCode == ProblemCode.StreamLimit
    val title = when {
        failure is PlayerFailure.Ended -> stringResource(R.string.playback_stopped)
        limit -> stringResource(R.string.stream_limit_title)
        else -> stringResource(R.string.couldnt_play)
    }
    val sentence = Display.failure(failure)
    val retry = remember { FocusRequester() }
    Box(Modifier.fillMaxSize().background(colors.playerScrim), contentAlignment = Alignment.Center) {
        Column(Modifier.widthIn(max = 640.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(Kivo.space(3))) {
            Text(title, style = TvType.heading, color = colors.onPlayer, textAlign = TextAlign.Center)
            Text(sentence, style = TvType.body, color = colors.onPlayerMuted, textAlign = TextAlign.Center)
            if (limit) {
                problem.plays?.forEach { other ->
                    Text(listOfNotNull(other.title, other.clientName).joinToString(" · "), style = TvType.small, color = colors.onPlayer)
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(Kivo.space(3))) {
                KivoButton(stringResource(R.string.try_again), onRetry, Modifier.focusRequester(retry).testTag("tryAgain"), primary = true)
                if (onPlayOther != null) KivoButton(stringResource(R.string.play_another_version), onPlayOther)
                KivoButton(stringResource(R.string.back), onBack)
            }
            problem?.takeIf { admin }?.let { Text(it.reason?.let { r -> "${it.code} ($r)" } ?: it.code, style = TvType.small, color = colors.onPlayerMuted) }
        }
    }
    LaunchedEffect(Unit) { focusWhenPlaced(retry) }
}
