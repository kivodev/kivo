package watch.kivo.player.core.session

import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.launch
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.core.server.Invalidation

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

/** An episode event omits its parents. Keep their counts and Next Up fresh,
 * including when the first read has yet to tell us the kind of work. */
internal fun Invalidation.affectsWork(id: String, kind: WorkKind?, nextUpId: String?) = when (this) {
    is Invalidation.UserStateChanged -> kind == null || kind == WorkKind.Series || kind == WorkKind.Season || id in workIds
    is Invalidation.WorkChanged -> workId == id || workId == nextUpId
    Invalidation.Everything, Invalidation.ListsChanged -> true
    else -> false
}

/** Pages made up of works, including their order and watched counts. */
internal fun Invalidation.affectsCatalog(libraryId: String? = null) = when (this) {
    is Invalidation.LibraryChanged -> libraryId == null || libraryId in libraryIds
    is Invalidation.WorkChanged, is Invalidation.UserStateChanged, Invalidation.Everything -> true
    else -> false
}

internal fun Invalidation.affectsLists() = this == Invalidation.ListsChanged || affectsCatalog()
