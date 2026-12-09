package com.mmcdole.kivo.android

import android.content.Context
import coil3.request.ImageRequest

/**
 * Builds a Coil [ImageRequest] for server image [imageId] at [pixels] width,
 * keyed by image ID and width so switching between LAN and remote server URLs
 * keeps the memory and disk caches warm.
 */
fun artworkRequest(
    context: Context,
    session: ServerSession,
    imageId: String,
    pixels: Int,
    configure: ImageRequest.Builder.() -> Unit = {},
): ImageRequest = ImageRequest.Builder(context)
    .data(session.session.imageUrl(imageId, pixels))
    .memoryCacheKey("$imageId/$pixels")
    .diskCacheKey("$imageId/$pixels")
    .apply(configure)
    .build()
