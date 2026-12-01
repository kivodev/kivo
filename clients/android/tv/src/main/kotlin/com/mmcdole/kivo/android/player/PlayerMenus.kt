package com.mmcdole.kivo.android.player

import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.ui.platform.LocalDensity
import com.mmcdole.kivo.core.data.SubtitleSearch
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.Stable
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.ChoiceMarker
import com.mmcdole.kivo.android.ui.ChoiceList
import com.mmcdole.kivo.android.ui.MenuPopup
import com.mmcdole.kivo.android.ui.menuAbove
import com.mmcdole.kivo.android.ui.menuWidth
import com.mmcdole.kivo.android.ui.SubtitleSearchPanel
import com.mmcdole.kivo.android.ui.TrackChoices
import com.mmcdole.kivo.android.ui.TrackColumns
import com.mmcdole.kivo.android.ui.columns
import com.mmcdole.kivo.android.ui.tracksMenuWidth
import com.mmcdole.kivo.android.ui.choosable
import com.mmcdole.kivo.core.display.bitrate
import com.mmcdole.kivo.core.display.quality
import com.mmcdole.kivo.core.display.size
import com.mmcdole.kivo.android.ui.SafeEdge
import com.mmcdole.kivo.android.ui.SafeTop
import com.mmcdole.kivo.android.ui.LocalPanelSurface
import com.mmcdole.kivo.android.ui.LocalSession
import com.mmcdole.kivo.android.ui.panelProperties
import com.mmcdole.kivo.android.ui.rememberPanelKeys
import com.mmcdole.kivo.android.ui.focusWhenPlaced
import com.mmcdole.kivo.android.ui.display
import com.mmcdole.kivo.api.models.CapabilityMismatch
import com.mmcdole.kivo.api.models.PlayStarted
import com.mmcdole.kivo.api.models.TrackType
import com.mmcdole.kivo.core.settings.Quality

/**
 * What the player opens over the video: the menus of Audio & Subtitles and
 * Playback Settings and the Quality, Version and Speed lists its rows open,
 * or the panels of the subtitle search and Stream info.
 */
internal enum class PlayerMenu { Tracks, SubtitleSearch, Settings, Quality, Version, Speed, Info }

/** The speeds a video plays at, normal among them. */
private val Speeds = listOf(0.5f, 0.75f, 1f, 1.25f, 1.5f, 1.75f, 2f)

/** Whether Audio & Subtitles has something for [play]: a track to choose, or the dialogue boost. */
internal fun tracksPanelShows(model: PlayerViewModel, play: PlayStarted): Boolean =
    trackChoices(model, play).choosable || play.dialogueBoost != null

/** The play's version's tracks, the ones playing, and whether its subtitles can be searched for. */
private fun trackChoices(model: PlayerViewModel, play: PlayStarted): TrackChoices {
    val version = model.screen.work?.versions?.firstOrNull { it.id == play.versionId }
    val tracks = version?.tracks.orEmpty()
    val audio = tracks.filter { it.type == TrackType.Audio }
    return TrackChoices(
        audio = audio,
        subtitles = tracks.filter { it.type == TrackType.Subtitle },
        audioSelected = model.audio ?: audio.firstOrNull { it.default }?.id ?: audio.firstOrNull()?.id,
        subtitleSelected = model.subtitle,
        searchable = SubtitleSearch.offered(version),
    )
}

/**
 * What's open over the video, the last of [menus]: the subtitle search or
 * Stream info, in a panel, or else a menu raised over the controls from the
 * button that opened the first of them ([anchors]), whose contents each one
 * opened from it replaces in place. [onOpen] opens another, [onBack] goes
 * back to the one before it, and [onClose] closes them all, as choosing a
 * quality, version or speed does.
 */
