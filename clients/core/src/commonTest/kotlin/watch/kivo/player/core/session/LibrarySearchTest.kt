package watch.kivo.player.core.session

import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.SearchResults
import watch.kivo.player.api.models.SearchSection
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class LibrarySearchTest {
    private val empty = SearchResults(emptyList(), emptyList(), emptyList(), emptyList())

    @Test
    fun typingCancelsOldWorkAndKeepsTheLastAnswerUntilCleared() = runTest {
        val calls = mutableListOf<String>()
        var cancelled = false
        val search = LibrarySearch("first", immediate = true) { query, _, _ ->
            calls += query
            if (query == "pending") try { awaitCancellation() } finally { cancelled = true }
            empty
        }
        val states = mutableListOf<SearchState>()
        search.states.onEach { states += it }.launchIn(backgroundScope)
        runCurrent()
        search.setQuery("p")
        advanceTimeBy(200)
        search.setQuery(" pending ")
        advanceTimeBy(349)
        assertEquals(listOf("first"), calls)
        advanceTimeBy(1)
        runCurrent()
        assertTrue(states.last().searching)
        assertEquals("first", states.last().answer?.query)
        search.setQuery("   ")
        runCurrent()
        assertTrue(cancelled)
        assertNull(states.last().answer)
    }

    @Test
    fun retryIsImmediateAndReturningReusesTheAnswer() = runTest {
        var attempts = 0
        val search = LibrarySearch("test", immediate = true) { _, _, _ ->
            if (++attempts == 1) error("offline")
            empty
        }
        assertNotNull(search.states.first { it.answer != null }.answer?.problem)
        search.retry()
        search.states.first { it.answer?.results != null }
        assertEquals(empty, search.states.first().answer?.results)
        assertEquals(2, attempts)
        assertEquals(0L, testScheduler.currentTime)
    }

    @Test
    fun rowsFollowCategoryOrderAndPreserveRelevanceWithinEachRow() {
        val works = listOf(WorkKind.Video, WorkKind.Book, WorkKind.Movie, WorkKind.Video).mapIndexed { index, kind ->
            WorkSummary("$index", kind, "Work", MatchState.Matched, true, WorkImages())
        }
        val rows = SearchAnswer("work", empty.copy(sections = listOf("book", "video", "movie").map { SearchSection(it, false) }, works = works)).rows
        assertEquals(listOf(SearchCategory.Books, SearchCategory.Videos, SearchCategory.Movies), rows.map { it.category })
        assertEquals(listOf("0", "3"), rows[1].works.map { it.id })
    }

    @Test
    fun seeAllPagesOnlyTheChosenKindAndBackRestoresThePreview() = runTest {
        fun movie(id: String) = WorkSummary(id, WorkKind.Movie, id, MatchState.Matched, true, WorkImages())
        val preview = empty.copy(
            sections = listOf(SearchSection("movie", true), SearchSection("video", false)),
            works = listOf(movie("1"), movie("2"), movie("v").copy(kind = WorkKind.Video)),
        )
        val requests = mutableListOf<Pair<String?, Int>>()
        val model = LibrarySearch("dune", immediate = true) { _, kind, offset ->
            requests += kind to offset
            when (requests.size) {
                1 -> preview
                2 -> error("offline")
                3 -> empty.copy(sections = listOf(SearchSection("movie", true)), works = listOf(movie("2"), movie("3")))
                else -> empty
            }
        }
        val states = mutableListOf<SearchState>()
        model.states.onEach { states += it }.launchIn(backgroundScope)
        runCurrent()
        model.showAll(SearchCategory.Movies)
        model.showAll(SearchCategory.Movies)
        runCurrent()
        assertNotNull(states.last().answer?.problem)
        assertEquals(2, states.last().answer?.rows?.single()?.works?.size)
        model.retry()
        runCurrent()
        assertEquals(listOf("1", "2", "3"), states.last().answer?.rows?.single()?.works?.map { it.id })
        model.showAll(SearchCategory.Movies)
        runCurrent()
        assertEquals(false, states.last().answer?.rows?.single()?.hasMore)
        model.showPreview()
        runCurrent()
        assertEquals(preview, states.last().answer?.results)
        assertNull(states.last().category)
        assertEquals(listOf(null to 0, "movie" to 2, "movie" to 2, "movie" to 4), requests)
    }
}
