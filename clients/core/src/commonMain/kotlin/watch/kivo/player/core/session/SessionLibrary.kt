package watch.kivo.player.core.session

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import watch.kivo.player.api.check
import watch.kivo.player.api.models.BookSeries
import watch.kivo.player.api.models.Collection
import watch.kivo.player.api.models.CollectionSummary
import watch.kivo.player.api.models.Home
import watch.kivo.player.api.models.HomeRowChange
import watch.kivo.player.api.models.HomeRowInfo
import watch.kivo.player.api.models.HomeRowKind
import watch.kivo.player.api.models.HomeRowsUpdate
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.ListCreate
import watch.kivo.player.api.models.ListMove
import watch.kivo.player.api.models.ListSort
import watch.kivo.player.api.models.ListUpdate
import watch.kivo.player.api.models.ListWorkAdd
import watch.kivo.player.api.models.Person
import watch.kivo.player.api.models.PersonRef
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.SearchResults
import watch.kivo.player.api.models.SmartQuery
import watch.kivo.player.api.models.UserState
import watch.kivo.player.api.models.UserStateUpdate
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkField
import watch.kivo.player.api.models.WorkFieldValue
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.api.models.WorkQueryRequest
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.Load
import watch.kivo.player.core.server.Reachability
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.catalog.DynamicRange
import watch.kivo.player.core.catalog.GridQuery
import watch.kivo.player.core.catalog.GridSort
import watch.kivo.player.core.catalog.LibraryFilters
import watch.kivo.player.core.catalog.LibraryTab
import watch.kivo.player.core.catalog.SeasonRef
import watch.kivo.player.core.catalog.SmartLists
import watch.kivo.player.core.done
import watch.kivo.player.core.kivoJson
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.quietly
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlin.concurrent.Volatile

/**
 * What the session reads of the server's libraries ([KivoSession.library]):
 * Home, the user's libraries and lists, works, people, book series and
 * collections, the grids, search, and the user's marks on works. Each read
 * is a Flow of [Load], read again as the live events say and asked again
 * while the server can't be reached; what it has read lately shows at once
 * ([known]).
 */
