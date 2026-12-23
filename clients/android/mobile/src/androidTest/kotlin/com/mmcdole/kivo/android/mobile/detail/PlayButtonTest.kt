package com.mmcdole.kivo.android.mobile.detail

import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.mmcdole.kivo.android.mobile.theme.KivoMobileTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import watch.kivo.player.api.models.EpisodeInfo
import kotlin.test.assertTrue

@RunWith(AndroidJUnit4::class)
class PlayButtonTest {
    @get:Rule
    val rule = createComposeRule()

    @Test
    fun anUnstartedWorkOffersPlay() {
        rule.setContent { KivoMobileTheme { PlayButton(episode = null, durationMs = 7_200_000, positionMs = null) {} } }
        rule.onNodeWithTag("play").assertTextEquals("Play")
    }

    @Test
    fun aStartedWorkOffersResumeWithTheTimeLeft() {
        var played = false
        rule.setContent { KivoMobileTheme { PlayButton(episode = null, durationMs = 7_200_000, positionMs = 2_880_000) { played = true } } }
        rule.onNodeWithTag("play").assertTextEquals("Resume", "1h 12m left").performClick()
        rule.runOnIdle { assertTrue(played) }
    }

    @Test
    fun aSeriesNamesTheEpisodeItPlays() {
        val episode = EpisodeInfo(seriesId = "series", seriesTitle = "The Wire", seasonId = "season", seasonNumber = 1, number = 5)
        rule.setContent { KivoMobileTheme { PlayButton(episode, durationMs = 3_600_000, positionMs = 1_680_000) {} } }
        rule.onNodeWithTag("play").assertTextEquals("Resume S1 E5", "32m left")
    }
}
