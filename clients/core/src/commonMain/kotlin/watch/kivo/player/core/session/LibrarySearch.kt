package watch.kivo.player.core.session

import watch.kivo.player.api.models.CollectionSummary
import watch.kivo.player.api.models.PersonSummary
import watch.kivo.player.api.models.SearchResults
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
    private val lookup: suspend (String, String?, Int) -> SearchResults,
) {
    private class Request(
        val text: String,
        val immediate: Boolean,
        val category: SearchCategory? = null,
        val previous: SearchResults? = null,
        val offset: Int = 0,
    )
    private val requests = MutableStateFlow(Request(initial, immediate))
    private var preview: SearchAnswer? = null
    private var completed: Request? = null
    private var last: SearchAnswer? = null

    fun setQuery(text: String) {
        if (text != requests.value.text) requests.value = Request(text, immediate = false)
    }

    fun retry() {
        val r = requests.value
        requests.value = Request(r.text, true, r.category, r.previous, r.offset)
    }

    /** Keep the first cards in place. Only fetch the remainder of this kind. */
    fun showAll(category: SearchCategory) {
        val answer = last ?: return
        val current = requests.value
        if (completed !== current || current.text.trim() != answer.query) return
        val row = answer.rows.firstOrNull { it.category == category && it.hasMore } ?: return
        val offset = if (current.category == null) row.items.size else answer.nextOffset
        requests.value = Request(current.text, true, category, row.items, offset)
    }

    fun showPreview() {
        requests.value = Request(requests.value.text, true)
    }

    val states: Flow<SearchState> = requests.transformLatest { request ->
        val text = request.text
        val query = text.trim()
        val category = request.category
        if (query.isEmpty()) preview = null
        val cached = when {
            request === completed -> last
            category == null && preview?.query == query -> preview
            else -> null
        }
        if (query.isEmpty() || cached != null) {
            last = cached
            completed = request
            emit(SearchState(text, cached, category = category))
            return@transformLatest
        }
        if (!request.immediate) {
            emit(SearchState(text, last, searching = last != null))
            delay(350)
        }
        val previous = request.previous
        val shown = previous?.let { SearchAnswer(query, it) } ?: last
        emit(SearchState(text, shown, searching = true, category = category))
        val answer = try {
            val page = lookup(query, category?.kind, request.offset)
            SearchAnswer(query, previous?.append(page) ?: page, nextOffset = request.offset + page.size)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            SearchAnswer(query, previous, problem = RequestProblem.of(e))
        }
        currentCoroutineContext().ensureActive()
        if (category == null && answer.problem == null) preview = answer
        last = answer
        completed = request
        emit(SearchState(text, answer, category = category))
    }
}

data class SearchState(
    val query: String,
    val answer: SearchAnswer? = null,
    val searching: Boolean = false,
    val category: SearchCategory? = null,
)

/** The trimmed query belongs to the displayed results, even while the field changes. */
class SearchAnswer internal constructor(
    val query: String,
    val results: SearchResults? = null,
    val problem: RequestProblem? = null,
    // A scan can move a match across a page boundary. Count server rows before deduplication.
    internal val nextOffset: Int = 0,
) {
    val rows: List<SearchRow> = results?.rows().orEmpty()
}

private fun SearchResults.rows(): List<SearchRow> =
    sections.mapNotNull { section ->
        val category = SearchCategory.entries.find { it.kind == section.kind } ?: return@mapNotNull null
        val items = copy(
            sections = listOf(section),
            works = works.filter { it.kind.value == section.kind },
            people = if (category == SearchCategory.People) people else emptyList(),
            collections = if (category == SearchCategory.Collections) collections else emptyList(),
        )
        SearchRow(category, items, section.hasMore).takeIf { items.size > 0 }
    }

enum class SearchCategory(internal val kind: String) {
    Movies("movie"), Shows("series"), Episodes("episode"), Videos("video"), Books("book"), People("person"), Collections("collection")
}

class SearchRow internal constructor(val category: SearchCategory, internal val items: SearchResults, val hasMore: Boolean) {
    val works: List<WorkSummary> get() = items.works
    val people: List<PersonSummary> get() = items.people
    val collections: List<CollectionSummary> get() = items.collections
}

private val SearchResults.size get() = works.size + people.size + collections.size

private fun SearchResults.append(page: SearchResults) = SearchResults(
    page.sections.ifEmpty { sections.map { it.copy(hasMore = false) } },
    (works + page.works).distinctBy { it.id },
    (people + page.people).distinctBy { it.id },
    (collections + page.collections).distinctBy { it.id },
)
