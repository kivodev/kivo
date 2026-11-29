package com.mmcdole.kivo.android.mobile.player

import androidx.activity.ComponentActivity
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.centerLeft
import androidx.compose.ui.test.centerRight
import androidx.compose.ui.test.doubleClick
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performTouchInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import kotlin.test.assertEquals

// Double taps on the video's sides skip, using the callback of the latest
// composition rather than the first one.

@RunWith(AndroidJUnit4::class)
class VideoGesturesTest {
    @get:Rule
    val rule = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun doubleTapSkipsWithTheLatestCallback() {
        var live by mutableStateOf(false)
        val skips = mutableListOf<Boolean>()
        rule.setContent {
            val playing = live
            VideoGestures(onTap = {}, onSkip = { forward -> if (playing) skips += forward }, onClose = {})
        }
        live = true
        rule.waitForIdle()

        rule.onNodeWithTag("video").performTouchInput { doubleClick(centerRight.copy(x = centerRight.x - 10f)) }
        rule.waitForIdle()
        rule.onNodeWithTag("video").performTouchInput { doubleClick(centerLeft.copy(x = centerLeft.x + 10f)) }
        rule.waitForIdle()

        assertEquals(listOf(true, false), skips)
    }
}
