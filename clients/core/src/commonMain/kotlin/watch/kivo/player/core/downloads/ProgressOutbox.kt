package watch.kivo.player.core.downloads

import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.models.OfflineProgress
import watch.kivo.player.api.models.WorkUserState
import watch.kivo.player.api.result
import watch.kivo.player.core.downloads.db.DownloadsQueries
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import watch.kivo.player.core.quietly
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.launch
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import watch.kivo.player.core.downloads.db.Download as Row

/**
 * The progress outbox: where offline play of each work got to, kept until
 * the server has it, each work's latest only, which the server applies when
 * it's newer than what it has.
 */
internal class ProgressOutbox(private val q: DownloadsQueries, private val now: () -> Long, private val scope: CoroutineScope) {
    private val sending = Mutex()

    /** Records where offline play of [row] on [versionId] is, in the outbox and on the download. */
    fun record(row: Row, versionId: String, positionMs: Long, baseUpdatedAt: Long): Long =
        q.transactionWithResult {
            val at = now()
            val previous = pending(row)
            if (previous != null && previous.at > at) return@transactionWithResult baseUpdatedAt
            // Keep the last server timestamp seen before this batch of offline play.
            val base = previous?.takeIf { it.version_id == versionId }?.base_revision ?: baseUpdatedAt
            q.record(row.server_id, row.account_id, row.work_id, versionId, positionMs, at, base)
            q.setPosition(positionMs, row.id)
            at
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
                    baseUpdatedAt = Instant.fromEpochMilliseconds(entry.base_revision ?: 0L),
                ).result()
            } catch (e: ProblemException) {
                if (e.status !in REFUSALS) throw e
                // A retained copy can outlive its server version or library grant.
                // Keep its local position authoritative without blocking other works.
                val copy = q.downloadByWork(entry.server_id, entry.account_id, entry.work_id).executeAsOneOrNull()
                if (copy != null && readablePlan(copy)?.versionId == entry.version_id) continue
                null
            }
            q.transaction {
                q.sent(entry.server_id, entry.account_id, entry.work_id, entry.at, entry.position_ms)
                if (state == null) return@transaction
                if (state.progressUpdatedAt?.toEpochMilliseconds() == entry.at) {
                    q.advanceBase(entry.at, entry.server_id, entry.account_id, entry.work_id, entry.version_id)
                }
                val row = q.downloadByWork(entry.server_id, entry.account_id, entry.work_id).executeAsOneOrNull() ?: return@transaction
                if (row.position_ms == entry.position_ms && pending(row) == null) sync(row, state)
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
        val revision = state.progressUpdatedAt?.toEpochMilliseconds()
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
