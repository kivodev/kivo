package watch.kivo.player.core.session

import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.SearchResults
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
    private val empty = SearchResults(emptyList(), emptyList(), emptyList())

    @Test
    fun typingCancelsOldWorkAndKeepsTheLastAnswerUntilCleared() = runTest {
        val calls = mutableListOf<String>()
        var cancelled = false
        val search = LibrarySearch("first", immediate = true) { query ->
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
        val search = LibrarySearch("test", immediate = true) {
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
        val works = listOf(WorkKind.Extra, WorkKind.Book, WorkKind.Movie, WorkKind.Video).mapIndexed { index, kind ->
            WorkSummary("$index", kind, "Work", MatchState.Matched, true, WorkImages())
        }
        val rows = SearchAnswer("work", empty.copy(works = works)).rows
        assertEquals(listOf(SearchCategory.Movies, SearchCategory.Videos, SearchCategory.Books), rows.map { it.category })
        assertEquals(listOf("0", "3"), rows[1].works.map { it.id })
    }
}
