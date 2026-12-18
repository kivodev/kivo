package com.mmcdole.kivo.android.mobile.library

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.DragInteraction
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryScrollableTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.app.BookSeriesRoute
import com.mmcdole.kivo.android.mobile.app.CollectionRoute
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.app.PersonRoute
import com.mmcdole.kivo.android.mobile.app.handle
import com.mmcdole.kivo.android.mobile.cast.CastButton
import com.mmcdole.kivo.android.mobile.lists.smartListBuilderRoute
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.CardShape
import com.mmcdole.kivo.android.mobile.ui.CollectionCard
import com.mmcdole.kivo.android.mobile.ui.Failed
import com.mmcdole.kivo.android.mobile.ui.LocalWide
import com.mmcdole.kivo.android.mobile.ui.Message
import com.mmcdole.kivo.android.mobile.ui.NamedCard
import com.mmcdole.kivo.android.mobile.ui.PageTopBar
import com.mmcdole.kivo.android.mobile.ui.WorkCard
import com.mmcdole.kivo.android.mobile.ui.WorkMenu
import com.mmcdole.kivo.android.mobile.ui.WorkMenuHost
import kotlin.math.roundToInt
import kotlinx.coroutines.launch
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.core.catalog.GridSort
import watch.kivo.player.core.catalog.LibraryTab
import watch.kivo.player.core.session.GridEmptyCase
import watch.kivo.player.core.session.GridItem
import watch.kivo.player.core.session.GridPager
import watch.kivo.player.core.session.LibraryGridState

/**
 * A library: its tabs, the filters on as chips, the count line that opens
 * Sort, and the grid, with the letter rail at the right in title order.
 * Filter, in the top bar, opens the filters; both in bottom sheets.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryScreen(session: ServerSession, libraryId: String, oneOffSort: GridSort?, nav: MobileNav) {
    val model = viewModel { LibraryViewModel(session.session, libraryId, oneOffSort) }
    val state by model.state.collectAsStateWithLifecycle()
    var sheet by rememberSaveable { mutableStateOf<String?>(null) }
    val scroll = TopAppBarDefaults.exitUntilCollapsedScrollBehavior()
    Scaffold(
        modifier = Modifier.nestedScroll(scroll.nestedScrollConnection),
        topBar = {
            PageTopBar({ LibraryTitle(session, state.library, nav) }, nav::back, scroll) {
                if (state.library?.kind != LibraryKind.Audiobooks) CastButton()
                if (state.tab == LibraryTab.Titles) FilterButton(!state.filters.isEmpty) { sheet = "filter" }
            }
        },
    ) { padding ->
        // The header scrolls away with the grid, and comes back as soon as it scrolls back.
        val header = remember { QuickReturn() }
        LaunchedEffect(state.pager) { header.offset = 0f }
        Box(Modifier.padding(padding).fillMaxSize().clipToBounds().nestedScroll(header)) {
            val top = with(LocalDensity.current) { header.height.toDp() }
            WorkMenuHost({ action, menu -> nav.handle(action, menu, model.workActions) }) { openMenu ->
                Grid(state, model, nav, openMenu, top)
            }
            Header(
                state,
                model,
                Modifier
                    .onSizeChanged { header.height = it.height }
                    .offset { IntOffset(0, header.offset.roundToInt()) }
                    .background(MaterialTheme.colorScheme.background),
            ) { sheet = "sort" }
        }
    }
    when (sheet) {
        "sort" -> SortSheet(
            state.sorts,
            state.sort,
            { it.value },
            { sortName(it) },
            { sortDirection(it) },
            onSort = model.grid::choose,
            onDismiss = { sheet = null },
        )
        "filter" -> FilterSheet(
            state,
            model,
            onSaveSmart = { nav.open(smartListBuilderRoute(state.library?.name.orEmpty(), it)) },
            onDismiss = { sheet = null },
        )
    }
}

@Composable
private fun FilterButton(filtered: Boolean, onClick: () -> Unit) {
    IconButton(onClick = onClick, modifier = Modifier.testTag("filter")) {
        Box {
            Icon(Icons.Default.FilterList, stringResource(if (filtered) R.string.mobile_filter_on else R.string.mobile_filter))
            if (filtered) Box(Modifier.align(Alignment.TopEnd).offset(x = 3.dp, y = (-3).dp).size(8.dp).background(MaterialTheme.colorScheme.primary, CircleShape))
        }
    }
}

/**
 * A header over a grid that scrolls away as the grid scrolls on and comes
 * back as it scrolls back, [height] high and moved [offset] up: it takes
 * what the grid scrolls after the top bar takes its share, without
 * consuming any.
 */
