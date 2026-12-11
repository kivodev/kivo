package watch.kivo.player.core.display

import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version

/**
 * What File info says of a version, for every app to label in its own
 * words: its files, its container, size, length and bitrate, its video's
 * resolution and each of its tracks in full. A fact the probe didn't give
 * is null, so the app leaves its line out.
 */
data class FileFacts(
    /** The version's files, in part order; one for most versions. */
    val files: List<FileFact>,
    /** "MKV". */
    val container: String?,
    /** The whole version's: "5.1 GB". */
    val size: String,
    /** The whole version's: "2h 46m"; null for a file not yet probed. */
    val duration: String?,
    /** "30 Mb/s". */
    val bitrate: String?,
    /** The resolution class and the video's own size: "4K · 3840×2160"; null without video. */
    val resolution: String?,
    /** Each video track in full: "HEVC Main 10 4K Dolby Vision". */
    val video: List<String>,
    /** Each audio track in full: "English · E-AC-3 5.1 · Default". */
    val audio: List<String>,
    /** Each subtitle track in full: "English · SDH · SRT · External". */
    val subtitles: List<String>,
) {
    companion object {
        /** The facts of [version], as its detail page has it. */
        fun of(version: Version): FileFacts {
            val tracks = version.tracks.groupBy({ it.type }, { it.fullName })
            val picture = version.tracks.firstOrNull { it.type == TrackType.Video }?.video
            // A resolution this version doesn't know is said as nothing rather than as an empty class.
            val resolution = version.resolution?.takeIf { it != Resolution.Unknown }
            return FileFacts(
                files = version.parts.map {
                    FileFact(it.name, Display.size(it.sizeBytes), runtime(it.durationMs.toLong()))
                },
                container = version.container?.takeIf { it.isNotEmpty() }?.let(Display::container),
                size = Display.size(version.sizeBytes),
                duration = runtime(version.durationMs.toLong()),
                bitrate = version.bitrateBps?.takeIf { it > 0 }?.let(Display::bitrate),
                resolution = picture?.let { v ->
                    listOfNotNull(resolution?.let(Display::resolution), "${v.width}×${v.height}").joinToString(" · ")
                },
                video = tracks[TrackType.Video].orEmpty(),
                audio = tracks[TrackType.Audio].orEmpty(),
                subtitles = tracks[TrackType.Subtitle].orEmpty(),
            )
        }

        /** A length, or null for none: a runtime is at least a minute, which a file not yet probed hasn't. */
        private fun runtime(ms: Long): String? = ms.takeIf { it > 0 }?.let(Display::runtime)
    }
}

/** One file of a version: its name, size and length ("CD1.avi", "700 MB", "52m"). */
data class FileFact(val name: String, val size: String, val duration: String?)
