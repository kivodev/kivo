package watch.kivo.player.core.downloads

import app.cash.sqldelight.coroutines.asFlow
import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.check
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.DownloadCreate
import watch.kivo.player.api.models.DownloadEstimate
import watch.kivo.player.api.models.DownloadEstimateItem
import watch.kivo.player.api.models.DownloadEstimateRequest
import watch.kivo.player.api.result
import watch.kivo.player.core.quietly
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.settings.DeviceSettings
import watch.kivo.player.core.settings.DownloadQuality
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlin.coroutines.CoroutineContext
import watch.kivo.player.api.models.Download as ServerDownload
import watch.kivo.player.core.downloads.db.Download as Row

/** User requests for new downloads and retries of failed downloads. */
internal class DownloadRequests(
    private val store: DownloadStore,
    private val server: StateFlow<DownloadServer?>,
    private val settings: suspend () -> DeviceSettings,
    private val room: Storage,
    private val transfers: Transfers,
    private val updates: DownloadSync,
    private val background: CoroutineContext,
) {
    private data class WorkKey(val serverId: String, val accountId: String, val workId: String)

    /** Pending requests use the same identity as the stored download. */
    private val inFlight = MutableStateFlow<Map<WorkKey, Deferred<String>>>(emptyMap())

    /** The works being asked of the server now, before their downloads are listed. */
    fun askingFor(connection: ServerConnection): Flow<Set<String>> = combine(server, inFlight) { current, pending ->
        if (current == null || current.connection !== connection) emptySet() else pending.keys.workIds(current)
    }.distinctUntilChanged()

    private fun Set<WorkKey>.workIds(server: DownloadServer): Set<String> =
        filter { it.serverId == server.connection.serverId && it.accountId == server.accountId }.mapTo(mutableSetOf()) { it.workId }

    /** The episode picker only needs IDs. Reread when a request leaves [askingFor] so its new row is already visible. */
    fun requestedWorks(s: DownloadServer): Flow<Set<String>> =
        combine(store.q.downloadedWorkIds(s.connection.serverId, s.accountId).asFlow(), inFlight) { query, pending ->
            pending.keys.workIds(s) + query.executeAsList()
        }.flowOn(background).distinctUntilChanged()

    /**
     * What downloading these works would be at each quality, from the
     * server, for the download menu's sizes; a season's or a series'
     * episodes in one call.
     */
    suspend fun estimate(items: List<DownloadEstimateItem>): List<DownloadEstimate> = attached().estimate(items)

    private suspend fun DownloadServer.estimate(items: List<DownloadEstimateItem>): List<DownloadEstimate> =
        connection.downloads.estimateDownloads(DownloadEstimateRequest(items = items, capabilities = capabilities())).result().items

    /**
     * Downloads a work: asks the server for it, unless this work is
     * downloaded or on its way already, which is returned as it is (a failed
     * one asked again). Refused with [NotEnoughSpaceException] when the
     * estimate wouldn't fit beside the downloads under way, or
     * [DownloadRefusedException] when the server can't make it for this app.
     * Asked again while it's being asked for, it's the same download.
     * Returns the download's ID.
     */
    suspend fun download(request: DownloadRequest): String {
        val s = attached()
        val work = WorkKey(s.connection.serverId, s.accountId, request.workId)
        val mine = CompletableDeferred<String>()
        val pending = store.lock.withLock {
            val asked = inFlight.value[work]
            if (asked == null) inFlight.update { it + (work to mine) }
            asked
        }
        if (pending != null) return pending.await()
        try {
            return ask(s, request).also { mine.complete(it) }
        } catch (e: Throwable) {
            mine.completeExceptionally(e)
            throw e
        } finally {
            withContext(NonCancellable) { store.lock.withLock { inFlight.update { it - work } } }
        }
    }

    private suspend fun ask(s: DownloadServer, request: DownloadRequest): String {
        val c = s.connection
        store.q.downloadByWork(c.serverId, s.accountId, request.workId).executeAsOneOrNull()?.let {
            if (it.state == FAILED) retry(it.id, s)
            return it.id
        }
        val quality = request.quality ?: settings().downloadQuality
        val estimate = s.estimate(
            listOf(DownloadEstimateItem(workId = request.workId, versionId = request.versionId, audioTrackId = request.audioTrackId, subtitleTrackId = request.subtitleTrackId)),
        ).single()
        if (!estimate.playable) throw DownloadRefusedException(estimate.reason ?: DownloadStatus.NOT_PLAYABLE)
        val work = c.works.getWork(request.workId).result()
        // Books only offer the original. Never silently upgrade a video to a larger copy.
        val wanted = if (work.kind == WorkKind.Book) DownloadQuality.Original else quality
        val option = estimate.options.firstOrNull { it.quality == wanted.value }
            ?: throw DownloadRefusedException(DownloadStatus.NOT_PLAYABLE)
        room.ensureRoom(option.sizeBytes)
        val created = s.create(request.copy(versionId = estimate.versionId ?: request.versionId), option.quality)
        val id = randomId()
        // A download of this work stored meanwhile stays; the server's copy asked for here goes, unless it's the same one.
        val existing = store.insert(id, c.serverId, s.accountId, request, work, created)
        if (existing != null) {
            if (existing.remote_id != created.id) quietly { c.downloads.deleteDownload(created.id).check() }
            return existing.id
        }
        updates.apply(id, created)
        transfers.startTransfers(id)
        return id
    }

    /**
     * Asks again for a failed download: the server retries its own
     * failure, and the device fetches again what failed here. A download
     * the server forgot is asked for afresh.
     */
    suspend fun retry(id: String, s: DownloadServer = attached()) {
        val row = store.lock.withLock { store.row(id) } ?: error("no download $id")
        if (readablePlan(row) == null) {
            renew(s, row)
            transfers.startTransfers(id)
            return
        }
        val c = s.connection
        if (row.reason == DownloadStatus.NOT_ENOUGH_SPACE) room.ensureRoom(row.size_bytes - transfers.received(id), excluding = id)
        val remote = row.remote_id
        val d = try {
            if (remote != null) c.downloads.retryDownload(remote).result() else null
        } catch (e: ProblemException) {
            if (e.status != 404) throw refusal(e)
            null
        }
        if (d != null) {
            val updated = store.lock.withLock {
                if (store.row(id) == null) return@withLock false
                store.q.setServerState(QUEUED, null, null, null, row.plan, row.size_bytes, id)
                true
            }
            if (!updated) return
            updates.apply(id, d)
        } else {
            updates.reask(row)
        }
        transfers.startTransfers(id)
    }
    /**
     * Asks afresh for a download whose plan this app no longer reads, as
     * its Retry does, with the app's capabilities now; the server forgets
     * the old one. Files already here that the new plan names unchanged
     * are kept.
     */
    private suspend fun renew(s: DownloadServer, row: Row) {
        val remote = row.remote_id
        if (remote != null) quietly { s.connection.downloads.deleteDownload(remote).check() }
        updates.reask(row)
    }

    private fun attached(): DownloadServer = server.value ?: throw IllegalStateException("no server attached")
}

