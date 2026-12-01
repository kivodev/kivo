package com.mmcdole.kivo.core.display

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import com.mmcdole.kivo.api.models.CapabilityMismatch
import com.mmcdole.kivo.api.models.PlayDelivery
import com.mmcdole.kivo.api.models.PlayStarted
import com.mmcdole.kivo.api.models.PlayTrack
import com.mmcdole.kivo.api.models.TrackDelivery
import com.mmcdole.kivo.api.models.TrackReason
import com.mmcdole.kivo.api.models.TrackType
import com.mmcdole.kivo.api.models.Version
import com.mmcdole.kivo.core.settings.Quality

/** Why a track isn't direct: the display reason sentence and any capability limit it failed. */
data class StreamReason(val text: String, val mismatch: CapabilityMismatch?)

/** Container repackaging: the source container name ("MKV") and whether repackaging was caused by container incompatibility. */
data class StreamContainer(val name: String, val unsupported: Boolean)

/** One selected video or audio track as it plays. */
data class StreamTrackFact(
    val type: TrackType,
    /** "Direct Play", "Direct Stream" or "Transcode". */
    val method: String,
    /** Source track's full name ("HEVC Main 10 4K HDR10"), null for a download's converted file track. */
    val source: String?,
    /** Transcoded output description ("AAC 5.1", "H.264 720p · videotoolbox"), null when not transcoded. */
    val output: String?,
    /** Why it isn't direct; null for file delivery or container-only repackaging. */
    val reason: StreamReason?,
) {
    /** Source and/or output description: "source → output", or whichever is present. */
    val detail: String
        get() = listOfNotNull(source, output).joinToString(" → ")

    /** "method · detail", or just "method" when detail is empty. */
    val summary: String
        get() = if (detail.isEmpty()) method else "$method · $detail"
}

/** The subtitle track showing, as delivered. */
data class StreamSubtitleFact(
    /** Pre-composed description: "English · Styled (ASS) · External" (omits codec when a styled track is delivered plain). */
    val summary: String,
    val delivery: TrackDelivery?,
    /** Why it isn't direct; null when offline or container-only repackaging. */
    val reason: StreamReason?,
)

/** A quality limit applied to the play: either the file is already under [capBps], or capped to [capBps]. */
data class StreamQualityFact(
    val capBps: Long,
    /** Non-null when the source file's bitrate is at or under [capBps] and wasn't limited. */
    val originalUnderBps: Long?,
)

/**
 * Structured facts for the Stream info view, shared across Android and Apple:
 * playback method, container repackaging, selected video/audio tracks, subtitle delivery,
 * quality cap comparison, delivery mode, bitrate, offline source and cast client.
 */
