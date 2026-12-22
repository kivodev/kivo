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
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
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
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.SkeletonBlock
import com.mmcdole.kivo.android.ui.SkeletonLine
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.SafeEdge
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
import com.mmcdole.kivo.android.ui.rememberFocusMemory
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.compactEpisodeCode
import watch.kivo.player.core.display.rating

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
    val heading = state.displayedSeason
    val episodes = state.episodes?.items
    var confirming by remember { mutableStateOf<Pair<String, Int>?>(null) }

    val series = work?.series ?: head.series
    val years = series?.lastAirYear?.takeIf { it != head.year }
    val seasonCount = series?.seasonCount ?: seasons?.size
    val meta = listOfNotNull(
        head.year?.let { if (years != null) stringResource(R.string.years_range, it, years) else it.toString() },
        seasonCount?.let { pluralStringResource(R.plurals.seasons, it, it) },
        head.communityRating?.let { "★ ${Display.rating(it)}" },
        head.contentRating,
    ).joinToString(" · ")
    val server = LocalSession.current.session.baseUrl

    val pills = remember { FocusRequester() }
    val cards = remember { FocusRequester() }
    val strip = seasons != null && seasons.size > 1
    // Focus can be sent to the cards only while they're there, as a failure may stand in their place.
    val cardsShown = heading != null && episodes != null
    val toCards = { if (cardsShown) cards else FocusRequester.Default }
    hero.below = if (strip) pills else cards.takeIf { cardsShown }

    val restart = stringResource(R.string.restart)
    val markSeason = heading?.takeIf { strip }?.let { season ->
        stringResource(if (season.userState?.played == true) R.string.mark_season_unplayed else R.string.mark_season_played, seasonName(season.season?.number))
    }
    val more = buildList {
        nextUp?.takeIf { it.userState?.positionMs != null }?.let { add(MoreAction(restart) { navigator.push(Screen.Player(it.id, fromStart = true)) }) }
        if (markSeason != null) {
            add(
                MoreAction(markSeason) {
                    val unplayed = heading.season?.unplayedCount ?: 0
                    when {
                        heading.userState?.played == true -> model.setPlayed(heading.id, false)
                        unplayed > 1 -> confirming = heading.id to unplayed
                        else -> model.setPlayed(heading.id, true)
                    }
                },
            )
        }
    }

    DetailFrame(head.images.backdrop) {
        DetailList(top = HeroTop, bottom = SeriesRoomBelow) {
            item {
                Column(Modifier.bringsTopIntoView()) {
                    HeroTitle(head.title)
                    Spacer(Modifier.height(HeroGap))
                    HeroLine(meta)
                    Spacer(Modifier.height(HeroGap))
                    OverviewSlot(hero, page, head.title, work?.overview)
                    Spacer(Modifier.height(HeroGap))
                    nextUp?.let { next ->
                        val code = next.episode?.let(Display::compactEpisodeCode)
                        Text(listOfNotNull(code, next.title).joinToString(" · "), style = TvType.smallStrong, color = Kivo.colors.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Spacer(Modifier.height(HeroGapTight))
                    }
                    Column(Modifier.heroButtons(hero), verticalArrangement = Arrangement.spacedBy(HeroGapTight)) {
                        // Keep Play focused while Next Up loads.
                        if (nextUp != null || work == null) {
                            PlayButton(hero, nextUp?.durationMs, nextUp?.userState?.positionMs) {
                                nextUp?.let { navigator.push(Screen.Player(it.id)) }
                            }
                        }
                        WorkActionsRow(model, page, hero, navigator, more = more) {
                            if (state.played) model.setPlayed(head.id, false) else confirming = head.id to (series?.unplayedCount ?: 0)
                        }
                    }
                    // Room for its focus outline, and enough that it's wholly off the screen with the episodes at the top.
                    Spacer(Modifier.height(24.dp))
                }
            }
            val seasonsProblem = seasonsState?.problemOrNull()
            val episodesProblem = state.episodes?.problem
            if (seasonsProblem != null) {
                item { InlineFailed(seasonsProblem, server, page.retry) }
            } else if (seasons?.isEmpty() != true) {
                item(key = "episodes") {
                    // Its line and cards come to the screen's top together, the hero wholly away rather than half.
                    val above = with(LocalDensity.current) { (SafeTop - HeroTop).toPx() }
                    Column(Modifier.bringsTopIntoView(above).raisedOnFocus()) {
                        SeasonLine(heading, series?.seasonCount) {
                            if (strip) SeasonStrip(seasons.orEmpty(), state.selectedSeason, memory, pills, toCards, model.page::chooseSeason)
                        }
                        when {
                            episodesProblem != null -> InlineFailed(episodesProblem, server, page.retry, Modifier.padding(top = CardsUnderHeading))
                            heading != null && episodes != null -> key(heading.id) {
                                EpisodeCardRow(
                                    episodes,
                                    entry = nextUp?.id,
                                    currentId = null,
                                    memory = memory,
                                    group = cards,
                                    navigator = navigator,
                                    modifier = Modifier.rowPlace(top = FocusBleed - CardsUnderHeading),
                                    up = { if (strip) pills else FocusRequester.Default },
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
    confirming?.let { (targetId, count) ->
        ChoicePanel(
            title = pluralStringResource(R.plurals.mark_episodes_played, count, count),
            choices = listOf(Choice("no", stringResource(R.string.cancel)), Choice("yes", stringResource(R.string.mark_played))),
            selected = "no",
            onSelect = {
                confirming = null
                if (it == "yes") model.setPlayed(targetId, true)
            },
            onDismiss = { confirming = null },
        )
    }
    LaunchedEffect(Unit) { memory.restore(if (nextUp != null || work == null) "play" else "myList") }
    if (work != null && nextUp == null) LaunchedEffect(Unit) { memory.replaced("play", "myList") }
}

/**
 * The seasons as pills, the open one by its whole name, outlined in the
 * accent. Focus comes in on the open one, and Down from any goes to [below].
 */
@Composable
private fun SeasonStrip(seasons: List<WorkSummary>, open: WorkSummary?, memory: FocusMemory, group: FocusRequester, below: () -> FocusRequester, onOpen: (String) -> Unit) {
    val state = rememberLazyListState()
    Box(
        Modifier
            .stripPlace()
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

/** As wide as its pills, up to the room there is, and as high as a pill, with its room for focus outside it. */
private fun Modifier.stripPlace(): Modifier = layout { measurable, constraints ->
    val placeable = measurable.measure(constraints.copy(minHeight = 0, maxHeight = Constraints.Infinity))
    val bleed = FocusBleed.roundToPx()
    val end = if (placeable.width < constraints.maxWidth) SafeEdge.roundToPx() else 0
    layout(placeable.width - end, placeable.height - bleed * 2) { placeable.place(0, -bleed) }
}

/**
 * The line over a season's cards: the [strip] to choose it from, or
 * "Episodes" for the only one, then how many episodes it has. Until the
 * seasons are in, placeholders for as many as the series is known to have.
 */
@Composable
private fun SeasonLine(season: WorkSummary?, seasonCount: Int?, strip: @Composable () -> Unit) {
    val colors = Kivo.colors
    Row(Modifier.width(WideWidth).height(PillHeight), horizontalArrangement = Arrangement.spacedBy(HeroGap), verticalAlignment = Alignment.CenterVertically) {
        val several = (seasonCount ?: 0) > 1
        when {
            season == null && several -> repeat(minOf(seasonCount ?: 0, PLACEHOLDERS)) { SkeletonBlock(Modifier.width(60.dp).height(PillHeight), radius = KivoTokens.Radius.full) }
            season == null -> SkeletonLine(160.dp, TvType.large)
            several -> Box(Modifier.weight(1f, fill = false)) { strip() }
            else -> Text(stringResource(R.string.episodes), style = TvType.large, color = colors.text)
        }
        season?.season?.episodeCount?.let {
            Text(pluralStringResource(R.plurals.episodes, it, it), style = TvType.small, color = colors.textMuted)
        }
    }
}

@Composable
private fun SeasonChip(season: WorkSummary, current: Boolean, modifier: Modifier, onClick: () -> Unit) {
    Chip(if (current) seasonName(season.season?.number) else seasonLabel(season.season?.number), current, onClick, modifier, height = PillHeight) {
        val colors = Kivo.colors
        val unplayed = season.season?.unplayedCount ?: 0
        if (season.userState?.played == true) {
            KivoIconView(KivoIcon.Check, Modifier.padding(start = Kivo.space(2)), size = 16.dp, tint = colors.accent)
        } else if (unplayed > 0) {
            Text("$unplayed", style = TvType.small, color = colors.textMuted, modifier = Modifier.padding(start = Kivo.space(2)))
        }
    }
}
