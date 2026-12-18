package com.mmcdole.kivo.android.mobile.app

import androidx.annotation.Keep
import androidx.annotation.StringRes
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.automirrored.outlined.List
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.VideoLibrary
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.ui.WorkAction
import com.mmcdole.kivo.android.mobile.ui.perform
import com.mmcdole.kivo.android.mobile.ui.WorkMenu
import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.downloads.DownloadItem
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.session.SessionWorkActions
import kotlinx.serialization.Serializable

// The phone's destinations, type-safe: each tab is a graph with its first
// screen, and the pages any tab opens sit beside them, on the back stack of
// the tab that opened them.

@Serializable data object HomeTab

@Serializable data object LibrariesTab

@Serializable data object ListsTab

@Serializable data object DownloadsTab

@Serializable data object SearchTab

@Serializable data object HomeRoute

@Serializable data object LibrariesRoute

@Serializable data object ListsRoute

@Serializable data object DownloadsRoute

@Serializable data object SearchRoute

/** A library's grid; with [sort], a one-off view in that sort that leaves the saved one alone. */
@Serializable data class LibraryRoute(val id: String, val sort: String? = null)

/** A work's page; a series' opens on the season [seasonId] or [seasonNumber] names, as Go to series asks. */
@Serializable data class WorkRoute(val id: String, val seasonId: String? = null, val seasonNumber: Int? = null)

@Serializable data class CollectionRoute(val id: String)

@Serializable data class PersonRoute(val id: String)

@Serializable data class BookSeriesRoute(val id: String)

/** A list as a grid; [name] shows until the list is read, as it can change. */
@Serializable data class ListRoute(val id: String, val name: String)

/** The smart list builder, on a saved list's query with [listId], or a new list's starting [name] and [query], as JSON. */
@Serializable data class SmartListBuilderRoute(val listId: String? = null, val name: String = "", val query: String? = null)

/**
 * The video player, full screen: [workId] from where it was left, from the
 * start, or from [positionMs]; with the version and tracks a work's page
 * chose, or the server's where they're null; from its download [downloadId]
 * on the phone rather than the server, when it's given.
 */
@Serializable data class PlayerRoute(
    val workId: String,
    val fromStart: Boolean = false,
    val versionId: String? = null,
    val audioTrackId: String? = null,
    val subtitleTrackId: String? = null,
    val downloadId: String? = null,
    val positionMs: Long? = null,
) {
    constructor(choice: PlayChoice, fromStart: Boolean = false) : this(choice.workId, fromStart, choice.versionId, choice.audioTrackId, choice.subtitleTrackId)

    /** What it plays: the route keeps the choice's fields, as a route is saved by them. */
    val choice: PlayChoice get() = PlayChoice(workId, versionId, audioTrackId, subtitleTrackId)

    /** Where it starts; null for where it was left. */
    val startMs: Long? get() = positionMs ?: if (fromStart) 0 else null
}

/** A show's downloaded episodes. */
@Serializable data class ShowDownloadsRoute(val seriesId: String, val title: String)

/** The remote for what plays on the TV, full screen. */
@Serializable data object CastRemoteRoute

/** Link a device; with [link], the code a `kivo://link` link carries. */
@Serializable data class LinkDeviceRoute(val link: String? = null)

/** A page of Settings; kept by name, as its route names it. */
@Keep
enum class SettingsPage { Account, Devices, ChangePassword, Playback, Audio, Subtitles, Quality, Downloads, Home, Libraries, About }

@Serializable data class SettingsPageRoute(val page: SettingsPage)

/** The book playing, full screen over the tabs. */
@Serializable data object NowPlayingRoute

@Serializable data object SettingsRoute

@Serializable data object CreditsRoute

@Serializable data object LicensesRoute

@Serializable data class LicenseRoute(val id: String)

/** The navigation suite's destinations, each with its own back stack. */
enum class Tab(val graph: Any, val root: Any, @param:StringRes val label: Int, val icon: ImageVector, val selectedIcon: ImageVector) {
    Home(HomeTab, HomeRoute, R.string.mobile_tab_home, Icons.Outlined.Home, Icons.Filled.Home),
    Libraries(LibrariesTab, LibrariesRoute, R.string.mobile_tab_libraries, Icons.Outlined.VideoLibrary, Icons.Filled.VideoLibrary),
    Lists(ListsTab, ListsRoute, R.string.mobile_tab_lists, Icons.AutoMirrored.Outlined.List, Icons.AutoMirrored.Filled.List),
    Downloads(DownloadsTab, DownloadsRoute, R.string.mobile_tab_downloads, Icons.Outlined.Download, Icons.Filled.Download),
    Search(SearchTab, SearchRoute, R.string.mobile_tab_search, Icons.Outlined.Search, Icons.Filled.Search),
}

/**
 * Where the screens go, over the app's navigation: pages pushed on the
 * current tab's back stack, the tabs, and back. A video plays its download
 * when [readyDownload] has one ready, and on the TV instead while one is
 * connected ([cast] taking it, which opens the remote).
 */
