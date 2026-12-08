package com.mmcdole.kivo.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.painter.ColorPainter
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.tv.material3.Text
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import coil3.request.allowHardware
import coil3.request.crossfade
import com.mmcdole.kivo.android.Blurhash
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.KivoTokens
import com.mmcdole.kivo.android.theme.TvType
import watch.kivo.player.api.models.ImageRef

/** The signed-in server, for artwork and media URLs. */
val LocalSession = staticCompositionLocalOf<ServerSession> { error("no server session") }

/** Whether artwork may load: until it may, it shows its average colour, as for cards a list is scrolling past. */
val LocalArtworkShown = staticCompositionLocalOf<State<Boolean>> { mutableStateOf(true) }

/**
 * Artwork at the size it's shown, its average colour first; without artwork, a
 * titled tile in the placeholder colour, never a broken image.
 */
@Composable
fun Artwork(
    image: ImageRef?,
    title: String,
    aspect: Float,
    width: Dp,
    modifier: Modifier = Modifier,
    corners: Dp = KivoTokens.Radius.md,
) {
    Box(
        modifier
            .aspectRatio(aspect)
            .clip(RoundedCornerShape(corners))
            .background(Kivo.colors.placeholder),
        contentAlignment = Alignment.Center,
    ) {
        ArtworkImage(image, title, width)
    }
}

/** The widest artwork decoded to an ordinary bitmap: cards and stills, not backdrops. */
private val CardArtworkMaxWidth = 400.dp

/** What [Artwork] shows in its frame: the image over its average colour, or without one the title. */
@Composable
internal fun ArtworkImage(image: ImageRef?, title: String, width: Dp) {
    if (image == null) {
        Text(
            title,
            style = TvType.smallStrong,
            color = Kivo.colors.onPlaceholder,
            textAlign = TextAlign.Center,
            maxLines = 3,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(Kivo.space(3)),
        )
        return
    }
    val session = LocalSession.current
    val pixels = with(LocalDensity.current) { width.roundToPx() }
    val placeholder = remember(image.blurhash) { image.blurhash?.let(Blurhash::averageColor)?.let { ColorPainter(Color(it)) } }
    val context = LocalContext.current
    // Over its average colour as it arrives; at once when it's already in memory.
    val request = remember(image.id, pixels) {
        ImageRequest.Builder(context)
            .data(session.session.imageUrl(image.id, pixels))
            // Cached by the image, not its URL, which moves with the server's address.
            .memoryCacheKey("${image.id}/$pixels")
            .diskCacheKey("${image.id}/$pixels")
            .crossfade(KivoTokens.Duration.fadeMs)
            // A screenful of cards draws faster from ordinary bitmaps; a backdrop
            // is one large image, kept in GPU memory rather than the app's heap.
            .allowHardware(width > CardArtworkMaxWidth)
            .build()
    }
    // Once it may load it keeps loading, whatever the list does next.
    val load = remember(request) { mutableStateOf(false) }
    if (LocalArtworkShown.current.value) load.value = true
    AsyncImage(
        model = if (load.value) request else null,
        contentDescription = null,
        imageLoader = session.images,
        placeholder = placeholder,
        error = placeholder,
        contentScale = ContentScale.Crop,
        modifier = Modifier.fillMaxSize(),
    )
}
