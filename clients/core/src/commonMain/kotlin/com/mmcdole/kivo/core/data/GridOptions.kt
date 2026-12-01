package com.mmcdole.kivo.core.data

import com.mmcdole.kivo.core.display.Display

/** What a library lists: its works, its collections, or an audiobooks library's authors or book series; [value] names it where it's saved. */
enum class LibraryTab(val value: String) {
    Titles("titles"),
    Collections("collections"),
    Authors("authors"),
    BookSeries("bookSeries"),
    ;

    companion object {
        /** The tab [value] names; null for none or one this version doesn't know. */
        fun of(value: String?): LibraryTab? = entries.firstOrNull { it.value == value }
    }
}

/** A library grid's sort: a sortable field of a work query, by [value], in its own direction. */
enum class GridSort(val value: String) {
    Title("title"),
    AddedAt("addedAt"),
    LastEpisodeAddedAt("lastEpisodeAddedAt"),
    ReleaseDate("releaseDate"),
    Rating("rating"),
    Runtime("runtimeMs"),
    LastPlayedAt("lastPlayedAt"),
    Author("author"),
    ;

    override fun toString(): String = value

    companion object {
        /** The sort [value] names; null for none or one this version doesn't know. */
        fun of(value: String?): GridSort? = entries.firstOrNull { it.value == value }
    }
}

/** How far the user is through a work, as a work query's `playState` field names it by [value]. */
enum class WorkPlayState(val value: String) {
    Unplayed("unplayed"),
    InProgress("inProgress"),
    Played("played"),
    ;

    override fun toString(): String = value

    companion object {
        /** The state [value] names; null for none or one this version doesn't know. */
        fun of(value: String?): WorkPlayState? = entries.firstOrNull { it.value == value }
    }
}

/** A video's dynamic range, as a work query's `dynamicRange` field names it by [value]: `hdr` is any HDR format. */
enum class DynamicRange(val value: String) {
    Hdr("hdr"),
    DolbyVision("dolbyVision"),
    ;

    override fun toString(): String = value

    companion object {
        /** The range [value] names; null for none or one this version doesn't know. */
        fun of(value: String?): DynamicRange? = entries.firstOrNull { it.value == value }
    }
}

/** A dynamic range in words: "HDR" or "Dolby Vision". */
fun Display.dynamicRange(range: DynamicRange): String =
    if (range == DynamicRange.DolbyVision) "Dolby Vision" else "HDR"
