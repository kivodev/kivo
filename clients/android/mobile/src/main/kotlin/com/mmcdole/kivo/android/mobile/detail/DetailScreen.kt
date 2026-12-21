package com.mmcdole.kivo.android.mobile.detail

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsBottomHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.MoreHoriz
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Replay
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import watch.kivo.player.api.models.WorkKind
import kotlinx.coroutines.flow.map
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.app.BookSeriesRoute
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.app.PlayerRoute
import com.mmcdole.kivo.android.mobile.downloads.DownloadActions
import com.mmcdole.kivo.android.mobile.downloads.DownloadBadge
import com.mmcdole.kivo.android.mobile.downloads.DownloadButton
import com.mmcdole.kivo.android.mobile.downloads.EpisodesSheet
import com.mmcdole.kivo.android.mobile.downloads.WorkDownloads
import com.mmcdole.kivo.android.mobile.downloads.rememberNotificationAsk
import com.mmcdole.kivo.android.mobile.app.handle
import com.mmcdole.kivo.android.mobile.theme.KivoTokens
import com.mmcdole.kivo.android.mobile.theme.LocalKivo
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.ActionLabel
import com.mmcdole.kivo.android.mobile.ui.Artwork
import com.mmcdole.kivo.android.mobile.ui.CardCorners
import com.mmcdole.kivo.android.mobile.ui.LocalWide
import com.mmcdole.kivo.android.mobile.ui.wideWidth
import com.mmcdole.kivo.android.mobile.cast.CastButton
import com.mmcdole.kivo.android.mobile.ui.Failed
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.mobile.ui.ProgressBar
import com.mmcdole.kivo.android.mobile.ui.WorkMenu
import com.mmcdole.kivo.android.mobile.ui.WorkMenuHost
import com.mmcdole.kivo.android.mobile.ui.labelledTitle
import com.mmcdole.kivo.android.mobile.ui.markPlayedLabel
import com.mmcdole.kivo.android.mobile.ui.progressOf
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.catalog.SeasonRef
import watch.kivo.player.core.catalog.localTrailers
import watch.kivo.player.core.catalog.resumeAt
import watch.kivo.player.core.catalog.selectedVersion
import watch.kivo.player.core.catalog.youTubeTrailers
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.display.compactEpisodeCode
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.rating
import watch.kivo.player.core.display.runtime
import watch.kivo.player.core.display.timeLeft
import watch.kivo.player.core.downloads.DownloadStatus
import watch.kivo.player.core.player.PlayChoice

/**
 * A work's page, as the work's kind has it: a movie, episode, video or
 * book with Play and its tracks, or a series with its seasons and
 * episodes. The artwork runs edge to edge behind the status bar; the top
 * bar takes the page's colour and title once the title scrolls away.
 */
@Composable
fun DetailScreen(session: ServerSession, id: String, seasonId: String?, seasonNumber: Int?, nav: MobileNav) {
    val model = viewModel { DetailViewModel(session.session, id, seasonNumber?.let { SeasonRef(seasonId, it) }, session.graph.core.settings.map { it.downloadQuality }) }
    val state by model.state.collectAsStateWithLifecycle()
    val head = state.page.head
    val problem = state.page.problem
    if (head == null) {
        if (problem != null) {
            Box(Modifier.fillMaxSize().statusBarsPadding()) {
                Failed(problem, stringResource(R.string.mobile_couldnt_load_page), model.serverName, model.page::retry)
                BackButton(nav)
            }
        } else {
            DetailSkeleton(nav)
        }
        return
    }
    WorkMenuHost({ action, menu -> nav.handle(action, menu, model.workActions) }, seriesPage = head.id.takeIf { head.kind == WorkKind.Series }) { openMenu ->
        DetailPage(head, state, model, nav, openMenu)
    }
}

/**
 * In a wide window the art is shorter for its width, and the hero, actions
 * and rows under it keep to the leading edge at a readable width, with a
 * season's episodes a shelf of cards.
 */