@Composable
internal fun Menus(
    model: PlayerViewModel,
    play: PlayStarted,
    menus: List<PlayerMenu>,
    anchors: MenuAnchors,
    onOpen: (PlayerMenu) -> Unit,
    onBack: () -> Unit,
    onClose: () -> Unit,
) {
    // The Playback Settings row whose list was open last, focused as the menu comes back to it.
    var lastRow by remember { mutableStateOf<PlayerMenu?>(null) }
    when (val menu = menus.lastOrNull()) {
        null -> Unit
        // A subtitle chosen here plays at once, and Audio & Subtitles shows it chosen.
        PlayerMenu.SubtitleSearch -> SubtitleSearchPanel(
            display = LocalSession.current.graph.display,
            search = { model.searchSubtitles() },
            download = {
                model.downloadSubtitle(it)
                onBack()
            },
            onDismiss = onBack,
        )
        PlayerMenu.Info -> StreamInfoPanel(model, play, onBack)
        else -> {
            val tracks = trackChoices(model, play)
            val boost = play.dialogueBoost?.enabled
            val quality = qualityChoices(model, play)
            val versions = versionChoices(model)
            val speeds = Speeds.map { Choice(it.toString(), speedLabel(it)) }
            val settings = settingsRows(model, play, quality)
            // Playback Settings keeps one width through its lists; Audio & Subtitles is as wide as its columns.
            val settingsWidth = menuWidth(
                settings to ChoiceMarker.None,
                quality.choices to ChoiceMarker.Tick,
                versions to ChoiceMarker.Tick,
                speeds to ChoiceMarker.Tick,
                padding = PlayerMenuPadding,
            )
            MenuPopup(
                onDismiss = onBack,
                alignment = Alignment.BottomEnd,
                margin = anchors.above(menus.first()),
                width = if (menu == PlayerMenu.Tracks) tracksMenuWidth(tracks.columns(boost)) else settingsWidth,
                maxHeight = PlayerMenuMaxHeight,
                padding = PlayerMenuPadding,
            ) {
                key(menu) {
                    when (menu) {
                        PlayerMenu.Tracks -> TrackColumns(
                            tracks = tracks,
                            // The player has no Automatic, so a choice is always a track or Off.
                            onAudio = { if (it != null && it != model.audio) model.chooseAudio(it) },
                            onSubtitle = { if (it != null && it != tracks.subtitleSelected) model.chooseSubtitle(it) },
                            menu = true,
                            dialogueBoost = boost,
                            onDialogueBoost = model::boostDialogue,
                            onSearch = { onOpen(PlayerMenu.SubtitleSearch) },
                        )
                        PlayerMenu.Settings -> ChoiceList(
                            choices = settings,
                            selected = lastRow?.name,
                            ticked = emptySet(),
                            marker = ChoiceMarker.None,
                            menu = true,
                            onSelect = { id ->
                                val row = PlayerMenu.valueOf(id)
                                lastRow = row
                                if (row == PlayerMenu.Info) {
                                    onClose()
                                    onOpen(PlayerMenu.Info)
                                } else {
                                    onOpen(row)
                                }
                            },
                        )
                        // A list a row opens heads itself with a row of the row's name that goes back to it.
                        PlayerMenu.Quality -> ChoiceList(quality.choices, quality.selected, menu = true, back = stringResource(R.string.quality), onBack = onBack, onSelect = { id ->
                            onClose()
                            if (id != quality.selected) model.chooseQuality(Quality.of(id))
                        })
                        PlayerMenu.Version -> ChoiceList(versions, play.versionId, menu = true, back = stringResource(R.string.version), onBack = onBack, onSelect = { id ->
                            onClose()
                            if (id != play.versionId) model.chooseVersion(id)
                        })
                        PlayerMenu.Speed -> ChoiceList(speeds, model.speed.toString(), menu = true, back = stringResource(R.string.speed), onBack = onBack, onSelect = { id ->
                            onClose()
                            model.chooseSpeed(id.toFloat())
                        })
                        else -> Unit
                    }
                }
            }
        }
    }
}

/** The player's menus' padding, and the tallest they stand. */
private val PlayerMenuPadding = 7.dp
private val PlayerMenuMaxHeight = 392.dp