data class StreamFacts(
    /** Headline playback method ("Direct Play", "Direct Stream" or "Transcode"). */
    val method: String,
    val offline: Boolean,
    /** What a converted download was converted from ("HEVC 1080p"), when applicable. */
    val convertedFrom: String?,
    val container: StreamContainer?,
    /** Selected video and audio tracks, in play order. */
    val tracks: List<StreamTrackFact>,
    /** Shown subtitle; null when subtitles are off. */
    val subtitle: StreamSubtitleFact?,
    /** Quality limit fact; null when no limit applies or offline. */
    val quality: StreamQualityFact?,
    /** Stream vs File; null on a cast, which only the TV knows. */
    val delivery: PlayDelivery?,
    val local: Boolean,
    val client: String?,
    val bitrateBps: Long?,
) {
    companion object {
        private val STYLED_CODECS = setOf("ass", "ssa")

        /** Derives [StreamFacts] from a [PlayStarted]. */
        @DefaultArgumentInterop.Enabled
        fun of(
            play: PlayStarted,
            version: Version?,
            subtitleTrackId: String,
            quality: Quality? = Quality.of(play.quality),
            offline: Boolean = false,
            convertedFrom: String? = null,
        ): StreamFacts = of(
            tracks = play.tracks,
            delivery = play.delivery,
            local = play.local,
            bitrateBps = play.bitrateBps,
            version = version,
            quality = quality,
            subtitleTrackId = subtitleTrackId,
            offline = offline,
            convertedFrom = convertedFrom,
            client = null,
        )

        /** Derives [StreamFacts] from play or cast track facts. */
        @DefaultArgumentInterop.Enabled
        fun of(
            tracks: List<PlayTrack>,
            delivery: PlayDelivery?,
            local: Boolean,
            bitrateBps: Long?,
            version: Version?,
            quality: Quality?,
            subtitleTrackId: String,
            offline: Boolean = false,
            convertedFrom: String? = null,
            client: String? = null,
        ): StreamFacts {
            val selected = tracks.filter { it.selected == true }
            val main = selected.firstOrNull { it.type == TrackType.Video }
                ?: selected.firstOrNull { it.type == TrackType.Audio }
            val method = main?.let(Display::method)
                ?: Display.method(if (delivery == PlayDelivery.Stream) "directStream" else "directPlay")

            val container = if (delivery == PlayDelivery.Stream) {
                version?.container?.let { raw ->
                    val repackaged = selected.any { it.reason == TrackReason.ContainerUnsupported }
                    StreamContainer(Display.container(raw), repackaged)
                }
            } else {
                null
            }

            val trackFacts = selected.mapNotNull { t ->
                if (t.type == TrackType.Subtitle) return@mapNotNull null
                val from = version?.tracks?.firstOrNull { it.id == t.trackId }?.fullName
                val output = t.transcode?.let { tc ->
                    listOfNotNull(Display.delivered(t), tc.encoder.takeIf { t.type == TrackType.Video }).joinToString(" · ")
                }
                // A file's track with what it became is a download's conversion, which is what the file holds.
                val convertedDownload = t.delivery == TrackDelivery.File && output != null
                StreamTrackFact(
                    type = t.type,
                    method = Display.method(t),
                    source = if (convertedDownload) null else from,
                    output = output,
                    reason = if (t.delivery == TrackDelivery.File) null else reasonOf(t),
                )
            }

            val subtitle = subtitleFact(tracks, version, subtitleTrackId, offline)

            val cap = if (!offline) (quality as? Quality.Limit)?.maxBitrateBps else null
            val qualityFact = cap?.let { limit ->
                val limited = selected.any { it.reason == TrackReason.ClientQualityLimit }
                val source = version?.bitrateBps
                StreamQualityFact(limit, if (!limited && source != null && source <= limit) source else null)
            }

            return StreamFacts(
                method = method,
                offline = offline,
                convertedFrom = convertedFrom,
                container = container,
                tracks = trackFacts,
                subtitle = subtitle,
                quality = qualityFact,
                delivery = delivery,
                local = local,
                client = client,
                bitrateBps = bitrateBps,
            )
        }

        private fun subtitleFact(
            tracks: List<PlayTrack>,
            version: Version?,
            subtitleTrackId: String,
            offline: Boolean,
        ): StreamSubtitleFact? {
            if (subtitleTrackId == "off") return null
            val shown = tracks.firstOrNull { it.type == TrackType.Subtitle && it.trackId == subtitleTrackId } ?: return null
            val track = version?.tracks?.firstOrNull { it.id == subtitleTrackId }
            // A styled track shown plain doesn't name its codec: "Plain (ASS)" would read as styled.
            val plainStyled = track != null && track.codec in STYLED_CODECS && shown.delivery != TrackDelivery.Burn && shown.codec !in STYLED_CODECS
            val kind = Display.subtitleKind(shown) + (if (track != null && !plainStyled) " (${Display.codec(track.codec)})" else "")
            val summary = listOfNotNull(track?.name, kind, track?.subtitle?.source?.let(Display::subtitleSource)).joinToString(" · ")
            return StreamSubtitleFact(summary, shown.delivery, if (offline) null else reasonOf(shown))
        }

        private fun reasonOf(track: PlayTrack): StreamReason? {
            val reason = track.reason?.takeIf { it != TrackReason.ContainerUnsupported } ?: return null
            return StreamReason(Display.reason(reason.value), track.mismatch)
        }
    }
}
