package watch.kivo.player.core.catalog

import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.api.models.LinkedTrailer
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkSummary

/** The work's summary: its page's fields that every list shows too. */
fun WorkDetail.summary(): WorkSummary = WorkSummary(
    id = id, kind = kind, title = title, matchState = matchState, available = available, images = images,
    year = year, durationMs = durationMs, communityRating = communityRating, communityVotes = communityVotes,
    contentRating = contentRating, addedAt = addedAt, userState = userState, movie = movie, series = series,
    season = season, episode = episode, extra = extra, book = book, libraryId = libraryId,
)

/**
 * The version the work's page selects before any choice: the one the user
 * last played while the work still has it, else the first. The server
 * lists versions in order and plays this same version when a play names
 * none.
 */
internal fun WorkDetail.defaultVersion(): Version? = versions.firstOrNull { it.id == userState?.versionId } ?: versions.firstOrNull()

/** The version [versionId] names, else the [defaultVersion]. */
fun WorkDetail.selectedVersion(versionId: String?): Version? = versions.firstOrNull { it.id == versionId } ?: defaultVersion()

/**
 * Where the work resumes when the version [versionId] selects plays (see
 * [selectedVersion]), or null to start from the beginning. A position
 * belongs to the edition of the version it was saved on, so a version of
 * another edition starts from the beginning.
 */
fun WorkDetail.resumeAt(versionId: String?): Int? {
    val position = userState?.positionMs
    val saved = versions.firstOrNull { it.id == userState?.versionId }
    val selected = selectedVersion(versionId)
    return if (saved != null && selected != null && saved.edition != selected.edition) null else position
}

private const val TRAILER = "trailer"

/**
 * The trailer files in the work's folder, which play here. A page's
 * Trailers row shows them before the work's trailers on YouTube.
 */
fun WorkDetail.localTrailers(): List<WorkSummary> = extras.filter { it.extra?.type == TRAILER }

/** A movie's or series' trailers on YouTube, best first, which open there. */
fun WorkDetail.youTubeTrailers(): List<LinkedTrailer> = movie?.trailers ?: series?.trailers ?: emptyList()

/** The work's extras apart from its trailer files, which its Trailers row shows. */
fun WorkDetail.otherExtras(): List<WorkSummary> = extras.filterNot { it.extra?.type == TRAILER }

/** An episode's air date as `YYYY-MM-DD`, for the platform to format. */
fun EpisodeInfo.isoAirDate(): String? = airDate?.toString()

/** The season a series' page opens on, as Go to series asks: the season [id], else the one numbered [number]. */
data class SeasonRef(val id: String?, val number: Int)

internal object Seasons {
    /**
     * The season a series' page opens on, of its [seasons] as the server lists
     * them. A season [asked] for, by Go to series or by opening a season,
     * opens at once, found by its ID, else by its number; when it isn't among
     * them, the first season that isn't Specials does. With none asked, the
     * season holding [nextUp] does once the series is read or has failed to be
     * ([seriesRead]), else the first season that isn't Specials. Null while
     * there are no seasons, or while none was asked and the series isn't read.
     */
    fun openSeason(seasons: List<WorkSummary>, asked: SeasonRef?, nextUp: EpisodeInfo?, seriesRead: Boolean): WorkSummary? {
        if (seasons.isEmpty()) return null
        if (asked != null) {
            return asked.id?.let { id -> seasons.firstOrNull { it.id == id } }
                ?: seasons.firstOrNull { it.season?.number == asked.number }
                ?: seasons.firstRegular()
        }
        if (!seriesRead) return null
        return seasons.holding(nextUp) ?: seasons.firstRegular()
    }
}

private fun List<WorkSummary>.firstRegular(): WorkSummary = firstOrNull { it.season?.number != 0 } ?: first()

/** The season holding [episode]: by its season's ID, else by its season's number. */
private fun List<WorkSummary>.holding(episode: EpisodeInfo?): WorkSummary? {
    if (episode == null) return null
    return episode.seasonId?.let { id -> firstOrNull { it.id == id } } ?: firstOrNull { it.season?.number == episode.seasonNumber }
}