/**
 * Where the player's menus rise from, in the window's pixels: the top of
 * the controls' row of buttons, and the right edge of each button that
 * opens a menu.
 */
@Stable
internal class MenuAnchors {
    var rowTop by mutableFloatStateOf(0f)
    var tracksEnd by mutableFloatStateOf(0f)
    var settingsEnd by mutableFloatStateOf(0f)

    /** A menu's margin over the row, at the end of the button that opens [opener]. */
    @Composable
    fun above(opener: PlayerMenu): PaddingValues {
        val window = LocalWindowInfo.current.containerSize
        return with(LocalDensity.current) {
            menuAbove(rowTop.toDp(), (if (opener == PlayerMenu.Tracks) tracksEnd else settingsEnd).toDp(), DpSize(window.width.toDp(), window.height.toDp()))
        }
    }
}

/**
 * Playback Settings, the gear's menu: Audio & Subtitles (when it has
 * something), Quality, Version (with several), Speed and Stream info.
 * Quality, Version and Speed show what's playing and open their lists in
 * the menu's place; Audio & Subtitles opens its columns there, and Stream
 * info the panel in the menu's place.
 */
@Composable
private fun settingsRows(model: PlayerViewModel, play: PlayStarted, quality: QualityChoices): List<Choice> {
    val versions = model.screen.work?.versions.orEmpty()
    return buildList {
        if (tracksPanelShows(model, play)) add(Choice(PlayerMenu.Tracks.name, stringResource(R.string.audio_and_subtitles)))
        add(Choice(PlayerMenu.Quality.name, stringResource(R.string.quality), value = quality.choices.firstOrNull { it.id == quality.selected }?.label, opens = true))
        if (versions.size > 1) {
            add(Choice(PlayerMenu.Version.name, stringResource(R.string.version), value = versions.firstOrNull { it.id == play.versionId }?.name, opens = true))
        }
        add(Choice(PlayerMenu.Speed.name, stringResource(R.string.speed), value = speedLabel(model.speed), opens = true))
        add(Choice(PlayerMenu.Info.name, stringResource(R.string.stream_info)))
    }
}

/** Quality's choices for [play], and the one it plays at. */
private class QualityChoices(val choices: List<Choice>, val selected: String)

/** Auto, Original and the ladder's rungs below the file's own bitrate, those above the server's cap disabled. */
@Composable
private fun qualityChoices(model: PlayerViewModel, play: PlayStarted): QualityChoices {
    val sourceBps = model.screen.work?.versions?.firstOrNull { it.id == play.versionId }?.bitrateBps
    val cap = play.limitBps
    val limited = cap?.let { stringResource(R.string.limited_for_play, display.bitrate(it)) }
    val selected = Quality.of(play.quality).key
    val autoDetail = stringResource(R.string.auto_detail)
    val choices = model.screen.qualities.map { option ->
        when (val q = option.quality) {
            Quality.Auto -> Choice(q.key, display.quality(option, null), autoDetail)
            Quality.Original -> Choice(q.key, display.quality(option, sourceBps), limited, enabled = cap == null)
            is Quality.Limit -> Choice(
                q.key,
                display.quality(option, null),
                if (cap != null && q.maxBitrateBps > cap) limited else null,
                enabled = cap == null || q.maxBitrateBps <= cap,
            )
        }
    }
    return QualityChoices(choices, selected)
}

/** The work's versions, a missing one disabled, each with its video codec and size. */
@Composable
private fun versionChoices(model: PlayerViewModel): List<Choice> {
    val display = LocalSession.current.graph.display
    val missing = stringResource(R.string.version_missing)
    return model.screen.work?.versions.orEmpty().map { v ->
        val codec = v.tracks.firstOrNull { it.type == TrackType.Video }?.let { display.codec(it.codec) }
        Choice(
            v.id,
            if (v.available) v.name else missing.format(v.name),
            listOfNotNull(codec, display.size(v.sizeBytes)).joinToString(" · "),
            enabled = v.available,
        )
    }
}

