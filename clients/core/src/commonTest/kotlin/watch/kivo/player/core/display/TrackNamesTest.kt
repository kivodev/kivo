package watch.kivo.player.core.display

import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.TrackTranscode
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import kotlin.test.Test
import kotlin.test.assertEquals

class TrackNamesTest {
    private val en = Display

    @Test
    fun aPickerShowsTheServersNameWithTheTitleUnderIt() {
        fun track(title: String?) = Track("s", TrackType.Subtitle, "subrip", false, "English · SDH", "English · SDH · SRT · Embedded", title = title)
        assertEquals(TrackName("English · SDH", "SDH .srt"), track(" SDH .srt ").pickerName)
        assertEquals(TrackName("English · SDH"), track("   ").pickerName)
        assertEquals(TrackName("English · SDH"), track(null).pickerName)
    }

    @Test
    fun namesALanguageAlone() {
        fun language(name: String) = Track("a", TrackType.Audio, "eac3", false, name, name).languageName
        assertEquals("English", language("English · 7.1 · TrueHD Atmos"))
        assertEquals("Japanese", language("Japanese [Original] · 5.1"))
        assertEquals("Chinese (Traditional)", language("Chinese (Traditional) · SDH"))
    }

    @Test
    fun namesAVersionByWhatTellsItFromTheOthers() {
        fun version(id: String, name: String, resolution: Resolution?, edition: String? = null) =
            Version(id, true, 1, 1, emptyList(), emptyList(), emptyList(), name, edition = edition, resolution = resolution)
        fun words(vararg versions: Version): List<String?> {
            val work = WorkDetail(
                "w1", WorkKind.Movie, "Dune", MatchState.Matched, true, WorkImages(), emptyList(), emptyList(), emptyList(), emptyList(), versions.toList(), emptyList(), emptyList(),
            )
            return versions.map(work::versionWords)
        }
        assertEquals(listOf<String?>(null), words(version("1", "4K HDR", Resolution.FourK)), "the only version")
        assertEquals(listOf<String?>("4K", "1080p"), words(version("1", "4K HDR", Resolution.FourK), version("2", "1080p", Resolution.P1080)))
        assertEquals(
            listOf<String?>("Final Cut · 4K", "4K"),
            words(version("1", "Final Cut · 4K HDR", Resolution.FourK, "Final Cut"), version("2", "4K HDR", Resolution.FourK)),
        )
        assertEquals(
            listOf<String?>("4K HDR", "4K"),
            words(version("1", "4K HDR", Resolution.FourK), version("2", "4K", Resolution.FourK)),
            "the same resolution",
        )
        assertEquals(listOf<String?>("Audio", "720p"), words(version("1", "Audio", null), version("2", "720p", Resolution.P720)))
    }

    @Test
    fun namesWhatATrackIsDeliveredAs() {
        assertEquals("H.264 1080p", en.delivered(PlayTrack("v", TrackType.Video, codec = "h264", transcode = TrackTranscode(1920, 800))))
        assertEquals("HEVC 4K", en.delivered(PlayTrack("v", TrackType.Video, codec = "hevc", transcode = TrackTranscode(3840, 1600))))
        assertEquals("AAC 5.1", en.delivered(PlayTrack("a", TrackType.Audio, codec = "aac", transcode = TrackTranscode(channels = 6))))
        assertEquals("AAC", en.delivered(PlayTrack("a", TrackType.Audio, codec = "aac")), "not transcoded")
    }

    @Test
    fun namesLanguages() {
        assertEquals("Chinese (Traditional, Taiwan)", en.language("zh-Hant-TW"))
        assertEquals("American English", en.language("en-US"))
        assertEquals("Unknown language", en.language(null))
        assertEquals("Unknown language", en.language("und"))
    }
}
