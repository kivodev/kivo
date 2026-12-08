package watch.kivo.player.core.downloads

import kotlin.math.floor

/** Where a download under way is: in line, prepared on the server, coming, waiting for something, or paused. */
enum class DownloadStage { Queued, Preparing, Downloading, WaitingForWifi, WaitingForServer, Offline, Paused }

/**
 * Where a download under way is, as its line says it and its ring draws it:
 * a stage, and how much of the whole job is done, 0 to 100, once there's
 * something to measure. In line with nothing done, there's no percent.
 */
data class DownloadProgress(val stage: DownloadStage, val percent: Int?) {
    /** The ring's fill, 0 to 1. */
    val fraction: Float? get() = percent?.let { it / 100f }

    /** The accent while it's prepared or comes; grey while it's in line, waits or is paused. */
    val active: Boolean get() = stage == DownloadStage.Preparing || stage == DownloadStage.Downloading

    companion object {
        fun of(stage: DownloadStage, percent: Int?) = DownloadProgress(stage, percent.takeUnless { stage == DownloadStage.Queued && it == 0 })
    }
}

/**
 * How much of a download's whole job is done, 0 to 100, rounded down so
 * it's 100 only once it's here. One the server converts is half done once
 * converted and the rest as it comes; an original only comes. Null while
 * nothing has started, while the server prepares only an original's
 * subtitle, and once it failed.
 */
val DownloadItem.done: Int?
    get() {
        val share = when (val s = status) {
            DownloadStatus.Ready -> return 100
            is DownloadStatus.Queued, is DownloadStatus.Failed -> return null
            is DownloadStatus.Converting -> if (prepared) s.progress / 2 else return null
            is DownloadStatus.Downloading -> came(s.receivedBytes, s.totalBytes)
            is DownloadStatus.Waiting -> came(s.receivedBytes, s.totalBytes)
            is DownloadStatus.Paused -> came(s.receivedBytes, s.totalBytes)
        }
        return floor(share.coerceIn(0.0, 1.0) * 100 + 1e-9).toInt().coerceAtMost(99)
    }

private fun DownloadItem.came(received: Long, total: Long): Double {
    val here = if (total > 0) received.toDouble() / total else 0.0
    return if (prepared) 0.5 + here / 2 else here
}

/** Where a download under way is; null once it's here or failed. */
val DownloadItem.progress: DownloadProgress?
    get() = when (val s = status) {
        is DownloadStatus.Queued -> DownloadProgress.of(DownloadStage.Queued, null)
        is DownloadStatus.Converting -> DownloadProgress.of(DownloadStage.Preparing, done)
        is DownloadStatus.Downloading -> DownloadProgress.of(DownloadStage.Downloading, done)
        is DownloadStatus.Waiting -> DownloadProgress.of(
            when (s.reason) {
                WaitReason.Turn -> DownloadStage.Queued
                WaitReason.Wifi -> DownloadStage.WaitingForWifi
                WaitReason.Server -> DownloadStage.WaitingForServer
                WaitReason.Network -> DownloadStage.Offline
            },
            done,
        )
        is DownloadStatus.Paused -> DownloadProgress.of(DownloadStage.Paused, done)
        DownloadStatus.Ready, is DownloadStatus.Failed -> null
    }

/**
 * Where a show's [episodes] are together, each that hasn't failed counting
 * the same: Downloading while any is prepared or comes, else what holds
 * them, a wait, a pause or the line; null once every one of them is here.
 */
fun showProgress(episodes: List<DownloadItem>): DownloadProgress? {
    val counted = episodes.filter { it.status !is DownloadStatus.Failed }
    val stages = counted.mapNotNull { it.progress?.stage }
    val stage = when {
        stages.any { it == DownloadStage.Preparing || it == DownloadStage.Downloading } -> DownloadStage.Downloading
        else -> stages.firstOrNull { it == DownloadStage.WaitingForWifi || it == DownloadStage.WaitingForServer || it == DownloadStage.Offline }
            ?: listOf(DownloadStage.Paused, DownloadStage.Queued).firstOrNull { it in stages }
    } ?: return null
    return DownloadProgress.of(stage, counted.sumOf { it.done ?: 0 } / counted.size)
}
