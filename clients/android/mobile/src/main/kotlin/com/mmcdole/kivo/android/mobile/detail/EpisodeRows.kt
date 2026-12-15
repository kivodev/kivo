package com.mmcdole.kivo.android.mobile.detail

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.app.PersonRoute
import com.mmcdole.kivo.android.mobile.theme.LocalKivo
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.Artwork
import com.mmcdole.kivo.android.mobile.ui.Caption
import com.mmcdole.kivo.android.mobile.ui.CardCorners
import com.mmcdole.kivo.android.mobile.ui.CardShape
import com.mmcdole.kivo.android.mobile.ui.LocalWide
import com.mmcdole.kivo.android.mobile.ui.rowCardWidth
import com.mmcdole.kivo.android.mobile.ui.wideWidth
import com.mmcdole.kivo.android.mobile.ui.Failed
import com.mmcdole.kivo.android.mobile.ui.NamedCard
import com.mmcdole.kivo.android.mobile.ui.ProgressBar
import com.mmcdole.kivo.android.mobile.ui.WorkMenu
import com.mmcdole.kivo.android.mobile.ui.cardImage
import com.mmcdole.kivo.android.mobile.ui.progressOf
import com.mmcdole.kivo.android.mobile.ui.roleName
import com.mmcdole.kivo.android.mobile.ui.tapAndHold
import watch.kivo.player.api.models.Credit
import watch.kivo.player.api.models.ImageRef
import watch.kivo.player.api.models.LinkedTrailer
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.display.runtime
import watch.kivo.player.core.display.size
import watch.kivo.player.core.display.timeLeft