@Stable
private class QuickReturn : NestedScrollConnection {
    var height by mutableIntStateOf(0)
    var offset by mutableFloatStateOf(0f)

    override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
        offset = (offset + available.y).coerceIn(-height.toFloat(), 0f)
        return Offset.Zero
    }
}

@Composable
private fun LibraryTitle(session: ServerSession, library: Library?, nav: MobileNav) {
    if (library == null) return
    if (LocalWide.current) {
        Text(library.name, maxLines = 1, overflow = TextOverflow.Ellipsis)
        return
    }
    val libraries by session.libraryList.collectAsStateWithLifecycle()
    var expanded by remember { mutableStateOf(false) }
    Box {
        Row(
            Modifier.clickable { expanded = true }.heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(library.name, Modifier.weight(1f, fill = false), maxLines = 1, overflow = TextOverflow.Ellipsis)
            Icon(Icons.Default.ArrowDropDown, null)
        }
        DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
            for (choice in libraries.orEmpty()) {
                val current = choice.id == library.id
                if (!choice.pinned && !current) continue
                DropdownMenuItem(
                    text = { Text(choice.name) },
                    trailingIcon = { if (current) Icon(Icons.Default.Check, null) },
                    onClick = {
                        expanded = false
                        if (!current) nav.openLibrary(choice.id)
                    },
                )
            }
            HorizontalDivider()
            DropdownMenuItem(
                text = { Text(stringResource(R.string.mobile_all_libraries)) },
                onClick = {
                    expanded = false
                    nav.allLibraries()
                },
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Header(state: LibraryGridState, model: LibraryViewModel, modifier: Modifier, onSort: () -> Unit) = Column(modifier.fillMaxWidth()) {
    val books = state.library?.kind == LibraryKind.Audiobooks
    val chips = state.activeFilters
    if (state.tabs.size > 1) {
        PrimaryScrollableTabRow(selectedTabIndex = state.tabs.indexOf(state.tab), edgePadding = 0.dp) {
            for (tab in state.tabs) {
                Tab(
                    selected = tab == state.tab,
                    onClick = { model.grid.choose(tab) },
                    text = { Text(tabName(tab, state.library?.kind)) },
                    modifier = Modifier.testTag("tab:${tab.name}"),
                )
            }
        }
    }
    if (chips.isNotEmpty()) {
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = space(4)),
            horizontalArrangement = Arrangement.spacedBy(space(2)),
        ) {
            for (chip in chips) {
                InputChip(
                    selected = true,
                    onClick = { model.grid.choose(state.filters.toggling(chip)) },
                    label = { Text(chipName(chip, books)) },
                    trailingIcon = { Icon(Icons.Default.Close, stringResource(R.string.mobile_remove_filter), Modifier.size(16.dp)) },
                )
            }
        }
    }
    val total = state.pager.state.collectAsStateWithLifecycle().value.total
    CountSortLine(total?.let { countLine(it, state) }.orEmpty(), if (state.tab == LibraryTab.Titles) sortShort(state.sort) else null, onSort)
}

/** The count line: how many there are and, with [sort], the sort in a word or two, the line opening the sort sheet. */
@Composable
internal fun CountSortLine(count: String, sort: String?, onSort: () -> Unit) {
    Row(
        Modifier
            .padding(horizontal = space(2))
            .then(if (sort != null) Modifier.clickable(onClick = onSort).testTag("sort") else Modifier)
            .padding(horizontal = space(2), vertical = space(2)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val muted = MaterialTheme.colorScheme.onSurfaceVariant
        Text(count, style = MaterialTheme.typography.bodyMedium, color = muted)
        if (sort != null) {
            Text(" · ", style = MaterialTheme.typography.bodyMedium, color = muted)
            Text(sort, style = MaterialTheme.typography.labelLarge, color = muted)
            Icon(Icons.Default.ArrowDropDown, null, tint = muted)
        }
    }
}

/** The grid, its first row [top] down, under the header. */
@Composable
private fun Grid(state: LibraryGridState, model: LibraryViewModel, nav: MobileNav, openMenu: (WorkMenu) -> Unit, top: Dp) {
    val grid = state.pager
    val shape = state.cardShape.card
    val pages by grid.state.collectAsStateWithLifecycle()
    val problem = pages.problem
    val total = pages.total
    val under = Modifier.padding(top = top)
    when {
        problem != null -> return Failed(problem, stringResource(R.string.mobile_couldnt_load_library), state.library?.name.orEmpty(), model::retry, under)
        total == 0 && state.emptyCase != GridEmptyCase.Unfiltered -> return Message(emptyFiltered(state), null, under) {
            Button(onClick = { model.grid.clearFilters() }) { Text(stringResource(R.string.mobile_clear_filters)) }
        }
        total == 0 -> return Message(stringResource(R.string.mobile_nothing_here), null, under)
    }
    // Each grid keeps its own scroll, across a page opened from it; a new tab, sort or filter starts at the top.
    val list = rememberSaveable(grid, saver = LazyGridState.Saver) { LazyGridState() }
    val scope = rememberCoroutineScope()
    var refreshing by remember { mutableStateOf(false) }
    val letters = remember(pages.letters) { railLetters(pages.letters.map { it.letter }) }
    val rail = letters.size > 1
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val endPad = if (rail) LetterRailWidth + space(1) else space(4)
        val width = maxWidth - space(4) - endPad
        val wide = LocalWide.current
        val columns = gridColumns(width, shape, wide)
        val cardWidth = gridCardWidth(width, columns, wide)
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = {
                refreshing = true
                scope.launch {
                    model.refresh()
                    refreshing = false
                }
            },
            modifier = Modifier.fillMaxSize(),
        ) {
            val padding = PaddingValues(start = space(4), end = endPad, top = top + space(1), bottom = space(6))
            if (total == null) {
                SkeletonGrid(columns, shape, cardWidth, padding)
            } else {
                Cells(grid, state.tab, list, columns, padding, cardWidth, shape, nav, openMenu)
            }
        }
        if (rail && total != null) {
            // A letter tapped stays lit, wherever the grid can scroll to, until the grid is scrolled by hand.
            var tapped by remember(grid, pages.letters) { mutableStateOf<String?>(null) }
            LaunchedEffect(list) {
                list.interactionSource.interactions.collect { if (it is DragInteraction.Start) tapped = null }
            }
            val current by remember(grid, pages.letters) { derivedStateOf { tapped ?: pages.letterAt(list.firstVisibleItemIndex) } }
            LetterRail(
                letters,
                current,
                onLetter = { letter ->
                    tapped = letter
                    scope.launch { list.scrollToItem(pages.letterOffset(letter)) }
                },
                modifier = Modifier.align(Alignment.TopEnd).padding(top = top + space(2), bottom = space(2)),
            )
        }
    }
}

