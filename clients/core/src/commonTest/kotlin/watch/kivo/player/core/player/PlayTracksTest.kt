package watch.kivo.player.core.player

import watch.kivo.player.api.models.PlayDelivery
import watch.kivo.player.api.models.PlayPart
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayTrack
import watch.kivo.player.api.models.TrackDelivery
import watch.kivo.player.api.models.TrackReason
import watch.kivo.player.api.models.TrackType
import watch.kivo.player.core.kivoJson
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

private fun play(vararg tracks: PlayTrack) = PlayStarted(
    id = "p1", workId = "w1", versionId = "v1", startMs = 0, durationMs = 1, local = true,
    delivery = PlayDelivery.Stream, url = "plays/p1/hls/index.m3u8", tracks = tracks.toList(), parts = listOf(PlayPart(1)), chapters = emptyList(),
)

/** A stream play: its audio, two streamed subtitles around a styled file, a PGS in the file, one only a new play shows, and off. */
private val stream = play(
    PlayTrack("v1", TrackType.Video, selected = true, delivery = TrackDelivery.Stream),
    PlayTrack("a1", TrackType.Audio, selected = true, delivery = TrackDelivery.Stream),
    PlayTrack("a2", TrackType.Audio),
    PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.Stream, codec = "webvtt"),
    PlayTrack("t2", TrackType.Subtitle, delivery = TrackDelivery.External, codec = "ass", url = "plays/p1/subtitles/2.ass", fonts = listOf("fonts/f1")),
    PlayTrack("t3", TrackType.Subtitle, selected = true, delivery = TrackDelivery.Stream, codec = "webvtt"),
    PlayTrack("t4", TrackType.Subtitle, delivery = TrackDelivery.File, codec = "hdmv_pgs_subtitle", index = 5),
    PlayTrack("t5", TrackType.Subtitle, reason = TrackReason.SubtitleCodecUnsupported),
    PlayTrack("off", TrackType.Subtitle, delivery = TrackDelivery.None),
)

class PlayTracksTest {
    @Test
    fun theSelectedTrackOfEachType() {
        assertEquals("v1", PlayTracks.selected(stream, TrackType.Video))
        assertEquals("a1", PlayTracks.selected(stream, TrackType.Audio))
        assertEquals("t3", PlayTracks.selected(stream, TrackType.Subtitle))
        assertEquals(SUBTITLES_OFF, PlayTracks.selected(play(), TrackType.Subtitle), "no subtitle selected is off")
        assertNull(PlayTracks.selected(play(), TrackType.Audio))
    }

    @Test
    fun aChoiceShowsAsItsDeliverySays() {
        assertEquals(TrackShow.Stream("t1", 0), PlayTracks.show(stream, "t1"))
        assertEquals(TrackShow.Stream("t3", 1), PlayTracks.show(stream, "t3"), "its place among the streamed subtitles, not among all")
        assertEquals(TrackShow.External("t2", "plays/p1/subtitles/2.ass", "ass", listOf("fonts/f1")), PlayTracks.show(stream, "t2"))
        assertEquals(TrackShow.File(5), PlayTracks.show(stream, "t4"))
        assertEquals(TrackShow.Off, PlayTracks.show(stream, SUBTITLES_OFF))
    }

    @Test
    fun aChoiceWithoutADeliveryOrUnknownTakesANewPlay() {
        assertEquals(TrackShow.NewPlay, PlayTracks.show(stream, "t5"))
        assertEquals(TrackShow.NewPlay, PlayTracks.show(stream, "a2"))
        assertEquals(TrackShow.NewPlay, PlayTracks.show(stream, "t9"), "a track the play doesn't list")
        val later = kivoJson.decodeFromString(PlayTrack.serializer(), """{"trackId":"t1","type":"lyrics","delivery":"hologram"}""")
        assertEquals(PlayTrack("t1", TrackType.Unknown, delivery = TrackDelivery.Unknown), later, "a later server's type and delivery")
        assertEquals(TrackShow.NewPlay, PlayTracks.show(play(later), "t1"), "a delivery this version doesn't know")
        assertEquals(TrackShow.NewPlay, PlayTracks.show(play(PlayTrack("t1", TrackType.Subtitle, delivery = TrackDelivery.File)), "t1"), "a file track without its index")
    }

    @Test
    fun aBurnedSubtitleIsInThePictureAndEveryOtherChoiceTakesANewPlay() {
        val burned = play(
            PlayTrack("t1", TrackType.Subtitle, selected = true, delivery = TrackDelivery.Burn),
            PlayTrack("t2", TrackType.Subtitle),
            PlayTrack("off", TrackType.Subtitle),
        )
        assertEquals(TrackShow.Burned, PlayTracks.show(burned, "t1"))
        assertEquals(TrackShow.NewPlay, PlayTracks.show(burned, "t2"))
        assertEquals(TrackShow.NewPlay, PlayTracks.show(burned, SUBTITLES_OFF))
    }
}
