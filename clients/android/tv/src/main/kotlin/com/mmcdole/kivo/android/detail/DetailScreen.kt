package com.mmcdole.kivo.android.detail

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.view.KeyEvent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.nativeKeyCode
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.tv.material3.ClickableSurfaceDefaults
import androidx.tv.material3.Surface
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.main.RailWidth
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.Backdrop
import com.mmcdole.kivo.android.ui.CardRow
import com.mmcdole.kivo.android.ui.CardShape
import com.mmcdole.kivo.android.ui.RowsHoldPlace
import com.mmcdole.kivo.android.ui.bringsTopIntoView
import com.mmcdole.kivo.android.ui.labelledTitle
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.ChoicePanel
import com.mmcdole.kivo.android.ui.CollectionCard
import com.mmcdole.kivo.android.ui.Failed
import com.mmcdole.kivo.android.ui.InlineFailed
import com.mmcdole.kivo.android.ui.FocusMemory
import com.mmcdole.kivo.android.ui.ControlLabel
import com.mmcdole.kivo.android.ui.KivoButton
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.LandscapeWidth
import com.mmcdole.kivo.android.ui.SkeletonGate
import com.mmcdole.kivo.android.ui.SkeletonHero
import com.mmcdole.kivo.android.ui.SkeletonLine
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.PersonCard
import com.mmcdole.kivo.android.ui.roleLabel
import com.mmcdole.kivo.android.ui.PosterWidth
import com.mmcdole.kivo.android.ui.IconButton
import com.mmcdole.kivo.android.ui.RowTitle
import com.mmcdole.kivo.android.ui.SafeEdge
import com.mmcdole.kivo.android.ui.SafeTop
import com.mmcdole.kivo.android.ui.Screen
import com.mmcdole.kivo.android.ui.TrailerCard
import com.mmcdole.kivo.android.ui.WorkCard
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.Overview
import com.mmcdole.kivo.android.ui.focusKey
import com.mmcdole.kivo.android.ui.EpisodeCardRow
import com.mmcdole.kivo.android.ui.EpisodeCardRowSkeleton
import com.mmcdole.kivo.android.ui.FocusBleed
import com.mmcdole.kivo.android.ui.Lit
import com.mmcdole.kivo.android.ui.LocalCardLight
import com.mmcdole.kivo.android.ui.rememberCardLight
import com.mmcdole.kivo.android.ui.rememberOneMovePerFrame
import com.mmcdole.kivo.android.ui.rowPlace
import com.mmcdole.kivo.android.ui.raisedOnFocus
import com.mmcdole.kivo.android.ui.rememberFocusMemory
import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.api.models.ImageRef
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.catalog.localTrailers
import watch.kivo.player.core.catalog.otherExtras
import watch.kivo.player.core.catalog.resumeAt
import watch.kivo.player.core.catalog.selectedVersion
import watch.kivo.player.core.catalog.youTubeTrailers
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.display.compactEpisodeCode
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.rating
import watch.kivo.player.core.display.runtime
import watch.kivo.player.core.display.timeLeft
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.session.WorkPageState

/**
 * A work's page: a movie or video, a series (a season opens its series on
 * it) or an episode. What's known of the work shows at once,
 * its artwork, title and details line, and the rest fills in as it's read.
 */
@Composable
fun DetailScreen(session: ServerSession, id: String, navigator: Navigator, episode: EpisodeInfo? = null) {
    val model = viewModel(key = id) { DetailViewModel(session, id, episode) }
    val state by model.page.state.collectAsStateWithLifecycle()
    Shown(state, model, session) { page ->
        when (page.head.kind) {
            WorkKind.Series -> SeriesDetail(model, page, navigator)
            WorkKind.Episode -> EpisodeDetail(model, page, navigator)
            else -> MovieDetail(model, page, navigator)
        }
    }
}

/**
 * A page as far as it's known: [head], what shows at once, and the page's
 * [state], with the work once it's read, or the [problem] reading it,
 * which [retry] reads again.
 */
