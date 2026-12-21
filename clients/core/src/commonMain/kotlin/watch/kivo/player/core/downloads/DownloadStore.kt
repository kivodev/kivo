package watch.kivo.player.core.downloads

import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkUserState
import watch.kivo.player.core.server.imagePath
import watch.kivo.player.core.kivoJson
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.SerializationException
import kotlin.time.Instant
import watch.kivo.player.api.models.Download as ServerDownload
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.core.downloads.db.Download as Row
import watch.kivo.player.core.downloads.db.Download_file as FileRow
import watch.kivo.player.core.downloads.db.DownloadsQueries

/** The row and file writes shared by incoming plans and new requests.
 * Transfers use the same lock for their writes.
 */
internal class DownloadStore(
    val q: DownloadsQueries,
    val lock: Mutex,
    private val now: () -> Long,
    private val server: StateFlow<DownloadServer?>,
) {
    fun row(id: String): Row? = q.download(id).executeAsOneOrNull()?.takeIf { server.value?.owns(it) == true }

    /** Keep a download that appeared while the server was preparing its answer. */
    suspend fun insert(
        id: String,
        serverId: String,
        user: String,
        request: DownloadRequest,
        work: WorkDetail,
        created: ServerDownload,
    ): Row? = lock.withLock {
        val existing = q.downloadByWork(serverId, user, work.id).executeAsOneOrNull()
        if (existing != null) return@withLock existing
        val episode = work.episode
        q.transaction {
            q.insertDownload(
                Row(
                    id = id, server_id = serverId, account_id = user, remote_id = created.id, work_id = work.id,
                    asked_version = request.versionId, asked_audio = request.audioTrackId, asked_subtitle = request.subtitleTrackId,
                    quality = created.quality, state = QUEUED, progress = null, remaining_ms = null, reason = null,
                    plan = planJson(created),
                    work = kivoJson.encodeToString(WorkDetail.serializer(), work), title = work.title, kind = work.kind.value,
                    series_id = episode?.seriesId, series_title = episode?.seriesTitle, season = episode?.seasonNumber?.toLong(), episode = episode?.number?.toLong(),
                    size_bytes = created.sizeBytes,
                    created_at = now(), completed_at = null, position_ms = null, progress_revision = null,
                ),
            )
            artwork(work)?.let { q.insertFile(fileRow(id, ARTWORK, ARTWORK_NAME, it)) }
            poster(work)?.let { q.insertFile(fileRow(id, ARTWORK, POSTER_NAME, it)) }
        }
        null
    }

    /** Replace the file manifest under [lock]. The caller discards removed files before releasing it. */
    fun replaceFiles(row: Row, d: ServerDownload, plan: String): List<FileRow> {
        val id = row.id
        val kept = q.files(id).executeAsList().associateBy { it.name }
        val files = filesOf(id, d)
        // A file an earlier plan named that this one doesn't goes, so it neither takes room nor counts as here.
        val dropped = kept.values.filter { it.role != ARTWORK && files.none { f -> f.name == it.name } }
        q.transaction {
            for (f in dropped) q.deleteFile(id, f.name)
            for (f in files) {
                val old = kept[f.name]
                q.insertFile(if (old != null && old.state == DONE && old.size_bytes == f.size_bytes && old.sha256 == f.sha256) old else f)
            }
            q.setServerState(if (row.state == PAUSED) PAUSED else DOWNLOADING, null, null, null, plan, d.sizeBytes, id)
        }
        return dropped
    }

    /** The files of a download the server has ready: its parts, its subtitle files, their fonts. */
    private fun filesOf(id: String, d: ServerDownload): List<FileRow> = buildList {
        d.parts.forEachIndexed { i, p ->
            add(FileRow(id, "part-$i.${extension(p.contentType)}", PART, p.url, p.sizeBytes, p.etag, p.sha256, WAITING, 0, 0))
        }
        for (sub in d.tracks.filter { it.delivery == TrackDelivery.External }) {
            val url = sub.url ?: continue
            add(FileRow(id, subtitleName(sub.trackId, sub.codec.orEmpty()), SUBTITLE, url, null, null, null, WAITING, 0, 0))
            for (font in sub.fonts.orEmpty()) add(FileRow(id, fontName(font), FONT, font, null, null, null, WAITING, 0, 0))
        }
    }.distinctBy { it.name }

    private fun fileRow(id: String, role: String, name: String, url: String) = FileRow(id, name, role, url, null, null, null, WAITING, 0, 0)
    /** A subtitle file's name by its track and codec: `.vtt`, `.ass` or `.sup`. */
    private fun subtitleName(trackId: String, codec: String) = "subtitle-$trackId." + when (codec) {
        "webvtt" -> "vtt"
        "hdmv_pgs_subtitle" -> "sup"
        else -> codec
    }

    private fun fontName(url: String) = "font-" + url.substringAfterLast('/')

    /** A file's extension by its type, as AVPlayer and Media3 need it. */
    private fun extension(contentType: String): String = when (contentType.substringBefore(';').trim()) {
        "video/mp4" -> "mp4"
        "audio/mp4" -> "m4a"
        "audio/mpeg" -> "mp3"
        "audio/aac" -> "aac"
        "audio/flac" -> "flac"
        "audio/ogg" -> "ogg"
        "video/x-matroska" -> "mkv"
        "video/webm" -> "webm"
        "video/mp2t" -> "ts"
        "video/x-msvideo" -> "avi"
        else -> "bin"
    }

    /** The work's artwork as its row shows it: an episode's still, else its poster, still or backdrop. */
    private fun artwork(work: WorkDetail): String? {
        val images = work.images
        val first = if (work.episode != null) images.still ?: images.poster else images.poster ?: images.still
        return (first ?: images.backdrop)?.let { imagePath(it.id, 480) }
    }

    /** An episode's series poster, as its show's row shows it; null for anything else. */
    private fun poster(work: WorkDetail): String? = work.episode?.let { work.images.poster }?.let { imagePath(it.id, 480) }
}

