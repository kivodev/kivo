package watch.kivo.player.core.session

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.onEach
import watch.kivo.player.api.models.Home
import watch.kivo.player.api.models.HomeRowChange
import watch.kivo.player.api.models.HomeLayoutRow
import watch.kivo.player.api.models.HomeRowKind
import watch.kivo.player.api.models.HomeLayoutUpdate
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.Load
import watch.kivo.player.core.done
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.server.ServerConnection

/** Home's feed and the user's row layout. */
class SessionHome internal constructor(
    private val connection: ServerConnection,
    private val invalidations: Flow<Invalidation>,
    private val seen: Known,
) {
    /** The full feed seeds detail pages. A single row kind is also available for Watch Next. */
    @DefaultArgumentInterop.Enabled
    fun feed(kind: HomeRowKind? = null): Flow<Load<Home>> = connection.reachability.load(
        refreshing(invalidations, { this == Invalidation.HomeChanged || affectsLists() }) {
            connection.works.getHome(kind?.let { listOf(it) }).result()
        }.onEach { if (kind == null) seen.read(it) },
    )

    /** Every row of Home, in order, shown or not, read again as the layout changes. */
    fun rows(): Flow<Load<List<HomeLayoutRow>>> = connection.reachability.load(
        refreshing(invalidations, { this == Invalidation.HomeChanged || this == Invalidation.ListsChanged || this is Invalidation.LibraryChanged }) {
            connection.works.getHomeLayout().result().items
        },
    )

    /**
     * Sets the rows' order and which are shown, rows left out following the
     * listed ones; the layout as the server has it. [rows] reads it
     * again from the live event.
     */
    @Throws(CancellationException::class)
    suspend fun setRows(rows: List<HomeRowChange>): Done<List<HomeLayoutRow>> =
        done { connection.works.updateHomeLayout(HomeLayoutUpdate(rows)).result().items }

    /** Forgets the order and hidden rows; the layout as the server has it. */
    @Throws(CancellationException::class)
    suspend fun resetRows(): Done<List<HomeLayoutRow>> = done { connection.works.resetHomeLayout().result().items }
}
