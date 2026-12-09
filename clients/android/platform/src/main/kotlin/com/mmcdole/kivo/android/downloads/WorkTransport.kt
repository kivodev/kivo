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

    /** Fixed stripe of locks serializing file access per transfer without unbounded map growth. */
    private val locks = Array(16) { Mutex() }

    override fun start(request: TransferRequest) {
        val last = requests.put(request.id, request)
        // Under way with the same rule and from the same URL, it's left alone; else it goes on under this request.
        val same = last != null && last.url == request.url && last.cellular == request.cellular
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
        work.cancelUniqueWork(name(id))
        io.launch {
            lock(id).withLock {
                if (!requests.containsKey(id)) RangeFetch.discard(dest)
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

    internal fun lock(id: String): Mutex = locks[(id.hashCode() and 0x7fffffff) % locks.size]

    private fun destination(id: String) = requests[id]?.destination?.let(::File) ?: File(folder, id)

    private fun name(id: String) = "download:$id"

    private companion object {
        const val TAG = "kivo-download"
        const val TRANSFER = "transfer:"
    }
}
