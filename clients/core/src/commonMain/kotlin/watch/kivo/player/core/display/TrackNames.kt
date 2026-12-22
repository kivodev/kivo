package watch.kivo.player.core.display

import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail

/** A track's name in a picker: [name] on one line, and [note], the file's own title, dim under it. */
data class TrackName(val name: String, val note: String? = null)

/** How a picker lists the track: the server's [Track.name], with the file's own title under it. */
val Track.pickerName: TrackName get() = TrackName(name, title?.trim()?.takeIf { it.isNotEmpty() })

/**
 * The track's language alone, where a page says what plays rather than
 * lists what could: the server's [Track.name] without its mark of an
 * original, flags and format, "Japanese" of "Japanese [Original] · 5.1".
 */
val Track.languageName: String get() = name.substringBefore(" · ").substringBefore(" [")

/**
 * What tells [version] from the work's others in as few words as do: its
 * edition and resolution, "4K" or "Final Cut · 4K", else its whole name.
 * Null for a work's only version.
 */
fun WorkDetail.versionWords(version: Version): String? {
    if (versions.size < 2) return null
    val words = version.words()
    return if (words.isEmpty() || versions.any { it.id != version.id && it.words() == words }) version.name else words
}

private fun Version.words(): String = listOfNotNull(edition, resolution?.let(Display::resolution)).joinToString(" · ")

/**
 * A track of a play as it's delivered, for stream info: its codec and,
 * transcoded, a video's resolution, classed by its width as the server
 * classes versions ("H.264 1080p"), or audio's channels ("AAC 5.1").
 */
internal fun Display.delivered(track: PlayTrack): String {
    val to = track.transcode
    val size = to?.width?.let { width ->
        resolution(
            when {
                width >= 3200 -> Resolution.FourK
                width >= 1700 -> Resolution.P1080
                width >= 1200 -> Resolution.P720
                else -> Resolution.Sd
            },
        )
    }
    return listOfNotNull(track.codec?.let(::codec), size ?: to?.channels?.let(::channels)).joinToString(" ")
}
