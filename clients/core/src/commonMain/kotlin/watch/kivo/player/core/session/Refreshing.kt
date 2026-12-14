package watch.kivo.player.core.session

import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.launch
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.server.Invalidation

/**
 * [fetch]'s answer, fetched again whenever an invalidation [refetchOn]
 * accepts arrives. The predicate sees the latest answer, or null during
 * a read. A burst of events during a fetch queues one more fetch.
 */
internal fun <T> refreshing(
    invalidations: Flow<Invalidation>,
    refetchOn: Invalidation.(T?) -> Boolean,
    fetch: suspend () -> T,
): Flow<T> = channelFlow {
    var current: T? = null
    val stale = Channel<Unit>(Channel.CONFLATED)
    stale.send(Unit)
    launch(start = CoroutineStart.UNDISPATCHED) {
        invalidations.filter { it == Invalidation.Everything || it.refetchOn(current) }.collect { stale.send(Unit) }
    }
    for (signal in stale) {
        // The new answer may name different works, such as a different Next Up.
        current = null
        val answer = fetch()
        current = answer
        send(answer)
    }
}

/** An episode event omits its parents. Keep their counts and Next Up fresh,
 * even when a read is still in progress. */
internal fun Invalidation.affectsWork(id: String, kind: WorkKind?, nextUpId: String?) = when (this) {
    is Invalidation.UserStateChanged -> kind == null || kind == WorkKind.Series || kind == WorkKind.Season || id in workIds
    is Invalidation.WorkChanged -> kind == null || workId == id || workId == nextUpId
    Invalidation.Everything, Invalidation.ListsChanged -> true
    else -> false
}

/** Pages made up of works, including their order and watched counts. */
internal fun Invalidation.affectsCatalog(libraryId: String? = null) = when (this) {
    is Invalidation.LibraryChanged -> libraryId == null || libraryId in libraryIds
    is Invalidation.WorkChanged, is Invalidation.UserStateChanged, Invalidation.Everything -> true
    else -> false
}

/** A metadata refresh can announce each episode separately. Only reload
 * a row for its parent or one of its members once we know them. */
internal fun Invalidation.affectsMembers(parentId: String, items: List<WorkSummary>?) =
    if (this is Invalidation.WorkChanged) items == null || workId == parentId || items.any { it.id == workId }
    else affectsCatalog()

internal fun Invalidation.affectsLists() = this == Invalidation.ListsChanged || affectsCatalog()