@Composable
private fun DetailPage(head: WorkSummary, state: DetailUiState, model: DetailViewModel, nav: MobileNav, openMenu: (WorkMenu) -> Unit) {
    val list = rememberLazyListState()
    val titleShown by remember { derivedStateOf { list.firstVisibleItemIndex > 1 } }
    val seasonHeading = stringResource(R.string.mobile_season_n, head.episode?.seasonNumber ?: 0)
    val wide = LocalWide.current
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val artHeight = if (wide) minOf(maxWidth * 9f / 16f, maxHeight * 0.55f) else null
        LazyColumn(Modifier.fillMaxSize().testTag("detail"), state = list) {
            item(key = "art") { Backdrop(head, artHeight) }
            item(key = "hero") { Hero(head, state, nav) }
            state.refusal?.let { problem -> item(key = "refusal") { InlineFailure(problem, model.page::retry) } }
            item(key = "actions") {
                if (head.kind == WorkKind.Series) SeriesActions(head, state, model, nav) else PlayActions(head, state, model, nav)
            }
            item(key = "overview") { Overview(head.episode?.overview ?: state.page.work?.overview) }
            if (head.kind != WorkKind.Series) {
                item(key = "tracks") {
                    state.page.work?.let { TrackRows(it, state.page.choice, model, downloaded = state.download?.item?.status == DownloadStatus.Ready) }
                }
            }
            when (head.kind) {
                WorkKind.Series -> seasonItems(state, model, nav, openMenu)
                WorkKind.Episode -> episodeItems(seasonHeading, state, head.id, nav, openMenu, model.page::retry)
                else -> {}
            }
            val credits = state.page.work?.credits.orEmpty()
            if (credits.isNotEmpty()) item(key = "credits") { CreditsRow(credits, nav) }
            val similar = state.page.work?.similar.orEmpty()
            if (similar.isNotEmpty()) item(key = "similar") { WorksRow(stringResource(R.string.mobile_more_like_this), similar, nav, openMenu) }
            val local = state.page.work?.localTrailers().orEmpty()
            val online = state.page.work?.youTubeTrailers().orEmpty()
            if (local.isNotEmpty() || online.isNotEmpty()) item(key = "trailers") { TrailersRow(local, online, nav, openMenu) }
            state.page.work?.genres?.takeIf { it.isNotEmpty() }?.let { genres ->
                item(key = "genres") {
                    Text(genres.joinToString(" · "), Modifier.padding(space(4)), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            item(key = "end") { Spacer(Modifier.windowInsetsBottomHeight(WindowInsets.navigationBars).padding(bottom = space(6))) }
        }
        TopBar(if (titleShown) head.title else null, nav, cast = head.kind != WorkKind.Book) { nav.addToList(head) }
    }
}

/** Why the page couldn't be read, under what's known of the work: what the server said, with Retry. */
@Composable
internal fun InlineFailure(problem: RequestProblem, onRetry: () -> Unit, title: Int = R.string.mobile_couldnt_load_page) {
    Row(
        Modifier.padding(horizontal = space(4), vertical = space(2)).wideWidth().fillMaxWidth().testTag("pageFailed"),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(stringResource(title), style = MaterialTheme.typography.titleSmall)
            Text(sentence(problem), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        TextButton(onClick = onRetry) { Text(stringResource(R.string.mobile_retry)) }
    }
}

/** The page's top bar over the artwork: back and Cast, then the page's colour and title once the title has scrolled away. */
@Composable
private fun TopBar(title: String?, nav: MobileNav, cast: Boolean, addToList: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .background(if (title != null) MaterialTheme.colorScheme.background else Color.Transparent)
            .statusBarsPadding()
            .height(56.dp)
            .padding(horizontal = space(1)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        BackButton(nav)
        Text(title.orEmpty(), Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        if (cast) CastButton()
        Box {
            var more by remember { mutableStateOf(false) }
            IconButton(onClick = { more = true }, modifier = Modifier.testTag("more")) {
                Icon(Icons.Default.MoreHoriz, stringResource(R.string.mobile_more))
            }
            DropdownMenu(more, onDismissRequest = { more = false }) {
                DropdownMenuItem(
                    text = { Text(stringResource(R.string.mobile_add_to_list)) },
                    onClick = {
                        more = false
                        addToList()
                    },
                    leadingIcon = { Icon(Icons.AutoMirrored.Filled.PlaylistAdd, null) },
                    modifier = Modifier.testTag("addToList"),
                )
            }
        }
    }
}

@Composable
private fun BackButton(nav: MobileNav) {
    IconButton(
        onClick = nav::back,
        colors = IconButtonDefaults.iconButtonColors(containerColor = LocalKivo.current.badge.copy(alpha = 0.35f)),
    ) {
        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.mobile_back))
    }
}

/** The artwork, 16:10 under the status bar, or [height] high, fading into the page at its foot. */
@Composable
private fun Backdrop(head: WorkSummary, height: Dp?) {
    val image = with(head.images) { if (head.kind == WorkKind.Episode || head.kind == WorkKind.Video) still ?: backdrop ?: poster else backdrop ?: poster }
    val bg = MaterialTheme.colorScheme.background
    Box(Modifier.fillMaxWidth().then(if (height != null) Modifier.height(height) else Modifier.aspectRatio(16f / 10f))) {
        Artwork(image, 960.dp, Modifier.matchParentSize(), blur = true)
        Box(Modifier.matchParentSize().background(Brush.verticalGradient(0f to Color.Black.copy(alpha = 0.45f), 0.3f to Color.Transparent, 0.7f to Color.Transparent, 1f to bg)))
    }
}

/** The title, an episode's series or a book's series and place in it over it, and the details line. */
@Composable
private fun Hero(head: WorkSummary, state: DetailUiState, nav: MobileNav) {
    val work = state.page.work
    val version = work?.selectedVersion(state.page.choice.versionId)
    val wide = LocalWide.current
    val align = if (wide) TextAlign.Start else TextAlign.Center
    Column(
        Modifier.padding(horizontal = space(4)).wideWidth().fillMaxWidth(),
        horizontalAlignment = if (wide) Alignment.Start else Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(space(1)),
    ) {
        head.episode?.let { episode ->
            TextButton(onClick = { nav.openSeries(episode) }) { Text(episode.seriesTitle, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        }
        (head.book ?: work?.book)?.primarySeries()?.let { series ->
            TextButton(onClick = { nav.open(BookSeriesRoute(series.id)) }) {
                Text(series.position?.let { stringResource(R.string.mobile_book_series_place, series.name, it) } ?: series.name)
            }
        }
        Text(
            labelledTitle(head.title, head.movie),
            style = if (wide) MaterialTheme.typography.displaySmall else MaterialTheme.typography.headlineMedium,
            textAlign = align,
            modifier = Modifier.testTag("title").semantics { heading() },
        )
        val meta = metaLine(head)
        if (meta.isNotEmpty()) Text(meta, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = align)
        val badges = Display.qualityBadges(version)
        if (badges.isNotEmpty()) {
            Row(horizontalArrangement = Arrangement.spacedBy(space(2))) {
                badges.forEach { badge ->
                    Text(badge, Modifier.background(MaterialTheme.colorScheme.surfaceVariant, MaterialTheme.shapes.extraSmall).padding(horizontal = space(2), vertical = space(1)), style = MaterialTheme.typography.labelSmall)
                }
            }
        }
    }
}

/** The details line: an episode's code, the years, seasons, runtime, rating, and content rating. */
@Composable
private fun metaLine(head: WorkSummary): String {
    val series = head.series
    val years = series?.lastAirYear?.takeIf { it != head.year }?.let { last -> head.year?.let { stringResource(R.string.mobile_years_range, it, last) } }
    return listOfNotNull(
        head.episode?.let { Display.episodeCode(it) },
        years ?: head.year?.toString(),
        series?.seasonCount?.let { pluralStringResource(R.plurals.mobile_count_seasons, it, it) },
        head.durationMs?.takeIf { head.kind != WorkKind.Series }?.let { Display.runtime(it.toLong()) },
        head.communityRating?.takeIf { (head.communityVotes ?: 0) > 0 }?.let { stringResource(R.string.mobile_rating, Display.rating(it)) },
        head.contentRating,
    ).joinToString(" · ")
}

@Composable
private fun PlayActions(head: WorkSummary, state: DetailUiState, model: DetailViewModel, nav: MobileNav) {
    val work = state.page.work
    val choices = state.page.choice
    val available = if (work == null) head.available else work.available && work.selectedVersion(choices.versionId)?.available == true
    val position = if (work != null) work.resumeAt(choices.versionId) else head.userState?.positionMs
    val book = head.kind == WorkKind.Book
    // A book plays in the book player, from its download when it has one; a video its download when it's ready, with the
    // subtitle chosen here where the download has it, else in the player with the version and tracks chosen here.
    val ready = state.download?.item?.takeIf { it.status == DownloadStatus.Ready }
    fun play(fromStart: Boolean) = when {
        book -> nav.play(head, fromStart)
        ready != null -> nav.play(PlayerRoute(head.id, fromStart, subtitleTrackId = choices.subtitleTrackId, downloadId = ready.id))
        else -> nav.play(choices, fromStart)
    }
    Column(Modifier.padding(horizontal = space(4), vertical = space(4)).wideWidth(KivoTokens.Container.form), verticalArrangement = Arrangement.spacedBy(space(3))) {
        if (available) {
            PlaybackButtons(position != null, ::play)
            val duration = head.durationMs
            if (book && duration != null && position != null) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(space(3))) {
                    progressOf(head)?.let { ProgressBar(it, Modifier.width(72.dp).clip(CircleShape)) }
                    Text(Display.timeLeft((duration - position).toLong()), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        } else {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(space(2))) {
                Icon(Icons.Default.Warning, null, tint = LocalKivo.current.warning)
                Text(stringResource(R.string.mobile_file_missing), color = LocalKivo.current.warning, style = MaterialTheme.typography.titleSmall)
            }
        }
        ActionRow(head, state, model)
        state.download?.let { download ->
            Box(Modifier.fillMaxWidth(), contentAlignment = if (LocalWide.current) Alignment.CenterStart else Alignment.Center) { DownloadBadge(download) }
        }
    }
}

private fun episodeTarget(next: WorkSummary): String {
    val code = next.episode?.let(Display::compactEpisodeCode)
    return listOfNotNull(code, next.title).joinToString(" · ")
}

@Composable
private fun SeriesActions(head: WorkSummary, state: DetailUiState, model: DetailViewModel, nav: MobileNav) {
    val next = state.page.work?.series?.nextUp
    Column(Modifier.padding(horizontal = space(4), vertical = space(4)).wideWidth(KivoTokens.Container.form), verticalArrangement = Arrangement.spacedBy(space(3))) {
        if (next != null) {
            Text(episodeTarget(next), style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            PlaybackButtons(next.userState?.positionMs != null) { nav.play(PlayChoice(next.id), fromStart = it) }
        }
        ActionRow(head, state, model)
    }
}

@Composable
internal fun PlaybackButtons(resume: Boolean, play: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(space(2))) {
        Button(
            onClick = { play(false) },
            modifier = Modifier.weight(1f).height(48.dp).testTag("play"),
            shape = CircleShape,
        ) {
            Icon(Icons.Default.PlayArrow, null)
            Spacer(Modifier.width(space(2)))
            Text(stringResource(if (resume) R.string.mobile_resume else R.string.mobile_play), style = MaterialTheme.typography.titleSmall)
        }
        if (resume) {
            IconButton(
                onClick = { play(true) },
                modifier = Modifier.testTag("startOver"),
                colors = IconButtonDefaults.filledTonalIconButtonColors(),
            ) {
                Icon(Icons.Default.Replay, stringResource(R.string.mobile_start_over))
            }
        }
    }
}

@Composable
private fun ActionRow(head: WorkSummary, state: DetailUiState, model: DetailViewModel) {
    val onMyList = state.page.onMyList
    val played = state.page.played
    val markLabel = markPlayedLabel(played, head.kind)
    val download = state.download
    val downloads = model.downloads
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
        // At most an even share each, so large text wraps under its icon rather than running into the next.
        val cell = Modifier.weight(1f, fill = false)
        RoundAction(
            if (onMyList) Icons.Default.Bookmark else Icons.Default.Add,
            stringResource(R.string.mobile_my_list),
            "myList",
            cell,
            on = onMyList,
            description = stringResource(if (onMyList) R.string.mobile_remove_from_my_list else R.string.mobile_add_to_my_list),
        ) { model.setOnMyList(head, !onMyList) }
        RoundAction(
            if (played) Icons.Default.CheckCircle else Icons.Outlined.CheckCircle,
            if (head.kind == WorkKind.Book) markLabel else stringResource(R.string.mobile_watched),
            "watched",
            cell,
            on = played,
            description = markLabel,
        ) { model.setPlayed(head, !played) }
        if (download != null && downloads != null) {
            if (head.kind == WorkKind.Series) {
                SeriesDownload(state, downloads, cell)
            } else if (state.page.work?.available == true || download.item != null) {
                DownloadButton(
                    download,
                    book = head.kind == WorkKind.Book,
                    DownloadActions(
                        download = { quality -> downloads.download(state.page.choice, quality) },
                        pause = { downloads.pause() },
                        resume = { downloads.resume() },
                        retry = { downloads.retry() },
                        remove = { downloads.remove() },
                        problemSeen = downloads::problemSeen,
                    ),
                    cell,
                )
            }
        }
    }
}

@Composable
private fun RoundAction(
    icon: ImageVector,
    label: String,
    tag: String,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    on: Boolean = false,
    description: String = label,
    onClick: () -> Unit,
) {
    val color = when {
        !enabled -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.38f)
        on -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.onSurface
    }
    Column(
        modifier
            .widthIn(min = 72.dp)
            .clip(MaterialTheme.shapes.medium)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(vertical = space(2))
            .testTag(tag),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(icon, description, tint = color)
        // TalkBack reads the description, which says what a tap does, in the word's place.
        ActionLabel(label, color, Modifier.padding(top = space(1)).then(if (description != label) Modifier.clearAndSetSemantics {} else Modifier))
    }
}

/** Download Next Up directly, or choose episodes from the open season or whole series. */
@Composable
private fun SeriesDownload(state: DetailUiState, downloads: WorkDownloads, modifier: Modifier) {
    var open by remember { mutableStateOf(false) }
    val seasons = state.page.seasons?.getOrNull().orEmpty()
    val ask = rememberNotificationAsk()
    val next = state.page.work?.series?.nextUp?.takeUnless { it.id == state.download?.item?.workId }
    Box(modifier) {
        RoundAction(Icons.Default.Download, stringResource(R.string.mobile_download), "download", enabled = (next != null || seasons.isNotEmpty()) && state.download?.asking != true) { open = true }
        DropdownMenu(open, onDismissRequest = { open = false }) {
            if (next != null) {
                DropdownMenuItem(
                    text = { Text(stringResource(R.string.mobile_download_named, episodeTarget(next))) },
                    onClick = {
                        open = false
                        ask()
                        downloads.download(PlayChoice(next.id))
                    },
                )
            }
            state.page.displayedSeason?.let { season ->
                DropdownMenuItem(
                    text = { Text(stringResource(R.string.mobile_download_named, season.title)) },
                    onClick = {
                        open = false
                        downloads.chooseEpisodes(season, seasons)
                    },
                    modifier = Modifier.testTag("downloadSeason"),
                )
            }
            DropdownMenuItem(
                text = { Text(stringResource(R.string.mobile_download_series)) },
                onClick = {
                    open = false
                    downloads.chooseEpisodes(null, seasons)
                },
                enabled = seasons.isNotEmpty(),
                modifier = Modifier.testTag("downloadSeries"),
            )
        }
    }
    state.download?.let { download ->
        EpisodesSheet(download, onPick = downloads::downloadEpisodes, onDismiss = downloads::closeEpisodes)
        download.problem?.let { problem ->
            AlertDialog(
                onDismissRequest = downloads::problemSeen,
                text = {
                    val batch = problem.batch
                    Text(
                        when {
                            batch == null -> problem.message
                            batch.remaining == 0 -> stringResource(R.string.mobile_episode_failures, batch.started, batch.failed, problem.message)
                            else -> stringResource(R.string.mobile_episode_stopped, batch.started, batch.failed, batch.remaining, problem.message)
                        },
                    )
                },
                confirmButton = { TextButton(onClick = downloads::problemSeen) { Text(stringResource(R.string.mobile_ok)) } },
            )
        }
    }
}

/** The overview, three lines until More. */
@Composable
internal fun Overview(text: String?) {
    if (text.isNullOrBlank()) return
    var expanded by rememberSaveable(text) { mutableStateOf(false) }
    var truncated by remember(text) { mutableStateOf(false) }
    val more = stringResource(R.string.mobile_more)
    val expand = if (truncated && !expanded) Modifier.clickable(onClickLabel = more) { expanded = true } else Modifier
    Column(Modifier.padding(horizontal = space(4), vertical = space(2)).wideWidth().animateContentSize().then(expand)) {
        Text(
            text, style = MaterialTheme.typography.bodyMedium, maxLines = if (expanded) Int.MAX_VALUE else 3,
            overflow = TextOverflow.Ellipsis, onTextLayout = { if (!expanded) truncated = it.hasVisualOverflow },
        )
        if (expanded) {
            TextButton(onClick = { expanded = false }, contentPadding = PaddingValues(0.dp)) {
                Text(stringResource(R.string.mobile_less))
            }
        } else if (truncated) {
            Text(more, Modifier.padding(vertical = space(3)), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary)
        }
    }
}

/** A page while its work is read, with nothing known of it yet. */
@Composable
private fun DetailSkeleton(nav: MobileNav) {
    val placeholder = LocalKivo.current.placeholder
    Box(Modifier.fillMaxSize()) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(space(3))) {
            Box(Modifier.fillMaxWidth().aspectRatio(16f / 10f).background(placeholder))
            Box(Modifier.width(220.dp).height(28.dp).clip(CardCorners).background(placeholder))
            Box(Modifier.width(160.dp).height(16.dp).clip(CardCorners).background(placeholder))
            Box(Modifier.padding(horizontal = space(4)).fillMaxWidth().height(48.dp).clip(CircleShape).background(placeholder))
        }
        Box(Modifier.statusBarsPadding().padding(space(1))) { BackButton(nav) }
    }
}
