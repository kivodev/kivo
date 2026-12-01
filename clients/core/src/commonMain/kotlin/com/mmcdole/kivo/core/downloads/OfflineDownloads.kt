package com.mmcdole.kivo.core.downloads

import com.mmcdole.kivo.api.models.WorkDetail
import com.mmcdole.kivo.core.downloads.db.DownloadsQueries
import com.mmcdole.kivo.core.kivoJson
import com.mmcdole.kivo.core.quietly
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.coroutines.CoroutineContext

/**
 * Offline playback and progress outbox operations for [Downloads]: opens ready
 * downloads from local files (catching up with the server when reachable),
 * reads stored work details offline, and records/flushes offline progress.
 */
internal class OfflineDownloads(
    private val downloads: Downloads,
    private val q: DownloadsQueries,
    private val server: StateFlow<DownloadServer?>,
    private val outbox: ProgressOutbox,
    private val availability: Availability,
    private val scope: CoroutineScope,
    private val background: CoroutineContext,
) {
    /** Records where offline play of a download is, in the outbox and on the download. */
    fun record(id: String, positionMs: Long) {
        val row = q.download(id).executeAsOneOrNull() ?: return
        outbox.record(row, downloads.plan(row).versionId, positionMs)
    }

    /** Sends the outbox ([ProgressOutbox]). */
    suspend fun sendOutbox() {
        server.value?.let { outbox.send(it) }
    }

    /**
     * A download ready to play with no server: its play as the player
     * plays it, from its files here, starting where the user last left
     * the work, as stored here.
     *
     * Catching up with the server goes on beside it: the outbox is sent,
     * the server's position is read and kept on the download, and the
     * availability check runs when it's due. While the server is answering
     * the app's reads, play waits up to [CATCH_UP_WAIT] for that, so a work
     * continued on another device resumes from there; past it, or while the
     * server doesn't answer, play starts at once and the position the server
     * gives later is the next play's.
     */
    suspend fun offline(id: String): OfflinePlay {
        var row = q.download(id).executeAsOneOrNull() ?: throw NoSuchElementException("no download $id")
        check(row.state == Downloads.READY) { "download $id isn't ready" }
        val s = server.value?.takeIf { it.connection.serverId == row.server_id }
        if (s != null) {
            val catchUp = availability.catchUp(s, row)
            if (!s.unreachable.value) withTimeoutOrNull(CATCH_UP_WAIT) { catchUp.join() }
            // The availability check catching up may have deleted it.
            row = q.download(id).executeAsOneOrNull() ?: throw NoSuchElementException("download $id is no longer available")
        }
        val work = kivoJson.decodeFromString(WorkDetail.serializer(), withTrackNames(row.work))
        val position = row.position_ms ?: work.userState?.positionMs?.toLong() ?: 0
        val plan = downloads.plan(row)
        return OfflinePlay(downloads, id, downloads.startedOffline(row, plan, work, position), work, plan)
    }

    /** [workId] as it was downloaded, when the attached server's download of it is ready; null otherwise. */
    suspend fun storedWork(workId: String): WorkDetail? {
        val s = server.value ?: return null
        val row = withContext(background) { q.downloads(s.connection.serverId).executeAsList() }
            .firstOrNull { it.work_id == workId && it.state == Downloads.READY } ?: return null
        return kivoJson.decodeFromString(WorkDetail.serializer(), withTrackNames(row.work))
    }

    /**
     * A work's download, to play rather than stream, when one of the
     * attached server's is ready; null otherwise, as for one the
     * availability check deleted as play began.
     */
    suspend fun playable(workId: String): OfflinePlay? {
        val s = server.value ?: return null
        val row = q.downloads(s.connection.serverId).executeAsList()
            .firstOrNull { it.work_id == workId && it.state == Downloads.READY && readablePlan(it) != null } ?: return null
        return try {
            offline(row.id)
        } catch (_: NoSuchElementException) {
            null
        }
    }

    /** Offline play of a download ended: where it got to goes to the server. */
    fun played() {
        val s = server.value ?: return
        scope.launch {
            s.reached()
            quietly { outbox.send(s) }
        }
    }
}
