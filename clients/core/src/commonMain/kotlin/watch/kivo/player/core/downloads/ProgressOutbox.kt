package watch.kivo.player.core.downloads

import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.models.UserStateUpdate
import watch.kivo.player.api.result
import watch.kivo.player.core.downloads.db.DownloadsQueries
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlin.time.Instant
import watch.kivo.player.core.downloads.db.Download as Row

/**
 * The progress outbox: where offline play of each work got to, kept until
 * the server has it, each work's latest only, which the server applies when
 * it's newer than what it has.
 */
internal class ProgressOutbox(private val q: DownloadsQueries, private val now: () -> Long) {
    /** One send at a time: a second one starting meanwhile sends what the first left. */
    private val sending = Mutex()

    /** Records where offline play of [row] on [versionId] is, in the outbox and on the download. */
    fun record(row: Row, versionId: String, positionMs: Long) {
        q.transaction {
            q.record(row.server_id, row.account_id, row.work_id, versionId, positionMs, now())
            q.setPosition(positionMs, row.id)
        }
    }

    /** Sends [s] the outbox: each work's latest offline position. */
    suspend fun send(s: DownloadServer) = sending.withLock {
        for (entry in q.outbox(s.connection.serverId).executeAsList()) {
            try {
                s.connection.works.updateWorkUserState(
                    entry.work_id,
                    UserStateUpdate(positionMs = entry.position_ms.toInt(), playedAt = Instant.fromEpochMilliseconds(entry.at), versionId = entry.version_id),
                ).result()
            } catch (e: ProblemException) {
                if (e.status !in PERMANENT_STATUSES) throw e
                // Permanent refusal (gone, forbidden, invalid): drop so later entries aren't blocked.
            }
            q.sent(entry.server_id, entry.account_id, entry.work_id, entry.at)
        }
    }

    private companion object {
        val PERMANENT_STATUSES = setOf(400, 403, 404, 422)
    }
}
