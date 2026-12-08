package com.mmcdole.kivo.android.detail

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.key
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.CardRow
import com.mmcdole.kivo.android.ui.bringsTopIntoView
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.ChoicePanel
import com.mmcdole.kivo.android.ui.Chip
import com.mmcdole.kivo.android.ui.InlineFailed
import com.mmcdole.kivo.android.ui.FocusMemory
import com.mmcdole.kivo.android.ui.IconButton
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.SkeletonBlock
import com.mmcdole.kivo.android.ui.SkeletonLine
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.SafeTop
import com.mmcdole.kivo.android.ui.Screen
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.focusKey
import com.mmcdole.kivo.android.ui.EpisodeCardRow
import com.mmcdole.kivo.android.ui.EpisodeCardRowSkeleton
import com.mmcdole.kivo.android.ui.FocusBleed
import com.mmcdole.kivo.android.ui.rowEntry
import com.mmcdole.kivo.android.ui.rowPlace
import com.mmcdole.kivo.android.ui.raisedOnFocus
import com.mmcdole.kivo.android.ui.formatRating
import com.mmcdole.kivo.android.ui.rememberFocusMemory
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.size
import watch.kivo.player.core.display.timeLeft

/** What a series' list leaves below its last row, so its episodes can come up to the screen's top. */
private val SeriesRoomBelow = 300.dp

/** A season's row: its pills, and its cards under its heading. */
private val PillHeight = 31.5.dp
internal val CardsUnderHeading = 10.5.dp

/** "Season 3", or "Specials" for season 0. */
@Composable
private fun seasonName(number: Int?) = if (number == 0) stringResource(R.string.specials) else stringResource(R.string.season_n, number ?: 1)

/** A season's pill: "S3", or "Specials" for season 0. */
@Composable
private fun seasonLabel(number: Int?) = if (number == 0) stringResource(R.string.specials) else stringResource(R.string.season_short, number ?: 1)

/**
 * A series: Next Up as the primary action, the season strip
 * (none for a single season), and the open season's episodes as a row of
 * cards that opens on Next Up, on the season the page opens on. Until the
 * seasons are in, placeholders hold their place.
 */