/** The download owns the current position. Its metadata is a snapshot from when it was saved. */
internal fun readableWork(row: Row): WorkDetail? {
    val work = try {
        kivoJson.decodeFromString(WorkDetail.serializer(), row.work)
    } catch (_: SerializationException) {
        return null
    }
    val position = row.position_ms ?: return work
    val state = work.userState ?: WorkUserState(played = false)
    val revision = row.progress_revision?.let(Instant::fromEpochMilliseconds) ?: state.progressUpdatedAt
    return work.copy(userState = state.copy(positionMs = position.toInt().takeIf { it > 0 }, progressUpdatedAt = revision))
}

internal fun plan(row: Row): ServerDownload =
    kivoJson.decodeFromString(ServerDownload.serializer(), row.plan)

/** [plan], or null for one stored in a shape this app no longer reads. */
internal fun readablePlan(row: Row): ServerDownload? = try {
    plan(row)
} catch (_: SerializationException) {
    null
}

internal fun planJson(d: ServerDownload) = kivoJson.encodeToString(ServerDownload.serializer(), d)

// A download's states, as stored.
internal const val QUEUED = "queued"
internal const val CONVERTING = "converting"
internal const val DOWNLOADING = "downloading"
internal const val READY = "ready"
internal const val FAILED = "failed"
internal const val PAUSED = "paused"

// A file's.
internal const val WAITING = "waiting"
internal const val DONE = "done"

// Its roles.
internal const val PART = "part"
internal const val SUBTITLE = "subtitle"
internal const val FONT = "font"
internal const val ARTWORK = "artwork"

/** The server's reason for a download whose plan can't be read. */
internal const val PLAN_UNREADABLE = "planUnreadable"
// The artwork files' names.
internal const val ARTWORK_NAME = "artwork"
internal const val POSTER_NAME = "poster"
