package com.mmcdole.kivo.core.data

import com.mmcdole.kivo.api.models.BookInfo
import com.mmcdole.kivo.api.models.BookSeries
import com.mmcdole.kivo.api.models.BookSeriesRef
import com.mmcdole.kivo.api.models.MatchState
import com.mmcdole.kivo.api.models.PersonRef
import com.mmcdole.kivo.api.models.WorkImages
import com.mmcdole.kivo.api.models.WorkKind
import com.mmcdole.kivo.api.models.WorkSummary
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class BookSeriesTest {
    private val law = BookSeriesRef("s1", "The First Law", primary = true, position = "2")
    private val world = BookSeriesRef("s2", "The World of the First Law", primary = false, position = "5")

    private fun book(id: String, author: String, vararg series: BookSeriesRef) = WorkSummary(
        id = id,
        kind = WorkKind.Book,
        title = id,
        matchState = MatchState.Matched,
        available = true,
        images = WorkImages(),
        book = BookInfo(authors = listOf(PersonRef(author, author)), narrators = emptyList(), series = series.toList()),
    )

    @Test
    fun primarySeriesPrefersMarkedThenFirst() {
        val marked = BookInfo(emptyList(), emptyList(), listOf(world, law))
        assertEquals("s1", BookSeriesLayout.primarySeries(marked)?.id)
        assertEquals("5", BookSeriesLayout.positionIn(marked, "s2"))
        assertNull(BookSeriesLayout.primarySeries(BookInfo(emptyList(), emptyList(), emptyList())))

        val unmarked = BookInfo(emptyList(), emptyList(), listOf(world.copy(primary = false), law.copy(primary = false)))
        assertEquals("s2", BookSeriesLayout.primarySeries(unmarked)?.id)
    }

    @Test
    fun commonAuthorAndPositionsDriveCardLines() {
        val single = BookSeries("s1", "The First Law", listOf(book("b1", "abercrombie", law), book("b2", "abercrombie", law)))
        assertEquals("abercrombie", BookSeriesLayout.commonAuthorId(single))
        assertFalse(BookSeriesLayout.namesAuthors(single))
        assertTrue(BookSeriesLayout.hasPositions(single))

        val guest = book("b3", "guest", law.copy(position = null))
        val mixed = BookSeries("s1", "The First Law", listOf(book("b1", "abercrombie", law), book("b2", "abercrombie", law), guest))
        assertTrue(BookSeriesLayout.namesAuthors(mixed))
        assertTrue(BookSeriesLayout.byCommonAuthor(mixed, mixed.items[0]))
        assertFalse(BookSeriesLayout.byCommonAuthor(mixed, guest))

        val anthology = BookSeries("s9", "Anthology", listOf(book("b1", "a"), book("b2", "b")))
        assertNull(BookSeriesLayout.commonAuthorId(anthology))
        assertTrue(BookSeriesLayout.namesAuthors(anthology))
        assertFalse(BookSeriesLayout.byCommonAuthor(anthology, anthology.items[0]))
        assertFalse(BookSeriesLayout.hasPositions(anthology))
    }
}
