package com.mmcdole.kivo.android.mobile.settings

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import watch.kivo.player.api.models.HomeLayoutRow
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Headphones
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.books.volumeBoostLabel
import com.mmcdole.kivo.android.mobile.downloads.RemoveDownloadsDialog
import com.mmcdole.kivo.android.mobile.home.rowTitle
import com.mmcdole.kivo.android.mobile.home.shownKinds
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.library.libraryIcon
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.settings.SubtitleBackground
import com.mmcdole.kivo.android.settings.SubtitleSize
import com.mmcdole.kivo.android.settings.languageChoices as platformLanguageChoices
import com.mmcdole.kivo.android.settings.languageName
import watch.kivo.player.api.models.HomeRowKind
import watch.kivo.player.api.models.ListKind
import watch.kivo.player.api.models.PlaybackPreferences
import watch.kivo.player.api.models.SubtitleMode
import watch.kivo.player.core.Load
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.bitrate
import watch.kivo.player.core.display.size
import watch.kivo.player.core.downloads.downloadQuality
import watch.kivo.player.core.settings.DeviceSettings
import watch.kivo.player.core.settings.DownloadQuality
import watch.kivo.player.core.settings.VolumeBoost

@Composable
private fun preferences(
    session: ServerSession,
    loadAccount: Boolean = false,
    loadQualities: Boolean = false,
    loadStorage: Boolean = false,
) = viewModel {
    PreferencesViewModel(session.session, session.graph.core, session.graph.screenSettings, loadAccount, loadQualities, loadStorage)
}

/**
 * A preferences page: [account]'s rows of the account's playback settings,
 * once they're read, under "Your account"; then [device]'s rows of this
 * device's own, under "This device"; and the last change's failure.
 */
@Composable
private fun PreferencesPage(
    title: String,
    tag: String,
    nav: MobileNav,
    model: PreferencesViewModel,
    account: (LazyListScope.(PlaybackPreferences, PreferencesViewModel) -> Unit)? = null,
    device: LazyListScope.(DeviceSettings, PreferencesUiState, PreferencesViewModel) -> Unit = { _, _, _ -> },
) {
    val state by model.state.collectAsStateWithLifecycle()
    SettingsList(title, nav, tag) {
        if (account != null) {
            when (val user = state.user) {
                is Load.Loaded -> account(user.value.playback, model)
                is Load.Failed -> item { FailureRow(sentence(user.problem), model::load) }
                Load.Loading -> item { Spinner() }
            }
        }
        state.device?.let { settings ->
            device(settings, state, model)
        }
        state.failure?.let { failure -> item { FailureRow(stringResource(R.string.mobile_couldnt_save, failure), model::retry) } }
    }
}

@Composable
private fun Spinner() {
    Column(Modifier.fillMaxWidth().padding(space(4)), horizontalAlignment = Alignment.CenterHorizontally) { CircularProgressIndicator() }
}

/** Playback: whether up next plays the next episode by itself, and whether a show remembers the tracks last chosen. */
@Composable
fun PlaybackSettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = preferences(session, loadAccount = true)
    val autoplay = stringResource(R.string.mobile_autoplay_next)
    val remember = stringResource(R.string.mobile_remember_tracks)
    PreferencesPage(stringResource(R.string.mobile_settings_playback), "playbackSettings", nav, model, account = { playback, vm ->
        item { Toggle(autoplay, playback.autoplayNext, "autoplayNext") { vm.setAutoplayNext(it) } }
        item { Toggle(remember, playback.rememberSeriesTracks, "rememberSeriesTracks") { vm.setRememberTracks(it) } }
    })
}

