package watch.kivo.player.core.session

import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.player.PlayTracks
import watch.kivo.player.core.player.TrackShow
import watch.kivo.player.core.settings.QualityOption
import watch.kivo.player.core.settings.qualityMenu

/** Choices available during playback. Unavailable versions stay visible but disabled. */
@ConsistentCopyVisibility
data class PlaybackOptions internal constructor(
    val audioTracks: List<Track> = emptyList(),
    val subtitleTracks: List<Track> = emptyList(),
    val versions: List<Version> = emptyList(),
    val qualities: List<QualityOption> = emptyList(),
) {
    /** One audio track plays as is. Even a single subtitle can be switched off. */
    val hasTrackChoices: Boolean get() = audioTracks.size > 1 || subtitleTracks.isNotEmpty()
}

/** A server play can restart to change tracks. Only rungs below the source bitrate change the picture. */
internal fun streamingOptions(work: WorkDetail?, version: Version?, ladder: List<QualityRung>?): PlaybackOptions {
    val tracks = version?.tracks.orEmpty()
    val bitrate = version?.bitrateBps
    return PlaybackOptions(
        audioTracks = tracks.filter { it.type == TrackType.Audio },
        subtitleTracks = tracks.filter { it.type == TrackType.Subtitle },
        versions = work?.versions.orEmpty(),
        qualities = ladder?.let { qualityMenu(it.filter { rung -> bitrate == null || rung.bitrateBps < bitrate }) }.orEmpty(),
    )
}

/** Offline playback can only switch to streams in the file and subtitles that arrived. */
internal fun downloadOptions(version: Version?, play: PlayStarted?): PlaybackOptions {
    if (version == null || play == null) return PlaybackOptions()
    val tracks = version.tracks.filter {
        when (PlayTracks.show(play, it.id)) {
            is TrackShow.File, is TrackShow.External -> true
            else -> false
        }
    }
    return PlaybackOptions(
        audioTracks = tracks.filter { it.type == TrackType.Audio },
        subtitleTracks = tracks.filter { it.type == TrackType.Subtitle },
    )
}
