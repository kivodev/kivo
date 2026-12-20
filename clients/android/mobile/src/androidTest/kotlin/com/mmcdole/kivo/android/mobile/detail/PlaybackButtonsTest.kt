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
import kotlin.test.assertEquals

@RunWith(AndroidJUnit4::class)
class PlaybackButtonsTest {
    @get:Rule
    val rule = createComposeRule()

    @Test
    fun anUnstartedWorkOnlyOffersPlay() {
        rule.setContent { KivoMobileTheme { PlaybackButtons(resume = false) {} } }
        rule.onNodeWithTag("play").assertTextEquals("Play")
        rule.onNodeWithTag("startOver").assertDoesNotExist()
    }

    @Test
    fun resumeAndRestartSendDifferentPlaybackRequests() {
        val starts = mutableListOf<Boolean>()
        rule.setContent { KivoMobileTheme { PlaybackButtons(resume = true) { starts += it } } }
        rule.onNodeWithTag("play").assertTextEquals("Resume").performClick()
        rule.onNodeWithTag("startOver").performClick()
        rule.runOnIdle { assertEquals(listOf(false, true), starts) }
    }
}
