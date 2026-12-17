package com.mmcdole.kivo.android.mobile.detail

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.wideWidth
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.catalog.selectedVersion
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.pickerName
import watch.kivo.player.core.display.size
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.SUBTITLES_OFF

/** Which picker sheet is open. */
private enum class Picker { Version, Audio, Subtitles }

/**
 * Version when there's more than one, Audio when there's more than one
 * track, and Subtitles, each a row opening its picker, named by the
 * server's track names; Automatic names the track a play starts with.
 */
@Composable
internal fun TrackRows(work: WorkDetail, choices: PlayChoice, model: DetailViewModel, downloaded: Boolean = false) {
    if (!work.available && !downloaded) return
    val version = work.selectedVersion(choices.versionId) ?: return
    val audio = version.tracks.filter { it.type == TrackType.Audio }
    val subtitles = version.tracks.filter { it.type == TrackType.Subtitle }
    var open by rememberSaveable { mutableStateOf<Picker?>(null) }
    val automatic = stringResource(R.string.mobile_automatic)
    val off = stringResource(R.string.mobile_off)
    fun audioName(id: String?) = audio.firstOrNull { it.id == id }?.name
    fun subtitleName(id: String?) = if (id == SUBTITLES_OFF) off else subtitles.firstOrNull { it.id == id }?.name
    val saved = work.savedSeriesTracks.orEmpty()
    val audioSaved = "audio" in saved
    val subtitleSaved = "subtitle" in saved
    val audioSelected = choices.audioTrackId ?: version.audioTrackId.takeIf { audioSaved }
    val subtitleSelected = choices.subtitleTrackId ?: (version.subtitleTrackId ?: SUBTITLES_OFF).takeIf { subtitleSaved }
    val reset = stringResource(R.string.mobile_reset_series_track)
    val named = stringResource(R.string.mobile_automatic_named)
    fun automaticChoice(saved: Boolean, name: String?) =
        if (saved) Choice(null, automatic, reset) else Choice(null, name?.let { named.format(it) } ?: automatic)
    Column(Modifier.padding(bottom = space(2)).wideWidth()) {
        if (!downloaded && work.versions.size > 1) TrackRow(stringResource(R.string.mobile_version), version.name, "version") { open = Picker.Version }
        if (!downloaded && (audio.size > 1 || audioSaved)) {
            TrackRow(stringResource(R.string.mobile_audio), audioName(choices.audioTrackId ?: version.audioTrackId) ?: automatic, "audio") { open = Picker.Audio }
        }
        if (subtitles.isNotEmpty() || subtitleSaved) {
            TrackRow(stringResource(R.string.mobile_subtitles), subtitleName(choices.subtitleTrackId ?: version.subtitleTrackId ?: SUBTITLES_OFF) ?: automatic, "subtitles") { open = Picker.Subtitles }
        }
    }
    when (open) {
        Picker.Version -> PickerSheet(
            stringResource(R.string.mobile_version),
            work.versions.map { v ->
                val codec = v.tracks.firstOrNull { it.type == TrackType.Video }?.let { Display.codec(it.codec) }
                Choice(v.id, v.name, listOfNotNull(codec, Display.size(v.sizeBytes)).joinToString(" · "))
            },
            version.id,
            onPick = { it?.let(model.page::chooseVersion) },
            onDismiss = { open = null },
        )
        Picker.Audio -> PickerSheet(
            stringResource(R.string.mobile_audio),
            listOf(automaticChoice(audioSaved, audioName(version.audioTrackId))) +
                audio.map { Choice(it.id, it.pickerName.name, it.pickerName.note) },
            audioSelected,
            onPick = model.page::chooseAudio,
            onDismiss = { open = null },
        )
        Picker.Subtitles -> PickerSheet(
            stringResource(R.string.mobile_subtitles),
            listOf(automaticChoice(subtitleSaved, subtitleName(version.subtitleTrackId ?: SUBTITLES_OFF)), Choice(SUBTITLES_OFF, off)) +
                subtitles.map { Choice(it.id, it.pickerName.name, it.pickerName.note) },
            subtitleSelected,
            onPick = model.page::chooseSubtitle,
            onDismiss = { open = null },
        )
        null -> Unit
    }
}

@Composable
private fun TrackRow(label: String, value: String, tag: String, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(label) },
        trailingContent = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(value, Modifier.widthIn(max = 220.dp), color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Icon(Icons.Default.ArrowDropDown, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        },
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        modifier = Modifier.testTag(tag).clickable(onClick = onClick),
    )
}

/** One of a picker's choices: its ID (null for the server's choice), name and the line under it. */
internal data class Choice(val id: String?, val name: String, val note: String? = null)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun PickerSheet(title: String, choices: List<Choice>, selected: String?, onPick: (String?) -> Unit, onDismiss: () -> Unit) {
    ModalBottomSheet(onDismissRequest = onDismiss, modifier = Modifier.testTag("picker")) {
        Text(title, Modifier.padding(horizontal = space(6), vertical = space(2)), style = MaterialTheme.typography.titleMedium)
        LazyColumn(contentPadding = PaddingValues(bottom = space(6))) {
            items(choices) { choice ->
                ListItem(
                    headlineContent = { Text(choice.name) },
                    supportingContent = choice.note?.let { { Text(it) } },
                    trailingContent = { if (choice.id == selected) Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.primary) },
                    colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    modifier = Modifier.clickable {
                        onPick(choice.id)
                        onDismiss()
                    },
                )
            }
        }
    }
}
