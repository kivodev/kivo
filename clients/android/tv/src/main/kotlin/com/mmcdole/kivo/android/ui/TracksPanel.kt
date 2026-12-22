package com.mmcdole.kivo.android.ui

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.tv.material3.DenseListItem
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import watch.kivo.player.api.models.Track
import watch.kivo.player.core.display.pickerName
import watch.kivo.player.core.catalog.SubtitleSearch
import watch.kivo.player.core.display.TrackName
import watch.kivo.player.core.player.SUBTITLES_OFF

/**
 * A version's audio and subtitle tracks, and which play: a track's ID, or
 * [SUBTITLES_OFF]; whether Subtitles offers "Search subtitles…"
 * ([SubtitleSearch.offered]); and, before a play, which of them the show
 * remembers a choice of, "audio" or "subtitle".
 */
data class TrackChoices(
    val audio: List<Track>,
    val subtitles: List<Track>,
    val audioSelected: String?,
    val subtitleSelected: String?,
    val searchable: Boolean = false,
    val saved: List<String> = emptyList(),
)

/** Whether [TrackChoices] has anything to choose: more than one audio track, a subtitle track besides Off, or a search. */
val TrackChoices.choosable: Boolean get() = audio.size > 1 || subtitles.isNotEmpty() || searchable

/** A work's [versions] to choose from, the one [selected] ticked. */
class VersionChoices(val versions: List<Choice>, val selected: String, val choose: (String) -> Unit)

/**
 * Audio & Subtitles, the panel across the foot of the screen that a detail
 * page's button opens: the versions, with more than one, then
 * [TrackColumns]. Back closes it.
 */
@Composable
fun TracksPanel(
    tracks: TrackChoices,
    onAudio: (String?) -> Unit,
    onSubtitle: (String?) -> Unit,
    onDismiss: () -> Unit,
    versions: VersionChoices? = null,
    onSearch: () -> Unit = {},
) {
    BottomPanel(stringResource(R.string.audio_and_subtitles), onDismiss) {
        TrackColumns(tracks, onAudio, onSubtitle, versions = versions, onSearch = onSearch)
    }
}

/** The width of a [MenuPopup] of [TrackColumns] in [columns] columns, as [TrackChoices.columns] counts them. */
fun tracksMenuWidth(columns: Int): Dp = if (columns > 1) TracksMenuWidth else TracksMenuColumn

/** How many columns [TrackColumns] shows: the audio, where there's a choice or [dialogueBoost], and the subtitles, where there's a track or a search. */
fun TrackChoices.columns(dialogueBoost: Boolean?): Int =
    listOf(dialogueBoost != null || audio.size > 1, subtitles.isNotEmpty() || searchable).count { it }

private val TracksMenuWidth = 560.dp
private val TracksMenuColumn = 280.dp

/**
 * Audio & Subtitles' columns, as the detail page's panel and, in a
 * [MenuPopup] ([menu]), the player's menu show them: [versions], before a
 * play; the Dialogue boost switch, where the play has one, and the audio
 * tracks; and Off and the subtitle tracks. Each track goes by its name
 * ([pickerName]), with the file's own title under it where it says more;
 * the ones chosen are ticked and the others dimmed. The panel always lists
 * the tracks, and the menu those with a choice. Where
 * [TrackChoices.searchable], Subtitles ends in "Search subtitles…", which
 * calls [onSearch]. A kind the show remembers says so, and ends in "Use
 * automatic", a choice of null. Each column scrolls on its own under its
 * heading and opens scrolled to its ticked row; Left and Right move between
 * them, entering one on its ticked row. Focus starts on the audio, and stays
 * as tracks are chosen.
 */