@Composable
internal fun SeriesDetail(model: DetailViewModel, page: Page, navigator: Navigator) {
    val memory = rememberFocusMemory()
    val hero = rememberHeroLevels(memory)
    val head = page.head
    val work = page.work
    val state = page.state
    val seasonsState = state.seasons
    val seasons = seasonsState?.getOrNull()
    val nextUp = work?.series?.nextUp
    val open = state.season
    val episodesState = state.episodes
    // The season on screen keeps its row until the chosen one's episodes are ready.
    val shown = episodesState?.getOrNull()?.let { episodes -> seasons?.firstOrNull { it.id == state.episodesOf }?.let { it to episodes } }
    var confirming by remember { mutableStateOf(false) }
    var confirmingSeason by remember { mutableStateOf<WorkSummary?>(null) }

    val series = work?.series ?: head.series
    val years = series?.lastAirYear?.takeIf { it != head.year }
    val seasonCount = series?.seasonCount ?: seasons?.size
    val meta = listOfNotNull(
        head.year?.let { if (years != null) stringResource(R.string.years_range, it, years) else it.toString() },
        seasonCount?.let { pluralStringResource(R.plurals.seasons, it, it) },
        head.communityRating?.let { "★ ${formatRating(it)}" },
        head.contentRating,
    ).joinToString(" · ")
    val played = state.played
    val onMyList = state.onMyList
    val server = LocalSession.current.session.baseUrl

    val pills = remember { FocusRequester() }
    val cards = remember { FocusRequester() }
    val strip = seasons != null && seasons.size > 1
    val current = shown
    // Focus can be sent to the cards only while they're there, as a failure may stand in their place.
    val cardsShown = current != null && episodesState?.problemOrNull() == null
    val toCards = { if (cardsShown) cards else FocusRequester.Default }
    hero.below = if (strip) pills else cards.takeIf { cardsShown }

    DetailFrame(head.images.backdrop) {
        DetailList(top = HeroTop, bottom = SeriesRoomBelow) {
            item {
                Column(Modifier.bringsTopIntoView()) {
                    HeroTitle(head.title)
                    Spacer(Modifier.height(HeroGap))
                    HeroLine(meta)
                    Spacer(Modifier.height(HeroGap))
                    Row(Modifier.heroButtons(hero), horizontalArrangement = Arrangement.spacedBy(HeroGapTight), verticalAlignment = Alignment.CenterVertically) {
                        // Until the series is read, the button holds Next Up's place, and focus, as Play.
                        if (nextUp != null || work == null) {
                            val e = nextUp?.episode
                            val position = nextUp?.userState?.positionMs
                            PlayButton(
                                when {
                                    nextUp == null -> stringResource(R.string.play)
                                    position != null -> stringResource(R.string.resume_at, Display.clock(position.toLong()))
                                    else -> stringResource(R.string.play_episode, e?.seasonNumber ?: 0, e?.number ?: 0)
                                },
                                hero,
                            ) { nextUp?.let { navigator.push(Screen.Player(it.id)) } }
                            nextUp?.takeIf { it.userState?.positionMs != null }?.let { RestartButton(hero) { navigator.push(Screen.Player(it.id, fromStart = true)) } }
                        }
                        HeroIconButton(if (onMyList) KivoIcon.ListCheck else KivoIcon.ListPlus, stringResource(if (onMyList) R.string.remove_from_my_list else R.string.add_to_my_list), hero, "myList", onMyList) { model.setOnMyList(head.id, !onMyList) }
                        HeroIconButton(KivoIcon.Check, stringResource(if (played) R.string.mark_unplayed else R.string.mark_played), hero, "played", played) {
                            if (played) model.setPlayed(head.id, false) else confirming = true
                        }
                        MoreButton(head, hero, navigator)
                    }
                    Spacer(Modifier.height(HeroGapTight))
                    // What the button plays: "S3 · E4 · Reload · 30 min left".
                    val left = nextUp?.userState?.positionMs?.let { p -> nextUp.durationMs?.let { d -> Display.timeLeft((d - p).toLong()) } }
                    HeroLine(if (nextUp == null) "" else listOfNotNull(nextUp.episode?.let(Display::episodeCode), nextUp.title, left).joinToString(" · "))
                    Spacer(Modifier.height(HeroGap))
                    OverviewSlot(hero, page, head.title, work?.overview)
                    // Room for its focus outline, and enough that it's wholly off the screen with the episodes at the top.
                    Spacer(Modifier.height(24.dp))
                }
            }
            val seasonsProblem = seasonsState?.problemOrNull()
            val episodesProblem = episodesState?.problemOrNull()
            if (seasonsProblem != null) {
                item { InlineFailed(seasonsProblem, server, page.retry) }
            } else if (seasons?.isEmpty() != true) {
                item(key = "episodes") {
                    // Its strip, heading and cards come to the screen's top together, the hero wholly away rather than half.
                    val above = with(LocalDensity.current) { (SafeTop - HeroTop).toPx() }
                    Column(Modifier.bringsTopIntoView(above).raisedOnFocus()) {
                        when {
                            strip -> {
                                SeasonStrip(seasons.orEmpty(), open, memory, pills, toCards, model.page::chooseSeason)
                                Spacer(Modifier.height(CardsUnderHeading))
                            }
                            // As many seasons as the series is known to have; a single season has no strip.
                            seasons == null && (series?.seasonCount ?: 0) > 1 -> {
                                Row(horizontalArrangement = Arrangement.spacedBy(HeroGapTight)) {
                                    repeat(minOf(series?.seasonCount ?: 0, PLACEHOLDERS)) { SkeletonBlock(Modifier.width(60.dp).height(PillHeight), radius = KivoTokens.Radius.full) }
                                }
                                Spacer(Modifier.height(CardsUnderHeading))
                            }
                        }
                        val heading = current?.first ?: open
                        SeasonHeading(heading, strip, memory, pills, toCards) { season ->
                            when {
                                season.userState?.played == true -> model.setPlayed(season.id, false)
                                (season.season?.unplayedCount ?: 0) > 1 -> confirmingSeason = season
                                else -> model.setPlayed(season.id, true)
                            }
                        }
                        when {
                            episodesProblem != null -> InlineFailed(episodesProblem, server, page.retry, Modifier.padding(top = CardsUnderHeading))
                            current != null -> key(current.first.id) {
                                EpisodeCardRow(
                                    current.second,
                                    entry = nextUp?.id,
                                    currentId = null,
                                    memory = memory,
                                    group = cards,
                                    navigator = navigator,
                                    modifier = Modifier.rowPlace(top = FocusBleed - CardsUnderHeading),
                                    up = { if (strip) memory.requester(SeasonPlayedKey) else FocusRequester.Default },
                                )
                            }
                            else -> EpisodeCardRowSkeleton(Modifier.padding(top = CardsUnderHeading))
                        }
                    }
                }
            }
            if (work != null) extraRows(work, memory, navigator)
        }
    }
    if (confirming) {
        val count = series?.unplayedCount ?: 0
        ChoicePanel(
            title = pluralStringResource(R.plurals.mark_episodes_played, count, count),
            choices = listOf(Choice("no", stringResource(R.string.cancel)), Choice("yes", stringResource(R.string.mark_played))),
            selected = "no",
            onSelect = {
                confirming = false
                if (it == "yes") model.setPlayed(head.id, true)
            },
            onDismiss = { confirming = false },
        )
    }
    confirmingSeason?.let { season ->
        val count = season.season?.unplayedCount ?: 0
        ChoicePanel(
            title = pluralStringResource(R.plurals.mark_episodes_played, count, count),
            choices = listOf(Choice("no", stringResource(R.string.cancel)), Choice("yes", stringResource(R.string.mark_played))),
            selected = "no",
            onSelect = {
                confirmingSeason = null
                if (it == "yes") model.setPlayed(season.id, true)
            },
            onDismiss = { confirmingSeason = null },
        )
    }
    LaunchedEffect(Unit) { memory.restore(if (nextUp != null || work == null) "play" else "myList") }
    if (work != null && nextUp == null) LaunchedEffect(Unit) { memory.replaced("play", "myList") }
}

