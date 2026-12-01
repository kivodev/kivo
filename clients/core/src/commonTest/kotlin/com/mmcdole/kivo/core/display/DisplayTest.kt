package com.mmcdole.kivo.core.display

import com.mmcdole.kivo.api.models.PlayTrack
import com.mmcdole.kivo.api.models.QualityRung
import com.mmcdole.kivo.api.models.TrackDelivery
import com.mmcdole.kivo.api.models.TrackType
import com.mmcdole.kivo.core.settings.Quality
import com.mmcdole.kivo.core.settings.qualityMenu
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
    fun formatsRatingsSpeedsCountsAndMinutes() {
        assertEquals("8.2", Display.rating(8.2))
        assertEquals("8.0", Display.rating(8.0))
        assertEquals("8.3", Display.rating(8.25))
        assertEquals("0.5×", Display.speed(0.5))
        assertEquals("0.75×", Display.speed(0.75))
        assertEquals("1×", Display.speed(1.0))
        assertEquals("1.25×", Display.speed(1.25))
        assertEquals("2×", Display.speed(2.0))
        assertEquals("237", Display.count(237))
        assertEquals("1,234", Display.count(1_234))
        assertEquals("90", Display.minutes(5_400_000))
        assertEquals("1.5", Display.minutes(90_000))
        assertEquals("0.75", Display.minutes(45_000))
    }
}