/** "Normal" for 1, else the rate: "0.5×", "1.25×", "2×". */
@Composable
private fun speedLabel(speed: Float): String =
    if (speed == 1f) stringResource(R.string.speed_normal) else stringResource(R.string.speed_rate, if (speed % 1f == 0f) speed.toInt().toString() else speed.toString())

/** A capability the file failed, in words: "maxLevel 5.1; this device: 4.1". */
@Composable
private fun limitWords(): (CapabilityMismatch) -> String {
    val declared = stringResource(R.string.info_limit)
    val undeclared = stringResource(R.string.info_limit_undeclared)
    val channels = stringResource(R.string.info_limit_channels)
    val channelsUndeclared = stringResource(R.string.info_limit_channels_undeclared)
    return { limit ->
        // Channels read as words; other limits go by the name the server gives them.
        val device = limit.declared
        when {
            limit.field == "maxChannels" && device != null -> channels.format(limit.actual, device)
            limit.field == "maxChannels" -> channelsUndeclared.format(limit.actual)
            device != null -> declared.format(limit.field, limit.actual, device)
            else -> undeclared.format(limit.field, limit.actual)
        }
    }
}

@Composable
private fun StreamInfoPanel(model: PlayerViewModel, play: PlayStarted, onClose: () -> Unit) {
    val display = LocalSession.current.graph.display
    val version = model.screen.work?.versions?.firstOrNull { it.id == play.versionId }
    val subtitle = model.subtitle
    val words = StreamInfoWords(
        playback = stringResource(R.string.info_playback),
        container = stringResource(R.string.info_container),
        video = stringResource(R.string.info_video),
        audio = stringResource(R.string.audio),
        subtitles = stringResource(R.string.subtitles),
        quality = stringResource(R.string.quality),
        delivery = stringResource(R.string.info_delivery),
        bitrate = stringResource(R.string.info_bitrate),
        off = stringResource(R.string.off),
        hls = "HLS",
        file = stringResource(R.string.info_file),
        local = stringResource(R.string.info_local),
        remote = stringResource(R.string.info_remote),
        toHls = stringResource(R.string.info_to_hls).let { t -> { c: String -> t.format(c) } },
        cantPlayContainer = stringResource(R.string.info_cant_play_container).let { t -> { c: String -> t.format(c) } },
        originalUnder = stringResource(R.string.info_original_under).let { t -> { f: String, c: String -> t.format(f, c) } },
        limitedTo = stringResource(R.string.info_limited_to).let { t -> { c: String -> t.format(c) } },
        limit = limitWords(),
    )
    val rows = streamInfo(play, version, play.quality, subtitle, display, words)
    val why = stringResource(R.string.info_why)
    val keys = rememberPanelKeys()
    Dialog(onDismissRequest = onClose, properties = panelProperties()) {
        val focus = remember { FocusRequester() }
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.CenterEnd) {
            LazyColumn(
                Modifier
                    .onPreviewKeyEvent { keys.dispatch(it.nativeKeyEvent) }
                    .width(420.dp)
                    .fillMaxSize()
                    .background(LocalPanelSurface.current)
                    .padding(start = Kivo.space(6), top = SafeTop, end = SafeEdge, bottom = SafeTop)
                    .focusRequester(focus)
                    .focusable()
                    .testTag("stream-info"),
                verticalArrangement = Arrangement.spacedBy(Kivo.space(3)),
            ) {
                item { Text(stringResource(R.string.stream_info), style = TvType.heading, color = Kivo.colors.onPlayer) }
                items(rows) { row ->
                    Row {
                        Text(row.label, style = TvType.small, color = Kivo.colors.onPlayerMuted, modifier = Modifier.width(110.dp))
                        Column {
                            Text(row.value, style = TvType.smallStrong, color = Kivo.colors.onPlayer)
                            row.why?.let { Text(why.format(it), style = TvType.small, color = Kivo.colors.onPlayerMuted) }
                        }
                    }
                }
            }
        }
        LaunchedEffect(Unit) { focusWhenPlaced(focus) }
    }
}