/** Audio: the audio language, on the account; the most channels this device is sent, and the video and audiobook boosts. */
@Composable
fun AudioSettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = preferences(session, loadAccount = true)
    val languageLabel = stringResource(R.string.mobile_audio_language)
    val languages = listOf(Choice<String?>(null, stringResource(R.string.mobile_original_language))) + languageChoices()
    val channelsLabel = stringResource(R.string.mobile_max_channels)
    val channels = listOf(
        Choice(0, stringResource(R.string.mobile_auto)),
        Choice(2, stringResource(R.string.mobile_stereo)),
        Choice(6, "5.1"),
        Choice(8, "7.1"),
    )
    val channelsNote = stringResource(R.string.mobile_max_channels_note)
    val boost = stringResource(R.string.mobile_dialogue_boost)
    val boostNote = stringResource(R.string.mobile_dialogue_boost_note)
    val bookBoostLabel = stringResource(R.string.mobile_volume_boost)
    val bookBoostNote = stringResource(R.string.mobile_book_volume_boost_note)
    val bookBoostChoices = VolumeBoost.entries.map { Choice(it, volumeBoostLabel(it)) }
    PreferencesPage(
        stringResource(R.string.mobile_audio),
        "audioSettings",
        nav,
        model,
        account = { playback, vm ->
            item { ChoiceRow(languageLabel, withChosen(languages, playback.audioLanguage), playback.audioLanguage, "audioLanguage") { vm.setAudioLanguage(it) } }
        },
        device = { settings, _, vm ->
            item { Label(stringResource(R.string.mobile_audio_output)) }
            item { ChoiceRow(channelsLabel, channels, settings.audio.maxChannels ?: 0, "maxChannels") { vm.setMaxAudioChannels(it) } }
            item { Footnote(channelsNote) }
            item { Toggle(boost, settings.dialogueBoost, "dialogueBoost", detail = boostNote) { vm.setDialogueBoost(it) } }
            item { Label(stringResource(R.string.mobile_audiobooks)) }
            item { ChoiceRow(bookBoostLabel, bookBoostChoices, settings.bookVolumeBoost, "bookVolumeBoost") { vm.setBookVolumeBoost(it) } }
            item { Footnote(bookBoostNote) }
        },
    )
}

/** Subtitles: when they show and in which language, on the account; the size and background of plain ones on this device. */
@Composable
fun SubtitleSettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = preferences(session, loadAccount = true)
    val modeLabel = stringResource(R.string.mobile_show_subtitles)
    val modes = listOf(
        Choice(SubtitleMode.None, stringResource(R.string.mobile_off)),
        Choice(SubtitleMode.Forced, stringResource(R.string.mobile_subtitles_forced)),
        Choice(SubtitleMode.Smart, stringResource(R.string.mobile_subtitles_smart)),
        Choice(SubtitleMode.Always, stringResource(R.string.mobile_subtitles_always)),
    )
    val languageLabel = stringResource(R.string.mobile_subtitle_language)
    val languages = listOf(Choice<String?>(null, stringResource(R.string.mobile_server_default))) + languageChoices()
    val sizeLabel = stringResource(R.string.mobile_subtitle_size)
    val sizes = listOf(
        Choice(SubtitleSize.Small, stringResource(R.string.mobile_small)),
        Choice(SubtitleSize.Medium, stringResource(R.string.mobile_medium)),
        Choice(SubtitleSize.Large, stringResource(R.string.mobile_large)),
    )
    val backgroundLabel = stringResource(R.string.mobile_subtitle_background)
    val backgrounds = listOf(
        Choice(SubtitleBackground.None, stringResource(R.string.mobile_background_none)),
        Choice(SubtitleBackground.Shadow, stringResource(R.string.mobile_background_shadow)),
        Choice(SubtitleBackground.Box, stringResource(R.string.mobile_background_box)),
    )
    val styledNote = stringResource(R.string.mobile_styled_subtitles_note)
    PreferencesPage(
        stringResource(R.string.mobile_subtitles),
        "subtitleSettings",
        nav,
        model,
        account = { playback, vm ->
            item { ChoiceRow(modeLabel, modes, playback.subtitleMode, "subtitleMode") { vm.setSubtitleMode(it) } }
            item {
                ChoiceRow(languageLabel, withChosen(languages, playback.subtitleLanguage), playback.subtitleLanguage, "subtitleLanguage", enabled = playback.subtitleMode != SubtitleMode.None) {
                    vm.setSubtitleLanguage(it)
                }
            }
        },
        device = { _, state, vm ->
            item { ChoiceRow(sizeLabel, sizes, state.screen.subtitleSize, "subtitleSize") { vm.setSubtitleSize(it) } }
            item { ChoiceRow(backgroundLabel, backgrounds, state.screen.subtitleBackground, "subtitleBackground") { vm.setSubtitleBackground(it) } }
            item { Footnote(styledNote) }
        },
    )
}

/**
 * Quality: the most a play uses on the server's local network and away from
 * it, from Auto, Original and the server's ladder, kept on this device. A
 * stored rung the ladder doesn't have shows as Auto.
 */
