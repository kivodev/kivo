package com.mmcdole.kivo.android.search

import android.content.Intent
import android.speech.RecognizerIntent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.tv.material3.ClickableSurfaceDefaults
import androidx.tv.material3.Surface
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.main.RailWidth
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.CardRow
import com.mmcdole.kivo.android.ui.CardShape
import com.mmcdole.kivo.android.ui.CollectionCard
import com.mmcdole.kivo.android.ui.RowCardsBelow
import com.mmcdole.kivo.android.ui.RowTitlePadding
import com.mmcdole.kivo.android.ui.RowsHoldPlace
import com.mmcdole.kivo.android.ui.EmptyState
import com.mmcdole.kivo.android.ui.FocusMemory
import com.mmcdole.kivo.android.ui.KivoButton
import com.mmcdole.kivo.android.ui.SeeAllCard
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.PersonCard
import com.mmcdole.kivo.android.ui.RowTitle
import com.mmcdole.kivo.android.ui.SafeEdge
import com.mmcdole.kivo.android.ui.SafeTop
import com.mmcdole.kivo.android.ui.Screen
import com.mmcdole.kivo.android.ui.TextInput
import com.mmcdole.kivo.android.ui.WorkCard
import com.mmcdole.kivo.android.ui.focusKey
import com.mmcdole.kivo.android.ui.Lit
import com.mmcdole.kivo.android.ui.raisedOnFocus
import com.mmcdole.kivo.android.ui.rememberFocusMemory
import com.mmcdole.kivo.android.ui.roleLabel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import watch.kivo.player.core.session.SearchCategory
import watch.kivo.player.core.session.SearchState
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.problem
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.stateIn

/** The keyboard column's width: six keys across. */
private val KeyboardWidth = 275.dp

/** The gap between the keyboard and the results. */
private val ColumnGap = 28.dp

/** How far in the results start in their column, which leaves a focused card's glow clear of the keyboard. */
private val ResultsStart = 14.dp

/** Where the results' cards start on the screen. */
internal val ResultsLeft = RailWidth + 24.dp + KeyboardWidth + ColumnGap + ResultsStart

/** What the results say when there are none, centred inside the screen's margin. */
private val InsideMargin = Modifier.padding(end = SafeEdge)

/** The gap between the results' rows. */
private val ResultRowGap = 12.dp

internal val ResultPosterWidth = 101.dp

internal val ResultLandscapeWidth = 231.dp

/** A key's size, and the gap between keys. */
private val KeyWidth = 40.dp
private val KeyHeight = 38.5.dp
private val KeyGap = 7.dp

/** The keys in the last line, which share the keyboard's width. */
private fun lastLineKeyWidth(keys: Int) = (KeyboardWidth - KeyGap * (keys - 1)) / keys

/** Restore the last query immediately when the TV keyboard opens. */
class SearchViewModel(private val session: ServerSession) : ViewModel() {
    val search = session.session.library.searchScreen(session.lastSearch, limit = 6, immediate = true)
    val state = search.states.stateIn(viewModelScope, SharingStarted.Eagerly, SearchState(session.lastSearch))

    fun retry() = search.retry()

    fun type(text: String) {
        session.lastSearch = text
        search.setQuery(text)
    }
}

/**
 * Search: the platform keyboard in the field, or the
 * on-screen grid keyboard beside the results, with voice input; one shelf per visible category in server order.
 */