class SessionLibrary internal constructor(
    private val connection: ServerConnection,
    private val invalidations: Flow<Invalidation>,
    private val reachability: Reachability,
    private val scope: CoroutineScope,
    private val preferences: DataStore<Preferences>,
    private val savedGrids: SavedGrids,
) {
    val smartListEditor = SmartListEditor(this)

    private val librariesKey = stringPreferencesKey("kivo.libraries.${connection.serverId}")

    /** Asks for the user's libraries again, beside the live events. */
    private val libraryRereads = MutableSharedFlow<Invalidation>(extraBufferCapacity = 1)

    private val seen = Known()

    /** The user's libraries as last read or kept, for a library's grid to open knowing its kind. */
    @Volatile
    private var lastLibraries: List<Library> = emptyList()

    init {
        scope.launch { invalidations.collect(seen::forget) }
    }

    fun home(): Flow<Load<Home>> = reachability.load(
        refreshing(invalidations, { it !is Invalidation.PlayEnded && it != Invalidation.DownloadsChanged }) {
            connection.works.getHome().result()
        }.onEach(seen::read),
    )

    /** Home's rows of one kind, shown or not. */
    fun home(kind: HomeRowKind): Flow<Load<Home>> = reachability.load(
        refreshing(invalidations, { it !is Invalidation.PlayEnded && it != Invalidation.DownloadsChanged }) {
            connection.works.getHome(listOf(kind)).result()
        },
    )

    /** Every row of Home, in order, shown or not, read again as the layout changes. */
    fun homeRows(): Flow<Load<List<HomeRowInfo>>> = reachability.load(
        refreshing(invalidations, { it == Invalidation.HomeChanged || it == Invalidation.ListsChanged || it is Invalidation.LibraryChanged }) {
            connection.works.listHomeRows().result().items
        },
    )

    /**
     * Sets the rows' order and which are shown, rows left out following the
     * listed ones; the layout as the server has it. [homeRows] reads it
     * again from the live event.
     */
    @Throws(CancellationException::class)
    suspend fun setHomeRows(rows: List<HomeRowChange>): Done<List<HomeRowInfo>> =
        done { connection.works.updateHomeRows(HomeRowsUpdate(rows)).result().items }

    /** Forgets the order and hidden rows; the layout as the server has it. */
    @Throws(CancellationException::class)
    suspend fun resetHomeRows(): Done<List<HomeRowInfo>> = done { connection.works.resetHomeRows().result().items }

    /** The user's lists, My List first, read again as they change; [previews] also fills each list's first works and counts each smart list. */
    @DefaultArgumentInterop.Enabled
    fun lists(previews: Boolean = false): Flow<Load<List<WorkList>>> = reachability.load(
        refreshing(invalidations, ::listsMayChange) {
            connection.works.listLists(previews = previews.takeIf { it }).result().items
        }.onEach { lists -> lists.forEach { seen.read(it.items.orEmpty()) } },
    )

    /**
     * A list's works of [kinds], or every kind when null, as a grid, a manual list's in its sort, read again in place
     * as they change; [settleMs] as for [libraryGrid].
     */
    @DefaultArgumentInterop.Enabled
    fun pagedListWorks(listId: String, kinds: List<WorkKind>?, settleMs: Long = 0): GridPager =
        paged("list $listId $kinds", invalidations.filter(::listsMayChange).map { }, settleMs) { offset, limit ->
            listPage(listId, offset, limit, kinds).let { GridPage(it.items.map(GridItem::Work), it.total, it.letters) }
        }

    internal suspend fun listPage(listId: String, offset: Int, limit: Int? = null, kinds: List<WorkKind>? = null, sort: ListSort? = null): WorkSummaryPage =
        connection.works.listListWorks(listId, kind = kinds, sort = sort, offset = offset.takeIf { it > 0 }, limit = limit).result()

    @Throws(CancellationException::class)
    suspend fun createList(name: String): Done<WorkList> = done { connection.works.createList(ListCreate(name)).result() }

    /** Makes a smart list that runs [query]. */
    @Throws(CancellationException::class)
    suspend fun createSmartList(name: String, query: WorkQuery): Done<WorkList> =
        done { connection.works.createList(ListCreate(name, SmartQuery(query))).result() }

    /** Renames a list when [name] is given and, for a smart list, replaces its rules with [query] when given, as one change. */
    @Throws(CancellationException::class)
    @DefaultArgumentInterop.Enabled
    suspend fun updateList(id: String, name: String?, query: WorkQuery? = null): Done<WorkList> =
        done { connection.works.updateList(id, ListUpdate(name, query?.let(::SmartQuery))).result() }

    /** Sets the order a manual list is shown in, on every screen and device. */
    @Throws(CancellationException::class)
    suspend fun setListSort(id: String, sort: ListSort): Done<WorkList> =
        done { connection.works.updateList(id, ListUpdate(sort = sort)).result() }

    /** Every work of a manual list in its custom order, whatever its sort, for a screen that moves them. */
    @Throws(Exception::class)
    suspend fun listWorksInCustomOrder(listId: String): List<WorkSummary> = buildList {
        do {
            val page = listPage(listId, size, CUSTOM_ORDER_PAGE, sort = ListSort.Custom)
            addAll(page.items)
        } while (page.items.size == CUSTOM_ORDER_PAGE)
    }.also(seen::read)

    /** Puts [workIds], in that order, just after [after] in a manual list's custom order, or first when it's null, and shows the list in that order. */
    @Throws(CancellationException::class)
    suspend fun moveInList(listId: String, workIds: List<String>, after: String?): Done<Unit> =
        done { connection.works.moveListWorks(listId, ListMove(workIds, after)).check() }

    /** How many works [query] selects, for a builder's live count. */
    @Throws(Exception::class)
    suspend fun countMatching(query: WorkQuery): Int =
        connection.works.queryWorks(WorkQueryRequest(query, limit = 1)).result().total ?: 0

    /** The fields a rule can use, for a builder. */
    @Throws(Exception::class)
    suspend fun workFields(): List<WorkField> = connection.works.listWorkFields().result().items

    /** A field's values the user can see: those matching [search], or the ones named by [ids]. */
    @Throws(Exception::class)
    suspend fun workFieldValues(field: String, search: String?, ids: List<String>?): List<WorkFieldValue> =
        connection.works.listWorkFieldValues(field, search, ids = ids).result().items

    /** The names of [query]'s chosen values, by `SmartLists.nameKey`, as far as they can be read. */
    @Throws(Exception::class)
    suspend fun smartListNames(query: WorkQuery, fields: List<WorkField>): Map<String, String> = buildMap {
        for ((field, values) in SmartLists.valuesToName(query, fields)) {
            quietly {
                for (found in workFieldValues(field, null, values.toList())) put(SmartLists.nameKey(field, found.value), found.name)
            }
        }
    }

    @Throws(CancellationException::class)
    suspend fun deleteList(id: String): Done<Unit> = done { connection.works.deleteList(id).check() }

    @Throws(CancellationException::class)
    suspend fun addToList(listId: String, workId: String): Done<Unit> =
        done { connection.works.addListWork(listId, ListWorkAdd(workId)).check().also { seen.forgetWork(workId) } }

    @Throws(CancellationException::class)
    suspend fun removeFromList(listId: String, workId: String): Done<Unit> =
        done { connection.works.removeListWork(listId, workId).check().also { seen.forgetWork(workId) } }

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
        val stream = refreshing(invalidations, { it.concerns(id) || it == Invalidation.ListsChanged }) {
            connection.works.getWork(id).result()
        }.onEach(seen::read)
        emitAll(reachability.load(stream, seen.work(id)))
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
            myListId = lists().map { load -> load.getOrNull()?.firstOrNull { it.builtIn }?.id }.distinctUntilChanged(),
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

    fun searchScreen(initial: String, limit: Int?, immediate: Boolean): LibrarySearch =
        LibrarySearch(initial, immediate) { query -> search(query, limit) }

    /** The works, people and collections matching [query], each best first, [limit] of each or the server's number. */
    @Throws(Exception::class)
    suspend fun search(query: String, limit: Int?): SearchResults =
        connection.works.searchWorks(query, limit).result().also(seen::read)

    @Throws(CancellationException::class)
    suspend fun setPlayed(workId: String, played: Boolean): Done<UserState> =
        done { connection.works.updateWorkUserState(workId, UserStateUpdate(played = played)).result().also { seen.forgetWork(workId) } }

    /** Takes a work out of Continue Watching or Continue Listening until it's played again; an episode takes its series. */
    @Throws(CancellationException::class)
    suspend fun removeFromContinue(workId: String): Done<Unit> =
        done { connection.works.removeFromContinue(workId).check().also { seen.forgetWork(workId) } }

    /** The marks a card's or a page's actions make, outliving the screen, and the failures among them to show. */
    val marks = WorkMarks(this, scope)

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

    private fun listsMayChange(invalidation: Invalidation) =
        invalidation !is Invalidation.PlayEnded && invalidation != Invalidation.DownloadsChanged && invalidation != Invalidation.HomeChanged

    private fun Invalidation.concerns(id: String) =
        (this is Invalidation.WorkChanged && workId == id) || (this is Invalidation.UserStateChanged && id in workIds)

    private fun Invalidation.touchesBooks() =
        this is Invalidation.LibraryChanged || this is Invalidation.WorkChanged || this is Invalidation.UserStateChanged
}

