package com.mmcdole.kivo.android.detail

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.ui.AutomaticTracks
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.ChoicePanel
import com.mmcdole.kivo.android.ui.KivoButton
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.SubtitleSearchPanel
import com.mmcdole.kivo.android.ui.TrackChoices
import com.mmcdole.kivo.android.ui.TracksPanel
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.catalog.SubtitleSearch
import watch.kivo.player.core.catalog.selectedVersion
import watch.kivo.player.core.catalog.withTrack
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.size
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.SUBTITLES_OFF
import watch.kivo.player.core.session.WorkPage

/** The picker whose choices are open, or the subtitle search Audio & Subtitles opens. */
private enum class Picker { Version, Audio, Subtitles, SubtitleSearch }

/** Show the effective tracks, including the server's choices for Automatic. */
@Composable
internal fun Pickers(read: WorkDetail, choices: PlayChoice, page: WorkPage, hero: HeroLevels) {
    var downloaded by remember(read) { mutableStateOf(emptyList<Pair<String, Track>>()) }
    val work = downloaded.fold(read) { w, (versionId, track) -> w.withTrack(versionId, track) }
    val version = work.selectedVersion(choices.versionId) ?: return
    val saved = work.savedSeriesTracks.orEmpty()
    val tracks = TrackChoices(
        saved = saved,
        audio = version.tracks.filter { it.type == TrackType.Audio },
        subtitles = version.tracks.filter { it.type == TrackType.Subtitle },
        audioSelected = choices.audioTrackId ?: version.audioTrackId.takeIf { "audio" in saved },
        subtitleSelected = choices.subtitleTrackId ?: (version.subtitleTrackId ?: SUBTITLES_OFF).takeIf { "subtitle" in saved },
        searchable = SubtitleSearch.offered(version),
    )
    val automatic = AutomaticTracks(version.audioTrackId, version.subtitleTrackId ?: SUBTITLES_OFF)
    var open by remember { mutableStateOf<Picker?>(null) }
    val offLabel = stringResource(R.string.off)
    val missingLabel = stringResource(R.string.version_missing)

    // What plays: the track chosen, else the one Automatic plays.
    val audio = choices.audioTrackId ?: automatic.audio
    val subtitle = choices.subtitleTrackId ?: automatic.subtitle
    val audioValue = tracks.audio.firstOrNull { it.id == audio }?.name.takeIf { tracks.audio.size > 1 || "audio" in saved }
    val subtitleValue = (if (subtitle == SUBTITLES_OFF) offLabel else tracks.subtitles.firstOrNull { it.id == subtitle }?.name)
        .takeIf { tracks.subtitles.isNotEmpty() || tracks.searchable || "subtitle" in saved }
    if (work.versions.size > 1 || audioValue != null || subtitleValue != null) {
        Row(horizontalArrangement = Arrangement.spacedBy(Kivo.space(2))) {
            if (work.versions.size > 1) PickerChip(stringResource(R.string.version), version.name, hero, "version") { open = Picker.Version }
            audioValue?.let { PickerChip(stringResource(R.string.audio), it, hero, "audio") { open = Picker.Audio } }
            subtitleValue?.let { PickerChip(stringResource(R.string.subtitles), it, hero, "subtitles") { open = Picker.Subtitles } }
        }
    }
    when (open) {
        Picker.Version -> ChoicePanel(
            title = stringResource(R.string.version),
            choices = work.versions.map { v ->
                val codec = v.tracks.firstOrNull { it.type == TrackType.Video }?.let { Display.codec(it.codec) }
                val name = v.name
                Choice(v.id, if (v.available) name else missingLabel.format(name), listOfNotNull(codec, Display.size(v.sizeBytes)).joinToString(" · "))
            },
            selected = version.id,
            onSelect = {
                open = null
                page.chooseVersion(it)
            },
            onDismiss = { open = null },
        )
        Picker.Audio, Picker.Subtitles -> TracksPanel(
            focusSubtitles = open == Picker.Subtitles,
            tracks = tracks,
            automatic = automatic,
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
                    open = Picker.Subtitles
                },
                onDismiss = { open = Picker.Subtitles },
            )
        }
        null -> Unit
    }
}

/** A picker among a hero's buttons. */
@Composable
private fun PickerChip(label: String, value: String, hero: HeroLevels, key: String, onClick: () -> Unit) {
    OfferButton(hero, key)
    KivoButton(
        onClick = onClick,
        modifier = Modifier.heroButton(hero, key).height(ButtonHeight).widthIn(max = 196.dp).testTag(key),
        contentPadding = PaddingValues(horizontal = Kivo.space(3)),
    ) {
        Text(label, style = TvType.small)
        Text(
            value, style = TvType.smallStrong, maxLines = 1, overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f, fill = false).padding(horizontal = Kivo.space(2)),
        )
        KivoIconView(KivoIcon.ChevronDown, size = 14.dp)
    }
}