@Composable
fun QualitySettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = preferences(session, loadAccount = true, loadQualities = true)
    val local = stringResource(R.string.mobile_local_quality)
    val remote = stringResource(R.string.mobile_remote_quality)
    PreferencesPage(stringResource(R.string.mobile_quality), "qualitySettings", nav, model, device = { settings, state, vm ->
        val qualities = state.qualities
        when {
            qualities.isNotEmpty() -> {
                val choices = qualities.map { Choice(it.quality, qualityName(it)) }
                val rungs = qualities.mapNotNull { it.rung }
                item { ChoiceRow(local, choices, settings.localQuality.onLadder(rungs), "localQuality") { vm.setLocalQuality(it) } }
                item { ChoiceRow(remote, choices, settings.remoteQuality.onLadder(rungs), "remoteQuality") { vm.setRemoteQuality(it) } }
                state.user.getOrNull()?.limits?.remoteQualityCapBps?.let { cap ->
                    item { RemoteCap(cap) }
                }
            }
            state.qualitiesFailed != null -> item { FailureRow(state.qualitiesFailed, vm::load) }
            else -> item { Spinner() }
        }
    })
}

@Composable
private fun RemoteCap(bps: Long) = Footnote(stringResource(R.string.mobile_remote_cap, Display.bitrate(bps)))

/**
 * Downloads: the quality videos download at, whether they may use mobile
 * data or wait for Wi-Fi, the space they take, and Delete all downloads,
 * which asks first.
 */
@Composable
fun DownloadSettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = preferences(session, loadStorage = true)
    val qualityLabel = stringResource(R.string.mobile_download_quality)
    val qualities = DownloadQuality.entries.map { Choice(it, Display.downloadQuality(it)) }
    val cellular = stringResource(R.string.mobile_cellular_downloads)
    val cellularNote = stringResource(R.string.mobile_cellular_downloads_note)
    var deviceWide by rememberSaveable { mutableStateOf<Boolean?>(null) }
    PreferencesPage(stringResource(R.string.mobile_tab_downloads), "downloadSettings", nav, model, device = { settings, state, vm ->
        item { ChoiceRow(qualityLabel, qualities, settings.downloadQuality, "downloadQuality") { vm.setDownloadQuality(it) } }
        item { Toggle(cellular, settings.cellularDownloads, "cellularDownloads", detail = cellularNote) { vm.setCellularDownloads(it) } }
        state.storage?.let { storage ->
            item { Label(stringResource(R.string.mobile_download_storage)) }
            item { Info(stringResource(R.string.mobile_your_downloads), Display.size(storage.usedBytes)) }
            if (storage.hasOtherDownloads) {
                item { Info(stringResource(R.string.mobile_other_accounts), Display.size(storage.otherBytes)) }
            }
            item { Info(stringResource(R.string.mobile_available_space), Display.size(storage.freeBytes)) }
            if (storage.hasDownloads) {
                item { SettingRow(stringResource(R.string.mobile_remove_mine), "removeMine", danger = true) { deviceWide = false } }
            }
            if (storage.hasOtherDownloads) {
                item { SettingRow(stringResource(R.string.mobile_clear_device), "deleteAll", danger = true) { deviceWide = true } }
            }
        }
    })
    deviceWide?.let { all ->
        val state by model.state.collectAsStateWithLifecycle()
        state.storage?.let { storage ->
            RemoveDownloadsDialog(storage, all, onDismiss = { deviceWide = null }) {
                deviceWide = null
                model.removeDownloads(all)
            }
        }
    }
}

/** Home: its rows in order, each with its switch, Move up and Move down, then Reset Home. */
@Composable
fun HomeSettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = viewModel { HomeSettingsViewModel(session.session) }
    val state by model.state.collectAsStateWithLifecycle()
    val rows = state.rows.filter { it.kind in shownKinds }
    SettingsList(stringResource(R.string.mobile_settings_home_section), nav, "homeSettings") {
        state.rowsFailure?.let { item { FailureRow(it, model::loadRows) } }
        itemsIndexed(rows, key = { _, row -> row.id }) { index, row ->
            OrderedSwitch(
                name = rowTitle(row.kind, row.library?.name, row.list?.name),
                checked = row.shown,
                tag = "show:${row.id}",
                canMoveUp = index > 0,
                canMoveDown = index < rows.lastIndex,
                icon = { HomeRowIcon(row) },
                supporting = if (row.broken == true) stringResource(R.string.mobile_smart_rules_failed) else null,
                onCheck = { model.show(row.id, it) },
                onMove = { model.moveRow(row.id, it) },
            )
        }
        item { SettingRow(stringResource(R.string.mobile_reset_home), "resetHome", onClick = model::resetHome) }
        state.failure?.let { item { FailureRow(stringResource(R.string.mobile_couldnt_save, it), model::retry) } }
    }
}

