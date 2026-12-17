package com.mmcdole.kivo.android.settings

import com.mmcdole.kivo.android.main.tvLibraries
import watch.kivo.player.api.models.HomeLayoutRow
import watch.kivo.player.api.models.HomeRowKind
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.LibraryRef
import kotlin.test.Test
import kotlin.test.assertEquals

private fun library(id: String, kind: LibraryKind = LibraryKind.Movies) = Library(id, id, pinned = true, kind = kind, workCount = 0)

class SettingsTest {
    @Test
    fun groupsAreInSettingsOrder() {
        assertEquals(
            listOf("Account", "Home", "Libraries", "Playback", "Audio", "Subtitles", "Quality", "Display", "About"),
            SettingsGroup.entries.map { it.name },
        )
    }

    @Test
    fun displayIsListedOnlyWhereTheSystemDoesntMatchFrameRates() {
        assertEquals(SettingsGroup.entries, settingsGroups(systemMatches = false))
        assertEquals(SettingsGroup.entries - SettingsGroup.Display, settingsGroups(systemMatches = true))
    }

    @Test
    fun movingARowPassesOverTheOnesTheTvDoesntList() {
        val watching = HomeLayoutRow("continueWatching", HomeRowKind.ContinueWatching, true)
        val listening = HomeLayoutRow("continueListening", HomeRowKind.ContinueListening, true)
        val shows = HomeLayoutRow("recentlyAdded:shows", HomeRowKind.RecentlyAdded, true, LibraryRef("shows", "Shows", LibraryKind.Shows))
        val all = listOf(watching, listening, shows)

        assertEquals(listOf(shows, listening, watching), movedRow(all, tvHomeRows(all), "recentlyAdded:shows", -1))
        assertEquals(all, movedRow(all, tvHomeRows(all), "continueWatching", -1))
    }

    @Test
    fun movingALibraryPassesOverTheOnesTheTvDoesntList() {
        val all = listOf(library("movies"), library("books", LibraryKind.Audiobooks), library("shows", LibraryKind.Shows), library("home", LibraryKind.Videos))

        val up = moved(all, "shows", -1)
        assertEquals(listOf("shows", "books", "movies", "home"), up.map { it.id })
        assertEquals(listOf("shows", "movies", "home"), tvLibraries(up).map { it.id })

        assertEquals(listOf("movies", "books", "home", "shows"), moved(all, "shows", 1).map { it.id })
    }

    @Test
    fun movingPastEitherEndChangesNothing() {
        val all = listOf(library("books", LibraryKind.Audiobooks), library("movies"), library("shows", LibraryKind.Shows))
        assertEquals(all, moved(all, "movies", -1))
        assertEquals(all, moved(all, "shows", 1))
    }
}
