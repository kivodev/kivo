package watch.kivo.player.core.downloads

import watch.kivo.player.core.downloads.db.DownloadsQueries
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext
import okio.FileSystem
import okio.SYSTEM

/**
 * The space downloads take in [disk]'s folder and what's free beside it,
 * and whether another fits beside those under way, by what of each has
 * arrived ([received]).
 */
internal class Storage(
    private val q: DownloadsQueries,
    private val disk: DownloadDisk,
    private val server: StateFlow<DownloadServer?>,
    private val received: (id: String) -> Long,
) {
    private val fs = FileSystem.SYSTEM

    /** The space downloads take, and what's free beside them, read off the main thread. */
    suspend fun storage(): DownloadStorage = withContext(Dispatchers.IO) {
        val current = server.value
        val (mine, others) = q.downloadOwners().executeAsList().partition {
            current != null && it.server_id == current.connection.serverId && it.account_id == current.accountId
        }
        DownloadStorage(
            usedBytes = mine.sumOf { size(it.id) },
            freeBytes = disk.freeBytes(),
            otherBytes = others.sumOf { size(it.id) },
            hasDownloads = mine.isNotEmpty(),
            hasOtherDownloads = others.isNotEmpty(),
        )
    }

    private fun size(id: String): Long {
        val dir = disk.dir(id)
        if (!fs.exists(dir)) return 0
        return fs.listRecursively(dir).sumOf { fs.metadataOrNull(it)?.size ?: 0 }
    }

    /** Throws [NotEnoughSpaceException] unless [bytes] fit beside the downloads under way, with headroom. */
    fun ensureRoom(bytes: Long, excluding: String? = null) {
        val s = server.value ?: return
        val pending = q.downloads(s.connection.serverId, s.accountId).executeAsList()
            .filter { it.id != excluding && (it.state == QUEUED || it.state == CONVERTING || it.state == DOWNLOADING || it.state == PAUSED) }
            .sumOf { (it.size_bytes - received(it.id)).coerceAtLeast(0) }
        val short = bytes + pending + HEADROOM_BYTES - disk.freeBytes()
        if (short > 0) throw NotEnoughSpaceException(short)
    }
}

/** Local storage for this account and everyone else. Queued downloads may have no files yet. */
data class DownloadStorage(
    val usedBytes: Long,
    val freeBytes: Long,
    val otherBytes: Long = 0,
    val hasDownloads: Boolean = usedBytes > 0,
    val hasOtherDownloads: Boolean = otherBytes > 0,
) {
    val totalBytes: Long get() = usedBytes + otherBytes
}

/** The device hasn't room for a download: [shortBytes] more must be freed. */
internal class NotEnoughSpaceException(val shortBytes: Long) : Exception("not enough space: $shortBytes bytes short")

/** Room kept free beyond the downloads under way, so the device isn't filled to the last byte. */
internal const val HEADROOM_BYTES: Long = 256L * 1024 * 1024
