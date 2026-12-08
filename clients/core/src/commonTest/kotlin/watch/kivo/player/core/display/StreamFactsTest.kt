package watch.kivo.player.core.display

import watch.kivo.player.api.models.AudioTrackInfo
import watch.kivo.player.api.models.CapabilityMismatch
import watch.kivo.player.api.models.PlayDelivery
import watch.kivo.player.api.models.PlayPart
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.SubtitleTrackInfo
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.api.models.TrackReason
import watch.kivo.player.api.models.TrackTranscode
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.VersionPart
import watch.kivo.player.api.models.VideoTrackInfo
import watch.kivo.player.core.settings.Quality
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class StreamFactsTest {
    private val version = Version(
        id = "v", available = true, durationMs = 60_000, sizeBytes = 1, parts = listOf(VersionPart("f", "film.mkv", 60_000, 1)),
        tracks = listOf(
            Track("tv", TrackType.Video, "hevc", true, "HEVC 4K HDR10", "HEVC Main 10 4K HDR10", video = VideoTrackInfo(3840, 2160, resolution = Resolution.FourK, profile = "Main 10", hdr = "hdr10")),
            Track("ta", TrackType.Audio, "truehd", true, "English · 7.1 · TrueHD", "English · TrueHD 7.1 · Default", language = "eng", audio = AudioTrackInfo(8, "7.1")),
            Track("ts", TrackType.Subtitle, "ass", false, "English", "English · ASS · Embedded", language = "eng", subtitle = SubtitleTrackInfo("embedded")),
        ),
        workIds = listOf("w"), name = "4K HDR", container = "matroska,webm", bitrateBps = 30_000_000, resolution = Resolution.FourK, hdr = "hdr10",
    )

    private val play = PlayStarted(
        id = "s", workId = "w", versionId = "v", startMs = 0, durationMs = 60_000, local = true,
        delivery = PlayDelivery.Stream,
        url = "plays/s/hls/index.m3u8",
        tracks = listOf(
            PlayTrack("tv", TrackType.Video, selected = true, delivery = TrackDelivery.Stream, codec = "hevc", hdr = "hdr10", reason = TrackReason.ContainerUnsupported),
            PlayTrack(
                "ta", TrackType.Audio, selected = true, delivery = TrackDelivery.Stream, codec = "aac", transcode = TrackTranscode(channels = 6),
                reason = TrackReason.AudioChannelsUnsupported, mismatch = CapabilityMismatch("maxChannels", "8", "6"),
            ),
            PlayTrack("ts", TrackType.Subtitle, selected = true, delivery = TrackDelivery.Stream, codec = "webvtt", reason = TrackReason.SubtitlePreparing),
            PlayTrack("off", TrackType.Subtitle, delivery = TrackDelivery.None),
        ),
        parts = listOf(PlayPart(60_000)), chapters = emptyList(), bitrateBps = 9_000_000,
    )

    @Test
    fun derivesContainerTracksSubtitleAndReasons() {
        val facts = StreamFacts.of(play, version, subtitleTrackId = "ts")
        assertEquals("Direct Stream", facts.method)
        assertEquals(StreamContainer("MKV", unsupported = true), facts.container)
        assertEquals(2, facts.tracks.size)
        assertEquals("Direct Stream · HEVC Main 10 4K HDR10", facts.tracks[0].summary)
        assertNull(facts.tracks[0].reason, "container repackaging is on the container row")
        assertEquals("Transcode · English · TrueHD 7.1 · Default → AAC 5.1", facts.tracks[1].summary)
        assertEquals(CapabilityMismatch("maxChannels", "8", "6"), facts.tracks[1].reason?.mismatch)
        assertEquals("English · Plain · Embedded", facts.subtitle?.summary, "styled track delivered plain omits ASS codec")
        assertEquals(Display.reason("subtitlePreparing"), facts.subtitle?.reason?.text)
        assertNull(facts.quality)
        assertEquals(9_000_000L, facts.bitrateBps)
    }

    @Test
    fun qualityCapDetectsOriginalUnderLimit() {
        val direct = play.copy(
            delivery = PlayDelivery.File,
            tracks = listOf(PlayTrack("tv", TrackType.Video, selected = true, delivery = TrackDelivery.File, index = 0)),
        )
        val under = StreamFacts.of(direct, version.copy(bitrateBps = 4_000_000), subtitleTrackId = "off", quality = Quality.Limit(8_000_000))
        assertEquals("Direct Play", under.method)
        assertNull(under.container)
        assertNull(under.subtitle)
        assertEquals(StreamQualityFact(8_000_000, originalUnderBps = 4_000_000), under.quality)

        val capped = StreamFacts.of(direct, version.copy(bitrateBps = 12_000_000), subtitleTrackId = "off", quality = Quality.Limit(8_000_000))
        assertEquals(StreamQualityFact(8_000_000, originalUnderBps = null), capped.quality)
    }

    @Test
    fun styledSubtitleNamesCodecWhenDeliveredStyledAndOfflineHidesStreamingReason() {
        val withStyled = play.copy(
            tracks = play.tracks + PlayTrack("tx", TrackType.Subtitle, delivery = TrackDelivery.External, codec = "ass", reason = TrackReason.SubtitlePreparing),
        )
        val styledVersion = version.copy(tracks = version.tracks + Track("tx", TrackType.Subtitle, "ass", false, "French", "French · ASS · External", language = "fre", subtitle = SubtitleTrackInfo("external")))

        val streaming = StreamFacts.of(withStyled, styledVersion, subtitleTrackId = "tx")
        assertEquals("French · Styled (ASS) · External", streaming.subtitle?.summary)
        assertEquals(Display.reason("subtitlePreparing"), streaming.subtitle?.reason?.text)

        val offline = StreamFacts.of(withStyled, styledVersion, subtitleTrackId = "tx", offline = true, convertedFrom = "HEVC 1080p")
        assertNull(offline.subtitle?.reason)
        assertNull(offline.quality)
        assertEquals("HEVC 1080p", offline.convertedFrom)
    }

    @Test
    fun videoTranscodeIncludesEncoderAndDownloadFileOmitsSource() {
        val videoTranscode = play.copy(
            tracks = listOf(
                PlayTrack("tv", TrackType.Video, selected = true, delivery = TrackDelivery.File, codec = "h264", transcode = TrackTranscode(1920, 1080, encoder = "videotoolbox")),
            ),
        )
        val facts = StreamFacts.of(videoTranscode, version, subtitleTrackId = "off", offline = true)
        assertNull(facts.tracks.single().source)
        assertEquals("H.264 1080p · videotoolbox", facts.tracks.single().output)
        assertNull(facts.tracks.single().reason)
    }

    @Test
    fun aPlaysMethodIsItsVideosElseItsAudios() {
        fun methodOf(vararg tracks: PlayTrack) = StreamFacts.of(
            play.copy(tracks = tracks.toList()),
            version = null,
            subtitleTrackId = "off",
        ).method
        val transcoded = PlayTrack("a1", TrackType.Audio, selected = true, delivery = TrackDelivery.Stream, transcode = TrackTranscode(channels = 2))

        assertEquals("Direct Play", methodOf(PlayTrack("v1", TrackType.Video, selected = true, delivery = TrackDelivery.File)))
        assertEquals("Direct Stream", methodOf(PlayTrack("v1", TrackType.Video, selected = true, delivery = TrackDelivery.Stream), transcoded))
        assertEquals("Transcode", methodOf(PlayTrack("v1", TrackType.Video, selected = true, delivery = TrackDelivery.Stream, transcode = TrackTranscode(1280, 720))))
        assertEquals("Transcode", methodOf(transcoded), "without video, the audio's")
        assertEquals("Direct Stream", methodOf(PlayTrack("v2", TrackType.Video, delivery = TrackDelivery.Stream, transcode = TrackTranscode(1280, 720))), "only a selected track counts")
    }
}