/** A series' season picker, "Season 1 ▾", then the open season's episodes. */
internal fun LazyListScope.seasonItems(state: DetailUiState, model: DetailViewModel, nav: MobileNav, openMenu: (WorkMenu) -> Unit) {
    state.page.seasons?.problemOrNull()?.let { problem ->
        item(key = "seasonsFailed") { InlineFailure(problem, model.page::retry, R.string.mobile_couldnt_load_seasons) }
        return
    }
    val seasons = state.page.seasons?.getOrNull() ?: return
    if (seasons.isEmpty()) return
    val season = state.page.displayedSeason
    item(key = "seasons") {
        var open by remember { mutableStateOf(false) }
        Row(Modifier.padding(horizontal = space(2), vertical = space(2)).wideWidth(), verticalAlignment = Alignment.CenterVertically) {
            TextButton(onClick = { open = true }, enabled = seasons.size > 1, modifier = Modifier.testTag("seasonPicker")) {
                Text(season?.title.orEmpty(), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface)
                if (seasons.size > 1) Icon(Icons.Default.ArrowDropDown, null)
            }
            Spacer(Modifier.weight(1f))
            season?.season?.episodeCount?.let {
                Text(pluralStringResource(R.plurals.mobile_count_episodes, it, it), Modifier.padding(end = space(2)), color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        if (open) {
            PickerSheet(
                stringResource(R.string.mobile_seasons),
                seasons.map { s ->
                    val unplayed = s.season?.unplayedCount ?: 0
                    Choice(s.id, s.title, if (unplayed > 0) pluralStringResource(R.plurals.mobile_n_unwatched, unplayed, unplayed) else stringResource(R.string.mobile_watched))
                },
                state.page.selectedSeason?.id,
                onPick = { it?.let(model.page::chooseSeason) },
                onDismiss = { open = false },
            )
        }
    }
    episodeRows(state, null, nav, openMenu, model.page::retry)
}

/** An episode's season's episodes, under [heading]. */
internal fun LazyListScope.episodeItems(heading: String, state: DetailUiState, current: String, nav: MobileNav, openMenu: (WorkMenu) -> Unit, onRetry: () -> Unit) {
    item(key = "seasonHeading") {
        HorizontalDivider(Modifier.padding(top = space(4)))
        Text(heading, Modifier.padding(horizontal = space(4), vertical = space(3)).semantics { heading() }, style = MaterialTheme.typography.titleMedium)
    }
    episodeRows(state, current, nav, openMenu, onRetry)
}

/** A season's episodes: rows, or in a wide window a shelf of cards opening on [current], else Next Up. */
private fun LazyListScope.episodeRows(state: DetailUiState, current: String?, nav: MobileNav, openMenu: (WorkMenu) -> Unit, onRetry: () -> Unit) {
    val episodes = state.page.episodes?.items
    val problem = state.page.episodes?.problem
    when {
        episodes != null -> {
            item(key = "shelf", contentType = "shelf") {
                if (LocalWide.current) EpisodeShelf(episodes, current, current ?: state.page.work?.series?.nextUp?.id, nav, openMenu)
            }
            items(episodes, key = { "e" + it.id }, contentType = { "episode" }) { episode ->
                if (!LocalWide.current) EpisodeRow(episode, episode.id == current, { nav.openWork(episode) }, { openMenu(WorkMenu(episode)) })
            }
        }
        problem != null -> item(key = "episodesFailed") {
            InlineFailure(problem, onRetry, R.string.mobile_couldnt_load_season)
        }
        else -> items(3, key = { "skeleton$it" }) { EpisodeSkeleton() }
    }
}

/** A wide window's season: a row of episode cards, scrolled to [focus]. */
@Composable
private fun EpisodeShelf(episodes: List<WorkSummary>, current: String?, focus: String?, nav: MobileNav, openMenu: (WorkMenu) -> Unit) {
    val start = episodes.indexOfFirst { it.id == focus }.coerceAtLeast(0)
    val shelf = rememberLazyListState(initialFirstVisibleItemIndex = start)
    LazyRow(state = shelf, contentPadding = PaddingValues(horizontal = space(4), vertical = space(2)), horizontalArrangement = Arrangement.spacedBy(space(3))) {
        items(episodes, key = { it.id }) { episode ->
            EpisodeCard(episode, episode.id == current, { nav.openWork(episode) }, { openMenu(WorkMenu(episode)) })
        }
    }
}

/** An episode on the shelf: its frame with progress and a check once watched, "1. Title", the time, and two lines of synopsis. */
@Composable
private fun EpisodeCard(episode: WorkSummary, current: Boolean, onClick: () -> Unit, onLongClick: () -> Unit) {
    val width = rowCardWidth(CardShape.Landscape)
    Column(
        Modifier
            .width(width)
            .clip(CardCorners)
            .tapAndHold(onClick, onLongClick)
            .semantics(mergeDescendants = true) {}
            .testTag("episode:${episode.title}"),
    ) {
        Box(Modifier.fillMaxWidth().aspectRatio(16f / 9f).clip(CardCorners)) {
            Artwork(episode.images.still ?: episode.images.backdrop, width, Modifier.matchParentSize())
            if (episode.userState?.played == true) {
                Icon(
                    Icons.Default.CheckCircle,
                    stringResource(R.string.mobile_watched),
                    Modifier.align(Alignment.TopEnd).padding(6.dp),
                    tint = Color.White,
                )
            }
            progressOf(episode)?.let { ProgressBar(it, Modifier.align(Alignment.BottomCenter)) }
        }
        EpisodeLines(episode, current, Modifier.padding(top = space(2)))
        episode.episode?.overview?.let {
            Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** An episode's number and title, in the accent when it's the page's, then its runtime or time left. */
@Composable
private fun EpisodeLines(episode: WorkSummary, current: Boolean, modifier: Modifier = Modifier) {
    Column(modifier) {
        val number = episode.episode?.let { e -> e.endNumber?.takeIf { it != e.number }?.let { "${e.number}–$it" } ?: e.number.toString() }
        Text(
            listOfNotNull(number, episode.title).joinToString(". "),
            style = MaterialTheme.typography.titleSmall,
            color = if (current) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        val position = episode.userState?.positionMs
        val duration = episode.durationMs
        val time = when {
            duration != null && position != null -> Display.timeLeft((duration - position).toLong())
            duration != null -> Display.runtime(duration.toLong())
            else -> null
        }
        time?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
    }
}

/** An episode: its frame with progress, its number and title, time, and synopsis. */
@Composable
private fun EpisodeRow(episode: WorkSummary, current: Boolean, onClick: () -> Unit, onLongClick: () -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .tapAndHold(onClick, onLongClick)
            .semantics(mergeDescendants = true) {}
            .padding(horizontal = space(4), vertical = space(2))
            .testTag("episode:${episode.title}"),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(space(3))) {
            Box(Modifier.width(128.dp).aspectRatio(16f / 9f).clip(CardCorners)) {
                Artwork(episode.images.still ?: episode.images.backdrop, 128.dp, Modifier.matchParentSize())
                progressOf(episode)?.let { ProgressBar(it, Modifier.align(Alignment.BottomCenter)) }
            }
            EpisodeLines(episode, current, Modifier.weight(1f))
            if (episode.userState?.played == true) Icon(Icons.Default.CheckCircle, stringResource(R.string.mobile_watched), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        episode.episode?.overview?.let {
            Text(it, Modifier.padding(top = space(2)), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
private fun EpisodeSkeleton() {
    Row(Modifier.padding(horizontal = space(4), vertical = space(2)), horizontalArrangement = Arrangement.spacedBy(space(3))) {
        Box(Modifier.width(128.dp).aspectRatio(16f / 9f).clip(CardCorners).background(LocalKivo.current.placeholder))
        Box(Modifier.width(160.dp).height(16.dp).clip(CardCorners).background(LocalKivo.current.placeholder))
    }
}

/**
 * Trailers: the trailer files in the work's folder, each opening its page, then a movie's or series' trailers on YouTube, which
 * the system opens in the YouTube app if it's installed, else the browser.
 */
@Composable
internal fun TrailersRow(local: List<WorkSummary>, online: List<LinkedTrailer>, nav: MobileNav, openMenu: (WorkMenu) -> Unit) {
    val uris = LocalUriHandler.current
    Column(Modifier.padding(top = space(4)).testTag("trailers")) {
        Text(stringResource(R.string.mobile_trailers), Modifier.padding(horizontal = space(4), vertical = space(2)).semantics { heading() }, style = MaterialTheme.typography.titleMedium)
        LazyRow(contentPadding = PaddingValues(horizontal = space(4)), horizontalArrangement = Arrangement.spacedBy(space(3))) {
            items(local, key = { it.id }) { work ->
                TrailerCard(
                    title = work.title,
                    image = cardImage(work, CardShape.Landscape),
                    mark = work.durationMs?.let { Display.clock(it.toLong()) },
                    markAt = Alignment.BottomEnd,
                    opens = null,
                    onClick = { nav.openWork(work) },
                    onLongClick = { openMenu(WorkMenu(work)) },
                )
            }
            items(online, key = { it.id }) { trailer ->
                TrailerCard(
                    title = trailer.title,
                    image = trailer.image,
                    mark = "YouTube ↗",
                    markAt = Alignment.BottomStart,
                    opens = stringResource(R.string.mobile_opens_in_youtube),
                    onClick = { uris.openUri(trailer.url) },
                    onLongClick = null,
                )
            }
        }
    }
}

/**
 * A trailer's card: its frame with [mark] on it, such as its running time, then its title. [opens], where it opens, is
 * read out with the title.
 */
@Composable
private fun TrailerCard(title: String, image: ImageRef?, mark: String?, markAt: Alignment, opens: String?, onClick: () -> Unit, onLongClick: (() -> Unit)?) {
    val width = rowCardWidth(CardShape.Landscape)
    Column(Modifier.width(width)) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(CardShape.Landscape.aspect)
                .clip(CardCorners)
                .tapAndHold(onClick, onLongClick)
                .semantics { contentDescription = listOfNotNull(title, mark, opens).joinToString(", ") }
                .testTag("trailer:$title"),
        ) {
            Artwork(image, width, Modifier.matchParentSize())
            if (mark != null) {
                Text(
                    mark,
                    Modifier.align(markAt).padding(6.dp).background(LocalKivo.current.badge, RoundedCornerShape(5.dp)).padding(horizontal = 6.dp, vertical = 2.dp),
                    color = Color.White,
                    style = MaterialTheme.typography.labelSmall,
                )
            }
        }
        Caption(title, null, 1)
    }
}

/** Cast & Crew: round photos with the name and the character or role, each opening the person's page. */
@Composable
internal fun CreditsRow(credits: List<Credit>, nav: MobileNav) {
    Column(Modifier.padding(top = space(4))) {
        Text(stringResource(R.string.mobile_cast_and_crew), Modifier.padding(horizontal = space(4), vertical = space(2)).semantics { heading() }, style = MaterialTheme.typography.titleMedium)
        LazyRow(contentPadding = PaddingValues(horizontal = space(4)), horizontalArrangement = Arrangement.spacedBy(space(3))) {
            items(credits, key = { it.personId + it.role + it.character.orEmpty() }) { credit ->
                NamedCard(credit.name, credit.character ?: roleName(credit.role), credit.photo, 80.dp, round = true, { nav.open(PersonRoute(credit.personId)) })
            }
        }
    }
}
