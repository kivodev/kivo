package watch.kivo.player.core

import watch.kivo.player.api.models.Chapter
import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.api.models.Marker
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.TrackTranscode
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.core.catalog.SubtitleSearchProblem
import watch.kivo.player.core.catalog.problem
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.bitrate
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.display.compactEpisodeCode
import watch.kivo.player.core.display.episodeCode
import watch.kivo.player.core.display.delivered
import watch.kivo.player.core.display.problem
import watch.kivo.player.core.display.quality
import watch.kivo.player.core.display.rung
import watch.kivo.player.core.display.runtime
import watch.kivo.player.core.display.size
import watch.kivo.player.core.display.timeLeft
import watch.kivo.player.core.player.PlayerFailure
import watch.kivo.player.core.player.failure
import watch.kivo.player.core.player.SkipShow
import watch.kivo.player.core.player.markersOf
import watch.kivo.player.core.player.upNextCredits
import watch.kivo.player.core.player.upNextAtMs
import watch.kivo.player.core.settings.Quality
import watch.kivo.player.core.settings.QualityOption
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.longOrNull
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * The shared conformance vectors (`shared/display/vectors`), which the web
 * client's tests read too, so both say the same words and keep the same
 * rules: each case is an input and what comes out of it, in English.
 */
class VectorsTest {
    private val json = Json { ignoreUnknownKeys = true }
    private val en = Display

    private fun vectors(name: String): JsonObject =
        json.parseToJsonElement(File("../../shared/display/vectors/$name.json").readText()).jsonObject

    /** Each `[in, out]` case of [key], with what [actual] gives for its input. */
    private fun JsonObject.cases(key: String, actual: (JsonElement) -> Any?) {
        val cases = getValue(key).jsonArray
        assertTrue(cases.isNotEmpty(), "$key has no cases")
        for (case in cases) {
            val (input, out) = case.jsonArray
            val expected = out.jsonPrimitive.let { it.longOrNull ?: if (it.isString) it.content else null }
            assertEquals(expected, actual(input), "$key of $input")
        }
    }

    private fun <T> JsonElement.decode(serializer: KSerializer<T>): T = json.decodeFromJsonElement(serializer, this)

    private val JsonElement.number: Long get() = jsonPrimitive.long

    private fun JsonObject.string(key: String): String? = get(key)?.jsonPrimitive?.takeIf { it.isString }?.content

    @Test
    fun formats() {
        val formats = vectors("formats")
        formats.cases("bitrate") { en.bitrate(it.number) }
        formats.cases("size") { en.size(it.number) }
        formats.cases("runtime") { en.runtime(it.number) }
        formats.cases("timeLeft") { en.timeLeft(it.number) }
        formats.cases("clock") { en.clock(it.number) }
        fun episode(e: JsonObject) = EpisodeInfo(
            e.getValue("seasonNumber").jsonPrimitive.int, e.getValue("number").jsonPrimitive.int,
            "", "", e["endNumber"]?.jsonPrimitive?.int,
        )
        formats.cases("episodeCode") { en.episodeCode(episode(it.jsonObject)) }
        formats.cases("compactEpisodeCode") { en.compactEpisodeCode(episode(it.jsonObject)) }
        formats.cases("rung") { en.rung(it.decode(QualityRung.serializer())) }
        formats.cases("quality") {
            val q = it.jsonObject
            val chosen = q.getValue("quality").jsonPrimitive
            val quality = when {
                chosen.content == "auto" -> Quality.Auto
                chosen.content == "original" -> Quality.Original
                else -> Quality.Limit(chosen.long)
            }
            en.quality(QualityOption(quality, q["rung"]?.decode(QualityRung.serializer())), q["sourceBps"]?.number)
        }
    }

    @Test
    fun problems() {
        val problems = vectors("problems")
        problems.cases("problem") { en.problem(it.jsonPrimitive.content) }
        problems.cases("subtitleSearch") {
            val p = it.jsonObject
            val time = p.string("time")
            val problem = when (val code = p.string("code")!!) {
                "notConfigured" -> SubtitleSearchProblem.NotConfigured
                "quotaUsed" -> SubtitleSearchProblem.QuotaUsed(time?.let { 0L })
                "notFound" -> SubtitleSearchProblem.NotFound
                "providerUnavailable" -> SubtitleSearchProblem.ProviderUnavailable
                else -> SubtitleSearchProblem.Other(code)
            }
            en.problem(problem) { time!! }
        }
        problems.cases("reason") { en.reason(it.jsonPrimitive.content) }
        problems.cases("playerFailure") {
            val f = it.jsonObject
            val failure = if (f["ended"]?.jsonPrimitive?.booleanOrNull == true) {
                PlayerFailure.Ended(f.string("message"))
            } else {
                PlayerFailure.Problem(f.string("code")!!, f.string("reason"))
            }
            en.failure(failure)
        }
    }

    @Test
    fun tracks() {
        val tracks = vectors("tracks")
        tracks.cases("languages") { en.language(it.jsonPrimitive.content) }
        // A track as delivered: a vector's width or channels is its transcode's.
        tracks.cases("outputs") {
            val o = it.jsonObject
            val width = o["width"]?.jsonPrimitive?.int
            val channels = o["channels"]?.jsonPrimitive?.int
            val transcode = if (width != null || channels != null) TrackTranscode(width, o["height"]?.jsonPrimitive?.int, channels = channels) else null
            en.delivered(PlayTrack("t", TrackType.Video, codec = o.getValue("codec").jsonPrimitive.content, transcode = transcode))
        }
    }

    /** A vector's markers. */
    private fun JsonObject.markers() = markersOf(
        get("markers")?.jsonArray?.map { it.decode(Marker.serializer()) },
    )

    @Test
    fun player() {
        val player = vectors("player")
        for (sequence in player.getValue("skipMarker").jsonArray.map { it.jsonObject }) {
            val markers = sequence.markers()
            val skip = SkipShow()
            for ((i, step) in sequence.getValue("steps").jsonArray.map { it.jsonObject }.withIndex()) {
                when {
                    step.containsKey("expire") -> skip.expire()
                    step.containsKey("skip") -> skip.skip()
                    else -> {
                        val at = skip.at(
                            markers,
                            step.getValue("positionMs").number,
                            step.getValue("controls").jsonPrimitive.booleanOrNull!!,
                            step.getValue("upNext").jsonPrimitive.booleanOrNull!!,
                        )
                        assertEquals(step.getValue("shows").jsonPrimitive.longOrNull, at?.startMs, "${sequence.string("about")}, step $i")
                    }
                }
            }
        }
        player.cases("upNextAt") { upNextAtMs(it.number) }
        for (case in player.getValue("upNextAtCredits").jsonArray.map { it.jsonObject }) {
            val at = upNextAtMs(case.getValue("durationMs").number, upNextCredits(case.markers())?.startMs)
            assertEquals(case.getValue("at").jsonPrimitive.longOrNull, at, case.string("about"))
        }
    }
}
