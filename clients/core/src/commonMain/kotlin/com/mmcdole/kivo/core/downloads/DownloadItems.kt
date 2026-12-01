package com.mmcdole.kivo.core.downloads

import com.mmcdole.kivo.api.models.DownloadDelivery
import com.mmcdole.kivo.api.models.TrackDelivery
import com.mmcdole.kivo.api.models.WorkDetail
import com.mmcdole.kivo.api.models.WorkKind
import com.mmcdole.kivo.core.auth.imagePath
import com.mmcdole.kivo.core.kivoJson
import com.mmcdole.kivo.core.settings.DownloadQuality
import kotlinx.serialization.SerializationException
import okio.Path.Companion.toPath
import com.mmcdole.kivo.api.models.Download as ServerDownload
import com.mmcdole.kivo.core.downloads.db.Download as Row
import com.mmcdole.kivo.core.downloads.db.Download_file as FileRow

/** A download's row with its stored plan and a book's authors read. */
internal class StoredDownload(val row: Row, val plan: ServerDownload?, val authors: String?)

/** Projects a stored download row, its files and live transfer state into a [DownloadItem]. */
internal fun Downloads.buildItem(
    stored: StoredDownload,
    files: List<FileRow>,
    live: Transfers.Live?,
    conditions: Transfers.Conditions,
    slotted: Boolean,
): DownloadItem {
    val row = stored.row
    val plan = stored.plan
    val received = files.filter { it.role == Downloads.PART }.sumOf { if (it.state == Downloads.DONE) it.size_bytes ?: 0 else live?.received?.get(it.name) ?: 0 }
    val status = when {
        plan == null -> DownloadStatus.Failed(row.reason ?: Downloads.PLAN_UNREADABLE)
        row.state == Downloads.QUEUED -> DownloadStatus.Queued
        row.state == Downloads.CONVERTING -> DownloadStatus.Converting(row.progress ?: 0.0, row.remaining_ms)
        row.state == Downloads.DOWNLOADING -> Transfers.waitingFor(files, live, conditions, slotted)?.let { DownloadStatus.Waiting(it, received, row.size_bytes) }
            ?: DownloadStatus.Downloading(received, row.size_bytes, live?.bytesPerSecond ?: 0)
        row.state == Downloads.PAUSED -> DownloadStatus.Paused(received, row.size_bytes)
        row.state == Downloads.READY -> DownloadStatus.Ready
        else -> DownloadStatus.Failed(row.reason ?: "unknown")
    }
    fun artwork(name: String) = files.firstOrNull { it.role == Downloads.ARTWORK && it.name == name && it.state == Downloads.DONE }?.let { path(it).toString() }
    return DownloadItem(
        id = row.id, workId = row.work_id, versionId = plan?.versionId ?: row.asked_version.orEmpty(), title = row.title, kind = WorkKind.of(row.kind),
        seriesId = row.series_id, seriesTitle = row.series_title, season = row.season?.toInt(), episode = row.episode?.toInt(),
        authors = stored.authors, quality = DownloadQuality.parseOrNull(row.quality),
        durationMs = plan?.durationMs?.toLong(),
        sizeBytes = row.size_bytes, sizeExact = status == DownloadStatus.Ready || plan?.sizeExact == true,
        prepared = plan?.delivery == DownloadDelivery.Conversion, status = status,
        artworkPath = artwork(Downloads.ARTWORK_NAME), posterPath = artwork(Downloads.POSTER_NAME),
        createdAtMs = row.created_at,
    )
}

/** A book's authors, from its work as downloaded; null for one stored in a shape this app no longer reads. */
internal fun authorsOf(row: Row): String? = if (row.kind != WorkKind.Book.value) {
    null
} else {
    try {
        kivoJson.decodeFromString(WorkDetail.serializer(), withTrackNames(row.work)).book?.authors?.takeIf { it.isNotEmpty() }?.joinToString(", ") { it.name }
    } catch (_: SerializationException) {
        null
    }
}

/** The files of a download the server has ready: its parts, its subtitle files, their fonts. */
internal fun filesOf(id: String, d: ServerDownload): List<FileRow> = buildList {
    d.parts.forEachIndexed { i, p ->
        add(FileRow(id, "part-$i.${Downloads.extension(p.contentType)}", Downloads.PART, p.url, p.sizeBytes, p.etag, p.sha256, Downloads.WAITING, 0, 0))
    }
    for (sub in d.tracks.filter { it.delivery == TrackDelivery.External }) {
        val url = sub.url ?: continue
        add(FileRow(id, Downloads.subtitleName(sub.trackId, sub.codec.orEmpty()), Downloads.SUBTITLE, url, null, null, null, Downloads.WAITING, 0, 0))
        for (font in sub.fonts.orEmpty()) add(FileRow(id, Downloads.fontName(font), Downloads.FONT, font, null, null, null, Downloads.WAITING, 0, 0))
    }
}.distinctBy { it.name }

internal fun fileRow(id: String, role: String, name: String, url: String) =
    FileRow(id, name, role, url, null, null, null, Downloads.WAITING, 0, 0)

internal fun decodePlan(row: Row): ServerDownload =
    // Migration (downloads): remove after every client has updated past this release.
    kivoJson.decodeFromString(ServerDownload.serializer(), withSizeExact(row.plan))

/** [decodePlan], or null for one stored in a shape this app no longer reads. */
internal fun readablePlan(row: Row): ServerDownload? = try {
    decodePlan(row)
} catch (_: SerializationException) {
    null
}

internal fun planJson(d: ServerDownload): String = kivoJson.encodeToString(ServerDownload.serializer(), d)

/**
 * Downloads in the order they come here: as they were asked for,
 * and a show's episodes asked for together, each within [TOGETHER]
 * of the one before, in season and episode order.
 */
internal fun orderDownloads(rows: List<Row>): List<Row> {
    val asked = rows.sortedBy { it.created_at }
    val batch = mutableMapOf<String, Long>()
    // Each series' latest batch: when it began, and when its last episode was asked for.
    val latest = mutableMapOf<String, Pair<Long, Long>>()
    for (row in asked) {
        val series = row.series_id
        if (series == null) {
            batch[row.id] = row.created_at
            continue
        }
        val last = latest[series]
        val began = if (last != null && row.created_at - last.second <= TOGETHER.inWholeMilliseconds) last.first else row.created_at
        latest[series] = began to row.created_at
        batch[row.id] = began
    }
    return asked.sortedWith(
        compareBy<Row>({ batch[it.id] }, { it.series_id.orEmpty() }, { it.season ?: 0 }, { it.episode ?: 0 }, { it.created_at }),
    )
}

/** The work's artwork as its row shows it: an episode's still, else its poster, still or backdrop. */
internal fun artworkUrl(work: WorkDetail): String? {
    val images = work.images
    val first = if (work.episode != null) images.still ?: images.poster else images.poster ?: images.still
    return (first ?: images.backdrop)?.let { imagePath(it.id, 480) }
}

/** An episode's series poster, as its show's row shows it; null for anything else. */
internal fun posterUrl(work: WorkDetail): String? = work.episode?.let { work.images.poster }?.let { imagePath(it.id, 480) }

/** A download's folder in [DownloadDisk.folder]. */
internal fun DownloadDisk.dir(id: String) = folder.toPath() / id

/** Where a download's file goes. */
internal fun DownloadDisk.path(f: FileRow) = dir(f.download_id) / f.name

/** A file's transfer, as the transport knows it: its download and name. */
internal val FileRow.transferId: String get() = "${download_id}/${name}"
