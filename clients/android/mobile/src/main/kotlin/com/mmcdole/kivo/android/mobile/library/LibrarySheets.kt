package com.mmcdole.kivo.android.mobile.library

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.theme.space
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.core.catalog.FilterGroupKind
import watch.kivo.player.core.catalog.GridFilter
import watch.kivo.player.core.catalog.WorkPlayState
import watch.kivo.player.core.session.LibraryGridState
import kotlinx.coroutines.launch

/** Sort by: [sorts], each tagged by its [value] and named by [name] with which way it runs, from [direction], under it, and [selected] ticked. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun <T> SortSheet(
    sorts: List<T>,
    selected: T,
    value: (T) -> String,
    name: @Composable (T) -> String,
    direction: @Composable (T) -> String?,
    onSort: (T) -> Unit,
    onDismiss: () -> Unit,
) {
    ModalBottomSheet(onDismissRequest = onDismiss, modifier = Modifier.testTag("sortSheet")) {
        Text(stringResource(R.string.mobile_sort_by), Modifier.padding(horizontal = space(6), vertical = space(2)), style = MaterialTheme.typography.titleMedium)
        for (sort in sorts) {
            val runs = direction(sort)
            ListItem(
                headlineContent = { Text(name(sort)) },
                supportingContent = runs?.let { { Text(it) } },
                trailingContent = { if (sort == selected) Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.primary) },
                colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                modifier = Modifier.testTag("sort:${value(sort)}").clickable {
                    onSort(sort)
                    onDismiss()
                },
            )
        }
        Box(Modifier.navigationBarsPadding().padding(bottom = space(4)))
    }
}

/**
 * Filters: watch status, then a group of chips for each filter the library
 * offers, each shown only when it has something. The grid behind follows
 * the choices once they've held still, and Show gives its count, the last
 * one known while the next is read, and closes the sheet.
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
internal fun FilterSheet(state: LibraryGridState, model: LibraryViewModel, onSaveSmart: (WorkQuery) -> Unit, onDismiss: () -> Unit) {
    val books = state.library?.kind == LibraryKind.Audiobooks
    val draft = state.filters
    val total = state.pager.state.collectAsStateWithLifecycle().value.total
    var count by remember { mutableStateOf(total) }
    LaunchedEffect(total) { if (total != null) count = total }
    var allGenres by rememberSaveable { mutableStateOf(false) }
    var allNarrators by rememberSaveable { mutableStateOf(false) }
    val close = {
        model.grid.choose(model.state.value.filters)
        onDismiss()
    }
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    ModalBottomSheet(onDismissRequest = close, sheetState = sheetState, modifier = Modifier.testTag("filterSheet")) {
        Box(Modifier.fillMaxWidth().padding(horizontal = space(3))) {
            Text(stringResource(R.string.mobile_filters), Modifier.align(Alignment.Center), style = MaterialTheme.typography.titleMedium)
            TextButton(
                onClick = { model.grid.clearFilters(settle = true) },
                enabled = !draft.isEmpty,
                modifier = Modifier.align(Alignment.CenterEnd).testTag("filtersClear"),
            ) { Text(stringResource(R.string.mobile_clear)) }
        }
        Column(
            Modifier
                .weight(1f, fill = false)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = space(5))
                .padding(top = space(2), bottom = space(4)),
            verticalArrangement = Arrangement.spacedBy(space(6)),
        ) {
            for (group in state.offer) {
                when (group.kind) {
                    FilterGroupKind.WatchStatus -> FilterGroup(stringResource(R.string.mobile_watch_status)) {
                        WatchStatus(draft.played, books) { played ->
                            val next = if (played == null) draft.clearing(FilterGroupKind.WatchStatus) else draft.choosing(GridFilter.Played(played))
                            model.grid.choose(next, settle = true)
                        }
                    }
                    else -> {
                        val whole = if (group.kind == FilterGroupKind.Genre) allGenres else allNarrators
                        val onWhole = { all: Boolean -> if (group.kind == FilterGroupKind.Genre) allGenres = all else allNarrators = all }
                        FilterGroup(groupName(group.kind), group.values.size, whole, onWhole.takeIf { group.isLong }) {
                            ChipFlow {
                                for (value in group.shown(whole, draft)) {
                                    SheetChip(valueName(value, books), draft.has(value), value.key) { model.grid.choose(draft.toggling(value), settle = true) }
                                }
                            }
                        }
                    }
                }
            }
            if (!draft.isEmpty) {
                TextButton(
                    onClick = {
                        close()
                        onSaveSmart(model.state.value.smartListQuery)
                    },
                    contentPadding = PaddingValues(0.dp),
                    modifier = Modifier.testTag("saveAsSmartList"),
                ) {
                    Icon(Icons.Default.AutoAwesome, null, Modifier.size(18.dp))
                    Text(stringResource(R.string.mobile_smart_save_as), Modifier.padding(start = space(2)))
                }
            }
        }
        HorizontalDivider()
        Button(
            onClick = { scope.launch { sheetState.hide() }.invokeOnCompletion { close() } },
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = space(5))
                .padding(top = space(3), bottom = space(2))
                .heightIn(min = 48.dp)
                .testTag("filtersShow"),
        ) {
            Text(count?.let { stringResource(R.string.mobile_show_count, countLine(it, state)) } ?: stringResource(R.string.mobile_show), style = MaterialTheme.typography.titleSmall)
        }
    }
}

/**
 * All, Unwatched, In progress, Watched, or a books library's Not started and
 * Finished: segments, or chips that wrap whole words when a segment can't
 * hold its word, as at large text.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun WatchStatus(played: WorkPlayState?, books: Boolean, onPlayed: (WorkPlayState?) -> Unit) {
    val states = listOf(null) + WorkPlayState.entries
    var cut by remember(books, LocalDensity.current.fontScale) { mutableStateOf(false) }
    if (cut) {
        ChipFlow {
            for (state in states) {
                SheetChip(playedName(state, books), played == state, "played:${state?.value.orEmpty()}") { onPlayed(state) }
            }
        }
        return
    }
    SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
        states.forEachIndexed { i, state ->
            SegmentedButton(
                selected = played == state,
                onClick = { onPlayed(state) },
                shape = SegmentedButtonDefaults.itemShape(i, states.size),
                icon = {},
                modifier = Modifier.testTag("played:${state?.value.orEmpty()}"),
            ) {
                Text(playedName(state, books), maxLines = 1, overflow = TextOverflow.Ellipsis, onTextLayout = { if (it.hasVisualOverflow) cut = true })
            }
        }
    }
}

/** A group: its [title], with All or Fewer of its [count] values when [onWhole] is given, as for a long one, over its [content]. */
@Composable
private fun FilterGroup(
    title: String,
    count: Int = 0,
    whole: Boolean = false,
    onWhole: ((Boolean) -> Unit)? = null,
    content: @Composable () -> Unit,
) = Column(verticalArrangement = Arrangement.spacedBy(space(1))) {
    Row(Modifier.fillMaxWidth().heightIn(min = 32.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(title, Modifier.weight(1f).semantics { heading() }, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (onWhole != null) {
            TextButton(onClick = { onWhole(!whole) }, contentPadding = PaddingValues(horizontal = space(2))) {
                Text(if (whole) stringResource(R.string.mobile_fewer) else stringResource(R.string.mobile_all_count, count))
            }
        }
    }
    content()
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ChipFlow(content: @Composable () -> Unit) = FlowRow(
    horizontalArrangement = Arrangement.spacedBy(space(2)),
    verticalArrangement = Arrangement.spacedBy(space(2)),
) { content() }

/** A choice in the filter sheet: neutral, or filled with the accent while chosen. */
@Composable
private fun SheetChip(label: String, selected: Boolean, tag: String, onClick: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    FilterChip(
        selected = selected,
        onClick = onClick,
        // At least its touch target wide, its label centred, so a one-letter chip starts where the others do.
        label = { Text(label, Modifier.widthIn(min = 28.dp), style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center) },
        modifier = Modifier.heightIn(min = 36.dp).testTag(tag),
        shape = CircleShape,
        colors = FilterChipDefaults.filterChipColors(
            containerColor = colors.surfaceContainerHighest,
            labelColor = colors.onSurface,
            selectedContainerColor = colors.primary,
            selectedLabelColor = colors.onPrimary,
        ),
        border = null,
    )
}