internal class Page(val head: WorkSummary, val state: WorkPageState, val retry: () -> Unit) {
    val work: WorkDetail? get() = state.work
    val problem: RequestProblem? get() = state.problem.takeIf { state.work == null }
}

/**
 * A page at once from what's known of the work, else its skeleton after a
 * moment; a failure fills the screen only when nothing's known.
 */
@Composable
private fun Shown(state: WorkPageState, model: DetailViewModel, session: ServerSession, content: @Composable (Page) -> Unit) {
    val head = state.head
    val problem = state.problem
    if (head == null && problem != null) {
        Failed(problem, session.session.baseUrl, model.page::retry, session.graph::changeServer)
        return
    }
    SkeletonGate(head, { SkeletonHero(Modifier.padding(start = 24.dp, top = 120.dp)) }) {
        content(Page(it, state, model.page::retry))
    }
}

/** Under the hero while the page is read: its overview's lines to come, or why it couldn't be read. */
@Composable
private fun Pending(page: Page) {
    val problem = page.problem
    when {
        page.work != null -> Unit
        problem != null -> InlineFailed(problem, LocalSession.current.session.baseUrl, page.retry)
        else -> Column {
            SkeletonLine(560.dp, TvType.body)
            SkeletonLine(520.dp, TvType.body)
            SkeletonLine(300.dp, TvType.body)
        }
    }
}

/** The D-pad keys that move focus. */
private val MoveKeys = setOf(KeyEvent.KEYCODE_DPAD_UP, KeyEvent.KEYCODE_DPAD_DOWN, KeyEvent.KEYCODE_DPAD_LEFT, KeyEvent.KEYCODE_DPAD_RIGHT)

/** How long focus stays before a card's light comes back on. */

/**
 * The page's frame: the backdrop across the whole screen, under the rail,
 * darkened at the left so text reads on any artwork and fading into the
 * background. A held key moves focus at most once a frame, and a focused
 * card's light goes out as focus moves on before resting, as on Home.
 */
@Composable
internal fun DetailFrame(backdrop: ImageRef?, wideTitle: Boolean = false, content: @Composable () -> Unit) {
    val colors = Kivo.colors
    val moves = remember { mutableIntStateOf(0) }
    val dropMove = rememberOneMovePerFrame()
    val light = rememberCardLight { moves.intValue }
    Box(
        Modifier
            .fillMaxSize()
            .onPreviewKeyEvent { event ->
                if (event.type != KeyEventType.KeyDown || event.key.nativeKeyCode !in MoveKeys) return@onPreviewKeyEvent false
                moves.intValue++
                dropMove()
            },
    ) {
        if (backdrop != null) {
            val layers = remember(colors, wideTitle) {
                listOf(
                    // Dark under the text on the left, clear on the right where the artwork shows.
                    Brush.horizontalGradient(
                        0f to colors.bg.copy(alpha = 0.92f),
                        0.3f to colors.bg.copy(alpha = 0.82f),
                        0.55f to colors.bg.copy(alpha = 0.56f),
                        0.8f to colors.bg.copy(alpha = 0.1f),
                        1f to colors.bg.copy(alpha = 0f),
                    ),
                    // Solid by the foot of the screen, where a season's captions are.
                    Brush.verticalGradient(
                        0f to colors.bg.copy(alpha = if (wideTitle) 0.82f else 0f),
                        0.35f to colors.bg.copy(alpha = 0f),
                        0.9f to colors.bg,
                    ),
                )
            }
            Backdrop(backdrop, BackdropWidth, layers, Modifier.underRail())
        }
        CompositionLocalProvider(LocalCardLight provides light, content = content)
    }
}

/** A backdrop's width: the whole TV canvas, so it's decoded for the pixels it covers. */
private val BackdropWidth = 960.dp

/**
 * Lays this out from the screen's left edge rather than from where the screen
 * starts, beside the rail, which is drawn over it. Nothing above a page clips,
 * and this only places it, so it costs no layer.
 */
