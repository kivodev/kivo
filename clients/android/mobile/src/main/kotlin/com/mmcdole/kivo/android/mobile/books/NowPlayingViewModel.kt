package com.mmcdole.kivo.android.mobile.books

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import watch.kivo.player.api.models.Chapter
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.session.BookPlayerModel
import watch.kivo.player.core.session.BookPlayerState
import watch.kivo.player.core.books.BookProgress
import watch.kivo.player.core.books.SleepChoice
import watch.kivo.player.core.books.SleepState
import watch.kivo.player.core.player.PlayerFailure
import watch.kivo.player.core.player.PlayerStatus
import watch.kivo.player.core.settings.VolumeBoost
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn

data class NowPlayingUiState(
    /** A book is loaded; without one, Now Playing closes. */
    val shown: Boolean = false,
    val work: WorkDetail? = null,
    val progress: BookProgress? = null,
    val chapters: List<Chapter> = emptyList(),
    val playing: Boolean = false,
    val loading: Boolean = false,
    /** The user's speed for books. */
    val speed: Double = 1.0,
    /** How much quiet speech is lifted on this device. */
    val volumeBoost: VolumeBoost = VolumeBoost.Off,
    val sleep: SleepState = SleepState.Off,
    /** The last sleep timer chosen, which the menu offers first. */
    val lastSleep: SleepChoice? = null,
    val failure: PlayerFailure? = null,
)

/**
 * Now Playing: the book the core's book player has loaded, where it is in
 * its chapter and in the book, its chapters, speed and sleep timer, and
 * their commands.
 */
class NowPlayingViewModel(private val books: BookPlayerModel) : ViewModel() {
    val state: StateFlow<NowPlayingUiState> = books.state
        .map(::nowPlayingOf)
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), nowPlayingOf(books.state.value))

    private fun nowPlayingOf(state: BookPlayerState) = NowPlayingUiState(
        shown = state.workId != null,
        work = state.work,
        progress = state.progress,
        chapters = state.chapters?.list.orEmpty(),
        playing = state.playing,
        loading = state.player.status == PlayerStatus.Loading,
        speed = state.speed,
        volumeBoost = state.volumeBoost,
        sleep = state.sleep,
        lastSleep = books.lastSleep,
        failure = state.failure,
    )

    fun togglePlay() = books.togglePlay()

    fun skipBack() = books.skipBack()

    fun skipForward() = books.skipForward()

    fun previousChapter() = books.previousChapter()

    fun nextChapter() = books.nextChapter()

    /** The seek bar let go [offsetMs] into the chapter at [index], the one it spanned. */
    fun seekInChapter(index: Int, offsetMs: Long) = books.seekInChapter(index, offsetMs)

    fun playChapter(index: Int) = books.playChapter(index)

    fun setSpeed(speed: Double) = books.setSpeed(speed)

    fun setVolumeBoost(boost: VolumeBoost) = books.setVolumeBoost(boost)

    fun setSleep(choice: SleepChoice) = books.setSleep(choice)

    fun stopSleep() = books.stopSleep()

    /** Stop listening: the place is saved and the player goes. */
    fun stop() = books.stop()
}
