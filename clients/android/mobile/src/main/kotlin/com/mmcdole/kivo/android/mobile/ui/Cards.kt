package com.mmcdole.kivo.android.mobile.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentSize
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.theme.KivoTokens
import com.mmcdole.kivo.android.mobile.theme.LocalKivo
import com.mmcdole.kivo.android.mobile.theme.space
import watch.kivo.player.api.models.CollectionSummary
import watch.kivo.player.api.models.ImageRef
import watch.kivo.player.api.models.WorkSummary

/** A poster's corners, as the design has them. */
val CardCorners = RoundedCornerShape(10.dp)

/** A card's width in a row: landscape and the rest, a wide window's the shared tokens' grid widths. */
@Composable
fun rowCardWidth(shape: CardShape): Dp = when {
    !LocalWide.current -> if (shape == CardShape.Landscape) 260.dp else 116.dp
    shape == CardShape.Landscape -> KivoTokens.Layout.landscapeMinWidth * 1.25f
    else -> KivoTokens.Layout.posterMinWidth
}

/** The artwork a card of [shape] shows of [work]: a frame for landscape, else the poster. */
fun cardImage(work: WorkSummary, shape: CardShape): ImageRef? = with(work.images) {
    if (shape == CardShape.Landscape) still ?: backdrop ?: poster else poster ?: still
}

/** A tap and a long press, the long press with a haptic tick. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Modifier.tapAndHold(onClick: () -> Unit, onLongClick: (() -> Unit)?): Modifier {
    val haptics = LocalHapticFeedback.current
    return combinedClickable(
        onClick = onClick,
        onLongClick = onLongClick?.let { hold ->
            {
                haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                hold()
            }
        },
    )
}

/**
 * A work's card: artwork in [shape], [width] wide, with a played check or
 * unplayed count and a progress bar, then its title and, in [captionLines]
 * of two, the line under it: [detail] when given ("" keeps it blank), else
 * the work's own. [overline] is a small line over the title. Null [work]
 * is a placeholder while its page is read.
 */
@Composable
fun WorkCard(
    work: WorkSummary?,
    shape: CardShape,
    width: Dp,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    captionLines: Int = 2,
    overline: String? = null,
    detail: String? = null,
) {
    Column(modifier.width(width)) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(shape.aspect)
                .clip(CardCorners)
                .then(
                    if (work != null) {
                        val label = cardLabel(work, overline, detail.takeIf { captionLines > 1 })
                        Modifier.tapAndHold(onClick, onLongClick).semantics { contentDescription = label }.testTag("card:${work.title}")
                    } else {
                        Modifier
                    },
                ),
        ) {
            if (work == null) {
                Box(Modifier.matchParentSize().background(LocalKivo.current.placeholder))
            } else {
                Artwork(cardImage(work, shape), width, Modifier.matchParentSize())
                Mark(work, Modifier.align(Alignment.TopEnd).padding(6.dp))
                progressOf(work)?.let { ProgressBar(it, Modifier.align(Alignment.BottomCenter)) }
            }
        }
        Caption(work?.let(::cardTitle), detail ?: work?.let(::cardCaption), captionLines, overline)
    }
}

/**
 * What TalkBack reads for a work's card, whose artwork is the one element
 * the card is to it: the title and the line under it, then whether it's
 * watched or a series' unwatched count, and how far in it is.
 */
@Composable
private fun cardLabel(work: WorkSummary, overline: String?, detail: String?): String {
    val unplayed = work.series?.unplayedCount ?: work.season?.unplayedCount
    return listOfNotNull(
        overline?.takeIf { it.isNotEmpty() },
        cardTitle(work),
        (detail ?: cardCaption(work))?.takeIf { it.isNotEmpty() },
        when {
            unplayed != null && unplayed > 0 -> pluralStringResource(R.plurals.mobile_n_unwatched, unplayed, unplayed)
            work.userState?.played == true || unplayed == 0 -> stringResource(R.string.mobile_watched)
            else -> null
        },
        progressOf(work)?.let { stringResource(R.string.mobile_percent_watched, (it * 100).toInt()) },
    ).joinToString(", ")
}

