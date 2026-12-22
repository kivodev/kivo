package watch.kivo.player.core.display

import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.api.models.Version
import watch.kivo.player.core.kivoJson
import kotlinx.serialization.Serializable

/**
 * How playback is put in words, from the display tables the server and the
 * web client share (`shared/display`), generated into the core: methods,
 * subtitle kinds, reason texts, track words, language names, and codec,
 * container, channel and resolution names. The server names tracks and
 * versions; bitrates, sizes, runtimes, episode codes, quality choices and
 * problems are put in words here ([bitrate], [problem]), so every app says
 * them alike. Each screen's own words stay in its platform's resources.
 */
object Display {
    internal val table: WordsTable get() = words

    internal val tracks: TrackWords get() = table.tracks

    /** "Direct Play", "Direct Stream" or "Transcode"; an unknown method as sent. */
    internal fun method(method: String): String = table.methods[method] ?: method

    /** How [track] of a play is delivered: Direct Play from the file, Transcode when it's encoded, else Direct Stream. */
    internal fun method(track: PlayTrack): String = method(
        when {
            track.delivery == TrackDelivery.File -> "directPlay"
            track.transcode != null -> "transcode"
            else -> "directStream"
        },
    )

    /** A sentence for a playback reason code; one this version doesn't know says so. */
    fun reason(code: String): String = table.reasons[code] ?: table.unknownReason

    /**
     * "Burned in", "Styled", "Image" or "Plain", for a subtitle track of a
     * play as it's delivered: burned in, ASS, a picture format, or any other
     * text.
     */
    internal fun subtitleKind(track: PlayTrack): String {
        val kinds = table.subtitleKinds
        val kind = when {
            track.delivery == TrackDelivery.Burn -> "burn"
            track.codec in STYLED_CODECS -> "ass"
            track.codec in IMAGE_CODECS -> "pgs"
            else -> "vtt"
        }
        return kinds.getValue(kind)
    }

    /** Where a subtitle track lives: "Embedded", "External" or "Downloaded". */
    internal fun subtitleSource(source: String): String? = table.tracks.sources[source]

    /** A codec as people know it: "TrueHD", "SRT". */
    fun codec(codec: String): String = media.codecs[codec] ?: codec.uppercase()

    /** A container as people know it: "matroska,webm" is MKV. */
    internal fun container(container: String): String {
        val first = container.substringBefore(',')
        return media.containers[first] ?: first.uppercase()
    }

    /** "Stereo", "5.1", "7.1", or the count in words, for a track that names no layout. */
    internal fun channels(channels: Int): String =
        media.channels[channels.toString()] ?: table.tracks.channels.replace("{channels}", channels.toString())

    /** A resolution class in words: "4K", "1080p", "SD". */
    fun resolution(resolution: Resolution): String = media.resolutions[resolution.value] ?: resolution.value

    /**
     * A version's quality badges, its resolution then its HDR: "4K", "Dolby
     * Vision"; no resolution badge for audio, and no HDR badge for SDR or an
     * HDR this version doesn't know.
     */
    fun qualityBadges(version: Version?): List<String> = listOfNotNull(
        version?.resolution?.takeIf { it != Resolution.Unknown }?.let(::resolution),
        version?.hdr?.let { media.versionHdr[it] },
    )

    /** A language tag in words, "English", "Chinese (Traditional)"; "Unknown language" for none. */
    fun language(tag: String?): String = LanguageNames.table.name(tag, table.tracks.unknownLanguage)
}

internal val media: MediaTable by lazy { kivoJson.decodeFromString(MediaTable.serializer(), DisplayJson.MEDIA) }

private val words: WordsTable by lazy { kivoJson.decodeFromString(WordsTable.serializer(), DisplayJson.WORDS) }

internal val STYLED_CODECS = setOf("ass", "ssa")
private val IMAGE_CODECS = setOf("hdmv_pgs_subtitle", "pgs", "dvd_subtitle")

/** The words for tracks, from the display table. */
@Serializable
internal data class TrackWords(
    val unknownLanguage: String,
    /** The short words a track's name adds: "Forced", "SDH". */
    val flags: TrackFlags,
    /** With `{channels}` for the count, for layouts without a name. */
    val channels: String,
    /** Where a subtitle lives: `embedded`, `external`, `downloaded`. */
    val sources: Map<String, String>,
)

/** The words for a track's flags, as its short name says them. */
@Serializable
internal data class TrackFlags(val forced: String, val hearingImpaired: String)

@Serializable
internal data class WordsTable(
    val methods: Map<String, String>,
    val subtitleKinds: Map<String, String>,
    val reasons: Map<String, String>,
    val unknownReason: String,
    val tracks: TrackWords,
    val numbers: NumberWords,
    /** With `{n}` for the megabits per second. */
    val bitrate: String,
    val sizes: SizeWords,
    val durations: DurationWords,
    val episodeCode: EpisodeCodeWords,
    val compactEpisodeCode: EpisodeCodeWords,
    val quality: QualityWords,
    /** A sentence per problem code. */
    val problems: Map<String, String>,
    val unknownProblem: String,
    /** A play stopped elsewhere. */
    val playStopped: String,
    /** A play an admin stopped with a message, with `{message}` for it. */
    val adminStopped: String,
    val subtitleSearch: SubtitleSearchWords,
    val downloads: DownloadWords,
)

/** The decimal and grouping separators. */
@Serializable
internal data class NumberWords(val decimal: String, val group: String)

/** Sizes, each with `{n}`. */
@Serializable
internal data class SizeWords(
    val gigabytes: String,
    val megabytes: String,
    val kilobytes: String,
)

/** Runtimes and time left, with `{hours}` and `{minutes}`. */
@Serializable
internal data class DurationWords(
    val hours: String,
    val minutes: String,
    val hoursMinutes: String,
    val minutesLeft: String,
    val hoursLeft: String,
    val hoursMinutesLeft: String,
)

/** An episode's place, with `{season}`, `{episode}` and, for a file of several, `{end}`. */
@Serializable
internal data class EpisodeCodeWords(val one: String, val range: String)

/** The quality menu's choices: Original with `{bitrate}`, a rung with `{height}` and `{bitrate}`. */
@Serializable
internal data class QualityWords(val auto: String, val original: String, val originalAt: String, val rung: String)

/** A failed subtitle search or download; `quotaUsedUntil` with `{time}`. */
@Serializable
internal data class SubtitleSearchWords(
    val notConfigured: String,
    val quotaUsed: String,
    val quotaUsedUntil: String,
    val notFound: String,
    val providerUnavailable: String,
)

/** A download's quality and size, the device's own failures, and why one couldn't start. */
@Serializable
internal data class DownloadWords(
    /** The qualities' names, by the server's name for each. */
    val qualities: Map<String, String>,
    /** The device's own reasons a download failed, by code. */
    val failures: Map<String, String>,
    /** With `{size}` for what to free. */
    val notEnoughSpace: String,
    val refused: String,
)

@Serializable
internal data class MediaTable(
    val codecs: Map<String, String>,
    val containers: Map<String, String>,
    val channels: Map<String, String>,
    val resolutions: Map<String, String>,
    /** A version's HDR as its badge says it: "HDR", "Dolby Vision". */
    val versionHdr: Map<String, String>,
)
