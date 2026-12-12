package watch.kivo.player.core.session

import watch.kivo.player.api.models.DownloadDelivery
import watch.kivo.player.api.models.DownloadEstimate
import watch.kivo.player.api.models.DownloadEstimateList
import watch.kivo.player.api.models.DownloadEstimateRequest
import watch.kivo.player.api.models.DownloadOption
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryList
import watch.kivo.player.core.Load
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.downloads.DownloadStart
import watch.kivo.player.core.json
import watch.kivo.player.core.kivoJson
import watch.kivo.player.core.settings.DownloadQuality
import io.ktor.http.content.OutgoingContent
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

private fun estimate(id: String, playable: Boolean = true, vararg options: DownloadOption) =
    DownloadEstimate(id, playable, options.toList())

private val original = DownloadOption("original", 4_000_000_000, true, DownloadDelivery.File)
private val high = DownloadOption("high", 2_000_000_000, false, DownloadDelivery.Conversion)

class EpisodeDownloadsTest {
    @Test
    fun onlySharedQualitiesCountOnlyTheEpisodesStillNeeded() {
        val estimates = listOf(
            estimate("unavailable", false),
            estimate("here", true, high),
            estimate("first", true, original, high),
            estimate("second", true, original.copy(asIs = false)),
        )
        val plan = episodePlanFor(estimates, setOf("here"))
        assertEquals(listOf("first", "second"), plan.workIds)
        assertEquals(2, plan.count)
        assertEquals(listOf(EpisodeOption(DownloadQuality.Original, 8_000_000_000, false)), plan.options)
        val kept = episodePlanFor(estimates, setOf("first", "second", "here"))
        assertTrue(kept.hasPlayable)
        assertTrue(kept.options.isEmpty())
        assertFalse(episodePlanFor(estimates.take(1), emptySet()).hasPlayable)
    }

    @Test
    fun aRefusedEpisodeDoesNotPreventLaterDownloads() = runTest {
        val refused = DownloadStart.Refused("unavailable")
        val called = mutableListOf<String>()
        val result = startEpisodes(listOf("a", "b", "c")) {
            called += it
            if (it == "b") refused else DownloadStart.Started(it)
        }
        assertEquals(listOf("a", "b", "c"), called)
        assertEquals(EpisodeDownloadResult(2, 1, 0, refused), result)
    }

    @Test
    fun aBatchFailureStopsFurtherRequestsAndExplainsWhyItStopped() = runTest {
        for (stop in listOf(DownloadStart.NoRoom(10), DownloadStart.Failed(RequestProblem.Unreachable))) {
            val called = mutableListOf<String>()
            val result = startEpisodes(listOf("a", "b", "c", "d")) {
                called += it
                when (it) {
                    "a" -> DownloadStart.Refused("unavailable")
                    "b" -> DownloadStart.Started(it)
                    else -> stop
                }
            }
            assertEquals(listOf("a", "b", "c"), called)
            assertEquals(EpisodeDownloadResult(1, 2, 1, stop), result)
        }
        assertFailsWith<CancellationException> {
            startEpisodes(listOf("a")) { throw CancellationException() }
        }
    }

    @Test
    fun aMissingSeasonFailsBeforeAnyEstimatesAreRequested() = runTest {
        val h = Harness(this, withDownloads = true)
        h.servers.server("home.test", info("server-1"))
        h.device.signedInTo("server-1")
        h.servers.on("home.test", "GET", "/api/v1/works/s1/children") {
            json(WorkSummaryList.serializer(), WorkSummaryList(listOf(episode("a"))))
        }
        val downloads = h.core.restore(home).downloads!!
        val answer = downloads.episodePlan(listOf("s1", "missing")).first { it !is Load.Loading }
        assertIs<Load.Failed>(answer)
        assertFalse(h.servers.seen.any { it.endsWith("/downloads/estimate") })
    }

    @Test
    fun aSeriesUsesTheServersBatchLimitAndPreservesOrder() = runTest {
        val h = Harness(this, withDownloads = true)
        h.servers.server("home.test", info("server-1"))
        h.device.signedInTo("server-1")
        val episodes = (1..1001).map { episode("e$it") }
        h.servers.on("home.test", "GET", "/api/v1/works/s1/children") {
            json(WorkSummaryList.serializer(), WorkSummaryList(episodes + episodes.last()))
        }
        val sizes = mutableListOf<Int>()
        h.servers.on("home.test", "POST", "/api/v1/downloads/estimate") { request ->
            val body = (request.body as OutgoingContent.ByteArrayContent).bytes().decodeToString()
            val items = kivoJson.decodeFromString(DownloadEstimateRequest.serializer(), body).items
            sizes += items.size
            json(DownloadEstimateList.serializer(), DownloadEstimateList(items.map { estimate(it.workId, true, high) }))
        }
        val downloads = h.core.restore(home).downloads!!
        val plan = downloads.episodePlan(listOf("s1", "s1")).first { it !is Load.Loading }.getOrNull()!!
        assertEquals(episodes.map { it.id }, plan.workIds)
        assertEquals(listOf(1000, 1), sizes)
        assertEquals(1, h.servers.seen.count { it.endsWith("/s1/children") })
    }

    private fun episode(id: String) = WorkSummary(id, WorkKind.Episode, id, MatchState.Matched, true, WorkImages())
}
