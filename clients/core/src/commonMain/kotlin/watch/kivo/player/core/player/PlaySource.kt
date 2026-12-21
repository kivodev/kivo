package watch.kivo.player.core.player

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow
import watch.kivo.player.api.models.PlayCreate
import watch.kivo.player.api.models.PlayFallbackRequest
import watch.kivo.player.api.models.PlayHeartbeat
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayStop
import watch.kivo.player.api.models.WorkUserState

/**
 * Where the player's plays come from: the server's, or a download's own,
 * played in the app without the server. A failure is the API's: a
 * `ProblemException`, a `404` for a play the server has forgotten.
 */
internal interface PlaySource {
    val conflicts: Flow<ProgressConflict?> get() = emptyFlow()

    suspend fun resolve(conflict: ProgressConflict, useSaved: Boolean) {}

    suspend fun start(request: PlayCreate): PlayStarted

    suspend fun heartbeat(id: String, heartbeat: PlayHeartbeat)

    /**
     * Reports [heartbeat] once the server answers: the play's media got no
     * answer. While none comes, it asks again after a wait, at the server's
     * address picked again each time.
     */
    suspend fun reconnect(id: String, heartbeat: PlayHeartbeat)

    /** Saves the position and ends the play. */
    suspend fun stop(id: String, stop: PlayStop)

    /** Ends a failed play and starts it again as a transcode. */
    suspend fun fallback(id: String, request: PlayFallbackRequest): PlayStarted
}

/** Two places in the same work. The local position keeps moving until the user chooses. */
@ConsistentCopyVisibility
data class ProgressConflict internal constructor(val positionMs: Long, val finished: Boolean, internal val revision: Long) {
    internal fun needsChoice(localMs: Long) = finished || kotlin.math.abs(positionMs - localMs) > 60_000
}

internal fun WorkUserState.conflict(): ProgressConflict {
    val position = positionMs?.toLong() ?: 0L
    return ProgressConflict(position, played && position == 0L, checkNotNull(progressRevision))
}