/** The grid's cards, a [tab]'s own placeholder while a card's page is read. */
@Composable
private fun Cells(
    grid: GridPager,
    tab: LibraryTab,
    list: LazyGridState,
    columns: Int,
    padding: PaddingValues,
    cardWidth: Dp,
    shape: CardShape,
    nav: MobileNav,
    openMenu: (WorkMenu) -> Unit,
) {
    PagedGrid(grid, list, columns, padding) { _, item ->
        when (tab) {
            LibraryTab.Titles -> {
                val work = (item as? GridItem.Work)?.work
                WorkCard(
                    work,
                    shape,
                    cardWidth,
                    onClick = { if (work != null) nav.openWork(work) },
                    onLongClick = { if (work != null) openMenu(WorkMenu(work)) },
                    captionLines = if (shape == CardShape.Square) 2 else 1,
                )
            }
            LibraryTab.Collections -> {
                val collection = (item as? GridItem.Collection)?.collection
                CollectionCard(collection, cardWidth, { if (collection != null) nav.open(CollectionRoute(collection.id)) })
            }
            LibraryTab.Authors -> {
                val author = (item as? GridItem.Author)?.author
                NamedCard(author?.name, author?.workCount?.let { pluralStringResource(R.plurals.mobile_count_books, it, it) }, author?.photo, cardWidth, round = true, {
                    if (author != null) nav.open(PersonRoute(author.id))
                })
            }
            LibraryTab.BookSeries -> {
                val series = (item as? GridItem.BookSeries)?.series
                NamedCard(series?.name, series?.bookCount?.let { pluralStringResource(R.plurals.mobile_count_books, it, it) }, series?.cover, cardWidth, round = false, {
                    if (series != null) nav.open(BookSeriesRoute(series.id))
                })
            }
        }
    }
}

/** A grid's placeholders while its first page is read: a screen of them, still. */
@Composable
private fun SkeletonGrid(columns: Int, shape: CardShape, cardWidth: Dp, padding: PaddingValues) {
    LazyVerticalGrid(
        columns = GridCells.Fixed(columns),
        contentPadding = padding,
        horizontalArrangement = Arrangement.spacedBy(gridGap(LocalWide.current)),
        verticalArrangement = Arrangement.spacedBy(GridLineGap),
        userScrollEnabled = false,
    ) {
        items(columns * 4) { WorkCard(null, shape, cardWidth, {}, null, captionLines = 1) }
    }
}
