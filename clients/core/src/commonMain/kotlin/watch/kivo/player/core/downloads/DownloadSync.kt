package watch.kivo.player.core.downloads

import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.check
import watch.kivo.player.api.result
import watch.kivo.player.core.quietly
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlin.concurrent.Volatile
import kotlin.coroutines.CoroutineContext
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import watch.kivo.player.api.models.Download as ServerDownload
import watch.kivo.player.core.downloads.db.Download as Row

/** Reconciles the server queue with local rows. A refresh consumes the whole
 * server response before handing ready downloads to the transfer scheduler.
 */
internal class DownloadSync(
    private val store: DownloadStore,
    private val server: StateFlow<DownloadServer?>,
    private val transfers: Transfers,
    private val availability: Availability,
    private val now: () -> Long,
    private val background: CoroutineContext,
) {
    /** Held while [refresh] runs, so the server's answers are taken in one at a time and in order. */
    private val refreshing = Mutex()

    /** When [refresh] last asked the server, by [now]; 0 before it has. */
    @Volatile
    private var refreshedAt = 0L

    /** Downloads currently being re-asked on the server after a 404 or missing remote copy; changed under the store lock. */
    private val reasking = mutableMapOf<String, Deferred<Unit>>()

    /**
     * Refreshes while a download of the attached server is in line or
     * being prepared there and nothing else, such as the live events, has
     * refreshed for [PREPARING_POLL], until cancelled. The app runs it in
     * the foreground.
     */
    suspend fun followPreparing() {
        while (true) {
            delay(PREPARING_POLL)
            // Outside the window also when the clock was set back.
            val quiet = now() - refreshedAt !in 0 until PREPARING_POLL.inWholeMilliseconds
            if (quiet && withContext(background) { preparing() }) quietly { refresh() }
        }
    }

    /** Whether the attached server has a download in line or being prepared. */
    private fun preparing(): Boolean {
        val s = server.value ?: return false
        return store.q.downloads(s.connection.serverId).executeAsList().any { it.state == QUEUED || it.state == CONVERTING }
    }

    /**
     * Hands the downloads the server has finished preparing to the
     * transport, as the platform's background refresh does while the app
     * isn't open. Returns whether any is still in line or being prepared
     * on the server.
     */
    suspend fun startReady(): Boolean {
        if (server.value == null) return false
        quietly { refresh() }
        return preparing()
    }

    /**
     * Where the downloads the server is preparing are, from its list; one it
     * has ready starts coming here, and one it no longer has is asked for
     * again. One runs at a time.
     */
    suspend fun refresh() = refreshing.withLock {
        val s = server.value ?: return@withLock
        val rows = store.q.downloads(s.connection.serverId).executeAsList().filter { (it.state == QUEUED || it.state == CONVERTING) && readablePlan(it) != null }
        if (rows.isEmpty()) return@withLock
        val listed = s.connection.downloads.listDownloads().result().items.associateBy { it.id }
        refreshedAt = now()
        for (row in rows) {
            val d = row.remote_id?.let { listed[it] }
            if (d == null) quietly { reask(row) } else apply(row.id, d)
        }
        // Once all are taken in, so the slots go in order.
        for (row in rows) transfers.startTransfers(row.id)
    }

    /** Reads a download again from the server and takes in where it is, as when an original may have changed there. */
    suspend fun reread(id: String) {
        val row = store.row(id) ?: return
        val s = server.value?.takeIf { it.connection.serverId == row.server_id } ?: return
        row.remote_id?.let { apply(id, s.connection.downloads.getDownload(it).result()) }
    }

    /**
     * Takes in where the server has a download: in line, being prepared,
     * failed, or ready, when its files are listed to fetch, any already
     * here and unchanged kept.
     */
    suspend fun apply(id: String, d: ServerDownload) {
        val stopTransfers = store.lock.withLock {
            val row = store.row(id) ?: return
            if (row.state == READY) return
            val plan = planJson(d)
            if (row.state == DOWNLOADING && d.state == "ready" && row.plan == plan) return
            when (d.state) {
                "queued" -> store.q.setServerState(QUEUED, null, null, null, plan, d.sizeBytes, id)
                "preparing" -> store.q.setServerState(CONVERTING, d.progress, d.remainingMs?.toLong(), null, plan, d.sizeBytes, id)
                "failed" -> store.q.setServerState(FAILED, null, null, d.reason ?: "transcodeFailed", plan, d.sizeBytes, id)
                "ready" -> store.replaceFiles(row, d, plan).forEach(transfers::discard)
            }
            d.state == "failed" || (row.state == DOWNLOADING && d.state in listOf("queued", "preparing"))
        }
        if (stopTransfers) {
            transfers.halt(id, keepArtwork = d.state != "failed")
            transfers.release(id)
        }
    }

    /**
     * Asks the server again for a download it forgot, as it was asked the
     * first time. One whose work or version is gone (`404`) goes through the
     * availability check, which deletes it and says so; one still there
     * after it fails with the server's reason.
     */
    suspend fun reask(row: Row) {
        val mine = CompletableDeferred<Unit>()
        val pending = store.lock.withLock {
            val active = reasking[row.id]
            if (active == null) reasking[row.id] = mine
            active
        }
        if (pending != null) {
            pending.await()
            return
        }
        try {
            reaskOnce(row)
            mine.complete(Unit)
        } catch (e: Throwable) {
            mine.completeExceptionally(e)
            throw e
        } finally {
            withContext(NonCancellable) { store.lock.withLock { reasking.remove(row.id) } }
        }
    }

    private suspend fun reaskOnce(row: Row) {
        val s = server.value?.takeIf { it.connection.serverId == row.server_id } ?: return
        val d = try {
            s.create(DownloadRequest(row.work_id, row.asked_version, row.asked_audio, row.asked_subtitle), row.quality)
        } catch (e: DownloadRefusedException) {
            store.lock.withLock { if (store.row(row.id) != null) store.q.setState(FAILED, e.reason, row.id) }
            transfers.halt(row.id)
            transfers.release(row.id)
            return
        } catch (e: ProblemException) {
            if (e.status != 404) throw e
            quietly { availability.checkNow() }
            store.lock.withLock { if (store.row(row.id) != null) store.q.setState(FAILED, e.problem?.reason ?: e.code, row.id) }
            transfers.halt(row.id)
            transfers.release(row.id)
            return
        }
        val kept = store.lock.withLock {
            val current = store.row(row.id)
            if (current == null || current.remote_id != row.remote_id) return@withLock false
            store.q.setRemote(d.id, row.id)
            if (current.state != PAUSED) {
                store.q.setServerState(QUEUED, null, null, null, current.plan, current.size_bytes, row.id)
            }
            true
        }
        if (!kept) {
            quietly { s.connection.downloads.deleteDownload(d.id).check() }
            return
        }
        transfers.halt(row.id, keepArtwork = true)
        transfers.release(row.id)
        apply(row.id, d)
    }

    /** Tells the server to forget its copies of the downloads every file of which is here. */
    suspend fun forgetFetched() {
        val s = server.value ?: return
        for (row in store.q.downloads(s.connection.serverId).executeAsList()) {
            val remote = row.remote_id ?: continue
            if (row.state != READY) continue
            try {
                s.connection.downloads.deleteDownload(remote).check()
            } catch (e: ProblemException) {
                if (e.status != 404) throw e
            }
            store.q.setRemote(null, row.id)
        }
    }
}

/** How often the foreground app asks the server about downloads in line or being prepared there. */
internal val PREPARING_POLL: Duration = 10.seconds