@Composable
fun ColumnScope.TrackColumns(
    tracks: TrackChoices,
    onAudio: (String?) -> Unit,
    onSubtitle: (String?) -> Unit,
    menu: Boolean = false,
    versions: VersionChoices? = null,
    dialogueBoost: Boolean? = null,
    onDialogueBoost: (Boolean) -> Unit = {},
    onSearch: () -> Unit = {},
) {
    val off = TrackName(stringResource(R.string.off))
    val useAutomatic = stringResource(R.string.use_automatic)
    val search = stringResource(R.string.search_subtitles)
    val audio = buildList {
        if (dialogueBoost != null) add(TrackRow.Boost(dialogueBoost, onDialogueBoost))
        if (!menu || tracks.audio.size > 1) {
            tracks.audio.forEach { add(TrackRow.Choice(it.id, it.id, it.pickerName, it.id == tracks.audioSelected, onAudio)) }
        }
        if ("audio" in tracks.saved) add(TrackRow.Action("automatic-audio", useAutomatic) { onAudio(null) })
    }
    val subtitles = buildList {
        if (!menu || tracks.subtitles.isNotEmpty() || tracks.searchable) {
            add(TrackRow.Choice(SUBTITLES_OFF, SUBTITLES_OFF, off, tracks.subtitleSelected == SUBTITLES_OFF, onSubtitle))
            tracks.subtitles.forEach {
                add(TrackRow.Choice(it.id, it.id, it.pickerName, it.id == tracks.subtitleSelected, onSubtitle))
            }
        }
        if ("subtitle" in tracks.saved) add(TrackRow.Action("automatic-subtitle", useAutomatic) { onSubtitle(null) })
        if (tracks.searchable) add(TrackRow.Action("search-subtitles", search, onSearch))
    }
    val remembered = stringResource(R.string.remembered_for_show)
    fun title(kind: String, name: String) = if (kind in tracks.saved) remembered.format(name) else name
    val audioTitle = title("audio", stringResource(R.string.audio))
    val subtitlesTitle = title("subtitle", stringResource(R.string.subtitles))
    val start = remember { FocusRequester() }
    Row(Modifier.weight(1f, fill = false), horizontalArrangement = Arrangement.spacedBy(if (menu) MenuColumnGap else Kivo.space(6))) {
        if (versions != null) {
            val rows = versions.versions.map { v ->
                TrackRow.Choice("version-${v.id}", v.id, TrackName(v.label, v.detail), v.id == versions.selected) { versions.choose(v.id) }
            }
            TrackColumn(stringResource(R.string.version), rows, null, menu, Modifier.weight(1f).testTag("version-column"))
        }
        if (audio.isNotEmpty()) TrackColumn(audioTitle, audio, start, menu, Modifier.weight(1f).testTag("audio-column"))
        if (subtitles.isNotEmpty()) {
            TrackColumn(subtitlesTitle, subtitles, start.takeIf { audio.isEmpty() }, menu, Modifier.weight(1f).testTag("subtitle-column"))
        }
    }
    LaunchedEffect(Unit) { focusWhenPlaced(start) }
}

private val MenuColumnGap = 12.dp

/** A row of Audio & Subtitles: the Dialogue boost switch, a version, a track or Off, [ticked] when it's chosen, or an action. */
private sealed interface TrackRow {
    val key: String
    val ticked: Boolean

    data class Boost(val on: Boolean, val switch: (Boolean) -> Unit) : TrackRow {
        override val key get() = "dialogue-boost"
        override val ticked get() = false
    }

    /** "Search subtitles…" or "Use automatic", never ticked. */
    data class Action(override val key: String, val label: String, val run: () -> Unit) : TrackRow {
        override val ticked get() = false
    }

    /** A version's or track's ID, or [SUBTITLES_OFF], as [value]. */
    data class Choice(
        override val key: String,
        val value: String,
        val name: TrackName,
        override val ticked: Boolean,
        val choose: (String?) -> Unit,
    ) : TrackRow
}

/**
 * One kind's rows under its [title], scrolled to its ticked row as it
 * opens. Entering the column lands on its ticked row, which [focusFirst],
 * when given, focuses.
 */
