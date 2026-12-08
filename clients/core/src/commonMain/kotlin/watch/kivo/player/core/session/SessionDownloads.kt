package watch.kivo.player.core.session

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import watch.kivo.player.api.models.DownloadEstimate
import watch.kivo.player.api.models.DownloadEstimateItem
import watch.kivo.player.core.Done
import watch.kivo.player.core.done
import watch.kivo.player.core.downloads.DownloadItem
import watch.kivo.player.core.downloads.DownloadRequest
import watch.kivo.player.core.downloads.DownloadStart
import watch.kivo.player.core.downloads.DownloadStorage
import watch.kivo.player.core.downloads.Downloads
import watch.kivo.player.core.downloads.started
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.settings.DownloadQuality
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.catch

/** A server's downloads on the device ([KivoSession.downloads]): the list, and what the user does with them. */
class SessionDownloads internal constructor(private val downloads: Downloads) {
    /** This server's downloads on the device, newest first. */
    val items: Flow<List<DownloadItem>> = downloads.items.catch { emit(emptyList()) }

    /** The works being asked of the server now, before their downloads are listed: a download button shows it's waiting. */
    val asking: Flow<Set<String>> = downloads.asking.catch { emit(emptySet()) }

    /** How many downloads the availability checks deleted, until [deletionsSeen]. */
    val deleted: Flow<Int> = downloads.deleted.catch { emit(0) }

    /**
     * What downloading each of [choices] would be at each quality, for the
     * download menu; a season's or series' episodes in one call.
     */
    @Throws(Exception::class)
    suspend fun estimates(choices: List<PlayChoice>): List<DownloadEstimate> = downloads.estimate(
        choices.map { DownloadEstimateItem(workId = it.workId, versionId = it.versionId, audioTrackId = it.audioTrackId, subtitleTrackId = it.subtitleTrackId) },
    )

    /** Downloads [choice] at [quality], or the download quality setting's when null. */
    @DefaultArgumentInterop.Enabled
    @Throws(CancellationException::class)
    suspend fun download(choice: PlayChoice, quality: DownloadQuality? = null): DownloadStart = started {
        downloads.download(DownloadRequest(choice.workId, choice.versionId, choice.audioTrackId, choice.subtitleTrackId, quality))
    }

    @Throws(CancellationException::class)
    suspend fun delete(id: String): Done<Unit> = done { downloads.delete(id) }

    /** Deletes a show's or a selection's downloads, cancelling those still under way. */
    @Throws(CancellationException::class)
    suspend fun delete(ids: List<String>): Done<Unit> = done { downloads.delete(ids) }

    /** Asks again for a failed download. */
    @Throws(CancellationException::class)
    suspend fun retry(id: String): DownloadStart = started { downloads.retry(id); id }

    /** Pauses a download coming to the device, keeping what arrived. */
    @Throws(CancellationException::class)
    suspend fun pause(id: String): Done<Unit> = done { downloads.pause(id) }

    /** Resumes a paused download from where it stopped. */
    @Throws(CancellationException::class)
    suspend fun resume(id: String): Done<Unit> = done { downloads.resume(id) }

    /** Brings the downloads up to date with the server: on returning to the foreground, and once the server is reached. */
    @Throws(Exception::class)
    suspend fun sync() = downloads.sync()

    /**
     * Starts the downloads the server has finished preparing, for the
     * platform's background refresh. Returns whether any is still in line
     * or being prepared, so the refresh is asked for again.
     */
    @Throws(Exception::class)
    suspend fun startReady(): Boolean = downloads.startReady()

    /** The space downloads take, and what's free beside them. */
    @Throws(Exception::class)
    suspend fun storage(): DownloadStorage = downloads.storage()

    /** The Downloads list has said how many downloads the checks deleted. */
    fun deletionsSeen() = downloads.deletionsSeen()
}
