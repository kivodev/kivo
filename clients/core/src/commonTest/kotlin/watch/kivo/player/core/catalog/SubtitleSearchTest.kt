package watch.kivo.player.core.catalog

import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.Problem
import watch.kivo.player.api.models.SubtitleResult
import watch.kivo.player.api.models.SubtitleTrackInfo
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.VersionPart
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.TrackName
import kotlinx.io.IOException
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

class SubtitleSearchTest {
    private val video = Track("t-video", TrackType.Video, "hevc", true, "HEVC", "HEVC")

    private fun version(tracks: List<Track> = listOf(video), parts: List<VersionPart> = listOf(VersionPart("f1", "Dune.mkv", 1, 1))) =
        Version("v1", true, 1, 1, parts, tracks, listOf("w1"), "")

    private fun result(id: String, hashMatch: Boolean = false, forced: Boolean = false, sdh: Boolean = false, release: String? = null) =
        SubtitleResult(id, "en", 10, hashMatch, forced, sdh, release)

    @Test
    fun aSearchIsOfferedForAServerVideoEvenWithoutSubtitleTracks() {
        assertTrue(SubtitleSearch.offered(version()))
        assertFalse(SubtitleSearch.offered(version(), offline = true), "a download playing from its files")
        assertFalse(SubtitleSearch.offered(version(tracks = listOf(Track("a", TrackType.Audio, "aac", true, "", "")))), "audio alone")
        assertFalse(SubtitleSearch.offered(version(parts = emptyList())))
        assertFalse(SubtitleSearch.offered(null))
    }

    @Test
    fun aDownloadedTrackJoinsItsVersion() {
        val other = version().copy(id = "v2")
        val work = WorkDetail(
            id = "w1", kind = WorkKind.Movie, title = "Dune", matchState = MatchState.Matched, available = true, images = WorkImages(),
            genres = emptyList(), studios = emptyList(), credits = emptyList(), externalIds = emptyList(),
            versions = listOf(version(), other), extras = emptyList(), collections = emptyList(),
        )
        val added = Track("t-new", TrackType.Subtitle, "subrip", false, "", "", subtitle = SubtitleTrackInfo("downloaded"))
        val shown = work.withTrack("v1", added).withTrack("v1", added)
        assertEquals(listOf(video, added), shown.versions[0].tracks)
        assertEquals(listOf(video), shown.versions[1].tracks)
    }

    @Test
    fun namesAResultByLanguageAndFlagsWithItsReleaseUnder() {
        val en = Display
        assertEquals(
            TrackName("English · Exact match · SDH", "Dune.2021.2160p.UHD.BluRay"),
            en.subtitleResultName(result("a", hashMatch = true, sdh = true, release = "Dune.2021.2160p.UHD.BluRay"), "Exact match"),
        )
        assertEquals(TrackName("English · Forced"), en.subtitleResultName(result("b", forced = true, release = " "), "Exact match"))
    }

    @Test
    fun aFailureIsTheProblemItMeans() {
        fun answer(status: Int, code: String, resetsAt: Instant? = null) =
            SubtitleSearch.problem(
                ProblemException(status, Problem("about:blank", code, status, code, "req", resetsAt = resetsAt)),
            )

        assertEquals(SubtitleSearchProblem.NotConfigured, answer(503, "notConfigured"))
        assertEquals(
            SubtitleSearchProblem.QuotaUsed(1_760_000_000_000),
            answer(503, "quotaUsed", Instant.parse("2025-10-09T08:53:20Z")),
        )
        assertEquals(SubtitleSearchProblem.QuotaUsed(null), answer(503, "quotaUsed"))
        assertEquals(SubtitleSearchProblem.NotFound, answer(404, "notFound"))
        assertEquals(SubtitleSearchProblem.ProviderUnavailable, answer(503, "providerUnavailable"))
        assertEquals(SubtitleSearchProblem.Other("internal"), answer(500, "internal"))
        assertEquals(SubtitleSearchProblem.Other("network"), SubtitleSearch.problem(ProblemException(503, null)))
        assertEquals(SubtitleSearchProblem.Other("network"), SubtitleSearch.problem(IOException("offline")))
        assertEquals(SubtitleSearchProblem.Other("unknown"), SubtitleSearch.problem(IllegalStateException("unreadable")))
        assertNull(version(parts = emptyList()).subtitleSearchFile)
    }
}
