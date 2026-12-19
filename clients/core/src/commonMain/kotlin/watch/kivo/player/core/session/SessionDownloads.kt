package watch.kivo.player.core.session

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import watch.kivo.player.api.models.DownloadEstimate
import watch.kivo.player.api.models.DownloadEstimateItem
import watch.kivo.player.core.Done
import watch.kivo.player.core.Load
import watch.kivo.player.core.RequestProblem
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
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map

/** A server's downloads on the device ([KivoSession.downloads]): the list, and what the user does with them. */
class SessionDownloads internal constructor(private val device: Downloads, private val session: KivoSession) {
    private val downloads: Downloads
        get() = device.also { it.requireAttached(session.connection) }

    /** This account's downloads on the device, newest first. */
    val items: Flow<List<DownloadItem>> = device.itemsFor(session.connection).catch { emit(emptyList()) }

    /** The works being asked of the server now, before their downloads are listed: a download button shows it's waiting. */
    val asking: Flow<Set<String>> = device.askingFor(session.connection).catch { emit(emptySet()) }

    /**
     * What downloading each of [choices] would be at each quality, for the
     * download menu; a season's or series' episodes in one call.
     */
    @Throws(Exception::class)
    suspend fun estimates(choices: List<PlayChoice>): List<DownloadEstimate> = downloads.estimate(
        choices.map { DownloadEstimateItem(workId = it.workId, versionId = it.versionId, audioTrackId = it.audioTrackId, subtitleTrackId = it.subtitleTrackId) },
    )

    private val kept = device.requestedWorks(session.connection)

    /** Read every season before offering the batch. Only local availability changes while the sheet is open. */
    fun episodePlan(seasonIds: List<String>): Flow<Load<EpisodePlan>> = flow<Load<EpisodePlan>> {
        emit(Load.Loading)
        val ids = linkedSetOf<String>()
        for (season in seasonIds.distinct()) {
            val read = session.library.children(season).first { it !is Load.Loading }
            if (read is Load.Failed) {
                emit(read)
                return@flow
            }
            read.getOrNull().orEmpty().mapTo(ids) { it.id }
        }
        val episodeEstimates = ids.chunked(ESTIMATE_LIMIT).flatMap { batch ->
            session.scope.ensureActive()
            estimates(batch.map { PlayChoice(it) })
        }
        emitAll(kept.map { Load.Loaded(episodePlanFor(episodeEstimates, it)) })
    }.catch { error ->
        if (error is CancellationException) throw error
        emit(Load.Failed(RequestProblem.of(error)))
    }

    /** Recheck the selection in case another request started while the sheet was open. */
    @Throws(CancellationException::class)
    suspend fun downloadEpisodes(plan: EpisodePlan, quality: DownloadQuality): EpisodeDownloadResult {
        val existing = try {
            kept.first()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            return EpisodeDownloadResult(0, 0, plan.count, DownloadStart.Failed(RequestProblem.of(e)))
        }
        return startEpisodes(plan.workIds.filterNot { it in existing }) { id ->
            session.scope.ensureActive()
            download(PlayChoice(id), quality)
        }
    }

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

    /** Removes only the calling account's downloads, including unfinished transfers. */
    @Throws(CancellationException::class)
    suspend fun removeAll(): Done<Unit> = done { device.removeAll(session.connection) }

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
}

// Maximum items in the server's DownloadEstimateRequest.
private const val ESTIMATE_LIMIT = 1_000
