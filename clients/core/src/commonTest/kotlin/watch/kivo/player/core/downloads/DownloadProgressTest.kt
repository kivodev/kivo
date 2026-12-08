package watch.kivo.player.core.downloads

import watch.kivo.player.api.models.WorkKind
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class DownloadProgressTest {
    private fun item(status: DownloadStatus, prepared: Boolean = true) = DownloadItem(
        id = "d", workId = "w", versionId = "v", title = "Half Loop", kind = WorkKind.Episode,
        seriesId = null, seriesTitle = null, season = null, episode = null, authors = null, quality = null,
        durationMs = null, sizeBytes = 0, sizeExact = false, prepared = prepared, status = status,
        artworkPath = null, posterPath = null, createdAtMs = 0,
    )

    private fun preparing(progress: Double) = DownloadStatus.Converting(progress, null)

    private fun downloading(percent: Long) = DownloadStatus.Downloading(percent, 100, 0)

    @Test
    fun aConvertedDownloadIsHalfDoneOnceConvertedAndOnlyAllDoneOnceHere() {
        assertEquals(22, item(preparing(0.45)).done)
        assertNull(item(preparing(0.45), prepared = false).done, "only its subtitle is prepared")
        assertEquals(70, item(DownloadStatus.Paused(40, 100)).done)
        assertEquals(63, item(downloading(63), prepared = false).done)
        assertEquals(99, item(downloading(100)).done)
        assertEquals(100, item(DownloadStatus.Ready).done)
        assertNull(item(DownloadStatus.Failed("notEnoughSpace")).done)
    }

    @Test
    fun theStageSaysWhatHoldsItAndInLineWithNothingDoneHasNoPercent() {
        assertEquals(DownloadProgress(DownloadStage.Queued, null), item(DownloadStatus.Queued).progress)
        assertEquals(DownloadProgress(DownloadStage.Queued, null), item(DownloadStatus.Waiting(WaitReason.Turn, 0, 100), prepared = false).progress)
        assertEquals(DownloadProgress(DownloadStage.WaitingForWifi, 60), item(DownloadStatus.Waiting(WaitReason.Wifi, 20, 100)).progress)
        assertEquals(DownloadProgress(DownloadStage.Offline, 50), item(DownloadStatus.Waiting(WaitReason.Network, 0, 100)).progress)
        assertEquals(0.22f, item(preparing(0.45)).progress?.fraction)
        assertNull(item(DownloadStatus.Ready).progress)
    }

    @Test
    fun aShowIsOneStateAndTheAverageOfItsEpisodesThatHaventFailed() {
        val queued = item(DownloadStatus.Queued)
        val failed = item(DownloadStatus.Failed("notEnoughSpace"))
        assertEquals(DownloadProgress(DownloadStage.Downloading, 23), showProgress(listOf(item(preparing(0.52)), item(preparing(0.40)))))
        assertEquals(DownloadProgress(DownloadStage.Downloading, 17), showProgress(listOf(item(DownloadStatus.Ready), item(downloading(50))) + List(8) { queued }))
        assertEquals(DownloadProgress(DownloadStage.Queued, 50), showProgress(listOf(item(DownloadStatus.Ready), queued)))
        assertEquals(DownloadProgress(DownloadStage.Queued, null), showProgress(listOf(queued, queued)))
        assertEquals(DownloadProgress(DownloadStage.Downloading, 26), showProgress(listOf(item(preparing(0.52)), failed)))
        assertNull(showProgress(listOf(item(DownloadStatus.Ready), item(DownloadStatus.Ready))))
    }
}
