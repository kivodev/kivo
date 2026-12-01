package com.mmcdole.kivo.core.display

import com.mmcdole.kivo.api.models.MatchState
import com.mmcdole.kivo.api.models.MovieInfo
import com.mmcdole.kivo.api.models.UserState
import com.mmcdole.kivo.api.models.WorkImages
import com.mmcdole.kivo.api.models.WorkKind
import com.mmcdole.kivo.api.models.WorkSummary
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class WorkCardsTest {
    private fun work(durationMs: Int? = 100_000, positionMs: Int? = null, played: Boolean = false) = WorkSummary(
        id = "w1",
        kind = WorkKind.Movie,
        title = "Blade Runner",
        matchState = MatchState.Matched,
        available = true,
        images = WorkImages(),
        durationMs = durationMs,
        userState = if (positionMs != null || played) UserState(played = played, positionMs = positionMs) else null,
    )

    @Test
    fun labelledTitleAppendsEditionWhenPresent() {
        assertEquals("Blade Runner", WorkCards.labelledTitle("Blade Runner", null))
        assertEquals("Blade Runner", WorkCards.labelledTitle("Blade Runner", MovieInfo(edition = null)))
        assertEquals("Blade Runner · Final Cut", WorkCards.labelledTitle("Blade Runner", MovieInfo(edition = "Final Cut")))
    }

    @Test
    fun progressAndResumeRequirePositiveUnplayedPosition() {
        assertNull(WorkCards.resumeMs(work()))
        assertNull(WorkCards.progress(work()))
        assertNull(WorkCards.resumeMs(work(positionMs = 0)), "zero position is not in progress")
        assertNull(WorkCards.progress(work(positionMs = 0)))
        assertNull(WorkCards.resumeMs(work(positionMs = 50_000, played = true)), "played work is not in progress")
        assertNull(WorkCards.progress(work(positionMs = 50_000, played = true)))
        assertNull(WorkCards.progress(work(durationMs = 0, positionMs = 50_000)))

        assertEquals(25_000L, WorkCards.resumeMs(work(positionMs = 25_000)))
        assertEquals(0.25f, WorkCards.progress(work(positionMs = 25_000)))
        assertEquals(1f, WorkCards.progress(work(durationMs = 100_000, positionMs = 120_000)))
    }
}
