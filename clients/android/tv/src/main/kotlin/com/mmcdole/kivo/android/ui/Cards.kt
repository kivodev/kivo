package com.mmcdole.kivo.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import watch.kivo.player.api.models.CollectionSource
import watch.kivo.player.api.models.CollectionSummary
import watch.kivo.player.api.models.ImageRef
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.MovieInfo
import watch.kivo.player.api.models.LinkedTrailer
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.catalog.CreditRole
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.timeLeft

/**
 * Whether [WorkCard]s show their captions and played badges yet, for a list whose rows or lines are built as it
 * scrolls: measuring a row's text costs as much as the rest of building it, so rows passing under a held key skip
 * it, with the captions' room kept. Null shows them at once, in only the room they need.
 */
val LocalCaptionsShown = staticCompositionLocalOf<State<Boolean>?> { null }

/** A card's shape: poster for movies, series and collections, and episodes in lists; landscape for episodes and videos; square for books. */
enum class CardShape(val aspect: Float) {
    Poster(KivoTokens.Aspect.poster),
    Landscape(KivoTokens.Aspect.landscape),
    Square(KivoTokens.Aspect.square),
}

/** The shape a list's card takes for its own work: a video landscape, an episode by its series' poster, a book square. */
fun cardShapeOf(work: WorkSummary): CardShape = when (work.kind) {
    WorkKind.Video, WorkKind.Extra -> CardShape.Landscape
    WorkKind.Book -> CardShape.Square
    else -> CardShape.Poster
}

/** The card's picture: a still or backdrop on landscape cards, else the poster. */
fun cardImage(work: WorkSummary, shape: CardShape): ImageRef? =
    if (shape == CardShape.Landscape) work.images.still ?: work.images.backdrop else work.images.poster

/** An episode, or a season bundled in Recently Added, goes by its series. */
fun cardTitle(work: WorkSummary): String = when {
    work.kind == WorkKind.Episode -> work.episode?.seriesTitle ?: work.title
    work.kind == WorkKind.Season && work.series?.recentlyAddedCount != null -> work.season?.seriesTitle ?: work.title
    else -> labelledTitle(work.title, work.movie)
}

/** A movie's title with its edition, "Blade Runner · Final Cut", when its cut is named. */
fun labelledTitle(title: String, movie: MovieInfo?): String = movie?.edition?.let { "$title · $it" } ?: title

/**
 * The card for a work, the same everywhere it appears: artwork
 * with progress, a played check or unplayed count, an episode's code, at
 * most one status badge; the title and a line under it.
 * Focus adds nothing but the light and scale. A long press of OK, or the
 * Menu key, opens its menu. [mark] is a short mark at the artwork's bottom
 * end, such as a trailer's running time. A null [work], one still loading, is the bare
 * card: focusable, so a grid scrolls on into it, and keeping focus as its
 * work arrives.
 */
@Composable
fun WorkCard(
    work: WorkSummary?,
    shape: CardShape,
    width: Dp,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    mark: String? = null,
) {
    val menu = LocalWorkMenu.current
    val title = work?.let(::cardTitle).orEmpty()
    val focus = rememberCardFocus()
    Column(Modifier.width(width).raisedOnFocus()) {
        CardSurface(
            onClick = onClick,
            onLongClick = work?.let { { menu(it) } },
            modifier = (if (work == null) modifier.testTag("placeholder") else modifier.menuKey(work, menu).testTag("card:${work.title}"))
                .aspectRatio(shape.aspect),
            focus = focus,
        ) {
            if (work != null) {
                ArtworkImage(cardImage(work, shape), title, width)
                CardOverlays(work, shape)
                if (mark != null) CardMark(mark, Alignment.BottomEnd)
            }
        }
        if (work != null) WorkCaption(work, title, focus)
    }
}

/** A short mark on a card's artwork. */
@Composable
private fun BoxScope.CardMark(text: String, alignment: Alignment) {
    val colors = Kivo.colors
    Text(
        text,
        style = TvType.smallStrong,
        color = colors.onBadge,
        modifier = Modifier
            .align(alignment)
            .padding(Kivo.space(2))
            .clip(RoundedCornerShape(KivoTokens.Radius.sm))
            .background(colors.badge)
            .padding(horizontal = Kivo.space(1)),
    )
}

/**
 * A trailer on YouTube: its thumbnail, marked as leaving for YouTube before
 * it's opened, then its title. With no thumbnail the tile is bare, as the
 * title is under it. [onClick] opens it there.
 */