class MobileNav(
    private val nav: NavHostController,
    private val playBook: (workId: String, fromStart: Boolean) -> Unit = { _, _ -> },
    private val readyDownload: (workId: String) -> String? = { null },
    private val cast: (PlayerRoute) -> Boolean = { false },
    tabState: MutableState<Tab> = mutableStateOf(Tab.Home),
) {
    /** The tab showing: the one chosen last, or the one whose first screen back has come to. */
    var tab by tabState
        private set

    /** The work whose Add to List chooser is open. */
    var addingToList by mutableStateOf<String?>(null)
        private set

    fun addToList(work: WorkSummary) {
        addingToList = work.id
    }

    fun closeAddToList() {
        addingToList = null
    }

    /** Follows the back stack to [entry]: a tab's first screen is that tab's, as back from another tab's first screen comes Home. */
    fun follow(entry: NavBackStackEntry?) {
        val destination = entry?.destination ?: return
        Tab.entries.firstOrNull { destination.hasRoute(it.root::class) }?.let { tab = it }
    }

    fun open(route: Any) = nav.navigate(route)

    fun openWork(work: WorkSummary) = open(WorkRoute(work.id))

    /** An episode's series, on the episode's season. */
    fun openSeries(episode: EpisodeInfo) = open(WorkRoute(episode.seriesId, episode.seasonId, episode.seasonNumber))

    /** Plays a video from the server in the player, with the version and tracks a work's page chose. */
    fun play(choice: PlayChoice, fromStart: Boolean = false) = play(PlayerRoute(choice, fromStart))

    /** Plays [route] in the player, or on the TV while one is connected, its remote opening. */
    fun play(route: PlayerRoute) {
        if (cast(route)) open(CastRemoteRoute) else open(route)
    }

    /** Plays [work]: a book in the book player, which the mini player shows; a video from its download when it's ready, else from the server. */
    fun play(work: WorkSummary, fromStart: Boolean = false) {
        if (work.kind == WorkKind.Book) playBook(work.id, fromStart) else play(PlayerRoute(work.id, fromStart, downloadId = readyDownload(work.id)))
    }

    /** Plays a ready download from its files: a book in the book player, a video in the player. */
    fun playDownload(item: DownloadItem) {
        if (item.kind == WorkKind.Book) playBook(item.workId, false) else play(PlayerRoute(item.workId, downloadId = item.id))
    }

    /** [route] in Now Playing's place, as Go to book opens the book's page. */
    fun replaceNowPlaying(route: Any) = nav.navigate(route) {
        popUpTo<NowPlayingRoute> { inclusive = true }
    }

    /** The player in the cast remote's place, carrying on here from where the TV was. */
    fun replaceCastRemote(route: PlayerRoute) = nav.navigate(route) {
        popUpTo<CastRemoteRoute> { inclusive = true }
    }

    /** The cast remote in the player's place, as the play here carries on on a TV. */
    fun replacePlayerWithRemote() = nav.navigate(CastRemoteRoute) {
        popUpTo<PlayerRoute> { inclusive = true }
    }

    /** [route] in the player's place: the next episode's player, or the series' page after its last. */
    fun replacePlayer(route: Any) = nav.navigate(route) {
        popUpTo<PlayerRoute> { inclusive = true }
    }

    /** [route] in the smart list builder's place: the list just made. */
    fun replaceBuilder(route: Any) = nav.navigate(route) {
        popUpTo<SmartListBuilderRoute> { inclusive = true }
    }

    fun back() {
        nav.popBackStack()
    }

    /**
     * Shows [tab] with its back stack as it was left, keeping the one left;
     * the tab showing goes back to its first screen.
     */
    fun select(tab: Tab) {
        if (tab == this.tab) {
            nav.popBackStack(tab.root, inclusive = false)
            return
        }
        this.tab = tab
        nav.navigate(tab.graph) {
            popUpTo(nav.graph.findStartDestination().id) { saveState = true }
            launchSingleTop = true
            restoreState = true
        }
    }

    fun allLibraries() {
        if (tab != Tab.Libraries) select(Tab.Libraries)
        nav.popBackStack(LibrariesRoute, inclusive = false)
    }

    /** Replace the previous grid so Back always returns to the library list. */
    fun openLibrary(libraryId: String) {
        allLibraries()
        open(LibraryRoute(libraryId))
    }
}

/** Handles navigation and sends title changes to [workActions]. */
fun MobileNav.handle(action: WorkAction, menu: WorkMenu, workActions: SessionWorkActions) {
    val work = menu.work
    when (action) {
        WorkAction.Play -> play(work)
        WorkAction.PlayFromStart -> play(work, fromStart = true)
        WorkAction.GoToSeries -> work.episode?.let(::openSeries)
        WorkAction.AddToList -> addToList(work)
        WorkAction.RemoveFromList -> menu.list?.let { workActions.setOnList(it.id, work.id, on = false) }
        else -> workActions.perform(action, work)
    }
}
