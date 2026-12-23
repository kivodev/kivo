package com.mmcdole.kivo.android.detail

import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.tv.material3.ClickableSurfaceDefaults
import androidx.tv.material3.Surface
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.KivoIcon
import com.mmcdole.kivo.android.ui.KivoIconView
import com.mmcdole.kivo.android.ui.Lit
import com.mmcdole.kivo.android.ui.LitOnFocus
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
import watch.kivo.player.core.display.languageName
import watch.kivo.player.core.display.size
import watch.kivo.player.core.display.versionWords
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.SUBTITLES_OFF
import watch.kivo.player.core.session.WorkPage

/** What Audio & Subtitles has open: its lists, or the subtitle search they lead to. */
private enum class Picker { Tracks, SubtitleSearch }

/**
 * What the next play uses, "Audio English · Subtitles Off", in a line under
 * a hero's actions that opens the versions and tracks to choose from, the
 * ones that play ticked. A choice applies at once, and another version's
 * tracks start at the server's choice. The line's place is held until the
 * work is [read].
 */
@Composable
internal fun PlaybackChoices(read: WorkDetail?, choices: PlayChoice, page: WorkPage, hero: HeroLevels) {
    var downloaded by remember(read) { mutableStateOf(emptyList<Pair<String, Track>>()) }
    var open by remember { mutableStateOf<Picker?>(null) }
    val work = read?.let { downloaded.fold(it) { w, (versionId, track) -> w.withTrack(versionId, track) } }
    val version = work?.selectedVersion(choices.versionId)
    if (version == null) {
        Spacer(Modifier.height(ChoicesHeight))
        return
    }
    val audio = version.tracks.filter { it.type == TrackType.Audio }
    val subtitles = version.tracks.filter { it.type == TrackType.Subtitle }
    val audioId = choices.audioTrackId ?: version.audioTrackId
    val subtitleId = choices.subtitleTrackId ?: version.subtitleTrackId ?: SUBTITLES_OFF
    ChoicesLine(
        // The version goes unnamed: "4K" says what it is.
        listOfNotNull(
            work.versionWords(version)?.let { null to it },
            (audio.firstOrNull { it.id == audioId } ?: audio.firstOrNull())?.let { stringResource(R.string.audio) to audioWords(it) },
            stringResource(R.string.subtitles) to (subtitles.firstOrNull { it.id == subtitleId }?.languageName ?: stringResource(R.string.off)),
        ),
        hero,
    ) { open = Picker.Tracks }
    when (open) {
        Picker.Tracks -> TracksPanel(
            tracks = TrackChoices(
                saved = work.savedSeriesTracks.orEmpty(),
                audio = audio,
                subtitles = subtitles,
                audioSelected = audioId,
                subtitleSelected = subtitleId,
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

private val ChoicesHeight = 28.dp

/** The line of [settings], each a name, where it needs one, and its value, lit with focus. */
@Composable
private fun ChoicesLine(settings: List<Pair<String?, String>>, hero: HeroLevels, onClick: () -> Unit) {
    val interactions = remember { MutableInteractionSource() }
    OfferButton(hero, "tracks")
    Surface(
        onClick = onClick,
        modifier = Modifier.offset(x = -TextLinkPadding).heroButton(hero, "tracks").testTag("tracks"),
        shape = ClickableSurfaceDefaults.shape(RoundedCornerShape(KivoTokens.Radius.sm)),
        colors = ClickableSurfaceDefaults.colors(
            containerColor = Color.Transparent,
            contentColor = Kivo.colors.text,
            focusedContainerColor = Lit.container,
            focusedContentColor = Lit.content,
        ),
        scale = ClickableSurfaceDefaults.scale(focusedScale = 1f),
        interactionSource = interactions,
    ) {
        LitOnFocus(interactions) {
            val muted = SpanStyle(color = Kivo.colors.textMuted, fontWeight = KivoTokens.FontWeights.normal)
            Row(Modifier.height(ChoicesHeight).padding(horizontal = TextLinkPadding), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    buildAnnotatedString {
                        settings.forEachIndexed { index, (name, value) ->
                            if (index > 0) withStyle(muted) { append(" · ") }
                            if (name != null) withStyle(muted) { append("$name ") }
                            append(value)
                        }
                    },
                    style = TvType.smallStrong,
                    maxLines = 1,
                )
                KivoIconView(KivoIcon.ChevronDown, Modifier.padding(start = Kivo.space(1)), size = 16.dp, tint = Kivo.colors.textMuted)
            }
        }
    }
}

@Composable
private fun audioWords(track: Track): String =
    if (track.commentary == true) stringResource(R.string.audio_commentary, track.languageName) else track.languageName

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
