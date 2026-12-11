package watch.kivo.player.core.display

import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.core.settings.Quality
import watch.kivo.player.core.settings.qualityMenu
import kotlin.test.Test
import kotlin.test.assertEquals

class DisplayTest {
    private val en = Display

    @Test
    fun fallsBackAsTheWebClientDoes() {
        assertEquals("Direct Stream", en.method("directStream"))
        assertEquals("somethingNew", en.method("somethingNew"))
        assertEquals("This version of Kivo doesn't know why.", en.reason("somethingNew"))
        assertEquals("The audio has more channels than this device plays.", en.reason("audioChannelsUnsupported"))
        assertEquals("TrueHD", en.codec("truehd"))
        assertEquals("PCM", en.codec("pcm_s16le"))
        assertEquals("WMAPRO", en.codec("wmapro"))
        assertEquals("MKV", en.container("matroska,webm"))
        assertEquals("5.1", en.channels(6))
        assertEquals("3 channels", en.channels(3))
    }

    @Test
    fun namesSubtitleKindsByHowTheyreDeliveredAndSources() {
        assertEquals("Burned in", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.Burn, codec = "ass")))
        assertEquals("Styled", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.External, codec = "ass")))
        assertEquals("Styled", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.File, codec = "ass")))
        assertEquals("Image", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.External, codec = "hdmv_pgs_subtitle")))
        assertEquals("Image", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.File, codec = "dvd_subtitle")))
        assertEquals("Plain", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.Stream, codec = "webvtt")))
        assertEquals("Plain", en.subtitleKind(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.File, codec = "subrip")))
        assertEquals("External", en.subtitleSource("external"))
        assertEquals("Unknown language", en.tracks.unknownLanguage)
    }

    @Test
    fun theQualityMenuIsAutoOriginalAndTheServersLadder() {
        val ladder = listOf(QualityRung(20_000_000, 1080), QualityRung(4_000_000, 720))

        val menu = qualityMenu(ladder)

        assertEquals(
            listOf(Quality.Auto, Quality.Original, Quality.Limit(20_000_000), Quality.Limit(4_000_000)),
            menu.map { it.quality },
        )
        assertEquals(listOf(null, null) + ladder, menu.map { it.rung })
    }

    @Test
    fun formatsCountsAndRatings() {
        assertEquals("0", en.count(0))
        assertEquals("999", en.count(999))
        assertEquals("1,234", en.count(1_234))
        assertEquals("-123", en.count(-123))
        assertEquals("-1,234", en.count(-1_234))
        assertEquals("-9,223,372,036,854,775,808", en.count(Long.MIN_VALUE))

        assertEquals("8.2", en.rating(8.2))
        assertEquals("8.0", en.rating(8.0))
        assertEquals("8.3", en.rating(8.25))
        assertEquals("10.0", en.rating(9.96))
        assertEquals("0.0", en.rating(0.0))
        assertEquals("0.0", en.rating(-0.04))
        assertEquals("0.0", en.rating(Double.NaN))
        assertEquals("0.0", en.rating(Double.POSITIVE_INFINITY))
    }

    private fun version(resolution: Resolution?, hdr: String?) = Version(
        id = "v", available = true, durationMs = 1, sizeBytes = 1, parts = emptyList(), tracks = emptyList(), workIds = listOf("w"), name = "v",
        resolution = resolution, hdr = hdr,
    )

    @Test
    fun qualityBadgesAreTheResolutionThenTheHdr() {
        assertEquals(listOf("4K", "Dolby Vision"), en.qualityBadges(version(Resolution.FourK, "dolbyVision")))
        assertEquals(listOf("4K", "HDR"), en.qualityBadges(version(Resolution.FourK, "hdr10")))
        assertEquals(listOf("1080p", "HDR"), en.qualityBadges(version(Resolution.P1080, "hlg")))
        assertEquals(listOf("SD"), en.qualityBadges(version(Resolution.Sd, null)))
    }

    @Test
    fun anSdrOrAudioVersionHasNoHdrBadge() {
        assertEquals(listOf("1080p"), en.qualityBadges(version(Resolution.P1080, null)))
        assertEquals(listOf("720p"), en.qualityBadges(version(Resolution.P720, "somethingNew")))
        assertEquals(emptyList(), en.qualityBadges(version(null, null)))
        assertEquals(emptyList(), en.qualityBadges(version(Resolution.Unknown, null)))
        assertEquals(emptyList(), en.qualityBadges(null))
    }
}
