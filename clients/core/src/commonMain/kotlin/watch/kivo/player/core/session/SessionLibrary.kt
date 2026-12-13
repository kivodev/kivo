package watch.kivo.player.core.session

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import kotlin.concurrent.Volatile
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.onEach
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import watch.kivo.player.api.models.BookSeries
import watch.kivo.player.api.models.Collection
import watch.kivo.player.api.models.CollectionSummary
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.Person
import watch.kivo.player.api.models.PersonRef
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkQueryRequest
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.api.result
import watch.kivo.player.core.Load
import watch.kivo.player.core.catalog.DynamicRange
import watch.kivo.player.core.catalog.GridQuery
import watch.kivo.player.core.catalog.GridSort
import watch.kivo.player.core.catalog.LibraryFilters
import watch.kivo.player.core.catalog.LibraryTab
import watch.kivo.player.core.catalog.SeasonRef
import watch.kivo.player.core.catalog.SmartLists
import watch.kivo.player.core.kivoJson
import watch.kivo.player.core.quietly
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.server.ServerConnection

/** Browsing, search and detail pages. Reads can show cached cards while the server responds. */
class SessionLibrary internal constructor(
    private val connection: ServerConnection,
    private val invalidations: Flow<Invalidation>,
    private val seen: Known,
    private val myListId: Flow<String?>,
    private val scope: CoroutineScope,
    private val preferences: DataStore<Preferences>,
    private val savedGrids: SavedGrids,
) {
    private val reachability = connection.reachability
    private val librariesKey = stringPreferencesKey("kivo.libraries.${connection.serverId}")

    /** Asks for the user's libraries again, beside the live events. */
    private val libraryRereads = MutableSharedFlow<Invalidation>(extraBufferCapacity = 1)

    /** The user's libraries as last read or kept, for a library's grid to open knowing its kind. */
    @Volatile
    private var lastLibraries: List<Library> = emptyList()

    /**
     * The libraries the user sees, in their order, read again as they change
     * and on [rereadLibraries]; as last read on this device at once, so they
     * show before the server answers.
     */
    fun libraries(): Flow<Load<List<Library>>> = flow {
        val stream = refreshing(merge(invalidations, libraryRereads), { it is Invalidation.LibraryChanged }) {
            connection.libraries.listLibraries().result().items
        }.onEach(::keepLibraries)
        emitAll(reachability.load(stream, quietly { keptLibraries() }).onEach { load -> load.getOrNull()?.let { lastLibraries = it } })
    }

    /**
     * Reads the user's libraries again, for a change the live events don't
     * announce, such as a pin changed elsewhere; [SessionAccount.setLibraries]
     * does it too.
     */
    fun rereadLibraries() {
        libraryRereads.tryEmit(Invalidation.Everything)
    }

    /** A work's page; as read earlier in the session at once, when it was. */
    fun work(id: String): Flow<Load<WorkDetail>> = flow {
        val cached = seen.work(id)
        // An episode's event names only the episode, but can change its series' Next Up.
        // Keep events during the initial read until we know what this page shows.
        var mayBeSeries = cached == null || cached.series != null
        val stream = refreshing(invalidations, {
            it.concerns(id) || it == Invalidation.ListsChanged || (mayBeSeries && it is Invalidation.UserStateChanged)
        }) {
            connection.works.getWork(id).result().also { mayBeSeries = it.series != null }
        }.onEach(seen::read)
        emitAll(reachability.load(stream, cached))
    }

    /**
     * What the session has read of a work, from its summary in any list read
     * lately or its page, for the page to show at once while [work] reads
     * the rest; null when it has read neither.
     */
    fun known(id: String): WorkSummary? = seen.summary(id)

    /** A person's name and photo, as the lists and pages read lately named them; null when none did. */
    fun knownPerson(id: String): Heading? = seen.personHeading(id)

    /** A book series' name and cover, as the lists and pages read lately named it; null when none did. */
    fun knownBookSeries(id: String): Heading? = seen.bookSeriesHeading(id)

    /** A collection's card, as the grids and pages read lately showed it; null when none did. */
    fun knownCollection(id: String): CollectionSummary? = seen.collectionCard(id)

    /** A person's page, for a search result, a credit or an author of a library's. */
    fun person(id: String): Flow<Load<Person>> = flow {
        val stream = refreshing(invalidations, { it.touchesBooks() }) {
            connection.works.getPerson(id).result()
        }.onEach(seen::read)
        emitAll(reachability.load(stream, seen.person(id)))
    }

    /** A book series' page, for a book's series or a library's. */
    fun bookSeries(id: String): Flow<Load<BookSeries>> = flow {
        val stream = refreshing(invalidations, { it.touchesBooks() }) {
            connection.works.getBookSeries(id).result()
        }.onEach(seen::read)
        emitAll(reachability.load(stream, seen.bookSeries(id)))
    }

    /** A collection's page with its root works; as read earlier in the session at once, when it was. */
    fun collection(id: String): Flow<Load<Collection>> = flow {
        val stream = refreshing(invalidations, { it is Invalidation.LibraryChanged || it is Invalidation.UserStateChanged }) {
            connection.works.getCollection(id).result()
        }.onEach(seen::read)
        emitAll(reachability.load(stream, seen.collection(id)))
    }

    /** A series' seasons or a season's episodes. */
    fun children(workId: String): Flow<Load<List<WorkSummary>>> = reachability.load(
        refreshing(invalidations, { it is Invalidation.LibraryChanged || it is Invalidation.UserStateChanged || it.concerns(workId) }) {
            connection.works.listWorkChildren(workId).result().items
        }.onEach(seen::read),
    )

    /**
     * A work's page, shown at once from [card], the card it was opened
     * from, else from what the session has read of it; a series' opens on
     * the season [openOn] names, as Go to series asks.
     */
    @DefaultArgumentInterop.Enabled
    fun workPage(id: String, card: WorkSummary? = null, openOn: SeasonRef? = null): WorkPage = WorkPage(
        id,
        card,
        openOn,
        WorkPageReads(
            work = ::work,
            children = ::children,
            known = ::known,
            myListId = myListId,
            retryNow = reachability::retryNow,
        ),
        scope,
    )

    /**
     * [libraryId]'s grid as this device last left it: its tab, sort and
     * filters, kept as they change; or with [oneOffSort], as from Recently
     * Added's heading, its works in that sort with no filters, keeping none
     * of what's chosen. With [settleMs], the pages asked for are read once
     * the grid has held still that long, as a touch screen's does after a
     * fling; with none they're read at once.
     */
    @DefaultArgumentInterop.Enabled
    fun libraryGrid(libraryId: String, oneOffSort: GridSort? = null, settleMs: Long = 0): LibraryGrid = LibraryGrid(
        libraryId,
        oneOffSort,
        lastLibraries.firstOrNull { it.id == libraryId },
        libraries(),
        reachability.load(libraryFilters(libraryId)),
        savedGrids,
        { tab, query -> libraryPager(tab, query, settleMs) },
        scope,
    )

    /** The grid of [tab] of [query]'s library: its works for [query], or its collections, authors or book series by name, each read again in place as the library changes. */
    private fun libraryPager(tab: LibraryTab, query: GridQuery, settleMs: Long): GridPager {
        val libraryId = query.libraryId
        val changes = gridChanges(libraryId)
        return when (tab) {
            LibraryTab.Titles -> paged("works $query", changes, settleMs) { offset, limit ->
                gridWorksPage(query, libraryKind(libraryId), offset, limit).let { GridPage(it.items.map(GridItem::Work), it.total, it.letters) }
            }
            LibraryTab.Collections -> paged("collections $libraryId", changes, settleMs) { offset, limit ->
                connection.libraries.listLibraryCollections(libraryId, offset.takeIf { it > 0 }, limit).result()
                    .let { GridPage(it.items.map(GridItem::Collection), it.total, it.letters) }
            }
            LibraryTab.Authors -> paged("authors $libraryId", changes, settleMs) { offset, limit ->
                connection.libraries.listLibraryAuthors(libraryId, offset.takeIf { it > 0 }, limit).result()
                    .let { GridPage(it.items.map(GridItem::Author), it.total, it.letters) }
            }
            LibraryTab.BookSeries -> paged("bookSeries $libraryId", changes, settleMs) { offset, limit ->
                connection.libraries.listLibraryBookSeries(libraryId, offset.takeIf { it > 0 }, limit).result()
                    .let { GridPage(it.items.map(GridItem::BookSeries), it.total, it.letters) }
            }
        }
    }

    internal suspend fun gridWorksPage(query: GridQuery, libraryKind: LibraryKind?, offset: Int, limit: Int): WorkSummaryPage =
        connection.works.queryWorks(
            WorkQueryRequest(SmartLists.gridQuery(query, libraryKind), library = query.libraryId, offset = offset.takeIf { it > 0 }, limit = limit),
        ).result()

    internal fun libraryFilters(libraryId: String): Flow<LibraryFilters> =
        refreshing(invalidations, { it is Invalidation.WorkChanged || (it is Invalidation.LibraryChanged && libraryId in it.libraryIds) }) {
            val kind = lastLibraries.firstOrNull { it.id == libraryId }?.kind
            coroutineScope {
                val fields = if (kind == LibraryKind.Audiobooks) AUDIOBOOK_FILTER_FIELDS else FILTER_FIELDS
                val values = fields.map { field -> async { fieldValues(field, libraryId) } }
                val narrators = if (kind == null || kind == LibraryKind.Audiobooks) {
                    async { connection.works.listWorkFieldValues("narrator", library = libraryId).result().items }
                } else {
                    null
                }
                val collections = if (kind != LibraryKind.Audiobooks) {
                    async { connection.libraries.listLibraryCollections(libraryId, null, 1).result().total > 0 }
                } else {
                    null
                }
                val resolved = values.map { it.await() }
                LibraryFilters(
                    resolved[0],
                    resolved[1].mapNotNull { it.toIntOrNull() },
                    resolved.getOrElse(2) { emptyList() },
                    resolved.getOrElse(3) { emptyList() }.map(Resolution::of).filter { it != Resolution.Unknown },
                    resolved.getOrElse(4) { emptyList() }.mapNotNull(DynamicRange::of),
                    narrators?.await()?.map { PersonRef(it.value, it.name) }.orEmpty(),
                    collections?.await() == true,
                )
            }
        }

    internal fun gridChanges(libraryId: String): Flow<Unit> = invalidations
        .filter {
            it == Invalidation.Everything ||
                it is Invalidation.UserStateChanged ||
                it is Invalidation.WorkChanged ||
                (it is Invalidation.LibraryChanged && libraryId in it.libraryIds)
        }
        .map { }

    /** Search results populate the same cache as the grids and detail pages. */
    fun searchScreen(initial: String, limit: Int?, immediate: Boolean): LibrarySearch =
        LibrarySearch(initial, immediate) { query ->
            connection.works.searchWorks(query, limit).result().also(seen::read)
        }

    private suspend fun fieldValues(field: String, libraryId: String): List<String> =
        connection.works.listWorkFieldValues(field, library = libraryId).result().items.map { it.value }

    private suspend fun keptLibraries(): List<Library>? {
        val user = connection.user.value?.id ?: return null
        val stored = preferences.data.first()[librariesKey] ?: return null
        return try {
            kivoJson.decodeFromString(KeptLibraries.serializer(), stored).takeIf { it.userId == user }?.libraries
        } catch (_: SerializationException) {
            null
        }
    }

    private suspend fun libraryKind(libraryId: String): LibraryKind? {
        val library = lastLibraries.firstOrNull { it.id == libraryId }
            ?: keptLibraries()?.firstOrNull { it.id == libraryId }
            ?: connection.libraries.listLibraries().result().items.firstOrNull { it.id == libraryId }
        return library?.kind
    }

    private suspend fun keepLibraries(libraries: List<Library>) {
        val user = connection.user.value?.id ?: return
        quietly {
            preferences.edit { it[librariesKey] = kivoJson.encodeToString(KeptLibraries.serializer(), KeptLibraries(user, libraries)) }
        }
    }

    private fun paged(key: String, changes: Flow<Unit>, settleMs: Long, read: suspend (Int, Int) -> GridPage) =
        GridPager(read, changes, reachability, seen, key, scope, Dispatchers.Default, settleMs)

    private fun Invalidation.concerns(id: String) =
        (this is Invalidation.WorkChanged && workId == id) || (this is Invalidation.UserStateChanged && id in workIds)

    private fun Invalidation.touchesBooks() =
        this is Invalidation.LibraryChanged || this is Invalidation.WorkChanged || this is Invalidation.UserStateChanged
}

@Serializable
private class KeptLibraries(val userId: String, val libraries: List<Library>)

/** The fields of a library's filters, in [LibraryFilters]' order. */
private val FILTER_FIELDS = listOf("genre", "year", "contentRating", "resolution", "dynamicRange")

/** The non-narrator filter fields an audiobooks library uses. */
private val AUDIOBOOK_FILTER_FIELDS = listOf("genre", "year")