@Composable
private fun TrackColumn(title: String, rows: List<TrackRow>, focusFirst: FocusRequester?, menu: Boolean, modifier: Modifier) {
    val ticked = rows.indexOfFirst { it.ticked }
    val state = rememberLazyListState(initialFirstVisibleItemIndex = (ticked - 2).coerceAtLeast(0))
    val entry = focusFirst ?: remember { FocusRequester() }
    val target = ticked.coerceAtLeast(0)
    Column(modifier) {
        Text(
            title,
            style = TvType.smallStrong,
            color = Kivo.colors.onPlayerMuted,
            modifier = if (menu) Modifier.padding(start = 8.dp, top = 4.dp, bottom = 4.dp) else Modifier.padding(start = Kivo.space(3), bottom = Kivo.space(2)),
        )
        KeepInView {
            LazyColumn(
                Modifier
                    .focusProperties { onEnter = { if (ticked >= 0) entry.requestFocus() } }
                    .focusGroup(),
                state = state,
                contentPadding = PaddingValues(bottom = if (menu) 0.dp else Kivo.space(6)),
            ) {
                items(rows.size, key = { rows[it].key }) { i ->
                    val focus = if (i == target) Modifier.focusRequester(entry) else Modifier
                    val row = rows[i]
                    if (menu) {
                        MenuTrackRow(row, focus)
                    } else {
                        when (row) {
                            is TrackRow.Boost -> BoostRow(row, focus)
                            is TrackRow.Choice -> ChoiceRow(row, focus)
                            is TrackRow.Action -> ActionRow(row, focus)
                        }
                    }
                }
            }
        }
    }
}

/** A row of the menu's columns: a track ticked or dimmed, an action, or the Dialogue boost switch at its end. */
@Composable
private fun MenuTrackRow(row: TrackRow, modifier: Modifier) {
    val tick: @Composable () -> Unit = { if (row.ticked) KivoIconView(KivoIcon.Check, size = MenuTick) }
    when (row) {
        is TrackRow.Choice -> MenuRow(
            row.name.name,
            { if (!row.ticked) row.choose(row.value) },
            modifier.testTag("track:${row.key}"),
            detail = row.name.note,
            strong = row.ticked,
            dimmed = !row.ticked,
            leading = tick,
        )
        is TrackRow.Action -> MenuRow(row.label, row.run, modifier.testTag("track:${row.key}"), leading = tick)
        is TrackRow.Boost -> MenuRow(stringResource(R.string.dialogue_boost), { row.switch(!row.on) }, modifier.testTag("dialogue-boost"), leading = tick) {
            SettingSwitch(row.on)
        }
    }
}

@Composable
private fun ChoiceRow(row: TrackRow.Choice, modifier: Modifier) {
    val colors = Kivo.colors
    DenseListItem(
        selected = row.ticked,
        onClick = { if (!row.ticked) row.choose(row.value) },
        modifier = modifier.testTag("track:${row.key}"),
        headlineContent = {
            Text(row.name.name, style = if (row.ticked) TvType.bodyStrong else TvType.body, maxLines = 1, overflow = TextOverflow.Ellipsis)
        },
        supportingContent = row.name.note?.let { { Text(it, style = TvType.small, maxLines = 1, overflow = TextOverflow.Ellipsis) } },
        leadingContent = { Box(Modifier.size(24.dp)) { if (row.ticked) KivoIconView(KivoIcon.Check, size = 24.dp) } },
        colors = ListItemStyle.colors(content = if (row.ticked) colors.onPlayer else colors.onPlayerMuted),
        shape = ListItemStyle.shape(),
        scale = ListItemStyle.scale(),
        border = ListItemStyle.border(),
    )
}

/** An action rather than a choice, so never dimmed. */
@Composable
private fun ActionRow(row: TrackRow.Action, modifier: Modifier) {
    val colors = Kivo.colors
    DenseListItem(
        selected = false,
        onClick = row.run,
        modifier = modifier.testTag("track:${row.key}"),
        headlineContent = { Text(row.label, style = TvType.body, maxLines = 1) },
        leadingContent = { Spacer(Modifier.width(24.dp)) },
        colors = ListItemStyle.colors(content = colors.onPlayer),
        shape = ListItemStyle.shape(),
        scale = ListItemStyle.scale(),
        border = ListItemStyle.border(),
    )
}

/** The Dialogue boost switch. */
@Composable
private fun BoostRow(row: TrackRow.Boost, modifier: Modifier) {
    val colors = Kivo.colors
    DenseListItem(
        selected = false,
        onClick = { row.switch(!row.on) },
        modifier = modifier.padding(bottom = Kivo.space(3)).testTag("dialogue-boost"),
        headlineContent = { Text(stringResource(R.string.dialogue_boost), style = TvType.body) },
        leadingContent = { Spacer(Modifier.width(24.dp)) },
        trailingContent = { SettingSwitch(row.on) },
        colors = ListItemStyle.colors(content = colors.onPlayer),
        shape = ListItemStyle.shape(),
        scale = ListItemStyle.scale(),
        border = ListItemStyle.border(),
    )
}
