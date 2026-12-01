package com.mmcdole.kivo.core.display

import com.mmcdole.kivo.api.models.MovieInfo
import com.mmcdole.kivo.api.models.WorkSummary

/** Shared card title and progress math for [WorkSummary] across Android and Apple. */
object WorkCards {
    /** A work's title with its movie edition ("Blade Runner · Final Cut") when named. */
    fun labelledTitle(title: String, movie: MovieInfo?): String =
        movie?.edition?.let { "$title · $it" } ?: title

    /** Where the user is in [work] in milliseconds; null unless it's in progress (position > 0 and not marked played). */
    fun resumeMs(work: WorkSummary): Long? {
        val state = work.userState ?: return null
        val position = state.positionMs ?: return null
        if (position <= 0 || state.played) return null
        return position.toLong()
    }

    /** Played progress of [work], 0f to 1f, while in progress; null otherwise. */
    fun progress(work: WorkSummary): Float? {
        val position = resumeMs(work) ?: return null
        val duration = work.durationMs ?: return null
        if (duration <= 0) return null
        return (position.toFloat() / duration).coerceIn(0f, 1f)
    }
}
