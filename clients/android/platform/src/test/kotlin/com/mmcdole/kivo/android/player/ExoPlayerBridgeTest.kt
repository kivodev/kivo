package com.mmcdole.kivo.android.player

import androidx.media3.common.Player
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import watch.kivo.player.core.player.PlayerEngine
import watch.kivo.player.core.player.PlayerError
import java.lang.reflect.Proxy
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertSame

@OptIn(ExperimentalCoroutinesApi::class)
class ExoPlayerBridgeTest {
    private var listener: Player.Listener? = null
    private var playing = false
    private var polls = 0
    private val player = Proxy.newProxyInstance(javaClass.classLoader, arrayOf(Player::class.java)) { _, method, args ->
        when (method.name) {
            "addListener" -> {
                assertNull(listener)
                listener = args!![0] as Player.Listener
                null
            }
            "removeListener" -> {
                assertSame(listener, args!![0])
                listener = null
                null
            }
            "isPlaying" -> {
                polls++
                playing
            }
            else -> error("Unexpected call to ${method.name}")
        }
    } as Player

    @Test
    fun replacingALoadOnTheSamePlayerDetachesItsListenerAndTicker() {
        val scope = TestScope()
        val first = Events()
        val old = ExoPlayerBridge(player, scope, first)
        val late = checkNotNull(listener)
        late.onPlaybackStateChanged(Player.STATE_READY)
        scope.advanceTimeBy(251)
        old.detach()

        val second = Events()
        val current = ExoPlayerBridge(player, scope, second)
        late.onPlaybackStateChanged(Player.STATE_ENDED)
        late.onIsPlayingChanged(true)
        listener!!.onPlaybackStateChanged(Player.STATE_READY)
        playing = true
        scope.advanceTimeBy(249)
        scope.runCurrent()
        assertEquals(listOf("ready"), second.calls)
        scope.advanceTimeBy(1)
        scope.runCurrent()
        current.detach()
        scope.advanceTimeBy(500)
        assertNull(listener)
        assertEquals(2, polls)
        assertEquals(listOf("ready"), first.calls)
        assertEquals(listOf("ready", "time"), second.calls)
    }

    @Test
    fun aSeekFinishesOnceOnReadyOrTheFirstFrameWithoutReportingAStall() {
        val events = Events()
        val bridge = ExoPlayerBridge(player, TestScope(), events)
        val callbacks = checkNotNull(listener)
        callbacks.onPlaybackStateChanged(Player.STATE_BUFFERING)
        callbacks.onPlaybackStateChanged(Player.STATE_READY)
        bridge.markSeeking()
        callbacks.onPlaybackStateChanged(Player.STATE_BUFFERING)
        callbacks.onRenderedFirstFrame()
        callbacks.onPlaybackStateChanged(Player.STATE_READY)
        bridge.markSeeking()
        callbacks.onPlaybackStateChanged(Player.STATE_READY)
        callbacks.onRenderedFirstFrame()
        callbacks.onPlaybackStateChanged(Player.STATE_BUFFERING)
        callbacks.onPlaybackStateChanged(Player.STATE_READY)
        bridge.detach()
        assertEquals(listOf("ready", "seeked", "seeked", "waiting", "playing"), events.calls)
    }

    private class Events : PlayerEngine.Events {
        val calls = mutableListOf<String>()
        override fun onReady() { calls += "ready" }
        override fun onPlay() { calls += "play" }
        override fun onPause() { calls += "pause" }
        override fun onWaiting() { calls += "waiting" }
        override fun onPlaying() { calls += "playing" }
        override fun onSeeked() { calls += "seeked" }
        override fun onTime() { calls += "time" }
        override fun onEnded() { calls += "ended" }
        override fun onFailure(failure: PlayerError) { calls += "failure" }
    }
}
