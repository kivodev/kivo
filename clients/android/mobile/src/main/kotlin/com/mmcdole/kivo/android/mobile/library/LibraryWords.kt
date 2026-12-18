package com.mmcdole.kivo.android.mobile.library

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import com.mmcdole.kivo.android.mobile.R
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.core.catalog.DynamicRange
import watch.kivo.player.core.catalog.FilterGroupKind
import watch.kivo.player.core.catalog.GridFilter
import watch.kivo.player.core.catalog.GridSort
import watch.kivo.player.core.catalog.LibraryTab
import watch.kivo.player.core.catalog.WorkPlayState
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.session.GridEmptyCase
import watch.kivo.player.core.session.LibraryGridState

/** A filter that's on, as its chip names it. */
@Composable
internal fun chipName(filter: GridFilter, books: Boolean): String = when (filter) {
    is GridFilter.Narrator -> filter.name?.let { stringResource(R.string.mobile_narrated_by, it) } ?: stringResource(R.string.mobile_narrator)
    else -> valueName(filter, books)
}

/** A value to filter by, as the sheet names it. */
@Composable
internal fun valueName(filter: GridFilter, books: Boolean): String = when (filter) {
    is GridFilter.Played -> playedName(filter.state, books)
    is GridFilter.Genre -> filter.name
    is GridFilter.ContentRating -> filter.name
    is GridFilter.Decade -> decadeName(filter.year)
    is GridFilter.Resolution -> resolutionName(filter.resolution)
    is GridFilter.DynamicRange -> dynamicRangeName(filter.range)
    is GridFilter.Narrator -> filter.name.orEmpty()
}

@Composable
internal fun groupName(group: FilterGroupKind, books: Boolean): String = stringResource(
    when (group) {
        FilterGroupKind.WatchStatus -> if (books) R.string.mobile_listening_status else R.string.mobile_watch_status
        FilterGroupKind.Decade -> R.string.mobile_decade
        FilterGroupKind.Genre -> R.string.mobile_genre
        FilterGroupKind.ContentRating -> R.string.mobile_content_rating
        FilterGroupKind.Quality -> R.string.mobile_quality
        FilterGroupKind.Narrator -> R.string.mobile_narrator
    },
)

/** "1990s". */
@Composable
private fun decadeName(decade: Int) = stringResource(R.string.mobile_decade_label, decade)

@Composable
internal fun tabName(tab: LibraryTab, kind: LibraryKind?): String = stringResource(
    when (tab) {
        LibraryTab.Titles -> when (kind) {
            LibraryKind.Movies -> R.string.mobile_tab_movies
            LibraryKind.Shows -> R.string.mobile_tab_shows
            LibraryKind.Audiobooks -> R.string.mobile_tab_books
            else -> R.string.mobile_tab_videos
        }
        LibraryTab.Collections -> R.string.mobile_collections
        LibraryTab.Authors -> R.string.mobile_authors
        LibraryTab.BookSeries -> R.string.mobile_series
    },
)

/** "1,996 movies", "5 collections". */
@Composable
internal fun countLine(total: Int, state: LibraryGridState): String {
    val plural = when (state.tab) {
        LibraryTab.Collections -> R.plurals.mobile_count_collections
        LibraryTab.Authors -> R.plurals.mobile_count_authors
        LibraryTab.BookSeries -> R.plurals.mobile_count_series
        LibraryTab.Titles -> when (state.library?.kind) {
            LibraryKind.Movies -> R.plurals.mobile_count_movies
            LibraryKind.Shows -> R.plurals.mobile_count_shows
            LibraryKind.Audiobooks -> R.plurals.mobile_count_books
            else -> R.plurals.mobile_count_videos
        }
    }
    return pluralStringResource(plural, total, total)
}

/** "No unwatched movies" for the watch status alone, else "No movies match these filters". */
@Composable
internal fun emptyFiltered(state: LibraryGridState): String {
    val noun = stringResource(
        when (state.library?.kind) {
            LibraryKind.Movies -> R.string.mobile_noun_movies
            LibraryKind.Shows -> R.string.mobile_noun_shows
            LibraryKind.Audiobooks -> R.string.mobile_noun_books
            else -> R.string.mobile_noun_videos
        },
    )
    val played = state.filters.played
    return if (played != null && state.emptyCase == GridEmptyCase.WatchStatus) {
        val books = state.library?.kind == LibraryKind.Audiobooks
        val name = stringResource(
            when (played) {
                WorkPlayState.Unplayed -> if (books) R.string.mobile_state_unstarted else R.string.mobile_state_unwatched
                WorkPlayState.InProgress -> R.string.mobile_state_in_progress
                else -> if (books) R.string.mobile_state_finished else R.string.mobile_state_watched
            },
        )
        stringResource(R.string.mobile_empty_played, name, noun)
    } else {
        stringResource(R.string.mobile_empty_filters, noun)
    }
}

@Composable
internal fun playedName(played: WorkPlayState?, books: Boolean): String = stringResource(
    when (played) {
        null -> R.string.mobile_all
        WorkPlayState.Unplayed -> if (books) R.string.mobile_not_started else R.string.mobile_unwatched
        WorkPlayState.InProgress -> R.string.mobile_in_progress
        else -> if (books) R.string.mobile_finished else R.string.mobile_watched
    },
)

@Composable
internal fun sortName(sort: GridSort?) = stringResource(
    when (sort) {
        GridSort.AddedAt -> R.string.mobile_sort_added
        GridSort.LastEpisodeAddedAt -> R.string.mobile_sort_last_episode_added
        GridSort.ReleaseDate -> R.string.mobile_sort_release
        GridSort.Rating -> R.string.mobile_sort_rating
        GridSort.Runtime -> R.string.mobile_sort_runtime
        GridSort.LastPlayedAt -> R.string.mobile_sort_last_played
        GridSort.Author -> R.string.mobile_sort_author
        else -> R.string.mobile_sort_title
    },
)

@Composable
internal fun sortDirection(sort: GridSort?) = stringResource(
    when (sort) {
        GridSort.Rating -> R.string.mobile_highest_first
        GridSort.AddedAt, GridSort.LastEpisodeAddedAt, GridSort.ReleaseDate -> R.string.mobile_newest_first
        GridSort.Runtime -> R.string.mobile_shortest_first
        GridSort.LastPlayedAt -> R.string.mobile_most_recent_first
        else -> R.string.mobile_a_to_z
    },
)

/** The sort in a word or two, for the count line: "A–Z", "Recently added". */
@Composable
internal fun sortShort(sort: GridSort?) = stringResource(
    when (sort) {
        GridSort.AddedAt -> R.string.mobile_sort_short_added
        GridSort.LastEpisodeAddedAt -> R.string.mobile_sort_last_episode_added
        GridSort.ReleaseDate -> R.string.mobile_sort_short_release
        GridSort.Rating -> R.string.mobile_sort_short_rating
        GridSort.Runtime -> R.string.mobile_sort_short_runtime
        GridSort.LastPlayedAt -> R.string.mobile_sort_short_last_played
        GridSort.Author -> R.string.mobile_sort_author
        else -> R.string.mobile_sort_short_title
    },
)

private fun resolutionName(r: Resolution) = Display.resolution(r)

@Composable
private fun dynamicRangeName(range: DynamicRange) = stringResource(if (range == DynamicRange.DolbyVision) R.string.mobile_dolby_vision else R.string.mobile_hdr)
