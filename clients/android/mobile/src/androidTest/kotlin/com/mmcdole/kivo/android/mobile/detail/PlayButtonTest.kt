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
import kotlin.test.assertTrue

@RunWith(AndroidJUnit4::class)
class PlayButtonTest {
    @get:Rule
    val rule = createComposeRule()

    @Test
    fun anUnstartedWorkOffersPlay() {
        rule.setContent { KivoMobileTheme { PlayButton(durationMs = 7_200_000, positionMs = null) {} } }
        rule.onNodeWithTag("play").assertTextEquals("Play")
    }

    @Test
    fun aStartedWorkOffersResumeWithTheTimeLeft() {
        var played = false
        rule.setContent { KivoMobileTheme { PlayButton(durationMs = 7_200_000, positionMs = 2_880_000) { played = true } } }
        rule.onNodeWithTag("play").assertTextEquals("Resume", "1 hr 12 min left").performClick()
        rule.runOnIdle { assertTrue(played) }
    }
}
