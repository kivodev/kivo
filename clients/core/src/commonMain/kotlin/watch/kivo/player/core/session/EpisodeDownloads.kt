package watch.kivo.player.core.session

import watch.kivo.player.api.models.DownloadEstimate
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.downloads.DownloadStart
import watch.kivo.player.core.settings.DownloadQuality

/** One choice for the whole batch. The total is exact only when every file goes as is. */
@ConsistentCopyVisibility
data class EpisodeOption internal constructor(val quality: DownloadQuality, val sizeBytes: Long, val asIs: Boolean)

/** A snapshot of the episodes still needed when the user picks a quality. */
class EpisodePlan internal constructor(
    internal val workIds: List<String>,
    val options: List<EpisodeOption>,
    /** Whether any episode was playable, including those already on the device. */
    val hasPlayable: Boolean,
) {
    val count: Int get() = workIds.size
}

/** Requests accepted, refused or left unattempted. Transfers continue in the background. */
@ConsistentCopyVisibility
data class EpisodeDownloadResult internal constructor(
    val started: Int,
    val failed: Int,
    val remaining: Int,
    /** The failure that stopped the batch, or the first individual failure. */
    val problem: DownloadStart?,
)

internal fun episodePlanFor(estimates: List<DownloadEstimate>, kept: Set<String>): EpisodePlan {
    val wanted = estimates.filter { it.playable && it.workId !in kept }
    val options = wanted.firstOrNull()?.options.orEmpty().mapNotNull { option ->
        val quality = DownloadQuality.parseOrNull(option.quality) ?: return@mapNotNull null
        val parts = wanted.map { episode ->
            episode.options.firstOrNull { it.quality == option.quality } ?: return@mapNotNull null
        }
        EpisodeOption(quality, parts.sumOf { it.sizeBytes }, parts.all { it.asIs })
    }
    return EpisodePlan(wanted.map { it.workId }, options, estimates.any { it.playable })
}

internal suspend fun startEpisodes(workIds: List<String>, start: suspend (String) -> DownloadStart): EpisodeDownloadResult {
    var started = 0
    var failed = 0
    var problem: DownloadStart? = null
    for (id in workIds) {
        val result = start(id)
        if (result is DownloadStart.Started) {
            started++
            continue
        }
        failed++
        if (result is DownloadStart.NoRoom || result is DownloadStart.Failed && result.problem == RequestProblem.Unreachable) {
            problem = result
            break
        }
        if (problem == null) problem = result
    }
    return EpisodeDownloadResult(started, failed, workIds.size - started - failed, problem)
}