private fun Modifier.underRail(): Modifier = layout { measurable, constraints ->
    val rail = RailWidth.roundToPx()
    val width = constraints.maxWidth + rail
    val placeable = measurable.measure(constraints.copy(minWidth = width, maxWidth = width))
    layout(constraints.maxWidth, placeable.height) { placeable.place(-rail, 0) }
}

/**
 * A detail page's list, its title [top] from the top of the screen. What
 * takes focus comes to rest [pivot] from there as the rows move under it, far
 * enough down to show a row's title above its cards; focus in the hero keeps
 * the whole hero in view.
 */
@Composable
internal fun DetailList(top: Dp, pivot: Dp = top, bottom: Dp = SafeEdge, content: LazyListScope.() -> Unit) {
    RowsHoldPlace(pivot) {
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 24.dp, top = top, bottom = bottom), content = content)
    }
}

// A hero's measures, from the Samsung TV app's at a dp to two of its pixels.

/** Where a movie's or series' title starts. */
internal val HeroTop = 72.dp

/** The gap between a movie's or series' hero's parts, and half of it, which an episode's are, and under the buttons. */
internal val HeroGap = 14.dp
internal val HeroGapTight = 7.dp

/** A hero's buttons. */
private val ButtonHeight = 42.dp
private val ButtonPadding = PaddingValues(horizontal = 21.dp)

/** The narrowest Play's icon and label are laid out, in the middle, inside [ButtonPadding]. */
private val PlayMinWidth = 84.dp

/** A line of a hero's details. */
private val MetaHeight = 16.dp

/** A line of a description. */
private val OverviewLine = 20.dp

/**
 * How wide a movie's or series' title and description go, and an episode's,
 * which has the screen's width up to its right margin, where a season's fourth
 * card ends.
 */
private val HeroWidth = 518.dp
internal val WideWidth = 808.dp

/** How wide an episode's description goes. */
private val EpisodeOverviewWidth = 616.dp

/** A row's title's gap to its room for focus, and the gaps above a row. */
private val RowTitleGap = 7.5.dp
private val RowGap = 19.dp

/** A hero's title, in display type. */
@Composable
internal fun HeroTitle(text: String) {
    Text(text, style = TvType.display, color = Kivo.colors.text, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.widthIn(max = HeroWidth))
}

/** A line of a hero's details, which holds its place when it's empty. */
@Composable
internal fun HeroLine(text: String) {
    Text(text, style = TvType.small, color = Kivo.colors.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.height(MetaHeight))
}

/**
 * A hero's description, over its buttons, holding its [lines] whatever its length; while the
 * page is read, its lines to come or why it couldn't be read.
 */
@Composable
internal fun OverviewSlot(
    hero: HeroLevels,
    page: Page,
    title: String,
    text: String?,
    lines: Int = 3,
    width: Dp = HeroWidth,
) {
    Box(Modifier.heightIn(min = OverviewLine * lines)) {
        if (!text.isNullOrBlank()) {
            Overview(
                title,
                text,
                Modifier.focusProperties { down = hero.buttons }.focusKey(hero.memory, "overview"),
                lines = lines,
                width = width,
            )
        } else {
            Pending(page)
        }
    }
}

/** The picture of the version that plays, "4K HDR". */
private fun quality(work: WorkDetail?, choices: PlayChoice): String? =
    Display.qualityBadges(work?.selectedVersion(choices.versionId)).joinToString(" ").ifEmpty { null }

/** The details line: year, runtime, community rating, content rating and, once read, genres and quality. */
private fun metaLine(head: WorkSummary, work: WorkDetail?, choices: PlayChoice): String = listOfNotNull(
    head.year?.toString(),
    head.durationMs?.let { Display.runtime(it.toLong()) },
    head.communityRating?.let { "★ ${Display.rating(it)}" },
    head.contentRating,
    work?.genres?.take(2)?.joinToString(", ")?.ifEmpty { null },
    quality(work, choices),
).joinToString(" · ")

