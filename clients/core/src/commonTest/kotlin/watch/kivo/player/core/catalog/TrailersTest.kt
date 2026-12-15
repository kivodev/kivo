package watch.kivo.player.core.catalog

import watch.kivo.player.api.models.ExtraInfo
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.MovieInfo
import watch.kivo.player.api.models.SeriesInfo
import watch.kivo.player.api.models.LinkedTrailer
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import kotlin.test.Test
import kotlin.test.assertEquals

class TrailersTest {
    private fun extra(id: String, type: String?) =
        WorkSummary(id, WorkKind.Extra, id, MatchState.Matched, true, WorkImages(), extra = type?.let { ExtraInfo(it) })

    private fun work(extras: List<WorkSummary>) = WorkDetail(
        "w1", WorkKind.Movie, "Dune", MatchState.Matched, true, WorkImages(), emptyList(), emptyList(), emptyList(), emptyList(), emptyList(), extras, emptyList(),
        libraryId = "l1",
    )

    @Test
    fun aWorksTrailerFilesAreApartFromItsOtherExtrasEachInOrder() {
        val work = work(listOf(extra("making", "featurette"), extra("teaser", "trailer"), extra("untyped", null), extra("final", "trailer")))
        assertEquals(listOf("teaser", "final"), work.localTrailers().map { it.id })
        assertEquals(listOf("making", "untyped"), work.otherExtras().map { it.id })
    }

    @Test
    fun aMoviesOrSeriesTrailersOnYouTubeAreItsOwn() {
        val trailer = LinkedTrailer("t1", "Official LinkedTrailer", "https://www.youtube.com/watch?v=abc")
        assertEquals(listOf(trailer), work(emptyList()).copy(movie = MovieInfo(trailers = listOf(trailer))).youTubeTrailers())
        assertEquals(listOf(trailer), work(emptyList()).copy(kind = WorkKind.Series, series = SeriesInfo(0, trailers = listOf(trailer))).youTubeTrailers())
        assertEquals(emptyList(), work(emptyList()).youTubeTrailers())
    }

    @Test
    fun aWorkWithoutExtrasHasNeither() {
        assertEquals(emptyList(), work(emptyList()).localTrailers())
        assertEquals(emptyList(), work(emptyList()).otherExtras())
    }
}
