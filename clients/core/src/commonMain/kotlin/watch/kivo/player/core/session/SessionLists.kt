package watch.kivo.player.core.session

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.onEach
import watch.kivo.player.api.check
import watch.kivo.player.api.models.ListCreate
import watch.kivo.player.api.models.ListReorder
import watch.kivo.player.api.models.ListSort
import watch.kivo.player.api.models.ListUpdate
import watch.kivo.player.api.models.ListWorkAdd
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.api.models.WorkQueryRequest
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.Load
import watch.kivo.player.core.done
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.server.ServerConnection

/** Manual and smart lists, their contents and the smart list editor. */
class SessionLists internal constructor(
    private val connection: ServerConnection,
    private val invalidations: Flow<Invalidation>,
    private val seen: Known,
    private val scope: CoroutineScope,
) {
    val editor = SmartListEditor(connection)

    internal val myListId = all().map { load -> load.getOrNull()?.firstOrNull { it.builtIn }?.id }.distinctUntilChanged()

    /** The user's lists, My List first, read again as they change; [previews] also fills each list's first works and counts each smart list. */
    @DefaultArgumentInterop.Enabled
    fun all(previews: Boolean = false): Flow<Load<List<WorkList>>> = connection.reachability.load(
        refreshing(invalidations, { affectsLists() }) {
            connection.works.listLists(previews = previews.takeIf { it }).result().items
        }.onEach { lists -> lists.forEach { seen.read(it.previewWorks.orEmpty()) } },
    )

    /**
     * A list's works of [kinds], or every kind when null, as a grid, a manual list's in its sort, read again in place
     * as they change; [settleMs] as for [SessionLibrary.libraryGrid].
     */
    @DefaultArgumentInterop.Enabled
    fun grid(listId: String, kinds: List<WorkKind>?, settleMs: Long = 0): GridPager =
        pager("list $listId $kinds", settleMs) { offset, limit -> listPage(listId, offset, limit, kinds) }

    /** The unsaved query, paged like a saved list. */
    fun preview(query: WorkQuery, settleMs: Long): GridPager =
        pager("list preview $query", settleMs) { offset, limit ->
            connection.works.queryWorks(WorkQueryRequest(query, offset = offset, limit = limit)).result()
        }

    private fun pager(key: String, settleMs: Long, load: suspend (Int, Int) -> WorkSummaryPage): GridPager = GridPager(
        read = { offset, limit ->
            val page = load(offset, limit)
            GridPage(page.items.map(GridItem::Work), page.total, page.letters)
        },
        changes = invalidations.filter(Invalidation::affectsLists).map { },
        reachability = connection.reachability,
        known = seen,
        key = key,
        scope = scope,
        work = Dispatchers.Default,
        settleMs = settleMs,
    )

    internal suspend fun listPage(listId: String, offset: Int, limit: Int? = null, kinds: List<WorkKind>? = null, sort: ListSort? = null): WorkSummaryPage =
        connection.works.listWorksInList(listId, kind = kinds, sort = sort, offset = offset.takeIf { it > 0 }, limit = limit).result()

    @Throws(CancellationException::class)
    suspend fun create(name: String): Done<WorkList> = done { connection.works.createList(ListCreate(name)).result() }

    @Throws(CancellationException::class)
    suspend fun rename(id: String, name: String): Done<WorkList> =
        done { connection.works.updateList(id, ListUpdate(name = name)).result() }

    /** Sets the order a manual list is shown in, on every screen and device. */
    @Throws(CancellationException::class)
    suspend fun setSort(id: String, sort: ListSort): Done<WorkList> =
        done { connection.works.updateList(id, ListUpdate(sort = sort)).result() }

    /** Every work of a manual list in its custom order, whatever its sort, for a screen that moves them. */
    @Throws(Exception::class)
    suspend fun customOrder(listId: String): List<WorkSummary> = buildList {
        do {
            val page = listPage(listId, size, CUSTOM_ORDER_PAGE, sort = ListSort.Custom)
            addAll(page.items)
        } while (page.items.size == CUSTOM_ORDER_PAGE)
    }.also(seen::read)

    /** Puts [workIds], in that order, just after [after] in a manual list's custom order, or first when it's null, and shows the list in that order. */
    @Throws(CancellationException::class)
    suspend fun move(listId: String, workIds: List<String>, after: String?): Done<Unit> =
        done { connection.works.moveWorksInList(listId, ListReorder(workIds, after)).check() }

    @Throws(CancellationException::class)
    suspend fun delete(id: String): Done<Unit> = done { connection.works.deleteList(id).check() }

    @Throws(CancellationException::class)
    suspend fun add(listId: String, workId: String): Done<Unit> =
        done { connection.works.addWorkToList(listId, ListWorkAdd(workId)).check().also { seen.forget(Invalidation.ListsChanged) } }

    @Throws(CancellationException::class)
    suspend fun remove(listId: String, workId: String): Done<Unit> =
        done { connection.works.removeWorkFromList(listId, workId).check().also { seen.forget(Invalidation.ListsChanged) } }
}

/** The most works the server gives in a page. */
private const val CUSTOM_ORDER_PAGE = 200
