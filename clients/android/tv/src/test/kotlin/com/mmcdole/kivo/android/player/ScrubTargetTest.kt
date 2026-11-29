package com.mmcdole.kivo.android.player

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ScrubTargetTest {
    private val calls = mutableListOf<String>()
    private val scrub = ScrubTarget(pause = { calls += "pause" }, resume = { calls += "play" }, seek = { calls += "seek $it" })

    @Test
    fun theFirstStepPausesAndNothingSeeksUntilACommit() {
        scrub.move(10_000, positionMs = 60_000, durationMs = 600_000, playing = true)
        scrub.move(10_000, positionMs = 61_000, durationMs = 600_000, playing = false)
        assertEquals(80_000L, scrub.targetMs)
        assertEquals(listOf("pause"), calls)
    }

    @Test
    fun aCommitSeeksToTheTargetAndPlaysOnIfItPlayedBefore() {
        scrub.move(10_000, positionMs = 60_000, durationMs = 600_000, playing = true)
        assertTrue(scrub.commit())
        assertNull(scrub.targetMs)
        assertEquals(listOf("pause", "seek 70000", "play"), calls)
        assertFalse(scrub.commit())
    }

    @Test
    fun aCommitStaysPausedIfItWasPausedUnlessAskedToPlay() {
        scrub.move(-10_000, positionMs = 60_000, durationMs = 600_000, playing = false)
        scrub.commit()
        assertEquals(listOf("seek 50000"), calls)
        scrub.move(-10_000, positionMs = 50_000, durationMs = 600_000, playing = false)
        scrub.commit(play = true)
        assertEquals(listOf("seek 50000", "seek 40000", "play"), calls)
    }

    @Test
    fun aCancelDropsTheTargetWithoutSeekingAndPlaysOnIfItPlayedBefore() {
        scrub.move(10_000, positionMs = 60_000, durationMs = 600_000, playing = true)
        assertTrue(scrub.cancel())
        assertNull(scrub.targetMs)
        assertEquals(listOf("pause", "play"), calls)
        assertFalse(scrub.cancel())
        scrub.move(10_000, positionMs = 60_000, durationMs = 600_000, playing = false)
        scrub.cancel()
        assertEquals(listOf("pause", "play"), calls)
    }

    @Test
    fun theTargetStaysWithinTheVideo() {
        scrub.move(-30_000, positionMs = 10_000, durationMs = 600_000, playing = false)
        assertEquals(0L, scrub.targetMs)
        scrub.move(900_000, positionMs = 10_000, durationMs = 600_000, playing = false)
        assertEquals(600_000L, scrub.targetMs)
    }
}
