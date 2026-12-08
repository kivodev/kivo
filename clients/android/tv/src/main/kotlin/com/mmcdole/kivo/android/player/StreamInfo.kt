package com.mmcdole.kivo.android.player

import watch.kivo.player.api.models.CapabilityMismatch
import watch.kivo.player.api.models.PlayDelivery
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.QualityRequest
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.StreamFacts
import watch.kivo.player.core.display.StreamReason
import watch.kivo.player.core.display.bitrate
import watch.kivo.player.core.settings.Quality

/** One line of the stream info overlay, with why it isn't direct. */
data class InfoRow(val label: String, val value: String, val why: String? = null)

/** The overlay's own words, from the app's strings; the rest come from the display tables. */
data class StreamInfoWords(
    val playback: String,
    val container: String,
    val video: String,
    val audio: String,
    val subtitles: String,
    val quality: String,
    val delivery: String,
    val bitrate: String,
    val off: String,
    val hls: String,
    val file: String,
    val local: String,
    val remote: String,
    /** "MKV → HLS stream". */
    val toHls: (container: String) -> String,
    /** "This device can't play MKV files." */
    val cantPlayContainer: (container: String) -> String,
    /** "Original: the file (1.9 Mb/s) is under your 8 Mb/s limit". */
    val originalUnder: (file: String, cap: String) -> String,
    /** "Limited to 8 Mb/s". */
    val limitedTo: (cap: String) -> String,
    /** The capability a track failed: "maxLevel 5.1; this device: 4.1". */
    val limit: (CapabilityMismatch) -> String,
)

/**
 * The stream info overlay's lines, from the core's [StreamFacts] of the
 * play: the headline is how its video is delivered; each selected track
 * says its own way, and why when it isn't from the file, with the
 * capability it failed; the subtitle line follows [subtitleTrackId], the
 * subtitle showing, chosen during playback or not; the quality line says
 * when a limit the file is already under plays the original.
 */
fun streamInfo(
    play: PlayStarted,
    version: Version?,
    quality: QualityRequest?,
    subtitleTrackId: String,
    words: StreamInfoWords,
): List<InfoRow> {
    val facts = StreamFacts.of(play, version, subtitleTrackId, Quality.of(quality))
    fun why(reason: StreamReason?): String? = reason?.let { it.text + (it.mismatch?.let { m -> " (${words.limit(m)})" } ?: "") }
    val names = mapOf(TrackType.Video to words.video, TrackType.Audio to words.audio)
    return buildList {
        add(InfoRow(words.playback, facts.method))
        facts.container?.let { add(InfoRow(words.container, words.toHls(it.name), if (it.unsupported) words.cantPlayContainer(it.name) else null)) }
        for (t in facts.tracks) add(InfoRow(names[t.type] ?: t.type.value, t.summary, why(t.reason)))
        val subtitle = facts.subtitle
        add(if (subtitle == null) InfoRow(words.subtitles, words.off) else InfoRow(words.subtitles, subtitle.summary, why(subtitle.reason)))
        facts.quality?.let { q ->
            val cap = Display.bitrate(q.capBps)
            add(InfoRow(words.quality, q.originalUnderBps?.let { words.originalUnder(Display.bitrate(it), cap) } ?: words.limitedTo(cap)))
        }
        add(InfoRow(words.delivery, listOf(if (facts.delivery == PlayDelivery.Stream) words.hls else words.file, if (facts.local) words.local else words.remote).joinToString(" · ")))
        facts.bitrateBps?.let { add(InfoRow(words.bitrate, Display.bitrate(it))) }
    }
}
