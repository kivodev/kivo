package com.mmcdole.kivo.android.mobile.lists

import androidx.compose.foundation.clickable
import androidx.compose.ui.input.key.key
import watch.kivo.player.core.ProblemCode
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.app.ListRoute
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.app.handle
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.CardShape
import com.mmcdole.kivo.android.mobile.ui.Failed
import com.mmcdole.kivo.android.mobile.ui.Loading
import com.mmcdole.kivo.android.mobile.ui.Message
import com.mmcdole.kivo.android.mobile.ui.TabTopBar
import com.mmcdole.kivo.android.mobile.ui.WorkCard
import com.mmcdole.kivo.android.mobile.ui.WorkMenu
import com.mmcdole.kivo.android.mobile.ui.WorkMenuHost
import com.mmcdole.kivo.android.mobile.ui.rowCardWidth
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.mobile.ui.listShapeOf
import watch.kivo.player.api.models.ListRef
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.core.RequestProblem
import kotlinx.coroutines.launch
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.style.TextAlign

/** The gap between a shelf's cards, and the page's side margin, as Home's. */
private val CardGap = 12.dp
private val SideMargin = 16.dp

/**
 * Lists: a shelf for each list, My List first and the others by name, its
 * name and count over a row of its first titles; the name opens the list.
 * The + makes a list, or opens the smart list builder. Pull to refresh; the
 * live events refresh it too.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ListsScreen(session: ServerSession, nav: MobileNav) {
    val model = viewModel { ListsViewModel(session.session) }
    val state by model.state.collectAsStateWithLifecycle()
    val scroll = TopAppBarDefaults.exitUntilCollapsedScrollBehavior()
    var naming by rememberSaveable { mutableStateOf(false) }
    Scaffold(
        modifier = Modifier.nestedScroll(scroll.nestedScrollConnection),
        topBar = {
            TabTopBar(stringResource(R.string.mobile_tab_lists), scroll, actions = {
                NewListMenu(onNewList = { naming = true }, onNewSmart = { nav.open(smartListBuilderRoute("", null)) })
            })
        },
    ) { padding ->
        val lists = state.lists
        val problem = state.problem
        Box(Modifier.padding(padding).fillMaxSize()) {
            when {
                lists == null && problem != null -> Failed(problem, stringResource(R.string.mobile_couldnt_load_lists), state.serverName, model::refresh)
                lists == null -> Loading()
                else -> PullToRefreshBox(state.refreshing, model::refresh, Modifier.fillMaxSize()) {
                    ListsContent(state, nav, model)
                }
            }
        }
    }
    if (naming) {
        ListNameDialog(
            title = stringResource(R.string.mobile_new_list),
            initial = "",
            confirm = stringResource(R.string.mobile_create),
            onSubmit = model::create,
            onDone = { naming = false },
        )
    }
}

@Composable
private fun NewListMenu(onNewList: () -> Unit, onNewSmart: () -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        IconButton(onClick = { open = true }, modifier = Modifier.testTag("newListMenu")) {
            Icon(Icons.Default.Add, stringResource(R.string.mobile_new_list_menu))
        }
        DropdownMenu(open, onDismissRequest = { open = false }) {
            DropdownMenuItem(text = { Text(stringResource(R.string.mobile_new_list)) }, onClick = { open = false; onNewList() }, leadingIcon = { Icon(Icons.AutoMirrored.Filled.List, null) }, modifier = Modifier.testTag("newList"))
            DropdownMenuItem(text = { Text(stringResource(R.string.mobile_smart_new)) }, onClick = { open = false; onNewSmart() }, leadingIcon = { Icon(Icons.Default.AutoAwesome, null, tint = MaterialTheme.colorScheme.primary) }, modifier = Modifier.testTag("newSmartList"))
        }
    }
}

@Composable
private fun ListsContent(state: ListsUiState, nav: MobileNav, model: ListsViewModel) {
    val shelves = state.shelves
    WorkMenuHost({ action, menu -> nav.handle(action, menu, model.marks) }) { openMenu ->
        LazyColumn(
            Modifier.fillMaxSize().testTag("lists"),
            contentPadding = PaddingValues(bottom = space(6)),
            verticalArrangement = Arrangement.spacedBy(space(7)),
        ) {
            if (shelves.isEmpty()) {
                item { Message(stringResource(R.string.mobile_no_lists), stringResource(R.string.mobile_no_lists_sentence), Modifier.height(400.dp)) }
            }
            items(shelves, key = { it.id }) { list -> Shelf(list, nav, openMenu) }
        }
    }
}

/** A list's shelf: its heading, which opens it, over its first titles as cards, or a placeholder for an empty list. */
@Composable
private fun Shelf(list: WorkList, nav: MobileNav, openMenu: (WorkMenu) -> Unit) {
    val works = list.items.orEmpty()
    val open = { nav.open(ListRoute(list.id, list.name)) }
    Column {
        ShelfHeading(list, open)
        if (works.isEmpty()) {
            EmptyShelf(Modifier.padding(horizontal = SideMargin).clickable(onClick = open))
        } else {
            LazyRow(contentPadding = PaddingValues(horizontal = SideMargin), horizontalArrangement = Arrangement.spacedBy(CardGap)) {
                items(works, key = { it.id }, contentType = { listShapeOf(it) }) { work ->
                    val shape = listShapeOf(work)
                    WorkCard(
                        work = work,
                        shape = shape,
                        width = rowCardWidth(shape),
                        onClick = { nav.openWork(work) },
                        onLongClick = { openMenu(WorkMenu(work, list = list.takeIf { it.isManual }?.let { ListRef(it.id, it.name, it.kind) })) },
                    )
                }
            }
        }
    }
}

