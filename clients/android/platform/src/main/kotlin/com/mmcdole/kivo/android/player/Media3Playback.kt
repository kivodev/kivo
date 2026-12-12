package com.mmcdole.kivo.android.player

import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import watch.kivo.player.core.player.SKIP_BACK_MS
import watch.kivo.player.core.player.SKIP_FORWARD_MS

/** Media keys skip by the same amounts as the screen. Media3 handles focus for movies and speech. */
@OptIn(UnstableApi::class)
internal fun ExoPlayer.Builder.configurePlayback(@C.AudioContentType contentType: Int): ExoPlayer.Builder =
    setSeekBackIncrementMs(SKIP_BACK_MS)
        .setSeekForwardIncrementMs(SKIP_FORWARD_MS)
        .setAudioAttributes(
            AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(contentType).build(),
            /* handleAudioFocus = */ true,
        )

/** Now Playing describes the same work across all its parts. */
internal fun Player.updateMetadata(metadata: MediaMetadata) {
    for (i in 0 until mediaItemCount) {
        replaceMediaItem(i, getMediaItemAt(i).buildUpon().setMediaMetadata(metadata).build())
    }
}