@Composable
fun TrailerCard(trailer: LinkedTrailer, width: Dp, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val focus = rememberCardFocus()
    val opens = stringResource(R.string.opens_in_youtube)
    Column(Modifier.width(width).raisedOnFocus()) {
        CardSurface(
            onClick = onClick,
            onLongClick = null,
            modifier = modifier
                .testTag("trailer:${trailer.title}")
                .semantics { contentDescription = "${trailer.title}, $opens" }
                .aspectRatio(CardShape.Landscape.aspect),
            focus = focus,
        ) {
            ArtworkImage(trailer.image, "", width)
            CardMark("YouTube ↗", Alignment.BottomStart)
        }
        val colors = Kivo.colors
        Column(Modifier.cardCaption(focus)) {
            Spacer(Modifier.height(CaptionGap))
            Text(trailer.title, style = TvType.smallStrong, color = colors.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** Apart from [WorkCard], so its captions arriving recomposes only them. */
@Composable
private fun WorkCaption(work: WorkSummary, title: String, focus: CardFocus) {
    val shown = LocalCaptionsShown.current
    val room = shown?.let {
        with(LocalDensity.current) { CaptionGap + TvType.smallStrong.lineHeight.toDp() + TvType.small.lineHeight.toDp() }
    }
    if (shown?.value == false) {
        Spacer(Modifier.height(room!!))
        return
    }
    val colors = Kivo.colors
    Column(Modifier.cardCaption(focus).then(if (room != null) Modifier.height(room) else Modifier)) {
        Spacer(Modifier.height(CaptionGap))
        Text(title, style = TvType.smallStrong, color = colors.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
        cardSubtitle(work)?.let {
            Text(it, style = TvType.small, color = colors.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/**
 * A collection's card, its poster, or its name in the poster's place when
 * it has none, with how many works it has under it. A null [collection],
 * one still loading, is the bare card, as [WorkCard]'s is.
 */
@Composable
fun CollectionCard(collection: CollectionSummary?, width: Dp, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val focus = rememberCardFocus()
    Column(Modifier.width(width).raisedOnFocus()) {
        CardSurface(
            onClick = onClick,
            onLongClick = null,
            modifier = (if (collection == null) modifier.testTag("placeholder") else modifier.testTag("card:${collection.name}"))
                .aspectRatio(CardShape.Poster.aspect),
            focus = focus,
        ) {
            if (collection != null) ArtworkImage(collection.images.poster, collection.name, width)
        }
        if (collection != null) {
            val colors = Kivo.colors
            Column(Modifier.cardCaption(focus)) {
                Spacer(Modifier.height(CaptionGap))
                Text(collection.name, style = TvType.smallStrong, color = colors.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(collectionCount(collection.workCount, collection.source), style = TvType.small, color = colors.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

/** How many works a collection has: a movie collection counts its movies; a videos library's folder, what it holds. */
@Composable
fun collectionCount(count: Int, source: CollectionSource?): String =
    pluralStringResource(if (source == CollectionSource.Provider) R.plurals.movies else R.plurals.items, count, count)

/**
 * The card at a row's end that opens the rest: the row's card shape and
 * size, with "See all" and [detail], such as how many there are, on its face.
 */
@Composable
fun SeeAllCard(detail: String?, shape: CardShape, width: Dp, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val colors = Kivo.colors
    CardSurface(onClick = onClick, onLongClick = null, modifier = modifier.raisedOnFocus().width(width).aspectRatio(shape.aspect).testTag("seeAll")) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.padding(Kivo.space(2))) {
            Text(stringResource(R.string.see_all), style = TvType.smallStrong, color = colors.text, textAlign = TextAlign.Center)
            if (detail != null) {
                Text(detail, style = TvType.small, color = colors.textMuted, textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

@Composable
internal fun BoxScope.CardOverlays(work: WorkSummary, shape: CardShape, showCode: Boolean = true) {
    val colors = Kivo.colors
    val landscape = shape == CardShape.Landscape
    PlayedBadge(work)
    val code = work.episode?.takeIf { showCode }?.let(Display::episodeCode)
    if (code != null) {
        // A poster has no dark frame to sit on, so there the code is a badge.
        Text(
            code,
            style = TvType.smallStrong,
            color = colors.onBadge,
            modifier = if (landscape) {
                Modifier.align(Alignment.BottomStart).padding(Kivo.space(3))
            } else {
                Modifier
                    .align(Alignment.BottomStart)
                    .padding(Kivo.space(2))
                    .clip(RoundedCornerShape(KivoTokens.Radius.sm))
                    .background(colors.badge)
                    .padding(horizontal = Kivo.space(1))
            },
        )
    }
    val status = when (work.matchState) {
        MatchState.Identifying -> R.string.badge_identifying
        MatchState.Unmatched -> R.string.badge_unmatched
        else -> null
    }
    if (status != null) {
        Text(
            stringResource(status).uppercase(),
            style = TvType.smallStrong,
            color = colors.onBadge,
            modifier = Modifier
                .align(if (landscape || code != null) Alignment.BottomEnd else Alignment.BottomStart)
                .padding(Kivo.space(2))
                .clip(RoundedCornerShape(KivoTokens.Radius.sm))
                .background(colors.badge)
                .padding(horizontal = Kivo.space(1)),
        )
    }
    progressOf(work)?.let { ProgressBar(it, Modifier.align(Alignment.BottomCenter)) }
}

/**
 * A card's unplayed count or played check, shown with its captions ([LocalCaptionsShown]): a line of shows' counts
 * costs a held key more than the rest of the line. Apart from [CardOverlays], so its arriving recomposes only it.
 */
@Composable
private fun BoxScope.PlayedBadge(work: WorkSummary) {
    if (LocalCaptionsShown.current?.value == false) return
    val colors = Kivo.colors
    val unplayed = work.series?.unplayedCount ?: work.season?.unplayedCount
    if (unplayed != null && unplayed > 0) {
        Text(
            unplayed.toString(),
            style = TvType.smallStrong,
            color = colors.onAccent,
            textAlign = TextAlign.Center,
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(Kivo.space(2))
                .widthIn(min = 24.dp)
                .clip(RoundedCornerShape(KivoTokens.Radius.full))
                .background(colors.accent)
                .padding(horizontal = Kivo.space(1)),
        )
    } else if (work.userState?.played == true) {
        Box(
            Modifier
                .align(Alignment.TopEnd)
                .padding(Kivo.space(2))
                .size(24.dp)
                .clip(RoundedCornerShape(KivoTokens.Radius.full))
                .background(colors.accent),
            contentAlignment = Alignment.Center,
        ) { KivoIconView(KivoIcon.Check, size = 16.dp, tint = colors.onAccent) }
    }
}

/** The share of a work played, for its progress bar; null when it isn't in progress. */
fun progressOf(work: WorkSummary): Float? {
    val position = work.userState?.positionMs ?: return null
    val duration = work.durationMs ?: return null
    if (duration <= 0) return null
    return (position.toFloat() / duration).coerceIn(0f, 1f)
}

/** The line under a card's title (the web's WorkCard), or null for none. */
@Composable
fun cardSubtitle(work: WorkSummary): String? {
    val added = work.series?.recentlyAddedCount
    return when (work.kind) {
        WorkKind.Series -> when {
            added != null -> pluralStringResource(R.plurals.episodes, added, added)
            else -> {
                val last = work.series?.lastAirYear
                if (work.year != null && last != null && last != work.year) "${work.year}–$last" else work.year?.toString()
            }
        }
        WorkKind.Season -> when {
            added != null -> "${work.title} · " + pluralStringResource(R.plurals.episodes, added, added)
            else -> work.season?.episodeCount?.let { pluralStringResource(R.plurals.episodes, it, it) }
        }
        WorkKind.Episode -> {
            val position = work.userState?.positionMs
            val duration = work.durationMs
            if (position != null && duration != null) {
                work.title + " · " + Display.timeLeft((duration - position).toLong())
            } else {
                work.title
            }
        }
        WorkKind.Movie -> {
            val position = work.userState?.positionMs
            val duration = work.durationMs
            // In progress, as in Continue Watching, the time left says where you are.
            if (position != null && duration != null) {
                Display.timeLeft((duration - position).toLong())
            } else {
                work.year?.toString()
            }
        }
        else -> work.year?.toString()
    }
}

/** A titled row of cards, as Home and the detail pages show them. */
@Composable
fun RowTitle(text: String, modifier: Modifier = Modifier) {
    Text(text, style = TvType.large, color = Kivo.colors.text, modifier = modifier.fillMaxWidth())
}

private val PersonCardWidth = 112.dp

/** A person's round photo or initial, name and [detail], such as their character or "Actor · 23 titles"; it opens their page. */
@Composable
fun PersonCard(name: String, image: ImageRef?, detail: String?, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val focus = rememberCardFocus()
    Column(Modifier.width(PersonCardWidth).raisedOnFocus()) {
        CardSurface(
            onClick = onClick,
            onLongClick = null,
            modifier = modifier.aspectRatio(1f),
            shape = RoundedCornerShape(KivoTokens.Radius.full),
            focus = focus,
        ) { Artwork(image, name.take(1), 1f, PersonCardWidth, corners = KivoTokens.Radius.full) }
        Column(Modifier.cardCaption(focus)) {
            Text(name, style = TvType.smallStrong, color = Kivo.colors.text, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = Kivo.space(2)))
            detail?.let { Text(it, style = TvType.small, color = Kivo.colors.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        }
    }
}

/** A credit's role as people read it: Actor, Director, Author. */
@Composable
fun roleLabel(role: String): String = when (CreditRole.of(role)) {
    CreditRole.Actor -> stringResource(R.string.role_actor)
    CreditRole.Director -> stringResource(R.string.role_director)
    CreditRole.Writer -> stringResource(R.string.role_writer)
    CreditRole.Author -> stringResource(R.string.role_author)
    CreditRole.Narrator -> stringResource(R.string.role_narrator)
    else -> role.replaceFirstChar { it.uppercase() }
}

/** A progress bar along a card's bottom edge. */
@Composable
fun ProgressBar(value: Float, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().height(4.dp).background(Kivo.colors.progressTrack)) {
        Box(Modifier.fillMaxWidth(value).fillMaxHeight().background(Kivo.colors.progress))
    }
}
