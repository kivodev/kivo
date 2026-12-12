package watch.kivo.player.core.session

import watch.kivo.player.api.models.SearchResults
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.RequestProblem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.transformLatest

/** One search screen. Collect [states] once while visible. Leaving cancels the
 * search, but returning to a completed query reuses its answer. */
@OptIn(ExperimentalCoroutinesApi::class)
class LibrarySearch internal constructor(
    initial: String,
    immediate: Boolean,
    private val lookup: suspend (String) -> SearchResults,
) {
    private class Request(val text: String, val immediate: Boolean)
    private val requests = MutableStateFlow(Request(initial, immediate))
    private var last: SearchAnswer? = null

    fun setQuery(text: String) {
        if (text != requests.value.text) requests.value = Request(text, immediate = false)
    }

    fun retry() {
        requests.value = Request(requests.value.text, immediate = true)
    }

    val states: Flow<SearchState> = requests.transformLatest { request ->
        val text = request.text
        val query = text.trim()
        if (query.isEmpty()) last = null
        if (query.isEmpty() || last?.query == query && last?.results != null) {
            emit(SearchState(text, last))
            return@transformLatest
        }
        if (!request.immediate) {
            emit(SearchState(text, last))
            delay(350)
        }
        emit(SearchState(text, last, searching = true))
        val answer = try {
            SearchAnswer(query, results = lookup(query))
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            SearchAnswer(query, problem = RequestProblem.of(e))
        }
        currentCoroutineContext().ensureActive()
        last = answer
        emit(SearchState(text, answer))
    }
}

data class SearchState(val query: String, val answer: SearchAnswer? = null, val searching: Boolean = false)

/** The trimmed query belongs to the displayed results, even while the field changes. */
class SearchAnswer internal constructor(val query: String, val results: SearchResults? = null, val problem: RequestProblem? = null) {
    val rows: List<SearchRow> = results?.works.orEmpty().groupBy { work ->
        when (work.kind) {
            WorkKind.Movie -> SearchCategory.Movies
            WorkKind.Series -> SearchCategory.Shows
            WorkKind.Episode -> SearchCategory.Episodes
            WorkKind.Video, WorkKind.Extra -> SearchCategory.Videos
            WorkKind.Book -> SearchCategory.Books
            else -> null
        }
    }.let { groups ->
        SearchCategory.entries.mapNotNull { category -> groups[category]?.let { SearchRow(category, it) } }
    }
}

enum class SearchCategory { Movies, Shows, Episodes, Videos, Books }

class SearchRow internal constructor(val category: SearchCategory, val works: List<WorkSummary>)