@Composable
private fun MovieDetail(model: DetailViewModel, page: Page, navigator: Navigator) {
    val memory = rememberFocusMemory()
    val hero = rememberHeroLevels(memory)
    val choices = page.state.choice
    val head = page.head
    val work = page.work
    DetailFrame(head.images.backdrop) {
        DetailList(top = HeroTop) {
            item {
                Column(Modifier.bringsTopIntoView()) {
                    HeroTitle(labelledTitle(head.title, head.movie))
                    Spacer(Modifier.height(HeroGap))
                    HeroLine(metaLine(head, work, choices))
                    Spacer(Modifier.height(HeroGap))
                    OverviewSlot(hero, page, head.title, work?.overview)
                    Spacer(Modifier.height(HeroGap))
                    PlayableActions(model, page, choices, hero, navigator)
                }
            }
            if (work != null) extraRows(work, memory, navigator, firstTop = 24.dp)
        }
    }
    val canPlay = playable(head, work, choices)
    LaunchedEffect(Unit) { memory.restore(if (canPlay) "play" else "myList") }
    if (!canPlay) LaunchedEffect(Unit) { memory.replaced("play", "myList") }
}

/** Whether the work, in the version selected, can play; before its versions are read, whether its card says it can. */
private fun playable(head: WorkSummary, work: WorkDetail?, choices: PlayChoice) = if (work == null) {
    head.available
} else {
    work.available && work.selectedVersion(choices.versionId)?.available == true
}

/** Play and a work's own actions on one line, over what plays, using the card until the page loads. */
@Composable
private fun PlayableActions(
    model: DetailViewModel,
    page: Page,
    choices: PlayChoice,
    hero: HeroLevels,
    navigator: Navigator,
) {
    val work = page.head
    val read = page.work
    val playable = playable(work, read, choices)
    val position = if (read != null) read.resumeAt(choices.versionId) else work.userState?.positionMs
    fun play(fromStart: Boolean) = navigator.push(
        Screen.Player(choices.copy(versionId = read?.selectedVersion(choices.versionId)?.id ?: choices.versionId), fromStart),
    )
    Column(Modifier.heroButtons(hero), verticalArrangement = Arrangement.spacedBy(HeroGapTight)) {
        WorkActionsRow(
            model, page, hero, navigator,
            more = if (playable && position != null) listOf(MoreAction(stringResource(R.string.restart)) { play(true) }) else emptyList(),
            primary = {
                if (playable) {
                    PlayButton(hero, null, work.durationMs, position) { play(false) }
                } else {
                    Row(Modifier.padding(end = Kivo.space(2)), verticalAlignment = Alignment.CenterVertically) {
                        KivoIconView(KivoIcon.Alert, tint = Kivo.colors.warning)
                        Text(stringResource(R.string.file_missing), style = TvType.bodyStrong, color = Kivo.colors.warning, modifier = Modifier.padding(start = Kivo.space(2)))
                    }
                }
            },
        ) { model.setPlayed(work.id, !page.state.played) }
        if (playable || read?.versions.orEmpty().size > 1) PlaybackChoices(read, choices, model.page, hero)
    }
}

/** An action a page puts first in its hero's More. */
internal class MoreAction(val label: String, val run: () -> Unit)

/** A hero's actions on one line: the page's [primary], Play, then Watchlist, Watched and More, which starts with [more]. */
@Composable
internal fun WorkActionsRow(
    model: DetailViewModel,
    page: Page,
    hero: HeroLevels,
    navigator: Navigator,
    more: List<MoreAction>,
    primary: @Composable () -> Unit,
    togglePlayed: () -> Unit,
) {
    val work = page.head
    val onMyList = page.state.onMyList
    val played = page.state.played
    Row(horizontalArrangement = Arrangement.spacedBy(HeroGap), verticalAlignment = Alignment.CenterVertically) {
        primary()
        HeroAction(
            if (onMyList) KivoIcon.Bookmark else KivoIcon.Plus,
            stringResource(if (onMyList) R.string.remove_from_my_list else R.string.add_to_my_list),
            hero, "myList", onMyList,
        ) { model.setOnMyList(work.id, !onMyList) }
        HeroAction(
            if (played) KivoIcon.WatchedFilled else KivoIcon.Check,
            stringResource(if (played) R.string.mark_unplayed else R.string.mark_played),
            hero, "played", played,
            onClick = togglePlayed,
        )
        MoreButton(work, hero, navigator, more)
    }
}

