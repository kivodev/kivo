package watch.kivo.player.core.session

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.launch
import watch.kivo.player.api.check
import watch.kivo.player.api.models.UserState
import watch.kivo.player.api.models.UserStateUpdate
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.done
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.server.ServerConnection

/** Card actions run in the session scope so they survive navigation.
 * Live events update the screens. Failures are reported once through [problems].
 */
class SessionWorkActions internal constructor(
    private val connection: ServerConnection,
    private val lists: SessionLists,
    private val seen: Known,
    private val scope: CoroutineScope,
) {
    private val failures = MutableSharedFlow<RequestProblem>(extraBufferCapacity = 8)

    /** Failures are delivered to active collectors only. */
    val problems: SharedFlow<RequestProblem> = failures.asSharedFlow()

    fun setPlayed(workId: String, played: Boolean) = launchChange { updatePlayed(workId, played) }

    fun setOnList(listId: String, workId: String, on: Boolean) = launchChange {
        if (on) lists.add(listId, workId) else lists.remove(listId, workId)
    }

    fun removeFromContinue(workId: String) = launchChange { dismissFromContinue(workId) }

    internal suspend fun updatePlayed(workId: String, played: Boolean): Done<UserState> =
        done { connection.works.updateWorkUserState(workId, UserStateUpdate(played = played)).result().also { seen.forget(Invalidation.UserStateChanged(setOf(workId))) } }

    /** Takes a work out of Continue Watching or Continue Listening until it's played again; an episode takes its series. */
    internal suspend fun dismissFromContinue(workId: String): Done<Unit> =
        done { connection.works.removeFromContinue(workId).check().also { seen.forget(Invalidation.UserStateChanged(setOf(workId))) } }

    private fun launchChange(change: suspend () -> Done<*>) {
        scope.launch { change().problemOrNull()?.let(failures::tryEmit) }
    }
}
