package com.mmcdole.kivo.core.data

import com.mmcdole.kivo.api.models.BookInfo
import com.mmcdole.kivo.api.models.BookSeries
import com.mmcdole.kivo.api.models.BookSeriesRef
import com.mmcdole.kivo.api.models.WorkSummary

/** Shared layout rules for a book's series and a book series page's cards. */
object BookSeriesLayout {
    /** The series a book is mainly in: the one marked primary, else the first. */
    fun primarySeries(book: BookInfo): BookSeriesRef? =
        book.series.firstOrNull { it.primary } ?: book.series.firstOrNull()

    /** The book's position in [seriesId] as written, such as "2" or "1.5". */
    fun positionIn(book: BookInfo, seriesId: String): String? =
        book.series.firstOrNull { it.id == seriesId }?.position

    /** Whether any of [series]'s books has a position, so each card keeps a line for one. */
    fun hasPositions(series: BookSeries): Boolean =
        series.items.any { it.book?.let { book -> positionIn(book, series.id) } != null }

    /** The primary author more than half the books share, whose name the cards leave out; null when none does. */
    fun commonAuthorId(series: BookSeries): String? {
        val best = series.items.mapNotNull { it.book?.authors?.firstOrNull()?.id }
            .groupingBy { it }.eachCount().maxByOrNull { it.value } ?: return null
        return best.key.takeIf { best.value * 2 > series.items.size }
    }

    /** Whether any card names its author: some book's primary author isn't the common one. */
    fun namesAuthors(series: BookSeries): Boolean {
        val common = commonAuthorId(series) ?: return true
        return series.items.any { it.book?.authors?.firstOrNull()?.id != common }
    }

    /** Whether [book]'s card leaves its author line blank: it's by the series' common author. */
    fun byCommonAuthor(series: BookSeries, book: WorkSummary): Boolean {
        val common = commonAuthorId(series) ?: return false
        return book.book?.authors?.firstOrNull()?.id == common
    }
}