/** Play, or Resume and how much of [durationMs] is left from [positionMs], naming the [episode] a series' plays: "Resume S1 E5". */
@Composable
internal fun PlayButton(hero: HeroLevels, episode: EpisodeInfo?, durationMs: Int?, positionMs: Int?, onPlay: () -> Unit) {
    val label = when {
        episode == null -> stringResource(if (positionMs != null) R.string.resume else R.string.play)
        else -> stringResource(if (positionMs != null) R.string.resume_episode else R.string.play_episode, Display.compactEpisodeCode(episode))
    }
    OfferButton(hero, "play")
    KivoButton(
        onClick = onPlay,
        primary = true,
        modifier = Modifier
            .heroButton(hero, "play")
            .height(ButtonHeight)
            .testTag("play"),
        contentPadding = ButtonPadding,
        radius = KivoTokens.Radius.full,
    ) {
        Row(Modifier.widthIn(min = PlayMinWidth), Arrangement.Center, Alignment.CenterVertically) {
            KivoIconView(KivoIcon.Play, size = 20.dp)
            Spacer(Modifier.width(Kivo.space(2)))
            Text(label, style = ControlLabel, maxLines = 1)
            if (positionMs != null && durationMs != null) {
                Text(Display.timeLeft((durationMs - positionMs).toLong()), style = TvType.smallStrong, maxLines = 1, modifier = Modifier.padding(start = Kivo.space(2)))
            }
        }
    }
}

/** One of a hero's actions, the round button [key] of its row, read out as [label]. */
@Composable
private fun HeroAction(icon: KivoIcon, label: String, hero: HeroLevels, key: String, on: Boolean = false, onClick: () -> Unit) {
    OfferButton(hero, key)
    IconButton(icon, label, onClick, Modifier.heroButton(hero, key), on = on, size = ButtonHeight)
}

/** The hero's More: the page's own [actions], Go to series for an episode, and Go to library. */
@Composable
private fun MoreButton(work: WorkSummary, hero: HeroLevels, navigator: Navigator, actions: List<MoreAction>) {
    var open by remember { mutableStateOf(false) }
    val goToSeries = stringResource(R.string.go_to_series)
    val goToLibrary = stringResource(R.string.go_to_library)
    val all = buildList {
        addAll(actions)
        work.episode?.let { add(MoreAction(goToSeries) { navigator.push(Screen.Work(it.seriesId, it)) }) }
        work.libraryId?.let { add(MoreAction(goToLibrary) { navigator.open(Screen.Library(it)) }) }
    }
    if (all.isEmpty()) return
    HeroAction(KivoIcon.More, stringResource(R.string.more_actions), hero, "more") { open = true }
    if (open) {
        ChoicePanel(
            title = work.title,
            choices = all.mapIndexed { index, action -> Choice("$index", action.label) },
            selected = null,
            onSelect = {
                open = false
                all[it.toInt()].run()
            },
            onDismiss = { open = false },
        )
    }
}

/**
 * Cast and crew, trailers, extras, collections and more like this under the hero, the first [firstTop] under it; rows with nothing
 * in them are left out. The Trailers row holds the trailer files in the work's folder, then a movie's or series' trailers on YouTube.
 */
