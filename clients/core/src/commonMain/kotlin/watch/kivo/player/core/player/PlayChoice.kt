package watch.kivo.player.core.player

import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop

/**
 * What to play, cast or download: a work, with the version and tracks
 * chosen for it, each null for the server's choice. Where it starts isn't
 * part of it: the same choice plays on at another position on a TV, and
 * a download has none.
 */
data class PlayChoice
@DefaultArgumentInterop.Enabled
constructor(
    val workId: String,
    val versionId: String? = null,
    val audioTrackId: String? = null,
    /** A subtitle track's ID, or `off`. */
    val subtitleTrackId: String? = null,
    /** #374 only. A diagnostic run pins quality to Original and requests file or stream. */
    val testDirectPlay: Boolean? = null,
)
