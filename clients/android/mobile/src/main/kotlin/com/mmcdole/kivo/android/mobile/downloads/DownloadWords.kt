package com.mmcdole.kivo.android.mobile.downloads

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.ui.display
import com.mmcdole.kivo.api.models.WorkKind
import com.mmcdole.kivo.core.display.runtime
import com.mmcdole.kivo.core.display.size
import com.mmcdole.kivo.core.downloads.DownloadItem
import com.mmcdole.kivo.core.downloads.DownloadProgress
import com.mmcdole.kivo.core.downloads.DownloadStage
import com.mmcdole.kivo.core.downloads.DownloadStatus
import com.mmcdole.kivo.core.downloads.downloadFailure
import com.mmcdole.kivo.core.downloads.progress
import com.mmcdole.kivo.core.downloads.showProgress

/** "Downloading · 52%", or "Queued" with no percent. */
@Composable
fun words(progress: DownloadProgress): String {
    val word = stringResource(
        when (progress.stage) {
            DownloadStage.Queued -> R.string.mobile_download_queued
            DownloadStage.Preparing -> R.string.mobile_download_preparing
            DownloadStage.Downloading -> R.string.mobile_download_downloading
            DownloadStage.WaitingForWifi -> R.string.mobile_download_waiting_wifi
            DownloadStage.WaitingForServer -> R.string.mobile_download_waiting_server
            DownloadStage.Offline -> R.string.mobile_download_offline
            DownloadStage.Paused -> R.string.mobile_download_paused
        },
    )
    return progress.percent?.let { stringResource(R.string.mobile_download_percent, word, it) } ?: word
}

/**
 * A row's line under its title. While it's under way, its state and how
 * much of the whole job is done; once it's here, how long it plays and its
 * size, a book's authors in its runtime's place. A failed one says only why.
 */
@Composable
fun downloadLine(item: DownloadItem): String {
    item.progress?.let { return words(it) }
    (item.status as? DownloadStatus.Failed)?.let { return display.downloadFailure(it.reason) }
    val what = if (item.kind == WorkKind.Book) item.authors else item.durationMs?.takeIf { it > 0 }?.let { display.runtime(it) }
    return listOfNotNull(what, display.size(item.sizeBytes)).joinToString(" · ")
}

/**
 * A show's line under its name: "6 episodes · 2.3 GB" once every episode
 * that hasn't failed is here, else one state for the whole show. When every
 * one failed, why the first did.
 */
@Composable
fun showLine(episodes: List<DownloadItem>): String {
    showProgress(episodes)?.let { return words(it) }
    val ready = episodes.filter { it.status == DownloadStatus.Ready }
    if (ready.isEmpty()) episodes.firstNotNullOfOrNull { it.status as? DownloadStatus.Failed }?.let { return display.downloadFailure(it.reason) }
    return pluralStringResource(R.plurals.mobile_download_episodes_size, ready.size, ready.size, display.size(ready.sumOf { it.sizeBytes }))
}

/** A row's title: an episode's number leads it on its show's page ([numbered]), "2. Trouble in Lumpy Space". */
fun downloadTitle(item: DownloadItem, numbered: Boolean): String =
    item.episode?.takeIf { numbered }?.let { "$it. ${item.title}" } ?: item.title

/** The state in short, under a detail page's actions: "Downloaded" once it's here, "Download failed", else the line's words. */
@Composable
fun downloadBadge(item: DownloadItem): String {
    item.progress?.let { return words(it) }
    return stringResource(if (item.status is DownloadStatus.Failed) R.string.mobile_download_failed else R.string.mobile_downloaded)
}
