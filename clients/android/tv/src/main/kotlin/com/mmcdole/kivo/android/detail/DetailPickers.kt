package com.mmcdole.kivo.android.detail

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.res.stringResource
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.SubtitleSearchPanel
import com.mmcdole.kivo.android.ui.TrackChoices
import com.mmcdole.kivo.android.ui.TracksPanel
import com.mmcdole.kivo.android.ui.VersionChoices
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.catalog.SubtitleSearch
import watch.kivo.player.core.catalog.selectedVersion
import watch.kivo.player.core.catalog.withTrack
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.size
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.SUBTITLES_OFF
import watch.kivo.player.core.session.WorkPage

/** What Audio & Subtitles has open: its lists, or the subtitle search they lead to. */
private enum class Picker { Tracks, SubtitleSearch }

/**
 * Audio & Subtitles among a hero's actions, which opens the versions and
 * tracks to choose from, the ones that play ticked. A choice applies at
 * once, and another version's tracks start at the server's choice. The
 * button is there before the work is [read], and opens once it is.
 */
@Composable
internal fun PlaybackChoices(read: WorkDetail?, choices: PlayChoice, page: WorkPage, hero: HeroLevels) {
    var downloaded by remember(read) { mutableStateOf(emptyList<Pair<String, Track>>()) }
    var open by remember { mutableStateOf<Picker?>(null) }
    HeroAction(KivoIcon.Sliders, stringResource(R.string.audio_and_subtitles), hero, "tracks") { open = Picker.Tracks }
    val work = read?.let { downloaded.fold(it) { w, (versionId, track) -> w.withTrack(versionId, track) } } ?: return
    val version = work.selectedVersion(choices.versionId) ?: return
    when (open) {
        Picker.Tracks -> TracksPanel(
            tracks = TrackChoices(
                saved = work.savedSeriesTracks.orEmpty(),
                audio = version.tracks.filter { it.type == TrackType.Audio },
                subtitles = version.tracks.filter { it.type == TrackType.Subtitle },
                audioSelected = choices.audioTrackId ?: version.audioTrackId,
                subtitleSelected = choices.subtitleTrackId ?: version.subtitleTrackId ?: SUBTITLES_OFF,
                searchable = SubtitleSearch.offered(version),
            ),
            versions = VersionChoices(work.versions.map { versionChoice(it) }, version.id, page::chooseVersion).takeIf { work.versions.size > 1 },
            onAudio = page::chooseAudio,
            onSubtitle = page::chooseSubtitle,
            onDismiss = { open = null },
            onSearch = { open = Picker.SubtitleSearch },
        )
        Picker.SubtitleSearch -> {
            val session = LocalSession.current
            SubtitleSearchPanel(
                search = { session.session.playback.subtitleResults(version) },
                download = { result ->
                    val track = session.session.playback.addSubtitle(version, result.id)
                    downloaded = downloaded + (version.id to track)
                    page.chooseSubtitle(track.id)
                    open = Picker.Tracks
                },
                onDismiss = { open = Picker.Tracks },
            )
        }
        null -> Unit
    }
}

/** A version by its name, marked where its file is missing, with its codec and size. */
@Composable
private fun versionChoice(version: Version): Choice {
    val codec = version.tracks.firstOrNull { it.type == TrackType.Video }?.let { Display.codec(it.codec) }
    return Choice(
        version.id,
        if (version.available) version.name else stringResource(R.string.version_missing, version.name),
        listOfNotNull(codec, Display.size(version.sizeBytes)).joinToString(" · "),
    )
}
