package watch.kivo.player.core.downloads

import okio.Path.Companion.toPath
import watch.kivo.player.core.downloads.db.Download_file as FileRow

/**
 * The device's storage for downloads, as the platform measures it: a
 * folder only downloads use, kept out of backups, the space free beside
 * it, and a file's hash.
 */
internal interface DownloadDisk {
    /** The folder downloads are kept in, an absolute path. */
    val folder: String

    /** Bytes free for downloads on the volume holding [folder]. */
    fun freeBytes(): Long

    /** A file's SHA-256, in lowercase hex. */
    fun sha256(path: String): String
}

/** A download's folder in [DownloadDisk.folder]. */
internal fun DownloadDisk.dir(id: String) = folder.toPath() / id

/** Where a download's file goes. */
internal fun DownloadDisk.path(f: FileRow) = dir(f.download_id) / f.name

/** A file's transfer, as the transport knows it: its download and name. */
internal val FileRow.transferId: String get() = "${download_id}/${name}"
