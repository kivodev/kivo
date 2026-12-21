package watch.kivo.player.core.downloads

import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.models.OfflineProgress
import watch.kivo.player.api.models.WorkUserState
import watch.kivo.player.api.result
import watch.kivo.player.core.downloads.db.Download as Row
import watch.kivo.player.core.downloads.db.DownloadsQueries
import watch.kivo.player.core.player.ProgressConflict
import watch.kivo.player.core.player.conflict
import watch.kivo.player.core.quietly

/** One unsent position per work. A conflict stays queued until the listener chooses. */
internal class ProgressOutbox(private val q: DownloadsQueries, private val now: () -> Long, private val scope: CoroutineScope) {
    private val sending = Mutex()

    // Only the active player may adopt a nearby position silently. A later
    // GET for this download must not change that player's starting revision.
    private var alignedPlay: Pair<String, Long>? = null
    private val choices = MutableStateFlow<Map<String, ProgressConflict>>(emptyMap())

    fun conflicts(id: String) = choices.map { it[id] }.distinctUntilChanged()

    fun resolve(id: String, conflict: ProgressConflict, useSaved: Boolean) {
        val row = q.download(id).executeAsOneOrNull() ?: return
        q.transaction {
            val entry = pending(row) ?: return@transaction
            if (useSaved) {
                q.sent(entry.server_id, entry.account_id, entry.work_id, entry.at, entry.position_ms, entry.play_id)
                q.syncPosition(conflict.positionMs, conflict.revision, row.id)
            } else {
                q.advanceBase(conflict.revision, row.server_id, row.account_id, row.work_id, entry.version_id)
            }
        }
        alignedPlay = null
        choices.value -= id
    }

    /** Records where offline play of [row] on [versionId] is, in the outbox and on the download. */
    fun record(row: Row, versionId: String, positionMs: Long, baseRevision: Long, playId: String?) {
        q.transaction {
            val at = now()
            val previous = pending(row)
            if (previous != null && previous.at > at) return@transaction
            // Keep the last server revision seen before this batch of offline play.
            val base = previous?.takeIf { it.version_id == versionId }?.base_revision
                ?: alignedPlay?.takeIf { it.first == playId }?.second
                ?: baseRevision
            q.record(row.server_id, row.account_id, row.work_id, versionId, positionMs, at, base, playId)
            q.setPosition(positionMs, row.id)
        }
    }

    /** Sends [s] the outbox: each work's latest offline position. */
    suspend fun send(s: DownloadServer) = sending.withLock {
        for (entry in q.outbox(s.connection.serverId, s.accountId).executeAsList()) {
            val state = try {
                s.connection.works.reportOfflineProgress(
                    entry.work_id,
                    OfflineProgress(
                        positionMs = entry.position_ms.toInt(),
                        playedAt = Instant.fromEpochMilliseconds(entry.at),
                        versionId = entry.version_id,
                    ),
                    baseRevision = entry.base_revision ?: 0L, playId = entry.play_id,
                ).result()
            } catch (e: ProblemException) {
                val server = e.problem?.progress
                if (server != null) {
                    val row = q.downloadByWork(entry.server_id, entry.account_id, entry.work_id).executeAsOneOrNull() ?: continue
                    // A new seek or a decision may have arrived during this request.
                    if (pending(row) != entry) continue
                    val conflict = server.conflict()
                    if (row.id in choices.value || conflict.needsChoice(entry.position_ms)) {
                        choices.value += row.id to conflict
                    } else {
                        resolve(row.id, conflict, useSaved = true)
                        alignedPlay = entry.play_id?.let { it to conflict.revision }
                    }
                    continue
                }
                if (e.status !in REFUSALS) throw e
                // A retained copy can outlive its server version or library grant.
                // Keep its local position authoritative without blocking other works.
                val copy = q.downloadByWork(entry.server_id, entry.account_id, entry.work_id).executeAsOneOrNull()
                if (copy != null && readablePlan(copy)?.versionId == entry.version_id) continue
                null
            }
            q.transaction {
                val latest = q.pendingProgress(entry.server_id, entry.account_id, entry.work_id).executeAsOneOrNull()
                if (latest == null || latest.base_revision != entry.base_revision || latest.version_id != entry.version_id) return@transaction
                q.sent(entry.server_id, entry.account_id, entry.work_id, entry.at, entry.position_ms, entry.play_id)
                if (state == null) return@transaction
                state.progressRevision?.let { revision ->
                    q.advanceBase(revision, entry.server_id, entry.account_id, entry.work_id, entry.version_id)
                }
                val row = q.downloadByWork(entry.server_id, entry.account_id, entry.work_id).executeAsOneOrNull() ?: return@transaction
                if (row.position_ms == entry.position_ms && pending(row) == null) {
                    // A report returns the exact position, including the first two minutes.
                    q.syncPosition(state.positionMs?.toLong() ?: 0L, state.progressRevision, row.id)
                    choices.value -= row.id
                }
            }
        }
    }

    private fun pending(row: Row) = q.pendingProgress(row.server_id, row.account_id, row.work_id).executeAsOneOrNull()

    private suspend fun refresh(s: DownloadServer, row: Row) {
        if (pending(row) != null) {
            quietly { send(s) }
            if (pending(row) != null) return
        }
        val state = quietly { s.connection.works.getWork(row.work_id).result().userState } ?: return
        q.transaction {
            val current = q.download(row.id).executeAsOneOrNull() ?: return@transaction
            if (current.position_ms == row.position_ms && current.progress_revision == row.progress_revision && pending(row) == null) sync(row, state)
        }
    }

    private fun sync(row: Row, state: WorkUserState) {
        // A book can be in progress again after it was finished.
        val revision = state.progressRevision
        val position = state.positionMs?.toLong() ?: when {
            revision != null && row.progress_revision == revision -> return
            state.played || revision != null -> 0L
            else -> return
        }
        q.syncPosition(position, revision, row.id)
    }

    private val catchingUp = mutableMapOf<String, Job>()

    /** Sync progress once per download. Offline playback can start before the server answers. */
    fun catchUp(s: DownloadServer, row: Row): Job {
        catchingUp[row.id]?.takeIf { it.isActive }?.let { return it }
        val job = scope.launch(start = CoroutineStart.LAZY) {
            try {
                s.reached()
                refresh(s, row)
            } finally {
                if (catchingUp[row.id] === currentCoroutineContext()[Job]) catchingUp.remove(row.id)
            }
        }
        catchingUp[row.id] = job
        job.start()
        return job
    }

    private companion object {
        val REFUSALS = setOf(400, 403, 404, 422)
    }
}

internal val CATCH_UP_WAIT = 1.seconds
