package com.mmcdole.kivo.android.player

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.test.runTest
import watch.kivo.player.core.player.TrackShow

class SubtitleSelectionTest {
    private val styled = TrackShow.External("en", "en.ass", "ass", listOf("fonts/a", "fonts/b"))

    @Test
    fun onlyTheChosenTrackLoadsFontsAndMissingFontsDoNotHideIt() = runTest {
        val requests = mutableListOf<String>()
        val installed = mutableListOf<String>()
        val selection = SubtitleSelection(this, { url ->
            requests.add(url)
            if (url == "fonts/a") byteArrayOf(1) else null
        }, { name, _ -> installed.add(name) }, {})

        selection.select(TrackShow.Off)
        selection.select(TrackShow.Stream("fr", 0))
        assertEquals(emptyList(), requests)
        selection.select(styled)
        assertEquals(TrackShow.Off, selection.active)
        testScheduler.runCurrent()
        assertEquals(styled, selection.active)
        selection.select(styled.copy(trackId = "de", fonts = listOf("fonts/a")))
        assertEquals(listOf("fonts/a", "fonts/b"), requests)
        assertEquals(listOf("a"), installed)
    }

    @Test
    fun switchingTracksCancelsPendingFonts() = runTest {
        val font = CompletableDeferred<ByteArray>()
        val selection = SubtitleSelection(this, { font.await() }, { _, _ -> error("stale font") }, {})
        selection.select(styled)
        testScheduler.runCurrent()
        val next = TrackShow.Stream("fr", 0)
        selection.select(next)
        font.complete(byteArrayOf(1))
        testScheduler.runCurrent()
        assertEquals(next, selection.active)
    }
}
