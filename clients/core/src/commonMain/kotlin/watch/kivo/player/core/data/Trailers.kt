package watch.kivo.player.core.data

import watch.kivo.player.api.models.Trailer
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkSummary

private const val TRAILER = "trailer"

/**
 * The trailer files in the work's folder, which play here. A page's
 * Trailers row shows them before the work's trailers on YouTube.
 */
fun WorkDetail.localTrailers(): List<WorkSummary> = extras.filter { it.extra?.type == TRAILER }

/** A movie's or series' trailers on YouTube, best first, which open there. */
fun WorkDetail.youTubeTrailers(): List<Trailer> = movie?.trailers ?: series?.trailers ?: emptyList()

/** The work's extras apart from its trailer files, which its Trailers row shows. */
fun WorkDetail.otherExtras(): List<WorkSummary> = extras.filterNot { it.extra?.type == TRAILER }