@Serializable
private class KeptLibraries(val userId: String, val libraries: List<Library>)

/** The most works the server gives in a page. */
private const val CUSTOM_ORDER_PAGE = 200

/** The fields of a library's filters, in [LibraryFilters]' order. */
private val FILTER_FIELDS = listOf("genre", "year", "contentRating", "resolution", "dynamicRange")

/** The non-narrator filter fields an audiobooks library uses. */
private val AUDIOBOOK_FILTER_FIELDS = listOf("genre", "year")

/**
 * The user's marks on works, for any screen: played, on a list, and out of
 * Continue. Each is made on the session's scope, so leaving the screen
 * doesn't stop it; every screen showing the work follows the live events,
 * so a failed mark leaves it as the server has it, and the failure is told
 * once on [problems], for the app to show.
 */
class WorkMarks internal constructor(private val library: SessionLibrary, private val scope: CoroutineScope) {
    private val failures = MutableSharedFlow<RequestProblem>(extraBufferCapacity = 8)

    /** Each failed mark's problem, once, to whichever collector there is then; none keeps it. */
    val problems: SharedFlow<RequestProblem> = failures.asSharedFlow()

    fun setPlayed(workId: String, played: Boolean) = mark { library.setPlayed(workId, played) }

    fun setOnList(listId: String, workId: String, on: Boolean) = mark {
        if (on) library.addToList(listId, workId) else library.removeFromList(listId, workId)
    }

    fun removeFromContinue(workId: String) = mark { library.removeFromContinue(workId) }

    private fun mark(change: suspend () -> Done<*>) {
        scope.launch { change().problemOrNull()?.let(failures::tryEmit) }
    }
}

/**
 * [fetch]'s answer, fetched again whenever an invalidation [refetchOn]
 * accepts arrives, as the live events say. A burst of invalidations during a
 * fetch is one more fetch. The answer is held only by the flow: there's no
 * persistent cache.
 */
internal fun <T> refreshing(
    invalidations: Flow<Invalidation>,
    refetchOn: (Invalidation) -> Boolean,
    fetch: suspend () -> T,
): Flow<T> = channelFlow {
    val stale = Channel<Unit>(Channel.CONFLATED)
    stale.send(Unit)
    launch(start = CoroutineStart.UNDISPATCHED) {
        invalidations.filter { it == Invalidation.Everything || refetchOn(it) }.collect { stale.send(Unit) }
    }
    for (signal in stale) send(fetch())
}
