package com.mmcdole.kivo.android.downloads

import android.content.Context
import androidx.work.Constraints
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.workDataOf
import watch.kivo.player.core.downloads.DownloadTransport
import watch.kivo.player.core.downloads.TransferEvent
import watch.kivo.player.core.downloads.TransferRequest
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.File
import java.util.concurrent.ConcurrentHashMap

/**
 * The core's transfers on WorkManager: each file is one unique work, by its
 * transfer's ID, run by [DownloadWorker] in the foreground with a progress
 * notification, under a network constraint, Wi-Fi only or any network as
 * the request's cellular rule says. WorkManager keeps the work across
 * relaunches and starts it again when its network comes back; each run goes
 * on from what the last fetched ([RangeFetch]).
 *
 * A request's token is kept in memory only, never in WorkManager's store: a
 * run in a process the app started afresh, with no request here yet, fails
 * at once, and the core starts it again with one.
 */
class WorkTransport(context: Context, private val folder: File) : DownloadTransport {
    private val work = WorkManager.getInstance(context)
    private val io = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** Hears each transfer's progress, end or failure: the core. */
    var events: (TransferEvent) -> Unit = {}

    /** A download's title for its notification, by its ID, while it's known. */
    var titleOf: (downloadId: String) -> String? = { null }

    /** The active requests started in this process, by transfer. */
    private val requests = ConcurrentHashMap<String, TransferRequest>()

    /** Pre-cancel destinations awaiting discard before any subsequent fetch begins. */
    private val pendingDiscard = ConcurrentHashMap<String, File>()

    private class LockEntry {
        val mutex = Mutex()
        var refs = 0
    }

    /** Per-transfer locks held only while a worker or cancel cleanup is active for that ID. */
    private val lockEntries = HashMap<String, LockEntry>()

    override fun start(request: TransferRequest) {
        val last = requests.put(request.id, request)
        // Under way with the same rule and from the same URL, it's left alone; else it goes on under this request.
        val same = last != null && last.url == request.url && last.authorization == request.authorization && last.cellular == request.cellular
        work.enqueueUniqueWork(
            name(request.id),
            if (same) ExistingWorkPolicy.KEEP else ExistingWorkPolicy.REPLACE,
            OneTimeWorkRequestBuilder<DownloadWorker>()
                .setConstraints(Constraints(requiredNetworkType = if (request.cellular) NetworkType.CONNECTED else NetworkType.UNMETERED))
                .setInputData(workDataOf(DownloadWorker.ID to request.id))
                .addTag(TAG)
                .addTag(TRANSFER + request.id)
                .build(),
        )
    }

    override fun stop(id: String) {
        requests.remove(id)
        work.cancelUniqueWork(name(id))
    }

    override fun cancel(id: String) {
        val dest = destination(id)
        requests.remove(id)
        pendingDiscard[id] = dest
        work.cancelUniqueWork(name(id))
        io.launch {
            withTransferLock(id) {
                discardPending(id)
            }
        }
    }

    override fun running(): List<String> = requests.keys.toList()

    /** The request [id] was started with in this process, with its token; null when it wasn't. */
    internal fun request(id: String): TransferRequest? = requests[id]

    /** Clears [id] as active once [request] reaches a terminal result. */
    internal fun finish(id: String, request: TransferRequest) {
        requests.remove(id, request)
    }

    /** Runs [block] while holding the per-transfer lock for [id]. */
    internal suspend fun <T> withTransferLock(id: String, block: suspend () -> T): T {
        val entry = synchronized(lockEntries) {
            lockEntries.getOrPut(id) { LockEntry() }.also { it.refs++ }
        }
        return try {
            entry.mutex.withLock { block() }
        } finally {
            synchronized(lockEntries) {
                if (--entry.refs == 0) lockEntries.remove(id, entry)
            }
        }
    }

    /** Discards any pre-cancel partial file recorded for [id]; call under [withTransferLock]. */
    internal fun discardPending(id: String) {
        pendingDiscard.remove(id)?.let(RangeFetch::discard)
    }

    private fun destination(id: String) = requests[id]?.destination?.let(::File) ?: File(folder, id)

    private fun name(id: String) = "download:$id"

    private companion object {
        const val TAG = "kivo-download"
        const val TRANSFER = "transfer:"
    }
}