/** Asks the server for [request]'s download at [quality], as the server names it; [request]'s own quality is ignored. */
internal suspend fun DownloadServer.create(request: DownloadRequest, quality: String): ServerDownload = try {
    connection.downloads.createDownload(
        DownloadCreate(
            workId = request.workId,
            capabilities = capabilities(),
            versionId = request.versionId,
            audioTrackId = request.audioTrackId,
            subtitleTrackId = request.subtitleTrackId,
            quality = quality,
        ),
    ).result()
} catch (e: ProblemException) {
    throw refusal(e)
}

internal fun refusal(e: ProblemException): Exception =
    if (e.status == 409) DownloadRefusedException(e.problem?.reason ?: e.code) else e

/** What to download: a work, with the detail page's choices, at a quality (null: the download quality setting's). */
internal data class DownloadRequest(
    val workId: String,
    val versionId: String? = null,
    val audioTrackId: String? = null,
    /** A subtitle track's ID, or `off`; null: by the user's preferences. */
    val subtitleTrackId: String? = null,
    val quality: DownloadQuality? = null,
)

/** The server can't make a download for this app, for [reason], a playback reason code. */
internal class DownloadRefusedException(val reason: String) : Exception("download refused: $reason")

private fun randomId(): String {
    val bytes = kotlin.random.Random.nextBytes(16)
    return bytes.joinToString("") { (it.toInt() and 0xff).toString(16).padStart(2, '0') }
}