/** A row's icon: what kind of row it is, a smart list's in the accent. */
@Composable
private fun HomeRowIcon(row: HomeLayoutRow) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    when {
        row.list?.kind == ListKind.Smart -> Icon(Icons.Default.AutoAwesome, null, tint = MaterialTheme.colorScheme.primary)
        row.kind == HomeRowKind.ContinueWatching -> Icon(Icons.Default.PlayArrow, null, tint = muted)
        row.kind == HomeRowKind.ContinueListening -> Icon(Icons.Default.Headphones, null, tint = muted)
        row.kind == HomeRowKind.RecentlyAdded -> Icon(Icons.Default.Schedule, null, tint = muted)
        else -> Icon(Icons.AutoMirrored.Filled.List, null, tint = muted)
    }
}

/** Libraries: every library the user sees, in their order, pinned or not. Pinned ones are in the sidebar; the others are listed under the rest in Libraries. */
@Composable
fun LibrariesSettingsScreen(session: ServerSession, nav: MobileNav) {
    val model = viewModel { LibrariesSettingsViewModel(session.session) }
    val state by model.state.collectAsStateWithLifecycle()
    SettingsList(stringResource(R.string.mobile_tab_libraries), nav, "librariesSettings") {
        state.librariesFailure?.let { item { FailureRow(it, model::load) } }
        itemsIndexed(state.libraries, key = { _, library -> library.id }) { index, library ->
            OrderedSwitch(
                name = library.name,
                checked = library.pinned,
                tag = "pin:${library.name}",
                canMoveUp = index > 0,
                canMoveDown = index < state.libraries.lastIndex,
                icon = { Icon(libraryIcon(library.kind), null) },
                onCheck = { model.pin(library.id, it) },
                onMove = { model.move(library.id, it) },
            )
        }
        state.failure?.let { item { FailureRow(stringResource(R.string.mobile_couldnt_save, it), model::retry) } }
    }
}

/** A row of Home or Libraries: its name, Move up and Move down, and its switch. */
@Composable
private fun LazyItemScope.OrderedSwitch(
    name: String,
    checked: Boolean,
    tag: String,
    canMoveUp: Boolean,
    canMoveDown: Boolean,
    icon: (@Composable () -> Unit)? = null,
    supporting: String? = null,
    onCheck: (Boolean) -> Unit,
    onMove: (Int) -> Unit,
) {
    ListItem(
        headlineContent = { Text(name) },
        leadingContent = icon,
        supportingContent = supporting?.let { { Text(it, color = MaterialTheme.colorScheme.error) } },
        trailingContent = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { onMove(-1) }, enabled = canMoveUp) { Icon(Icons.Default.KeyboardArrowUp, stringResource(R.string.mobile_move_up)) }
                IconButton(onClick = { onMove(1) }, enabled = canMoveDown) { Icon(Icons.Default.KeyboardArrowDown, stringResource(R.string.mobile_move_down)) }
                Switch(checked, onCheckedChange = onCheck, modifier = Modifier.testTag(tag))
            }
        },
        colors = clear(),
        modifier = Modifier.animateItem(),
    )
}

/** Languages by name, from the platform's locale data, as BCP 47 tags. */
@Composable
private fun languageChoices(): List<Choice<String?>> {
    val locale = LocalConfiguration.current.locales[0]
    return remember(locale) {
        platformLanguageChoices(locale).map { Choice<String?>(it.tag, it.label) }
    }
}

/** [choices] with [chosen] among them, named, when it isn't one of them. */
@Composable
private fun withChosen(choices: List<Choice<String?>>, chosen: String?): List<Choice<String?>> {
    if (chosen == null || choices.any { it.id == chosen }) return choices
    val locale = LocalConfiguration.current.locales[0]
    return choices.take(1) + Choice<String?>(chosen, languageName(chosen, locale)) + choices.drop(1)
}
