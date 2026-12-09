package com.mmcdole.kivo.android.detail

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.CardGap
import com.mmcdole.kivo.android.ui.CardRow
import com.mmcdole.kivo.android.ui.CardShape
import com.mmcdole.kivo.android.ui.EmptyState
import com.mmcdole.kivo.android.ui.collectionCount
import com.mmcdole.kivo.android.ui.Failed
import com.mmcdole.kivo.android.ui.InlineFailed
import com.mmcdole.kivo.android.ui.FocusRail
import com.mmcdole.kivo.android.ui.Loader
import com.mmcdole.kivo.android.ui.SkeletonCard
import com.mmcdole.kivo.android.ui.SkeletonGate
import com.mmcdole.kivo.android.ui.SkeletonHero
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.PosterWidth
import com.mmcdole.kivo.android.ui.Screen
import com.mmcdole.kivo.android.ui.WorkCard
import com.mmcdole.kivo.android.ui.focusKey
import com.mmcdole.kivo.android.ui.rememberFocusMemory
import watch.kivo.player.api.models.CollectionSummary

/** The title and line of a collection's hero. */
@Composable
private fun HeroText(heading: String, meta: String) {
    val colors = Kivo.colors
    Column(Modifier.widthIn(max = 600.dp), verticalArrangement = Arrangement.spacedBy(Kivo.space(2))) {
        Text(heading, style = TvType.title, color = colors.text, maxLines = 2, overflow = TextOverflow.Ellipsis)
        if (meta.isNotEmpty()) Text(meta, style = TvType.body, color = colors.textMuted)
    }
}

/** A collection's page's read, refetched as the libraries or played marks change. */
class CollectionViewModel(session: ServerSession, id: String) : ViewModel() {
    /** Its card as the grids and pages read lately showed it, which shows at once; null when none did. */
    val seed: CollectionSummary? = session.session.library.knownCollection(id)

    val collection = Loader(viewModelScope) { session.session.library.collection(id) }
}

/**
 * A collection, a movie collection or a folder of an other-videos library:
 * its name and count, at once when a card showed them, over its backdrop
 * once read, then its root works as posters, as many placeholders as it's known
 * to hold until they're in; with none, focus goes to the rail.
 */
@Composable
fun CollectionScreen(session: ServerSession, id: String, navigator: Navigator) {
    val model = viewModel(key = id) { CollectionViewModel(session, id) }
    val state by model.collection.state.collectAsStateWithLifecycle()
    val collection = state.getOrNull()
    val problem = state.problemOrNull()
    val seed = model.seed
    val name = collection?.name ?: seed?.name
    if (name == null && problem != null) {
        Failed(problem, session.session.baseUrl, model.collection::retry, session.graph::changeServer)
        return
    }
    val memory = rememberFocusMemory()
    val members = collection?.items
    SkeletonGate(name, { SkeletonHero(Modifier.padding(start = 24.dp, top = 120.dp)) }) { title ->
        if (members != null && members.isEmpty()) FocusRail()
        DetailFrame(collection?.images?.backdrop) {
            DetailList(top = 120.dp) {
                item {
                    val count = members?.size ?: seed?.workCount ?: 0
                    HeroText(title, collectionCount(count, collection?.source ?: seed?.source))
                }
                item {
                    when {
                        members != null && members.isEmpty() -> EmptyState(stringResource(R.string.empty_nothing_yet), null, Modifier.padding(top = Kivo.space(8)))
                        members != null -> CardRow(Modifier.padding(top = Kivo.space(8))) {
                            items(members, key = { it.id }) { w ->
                                WorkCard(w, CardShape.Poster, PosterWidth, { navigator.push(Screen.Work(w.id)) }, Modifier.focusKey(memory, w.id))
                            }
                        }
                        problem != null -> InlineFailed(problem, session.session.baseUrl, model.collection::retry, Modifier.padding(top = Kivo.space(8)))
                        else -> Row(Modifier.padding(top = Kivo.space(8)), horizontalArrangement = Arrangement.spacedBy(CardGap)) {
                            repeat(minOf(seed?.workCount ?: PLACEHOLDERS, PLACEHOLDERS)) { SkeletonCard(CardShape.Poster, PosterWidth) }
                        }
                    }
                }
            }
        }
    }
    LaunchedEffect(members?.isNotEmpty()) { members?.firstOrNull()?.let { memory.restore(it.id) } }
}