/**
 * A card's caption under its artwork: the title, and the line under it,
 * which keeps its room. [overline] is a small muted line over the title,
 * such as a book's "Book 2" in its series ("" keeps its room). TalkBack
 * reads them with the artwork.
 */
@Composable
fun Caption(title: String?, detail: String?, lines: Int, overline: String? = null) {
    if (overline != null) {
        Text(
            overline,
            Modifier.padding(top = space(2)).clearAndSetSemantics {},
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
    Text(
        title.orEmpty(),
        Modifier.padding(top = if (overline != null) 0.dp else space(2)).clearAndSetSemantics {},
        style = MaterialTheme.typography.bodyMedium,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
    )
    if (lines > 1) {
        Text(
            detail.orEmpty(),
            Modifier.clearAndSetSemantics {},
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** A played check, or a series' or season's unplayed count. */
@Composable
private fun Mark(work: WorkSummary, modifier: Modifier) {
    val unplayed = work.series?.unplayedCount ?: work.season?.unplayedCount
    val played = work.userState?.played == true
    val badge = LocalKivo.current.badge
    when {
        unplayed != null && unplayed > 0 -> Text(
            unplayed.toString(),
            modifier.background(MaterialTheme.colorScheme.primary, CircleShape).padding(horizontal = 7.dp, vertical = 1.dp),
            color = MaterialTheme.colorScheme.onPrimary,
            style = MaterialTheme.typography.labelSmall,
        )
        played || unplayed == 0 -> Icon(
            Icons.Default.Check,
            null,
            modifier.background(badge, CircleShape).padding(3.dp).size(14.dp),
            tint = Color.White,
        )
    }
}

/** A 4 dp bar of how far in a work is, along a card's bottom edge. */
@Composable
fun ProgressBar(progress: Float, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().height(4.dp).background(LocalKivo.current.progressTrack)) {
        Box(Modifier.fillMaxHeight().fillMaxWidth(progress).background(MaterialTheme.colorScheme.primary))
    }
}

/** A collection's card: its poster, name and count. */
@Composable
fun CollectionCard(collection: CollectionSummary?, width: Dp, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.width(width)) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(CardShape.Poster.aspect)
                .clip(CardCorners)
                .then(
                    if (collection != null) {
                        Modifier.tapAndHold(onClick, null).semantics { contentDescription = "${collection.name}, ${collection.workCount}" }
                    } else {
                        Modifier
                    },
                ),
        ) {
            Artwork(collection?.images?.poster, width, Modifier.matchParentSize())
        }
        Caption(collection?.name, collection?.workCount?.toString(), 1)
    }
}

/** A person's round photo, or their initial without one. */
@Composable
fun PersonPhoto(name: String, image: ImageRef?, size: Dp) {
    Box(Modifier.size(size).clip(CircleShape)) { NamedArtwork(name, image, size) }
}

/** [image] filling this box, or the initial of [name] without one. */
@Composable
private fun BoxScope.NamedArtwork(name: String?, image: ImageRef?, width: Dp) {
    Artwork(image, width, Modifier.matchParentSize())
    if (image == null && name != null) {
        Text(
            name.take(1).uppercase(),
            Modifier.align(Alignment.Center).wrapContentSize(),
            style = MaterialTheme.typography.headlineSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** A square or round picture with a name and line under it: an author, a book series or a credit. */
@Composable
fun NamedCard(
    name: String?,
    detail: String?,
    image: ImageRef?,
    width: Dp,
    round: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier.width(width), horizontalAlignment = if (round) Alignment.CenterHorizontally else Alignment.Start) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(1f)
                .clip(if (round) CircleShape else CardCorners)
                .then(
                    if (name != null) {
                        Modifier.tapAndHold(onClick, null).semantics { contentDescription = listOfNotNull(name, detail).joinToString(", ") }
                    } else {
                        Modifier
                    },
                ),
        ) {
            NamedArtwork(name, image, width)
        }
        Text(name.orEmpty(), Modifier.padding(top = space(2)).clearAndSetSemantics {}, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(
            detail.orEmpty(),
            Modifier.clearAndSetSemantics {},
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
