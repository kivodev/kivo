package watch.kivo.player.core.display

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import watch.kivo.player.api.models.CapabilityMismatch
import watch.kivo.player.api.models.PlayDelivery
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.api.models.TrackReason
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.core.settings.Quality

/**
 * What Stream info says of a play, for every app to lay out in its own
 * words: the headline method, the container's repackaging, each selected
 * video and audio track and why it isn't direct, the subtitle showing, any
 * quality limit, the delivery and where it plays.
 */
data class StreamFacts(
    /** How the play is delivered, by its selected video, or without video its audio. */
    val method: String,
    /** Playing a download from its files. */
    val offline: Boolean,
    /** What a converted download was converted from ("HEVC 1080p"). */
    val convertedFrom: String?,
    /** Set when the play streams. */
    val container: StreamContainer?,
    /** The selected video and audio tracks, in the play's order. */
    val tracks: List<StreamTrackFact>,
    /** Null when subtitles are off. */
    val subtitle: StreamSubtitleFact?,
    /** Null without a limit, or for a download. */
    val quality: StreamQualityFact?,
    /** Stream or file; null on a cast, which only the TV knows. */
    val delivery: PlayDelivery?,
    val local: Boolean,
    /** The Cast device playing it. */
    val client: String?,
    val bitrateBps: Long?,
) {
    companion object {
        /** The facts of [play], with the subtitle [subtitleTrackId] showing, chosen during playback or not. */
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
        )

        /** The facts of a play's or a cast's [tracks]. */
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
            val main = selected.firstOrNull { it.type == TrackType.Video } ?: selected.firstOrNull { it.type == TrackType.Audio }
            val method = main?.let(Display::method)
                ?: Display.method(if (delivery == PlayDelivery.Stream) "directStream" else "directPlay")

            // Repackaging is the container's doing, said once on its own line.
            val container = version?.container?.takeIf { delivery == PlayDelivery.Stream }?.let {
                StreamContainer(Display.container(it), selected.any { t -> t.reason == TrackReason.ContainerUnsupported })
            }

            val trackFacts = selected.filter { it.type != TrackType.Subtitle }.map { t ->
                val output = t.transcode?.let { transcode ->
                    listOfNotNull(Display.delivered(t), transcode.encoder.takeIf { t.type == TrackType.Video }).joinToString(" · ")
                }
                // A file's track with what it became is a download's conversion, which is what the file holds.
                val converted = t.delivery == TrackDelivery.File && output != null
                StreamTrackFact(
                    type = t.type,
                    method = Display.method(t),
                    source = if (converted) null else version?.tracks?.firstOrNull { it.id == t.trackId }?.fullName,
                    output = output,
                    reason = if (t.delivery == TrackDelivery.File) null else reasonOf(t),
                )
            }

            val cap = (quality as? Quality.Limit)?.maxBitrateBps?.takeIf { !offline }
            val qualityFact = cap?.let {
                val limited = selected.any { t -> t.reason == TrackReason.ClientQualityLimit }
                val source = version?.bitrateBps
                StreamQualityFact(it, source?.takeIf { s -> !limited && s <= it })
            }

            return StreamFacts(
                method = method,
                offline = offline,
                convertedFrom = convertedFrom,
                container = container,
                tracks = trackFacts,
                subtitle = subtitleFact(tracks, version, subtitleTrackId, offline),
                quality = qualityFact,
                delivery = delivery,
                local = local,
                client = client,
                bitrateBps = bitrateBps,
            )
        }

        private fun subtitleFact(tracks: List<PlayTrack>, version: Version?, subtitleTrackId: String, offline: Boolean): StreamSubtitleFact? {
            // A play lists subtitles off as a track of its own, "off" (the player's SUBTITLES_OFF).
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

/** Why a track isn't as the file has it: the reason in a sentence, and the capability it failed. */
data class StreamReason(val text: String, val mismatch: CapabilityMismatch?)

/** A stream's container, repackaged as HLS: its name ("MKV"), and whether this device can't play it. */
data class StreamContainer(val name: String, val unsupported: Boolean)

/** A selected video or audio track as it plays. */
data class StreamTrackFact(
    val type: TrackType,
    /** "Direct Play", "Direct Stream" or "Transcode". */
    val method: String,
    /** What the file has ("HEVC Main 10 4K HDR10"); null for a download's converted track. */
    val source: String?,
    /** What it became ("AAC 5.1", "H.264 720p · videotoolbox"); null when it isn't encoded. */
    val output: String?,
    /** Why it isn't from the file; null from the file, or when only the container is repackaged. */
    val reason: StreamReason?,
) {
    /** "method · source → output", leaving out what's missing: "Transcode · English · TrueHD 7.1 → AAC 5.1". */
    val summary: String
        get() {
            val what = listOfNotNull(source, output).joinToString(" → ")
            return if (what.isEmpty()) method else "$method · $what"
        }
}

/** The subtitle showing, as it's delivered. */
data class StreamSubtitleFact(
    /** "English · Styled (ASS) · External". */
    val summary: String,
    val delivery: TrackDelivery?,
    /** Why it isn't from the file; null for a download, whose subtitle is as the server prepared it. */
    val reason: StreamReason?,
)

/** A quality limit on the play: [capBps], and the file's bitrate when the file is already under it and plays as it is. */
data class StreamQualityFact(val capBps: Long, val originalUnderBps: Long?)