/** The focus key of the open season's watched check. */
private const val SeasonPlayedKey = "season-played"

/**
 * The seasons as pills, the open one outlined in the accent. Focus comes in
 * on the open one, and Down from any goes to [below], past the watched check.
 */
@Composable
private fun SeasonStrip(seasons: List<WorkSummary>, open: WorkSummary?, memory: FocusMemory, group: FocusRequester, below: () -> FocusRequester, onOpen: (String) -> Unit) {
    val state = rememberLazyListState()
    Box(
        Modifier
            .rowPlace(top = FocusBleed, bottom = FocusBleed)
            .focusRequester(group)
            .focusProperties {
                onEnter = {
                    val shown = state.layoutInfo.visibleItemsInfo.mapNotNull { it.key as? String }
                    rowEntry(shown, null, open?.id)?.let { memory.requester("season/$it").requestFocus() }
                }
            }
            .focusGroup(),
    ) {
        CardRow(spacing = HeroGapTight, state = state) {
            items(seasons, key = { it.id }) { s ->
                SeasonChip(s, s.id == open?.id, Modifier.focusProperties { down = below() }.focusKey(memory, "season/${s.id}")) { onOpen(s.id) }
            }
        }
    }
}

/**
 * The open season's name, with its watched check when there's a strip above
 * it, which Up from the cards lands on, and how many episodes it has at the
 * right.
 */
@Composable
private fun SeasonHeading(season: WorkSummary?, strip: Boolean, memory: FocusMemory, pills: FocusRequester, below: () -> FocusRequester, onPlayed: (WorkSummary) -> Unit) {
    val colors = Kivo.colors
    Row(Modifier.width(WideWidth).height(ButtonHeight), verticalAlignment = Alignment.CenterVertically) {
        when {
            !strip && season != null -> Text(stringResource(R.string.episodes), style = TvType.large, color = colors.text)
            season != null -> Text(seasonName(season.season?.number), style = TvType.large, color = colors.text)
            else -> SkeletonLine(160.dp, TvType.large)
        }
        if (strip && season != null) {
            val played = season.userState?.played == true
            Spacer(Modifier.width(HeroGapTight))
            IconButton(
                KivoIcon.Check,
                stringResource(if (played) R.string.mark_unplayed else R.string.mark_played),
                { onPlayed(season) },
                Modifier
                    .focusProperties {
                        up = pills
                        down = below()
                    }
                    .focusKey(memory, SeasonPlayedKey),
                on = played,
                size = ButtonHeight,
                corners = KivoTokens.Radius.md,
                container = Color.Transparent,
            )
        }
        Spacer(Modifier.weight(1f))
        season?.season?.episodeCount?.let {
            Text(pluralStringResource(R.plurals.episodes, it, it), style = TvType.small, color = colors.textMuted)
        }
    }
}

@Composable
private fun SeasonChip(season: WorkSummary, current: Boolean, modifier: Modifier, onClick: () -> Unit) {
    Chip(seasonLabel(season.season?.number), current, onClick, modifier, height = PillHeight) {
        val colors = Kivo.colors
        val unplayed = season.season?.unplayedCount ?: 0
        if (season.userState?.played == true) {
            KivoIconView(KivoIcon.Check, Modifier.padding(start = Kivo.space(2)), size = 16.dp, tint = colors.accent)
        } else if (unplayed > 0) {
            Text("$unplayed", style = TvType.small, color = colors.textMuted, modifier = Modifier.padding(start = Kivo.space(2)))
        }
    }
}