internal fun LazyListScope.extraRows(work: WorkDetail, memory: FocusMemory, navigator: Navigator, firstTop: Dp = RowGap) {
    var top = firstTop
    fun nextTop() = top.also { top = RowGap }
    val cast = work.credits.distinctBy { it.personId }
    if (cast.isNotEmpty()) {
        extraRow(R.string.cast, nextTop()) {
            items(cast, key = { it.personId }) { credit ->
                PersonCard(credit.name, credit.photo, credit.character ?: roleLabel(credit.role), { navigator.push(Screen.Person(credit.personId)) }, Modifier.focusKey(memory, "cast/${credit.personId}"))
            }
        }
    }
    val local = work.localTrailers()
    val online = work.youTubeTrailers()
    if (local.isNotEmpty() || online.isNotEmpty()) {
        extraRow(R.string.trailers, nextTop()) {
            items(local, key = { it.id }) { w ->
                WorkCard(
                    w,
                    CardShape.Landscape,
                    LandscapeWidth,
                    { navigator.push(Screen.Work(w.id)) },
                    Modifier.focusKey(memory, "row/${w.id}"),
                    mark = w.durationMs?.let { Display.clock(it.toLong()) },
                )
            }
            items(online, key = { it.id }) { trailer ->
                val context = LocalContext.current
                TrailerCard(trailer, LandscapeWidth, { context.openTrailer(trailer.url) }, Modifier.focusKey(memory, "row/${trailer.id}"))
            }
        }
    }
    val extras = work.otherExtras()
    if (extras.isNotEmpty()) {
        extraRow(R.string.extras, nextTop()) {
            items(extras, key = { it.id }) { w ->
                WorkCard(w, CardShape.Landscape, LandscapeWidth, { navigator.push(Screen.Work(w.id)) }, Modifier.focusKey(memory, "row/${w.id}"))
            }
        }
    }
    if (work.collections.isNotEmpty()) {
        extraRow(R.string.collections, nextTop()) {
            items(work.collections, key = { it.id }) { c ->
                CollectionCard(c, PosterWidth, { navigator.push(Screen.Collection(c.id)) }, Modifier.focusKey(memory, "row/${c.id}"))
            }
        }
    }
    val similar = work.similar.orEmpty()
    if (similar.isNotEmpty()) {
        extraRow(R.string.more_like_this, nextTop()) {
            items(similar, key = { it.id }) { w ->
                WorkCard(w, CardShape.Poster, PosterWidth, { navigator.push(Screen.Work(w.id)) }, Modifier.focusKey(memory, "row/${w.id}"))
            }
        }
    }
}

/** Opens a trailer in the YouTube app. On a TV with nothing to open it, it does nothing. */
private fun Context.openTrailer(url: String) {
    try {
        startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
    } catch (_: ActivityNotFoundException) {
        // No app here plays it.
    }
}

/** A titled row under a hero, raised with its focused card, so the card's glow lies over the row below. */
private fun LazyListScope.extraRow(title: Int, top: Dp, cards: LazyListScope.() -> Unit) {
    item(key = title) {
        Column(Modifier.raisedOnFocus().padding(top = top)) {
            RowTitle(stringResource(title), Modifier.padding(bottom = RowTitleGap))
            CardRow(Modifier.rowPlace(), content = cards)
        }
    }
}

/** Placeholders shown at most for a list being read: about as many as fit on the screen. */
internal const val PLACEHOLDERS = 6

/**
 * An episode: its still behind it, one screen that doesn't scroll to reach
 * its season. The series' name, leading back to the series; its title on one
 * line and "S3 · E4 · date · runtime"; up to three lines of description;
 * Play or Resume over its actions; and its season's
 * row of cards, opening on this episode, whose neighbours are a move away.
 */
