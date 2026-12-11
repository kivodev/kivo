package watch.kivo.player.core.display

import watch.kivo.player.api.models.AudioTrackInfo
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.SubtitleTrackInfo
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.VersionPart
import watch.kivo.player.api.models.VideoTrackInfo
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class FileFactsTest {
    private val video = Track(
        "tv", TrackType.Video, "hevc", true, "HEVC 4K HDR10", "HEVC Main 10 4K HDR10",
        video = VideoTrackInfo(3840, 2160, resolution = Resolution.FourK, profile = "Main 10", hdr = "hdr10"),
    )
    private val audio = Track("ta", TrackType.Audio, "truehd", true, "English · 7.1 · TrueHD", "English · TrueHD 7.1 · Default", language = "eng", audio = AudioTrackInfo(8, "7.1"))
    private val subtitle = Track("ts", TrackType.Subtitle, "ass", false, "English", "English · ASS · Embedded", language = "eng", subtitle = SubtitleTrackInfo("embedded"))

    private val heat = Version(
        id = "v", available = true, durationMs = 9_960_000, sizeBytes = 5_100_000_000,
        parts = listOf(VersionPart("f", "Heat (1995).mkv", 9_960_000, 5_100_000_000)),
        tracks = listOf(video, audio, subtitle), workIds = listOf("w"), name = "4K HDR",
        container = "matroska,webm", bitrateBps = 30_000_000, resolution = Resolution.FourK, hdr = "hdr10",
    )

    @Test
    fun saysAllOfOneFile() {
        val facts = FileFacts.of(heat)
        assertEquals("MKV", facts.container)
        assertEquals("5.1 GB", facts.size)
        assertEquals("2h 46m", facts.duration)
        assertEquals("30 Mb/s", facts.bitrate)
        assertEquals("4K · 3840×2160", facts.resolution)
        assertEquals(FileFact("Heat (1995).mkv", "5.1 GB", "2h 46m"), facts.files.single())
        assertEquals(listOf(video.fullName), facts.video)
        assertEquals(listOf(audio.fullName), facts.audio)
        assertEquals(listOf(subtitle.fullName), facts.subtitles)
    }

    @Test
    fun listsEachFileOfASplitVersion() {
        val split = heat.copy(
            durationMs = 2_000_000, sizeBytes = 4_000_000_000,
            parts = listOf(VersionPart("1", "CD1.avi", 1_000_000, 2_000_000_000), VersionPart("2", "CD2.avi", 1_000_000, 2_000_000_000)),
        )
        val facts = FileFacts.of(split)
        assertEquals(listOf("CD1.avi", "CD2.avi"), facts.files.map { it.name })
        assertEquals(listOf("2 GB", "2 GB"), facts.files.map { it.size })
        assertEquals("4 GB", facts.size)
    }

    @Test
    fun anAudioVersionHasNoResolution() {
        val facts = FileFacts.of(heat.copy(tracks = listOf(audio), resolution = null, hdr = null))
        assertNull(facts.resolution)
        assertTrue(facts.video.isEmpty())
    }

    @Test
    fun leavesOutWhatTheProbeDidntSay() {
        val facts = FileFacts.of(heat.copy(container = null, bitrateBps = null))
        assertNull(facts.container)
        assertNull(facts.bitrate)
        assertNull(FileFacts.of(heat.copy(bitrateBps = 0)).bitrate)
    }

    @Test
    fun anUnprobedFileHasNoDuration() {
        val facts = FileFacts.of(heat.copy(durationMs = 0, parts = listOf(VersionPart("f", "Heat (1995).mkv", 0, 5_100_000_000))))
        assertNull(facts.duration)
        assertNull(facts.files.single().duration)
    }
}