/** A shelf's heading: the list's name and chevron, a smart list's mark, and its count. */
@Composable
private fun ShelfHeading(list: WorkList, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .heightIn(min = 48.dp)
            .padding(horizontal = SideMargin, vertical = space(2))
            .semantics(mergeDescendants = true) { heading() }
            .testTag("list:${list.name}"),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(list.name, Modifier.weight(1f, fill = false), style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        if (list.smart != null) {
            Icon(Icons.Default.AutoAwesome, null, Modifier.padding(start = space(1)).size(16.dp), tint = MaterialTheme.colorScheme.primary)
            Text(
                stringResource(R.string.mobile_smart_list),
                Modifier.padding(start = space(1), end = space(2)),
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.primary,
                maxLines = 1,
            )
        }
        val count = list.workCount ?: 0
        Text(
            if (count == 0) stringResource(R.string.mobile_list_no_titles) else pluralStringResource(R.plurals.mobile_count_titles, count, count),
            Modifier.padding(start = space(1)),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
        )
    }
}

/** An empty list's shelf: a dashed outline the size of a poster, saying so. */
@Composable
private fun EmptyShelf(modifier: Modifier) {
    val outline = MaterialTheme.colorScheme.outlineVariant
    Box(
        modifier
            .width(rowCardWidth(CardShape.Poster))
            .aspectRatio(CardShape.Poster.aspect)
            .drawBehind {
                val stroke = 1.dp.toPx()
                val dash = 4.dp.toPx()
                val radius = 10.dp.toPx()
                drawRoundRect(
                    color = outline,
                    topLeft = Offset(stroke / 2, stroke / 2),
                    size = Size(size.width - stroke, size.height - stroke),
                    cornerRadius = CornerRadius(radius, radius),
                    style = Stroke(stroke, pathEffect = PathEffect.dashPathEffect(floatArrayOf(dash, dash))),
                )
            }
            .padding(space(3))
            .testTag("emptyShelf"),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            stringResource(R.string.mobile_list_empty_shelf),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
    }
}

/**
 * A list's name, asked for in a dialog: [onSubmit] runs with it and says why
 * it was refused; a name in use shows under the field. [onDone] closes it
 * once it's saved or it's cancelled.
 */
@Composable
internal fun ListNameDialog(
    title: String,
    initial: String,
    confirm: String,
    onSubmit: suspend (String) -> RequestProblem?,
    onDone: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var name by rememberSaveable { mutableStateOf(initial) }
    var problem by remember { mutableStateOf<RequestProblem?>(null) }
    AlertDialog(
        onDismissRequest = onDone,
        title = { Text(title) },
        text = {
            OutlinedTextField(
                value = name,
                onValueChange = {
                    name = it
                    problem = null
                },
                label = { Text(stringResource(R.string.mobile_list_name)) },
                singleLine = true,
                isError = problem != null,
                supportingText = problem?.let { failure -> { Text(nameProblem(failure)) } },
                modifier = Modifier.fillMaxWidth().testTag("listName"),
            )
        },
        confirmButton = {
            TextButton(
                onClick = {
                    scope.launch {
                        problem = onSubmit(name.trim())
                        if (problem == null) onDone()
                    }
                },
                enabled = name.isNotBlank(),
                modifier = Modifier.testTag("confirmName"),
            ) { Text(confirm) }
        },
        dismissButton = { TextButton(onClick = onDone) { Text(stringResource(R.string.mobile_cancel)) } },
    )
}

@Composable
internal fun nameProblem(problem: RequestProblem): String =
    if (problem.knownCode == ProblemCode.NameTaken) stringResource(R.string.mobile_list_name_taken) else sentence(problem)