@Composable
private fun EpisodeDetail(model: DetailViewModel, page: Page, navigator: Navigator) {
    val memory = rememberFocusMemory()
    val hero = rememberHeroLevels(memory)
    val choices = page.state.choice
    val head = page.head
    val work = page.work
    val e = head.episode
    val cards = remember { FocusRequester() }
    // All of it stays where it opened, wherever focus moves in it, its season's row too.
    val atRest = with(LocalDensity.current) { (SafeTop - HeroTop).toPx() }
    DetailFrame(head.images.still ?: head.images.backdrop, wideTitle = true) {
        DetailList(top = SafeTop, pivot = HeroTop) {
            item {
                Column(Modifier.bringsTopIntoView(atRest)) {
                    Box(Modifier.height(20.dp)) {
                        e?.let { SeriesLink(it, hero, navigator) }
                    }
                    Spacer(Modifier.height(HeroGapTight))
                    Text(head.title, style = TvType.title, color = Kivo.colors.text, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.widthIn(max = WideWidth))
                    Spacer(Modifier.height(HeroGapTight))
                    EpisodeLine(head, quality(work, choices))
                    Spacer(Modifier.height(HeroGapTight))
                    OverviewSlot(hero, page, head.title, work?.overview, lines = 3, width = EpisodeOverviewWidth)
                    Spacer(Modifier.height(HeroGap))
                    PlayableActions(model, page, choices, hero, navigator)
                    Spacer(Modifier.height(HeroGap))
                    if (e != null) page.state.episodes?.let { state ->
                        val episodes = state.items
                        val problem = state.problem
                        hero.below = cards.takeIf { episodes != null }
                        Text(
                            if (e.seasonNumber == 0) stringResource(R.string.specials) else stringResource(R.string.season_n, e.seasonNumber),
                            style = TvType.large,
                            color = Kivo.colors.text,
                        )
                        when {
                            episodes != null -> EpisodeCardRow(
                                episodes,
                                entry = head.id,
                                currentId = head.id,
                                memory = memory,
                                group = cards,
                                navigator = navigator,
                                modifier = Modifier.rowPlace(top = FocusBleed - CardsUnderHeading),
                            )
                            problem != null -> InlineFailed(problem, LocalSession.current.session.baseUrl, page.retry, Modifier.padding(top = CardsUnderHeading))
                            else -> EpisodeCardRowSkeleton(Modifier.padding(top = CardsUnderHeading))
                        }
                    }
                }
            }
            if (work != null) extraRows(work, memory, navigator)
        }
    }
    val canPlay = playable(head, work, choices)
    LaunchedEffect(Unit) { memory.restore(if (canPlay) "play" else "myList") }
    if (!canPlay) LaunchedEffect(Unit) { memory.replaced("play", "myList") }
}

/** The series' name over an episode's title: its own stop, leading back to the series, lit with focus. */
@Composable
private fun SeriesLink(episode: EpisodeInfo, hero: HeroLevels, navigator: Navigator) {
    val colors = Kivo.colors
    Surface(
        onClick = { navigator.push(Screen.Work(episode.seriesId, episode)) },
        modifier = Modifier
            .offset(x = -TextLinkPadding)
            .focusProperties { down = hero.buttons }
            .focusKey(hero.memory, "series"),
        shape = ClickableSurfaceDefaults.shape(RoundedCornerShape(KivoTokens.Radius.sm)),
        colors = ClickableSurfaceDefaults.colors(
            containerColor = Color.Transparent,
            contentColor = colors.text,
            focusedContainerColor = Lit.container,
            focusedContentColor = Lit.content,
        ),
        scale = ClickableSurfaceDefaults.scale(focusedScale = 1f),
    ) {
        Text(episode.seriesTitle, style = ControlLabel, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(horizontal = TextLinkPadding))
    }
}

/** How far a hero's line of text's focus reaches past the text, which lines up with the title. */
internal val TextLinkPadding = 6.dp

/** An episode's details, "S3 · E4 · Feb 4, 2017 · 44m · ★ 8.5 · TV-14". */
@Composable
private fun EpisodeLine(head: WorkSummary, quality: String?) {
    val e = head.episode
    HeroLine(
        listOfNotNull(
            e?.let(Display::episodeCode),
            e?.airDate?.let { java.time.LocalDate.parse(it.toString()).format(java.time.format.DateTimeFormatter.ofLocalizedDate(java.time.format.FormatStyle.MEDIUM)) },
            head.durationMs?.let { Display.runtime(it.toLong()) },
            head.communityRating?.let { "★ ${Display.rating(it)}" },
            head.contentRating,
            quality,
        ).joinToString(" · "),
    )
}