@Composable
fun SearchScreen(session: ServerSession, navigator: Navigator) {
    val model = viewModel { SearchViewModel(session) }
    val state by model.state.collectAsStateWithLifecycle()
    BackHandler(enabled = state.category != null) { model.search.showPreview() }
    val memory = rememberFocusMemory()
    Row(Modifier.fillMaxSize().padding(start = 24.dp, top = SafeTop, bottom = SafeTop)) {
        Column(Modifier.width(KeyboardWidth), verticalArrangement = Arrangement.spacedBy(21.dp)) {
            TextInput(
                label = stringResource(R.string.search),
                value = state.query,
                onValueChange = model::type,
                labelShown = false,
                icon = KivoIcon.Search,
                minHeight = 43.dp,
            )
            GridKeyboard(state.query, model::type, memory)
        }
        Spacer(Modifier.width(ColumnGap))
        // Its rows run on to the screen's edge, scrolling inside themselves.
        Box(Modifier.weight(1f).fillMaxHeight()) {
            val answer = state.answer
            val rows = answer?.rows?.filterNot { it.category == SearchCategory.Books }.orEmpty()
            val failed = answer?.problem
            when {
                failed != null && rows.isEmpty() -> EmptyState(stringResource(R.string.couldnt_load), Display.problem(failed), InsideMargin) {
                    KivoButton(stringResource(R.string.try_again), model::retry, Modifier.testTag("tryAgain"), primary = true)
                }
                answer?.results == null -> EmptyState(stringResource(R.string.search_prompt), null, InsideMargin)
                rows.isEmpty() && !state.searching -> EmptyState(stringResource(R.string.no_results_for, answer.query), null, InsideMargin) {
                    KivoButton(stringResource(R.string.clear_search), { model.type("") })
                }
                else -> RowsHoldPlace(RowCardsBelow) {
                    LazyColumn(
                        Modifier.fillMaxSize().alpha(if (state.searching) 0.6f else 1f),
                        contentPadding = PaddingValues(start = ResultsStart),
                        verticalArrangement = Arrangement.spacedBy(ResultRowGap),
                    ) {
                        for (row in rows) {
                            val title = when (row.category) {
                                SearchCategory.People -> R.string.results_people
                                SearchCategory.Collections -> R.string.collections
                                SearchCategory.Movies -> R.string.results_movies
                                SearchCategory.Shows -> R.string.results_shows
                                SearchCategory.Episodes -> R.string.results_episodes
                                SearchCategory.Videos -> R.string.results_videos
                                SearchCategory.Books -> continue
                            }
                            val landscape = row.category == SearchCategory.Episodes || row.category == SearchCategory.Videos
                            val shape = if (landscape) CardShape.Landscape else CardShape.Poster
                            val width = if (landscape) ResultLandscapeWidth else ResultPosterWidth
                            item(key = row.category.name) {
                                Column(Modifier.raisedOnFocus()) {
                                    RowTitle(stringResource(title), Modifier.padding(RowTitlePadding))
                                    CardRow {
                                        items(row.people, key = { it.id }) { person ->
                                            val titles = pluralStringResource(R.plurals.titles, person.workCount, person.workCount)
                                            PersonCard(
                                                person.name,
                                                person.photo,
                                                stringResource(R.string.person_titles, roleLabel(person.role), titles),
                                                { navigator.push(Screen.Person(person.id)) },
                                                Modifier.focusKey(memory, "person/${person.id}"),
                                            )
                                        }
                                        items(row.works, key = { it.id }) { work ->
                                            WorkCard(work, shape, width, { navigator.push(Screen.Work(work.id)) }, Modifier.focusKey(memory, work.id), showYear = true)
                                        }
                                        items(row.collections, key = { it.id }) { c ->
                                            CollectionCard(c, ResultPosterWidth, { navigator.push(Screen.Collection(c.id)) }, Modifier.focusKey(memory, "collection/${c.id}"))
                                        }
                                        if (row.hasMore) item(key = "more") {
                                            val modifier = Modifier.focusKey(memory, "more/${row.category}")
                                            when {
                                                failed != null -> KivoButton(stringResource(R.string.try_again), model::retry, modifier)
                                                state.category != null -> KivoButton(stringResource(R.string.more), { model.search.showAll(row.category) }, modifier)
                                                else -> SeeAllCard(null, shape, width, { model.search.showAll(row.category) }, modifier)
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    // The grid keyboard first, so the platform keyboard opens only when the field is chosen.
    LaunchedEffect(Unit) { memory.restore("key/a") }
}

private val keys = (('a'..'z') + ('0'..'9')).map { it.toString() }

/**
 * The on-screen grid keyboard: letters, digits, space, delete and clear, and
 * the microphone where the TV has voice input, which searches for what's said.
 */
@Composable
private fun GridKeyboard(query: String, onType: (String) -> Unit, memory: FocusMemory) {
    val context = LocalContext.current
    val voice = remember { voiceIntent().takeIf { it.resolveActivity(context.packageManager) != null } }
    val listen = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        result.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull()?.let(onType)
    }
    Column(verticalArrangement = Arrangement.spacedBy(KeyGap)) {
        for (row in keys.chunked(6)) {
            Row(horizontalArrangement = Arrangement.spacedBy(KeyGap)) {
                for (key in row) Key(Modifier.width(KeyWidth).focusKey(memory, "key/$key"), key) { onType(query + key) }
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(KeyGap)) {
            val width = lastLineKeyWidth(if (voice != null) 4 else 3)
            Key(Modifier.width(width).focusKey(memory, "key/space"), stringResource(R.string.key_space)) { onType("$query ") }
            Key(Modifier.width(width).focusKey(memory, "key/delete"), null, KivoIcon.ChevronLeft, tag = "delete") { onType(query.dropLast(1)) }
            Key(Modifier.width(width).focusKey(memory, "key/clear"), stringResource(R.string.key_clear)) { onType("") }
            if (voice != null) {
                Key(Modifier.width(width).focusKey(memory, "key/voice"), null, KivoIcon.Mic, tag = "voice") { listen.launch(voice) }
            }
        }
    }
}

/** Speech input for a search, as the TV's own voice search takes it. */
private fun voiceIntent() = Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
    .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_WEB_SEARCH)

@Composable
private fun Key(modifier: Modifier, label: String?, icon: KivoIcon? = null, tag: String? = null, onClick: () -> Unit) {
    val colors = Kivo.colors
    Surface(
        onClick = onClick,
        modifier = modifier.height(KeyHeight).testTag("key:${tag ?: label}"),
        shape = ClickableSurfaceDefaults.shape(RoundedCornerShape(KivoTokens.Radius.sm)),
        colors = ClickableSurfaceDefaults.colors(
            containerColor = colors.surface,
            contentColor = colors.text,
            focusedContainerColor = Lit.container,
            focusedContentColor = Lit.content,
        ),
        scale = ClickableSurfaceDefaults.scale(focusedScale = KivoTokens.Tv.focusScale),
    ) {
        Box(Modifier.fillMaxWidth().height(KeyHeight), contentAlignment = Alignment.Center) {
            if (icon != null) KivoIconView(icon, size = 18.dp) else Text(label.orEmpty(), style = TvType.bodyStrong, maxLines = 1)
        }
    }
}
