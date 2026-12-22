package com.mmcdole.kivo.android.mobile.detail

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.theme.KivoTokens
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.wideWidth
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.catalog.selectedVersion
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.languageName
import watch.kivo.player.core.display.pickerName
import watch.kivo.player.core.display.size
import watch.kivo.player.core.display.versionWords
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.SUBTITLES_OFF

/**
 * What the next play uses, "Audio English  Subtitles Off", in one row that
 * opens a sheet of the versions and tracks to choose from, the ones that play
 * checked. A choice applies at once, and another version's tracks start at
 * the server's choice. A [downloaded] work plays its file, so only its
 * subtitles are there to choose.
 */
@Composable
internal fun PlaybackChoices(work: WorkDetail, choices: PlayChoice, model: DetailViewModel, downloaded: Boolean) {
    if (!work.available && !downloaded) return
    val version = work.selectedVersion(choices.versionId) ?: return
    val audio = version.tracks.filter { it.type == TrackType.Audio }
    val subtitles = version.tracks.filter { it.type == TrackType.Subtitle }
    val audioId = choices.audioTrackId ?: version.audioTrackId
    val subtitleId = choices.subtitleTrackId ?: version.subtitleTrackId ?: SUBTITLES_OFF
    var open by rememberSaveable { mutableStateOf(false) }
    // The version goes unnamed: "4K" says what it is.
    val settings = listOfNotNull(
        work.versionWords(version)?.takeUnless { downloaded }?.let { null to it },
        (audio.firstOrNull { it.id == audioId } ?: audio.firstOrNull())?.takeUnless { downloaded }?.let { stringResource(R.string.mobile_audio) to audioWords(it) },
        stringResource(R.string.mobile_subtitles) to (subtitles.firstOrNull { it.id == subtitleId }?.languageName ?: stringResource(R.string.mobile_off)),
    )
    ChoicesRow(settings) { open = true }
    if (!open) return
    ChoicesSheet(stringResource(R.string.mobile_audio_and_subtitles), onDismiss = { open = false }) {
        if (!downloaded && work.versions.size > 1) {
            section(remembered = false, R.string.mobile_version)
            items(work.versions, key = { "version-${it.id}" }) { v ->
                ChoiceRow(v.name, versionNote(v), v.id == version.id) { model.page.chooseVersion(v.id) }
            }
        }
        val saved = work.savedSeriesTracks.orEmpty()
        if (!downloaded && audio.isNotEmpty()) {
            section("audio" in saved, R.string.mobile_audio)
            tracks(audio, audioId, model.page::chooseAudio)
            if ("audio" in saved) automatic("audio") { model.page.chooseAudio(null) }
        }
        section("subtitle" in saved, R.string.mobile_subtitles)
        item(key = SUBTITLES_OFF) {
            ChoiceRow(stringResource(R.string.mobile_off), null, subtitleId == SUBTITLES_OFF) { model.page.chooseSubtitle(SUBTITLES_OFF) }
        }
        tracks(subtitles, subtitleId, model.page::chooseSubtitle)
        if ("subtitle" in saved) automatic("subtitle") { model.page.chooseSubtitle(null) }
    }
}

@Composable
private fun audioWords(track: Track): String =
    if (track.commentary == true) stringResource(R.string.mobile_audio_commentary, track.languageName) else track.languageName

private fun versionNote(version: Version): String {
    val codec = version.tracks.firstOrNull { it.type == TrackType.Video }?.let { Display.codec(it.codec) }
    return listOfNotNull(codec, Display.size(version.sizeBytes)).joinToString(" · ")
}

/** The row of [settings], each a name, where it needs one, and its value. */
@Composable
private fun ChoicesRow(settings: List<Pair<String?, String>>, onClick: () -> Unit) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Surface(
        onClick = onClick,
        modifier = Modifier.padding(horizontal = space(4), vertical = space(2)).wideWidth(KivoTokens.Container.form).fillMaxWidth().testTag("playbackChoices"),
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceVariant,
        contentColor = MaterialTheme.colorScheme.onSurface,
    ) {
        Row(
            Modifier.heightIn(min = 60.dp).padding(horizontal = space(4), vertical = space(2)),
            horizontalArrangement = Arrangement.spacedBy(space(3)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Default.Tune, null, tint = muted)
            FlowRow(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(space(4)), verticalArrangement = Arrangement.spacedBy(space(1))) {
                for ((name, value) in settings) {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (name != null) Text(name, style = MaterialTheme.typography.bodyMedium, color = muted)
                        Text(value, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                    }
                }
            }
            Icon(Icons.Default.KeyboardArrowDown, null, tint = muted)
        }
    }
}

private fun LazyListScope.section(remembered: Boolean, title: Int) {
    item(key = title) {
        val name = stringResource(title)
        Text(
            if (remembered) stringResource(R.string.mobile_remembered_for_show, name) else name,
            Modifier.padding(start = space(4), top = space(4), end = space(4), bottom = space(1)).semantics { heading() },
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private fun LazyListScope.tracks(tracks: List<Track>, chosen: String?, onChoose: (String) -> Unit) {
    items(tracks, key = { it.id }) { ChoiceRow(it.pickerName.name, it.pickerName.note, it.id == chosen) { onChoose(it.id) } }
}

private fun LazyListScope.automatic(kind: String, onChoose: () -> Unit) {
    item(key = "automatic-$kind") { ChoiceRow(stringResource(R.string.mobile_use_automatic), null, chosen = false, onChoose) }
}

/** One of a sheet's choices: its ID, name and the line under it. */
internal data class Choice(val id: String, val name: String, val note: String? = null)

/** A sheet of [choices], which closes on one. */
@Composable
internal fun PickerSheet(title: String, choices: List<Choice>, selected: String?, onPick: (String) -> Unit, onDismiss: () -> Unit) {
    ChoicesSheet(title, onDismiss) {
        items(choices, key = { it.id }) { choice ->
            ChoiceRow(choice.name, choice.note, choice.id == selected) {
                onPick(choice.id)
                onDismiss()
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ChoicesSheet(title: String, onDismiss: () -> Unit, content: LazyListScope.() -> Unit) {
    ModalBottomSheet(onDismissRequest = onDismiss, modifier = Modifier.testTag("picker")) {
        Text(title, Modifier.padding(horizontal = space(4), vertical = space(2)).semantics { heading() }, style = MaterialTheme.typography.titleLarge)
        LazyColumn(contentPadding = PaddingValues(bottom = space(6)), content = content)
    }
}

@Composable
private fun ChoiceRow(name: String, note: String?, chosen: Boolean, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(name) },
        supportingContent = note?.let { { Text(it) } },
        trailingContent = { if (chosen) Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.primary) },
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        modifier = Modifier.selectable(chosen, role = Role.RadioButton, onClick = onClick),
    )
}
