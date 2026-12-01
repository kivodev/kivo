package com.mmcdole.kivo.android.mobile.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.settings.ScreenSettings
import com.mmcdole.kivo.android.settings.ScreenSettingsStore
import com.mmcdole.kivo.android.settings.SubtitleBackground
import com.mmcdole.kivo.android.settings.SubtitleSize
import com.mmcdole.kivo.api.models.CurrentUser
import com.mmcdole.kivo.api.models.SubtitleMode
import com.mmcdole.kivo.core.Done
import com.mmcdole.kivo.core.Load
import com.mmcdole.kivo.core.RequestProblem
import com.mmcdole.kivo.core.display.Display
import com.mmcdole.kivo.core.display.quality
import com.mmcdole.kivo.core.downloads.DownloadStorage
import com.mmcdole.kivo.core.session.KivoClient
import com.mmcdole.kivo.core.session.KivoSession
import com.mmcdole.kivo.core.settings.DeviceSettings
import com.mmcdole.kivo.core.settings.DownloadQuality
import com.mmcdole.kivo.core.settings.Quality
import com.mmcdole.kivo.core.settings.QualityOption
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Sends a settings page's changes to the server or device, keeping the last
 * one for [retry] and reporting its failure message (or null once one succeeds).
 */
internal class RetryableSave(
    private val scope: CoroutineScope,
    private val onFailure: (String?) -> Unit,
) {
    private var last: (suspend () -> RequestProblem?)? = null

    fun send(call: suspend () -> RequestProblem?) {
        last = call
        scope.launch {
            onFailure(call()?.let(::sentence))
        }
    }

    fun retry() {
        last?.let(::send)
    }
}

data class PreferencesUiState(
    /** The account's settings, kept on the server, once read. */
    val user: Load<CurrentUser> = Load.Loading,
    /** This device's settings the core plays and downloads by. */
    val device: DeviceSettings? = null,
    /** This device's settings only the app's screens follow. */
    val screen: ScreenSettings = ScreenSettings(),
    /** Auto, Original and the server's ladder, once read; empty while it isn't. */
    val qualities: List<QualityOption> = emptyList(),
    /** Why reading the ladder failed. */
    val qualitiesFailed: String? = null,
    /** The space downloads take and what's free, on a device that keeps them. */
    val storage: DownloadStorage? = null,
    /** Whether this device keeps downloads. */
    val downloads: Boolean = false,
    /** Why the last change wasn't saved, with what Retry sends again. */
    val failure: String? = null,
)

/**
 * A page of preferences, as Playback, Audio, Subtitles, Quality and
 * Downloads show them: the account's, kept on the server for every app the
 * user signs in on, and this device's own. Each change applies at once and
 * says nothing unless it fails, when the page says why, with Retry.
 */
class PreferencesViewModel(
    private val session: KivoSession,
    private val core: KivoClient,
    private val screen: ScreenSettingsStore,
) : ViewModel() {
    private val user = MutableStateFlow<Load<CurrentUser>>(Load.Loading)
    private val extras = MutableStateFlow(PreferencesUiState(downloads = session.downloads != null))
    private val saves = RetryableSave(viewModelScope) { failure -> extras.update { it.copy(failure = failure) } }

    val state: StateFlow<PreferencesUiState> = combine(user, core.settings, screen.values, extras) { user, device, screen, extras ->
        extras.copy(user = user, device = device, screen = screen)
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), extras.value)

    init {
        load()
    }

    /** Reads the account's settings, the server's quality ladder and the space downloads take. */
    fun load() {
        viewModelScope.launch {
            user.value = Load.Loading
            user.value = try {
                Load.Loaded(session.account.currentUser())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(RequestProblem.of(e))
            }
        }
        viewModelScope.launch {
            try {
                val qualities = session.playback.qualityMenu()
                extras.update { it.copy(qualities = qualities, qualitiesFailed = null) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                extras.update { it.copy(qualitiesFailed = sentence(RequestProblem.of(e))) }
            }
        }
        readStorage()
    }

    private fun readStorage() {
        val downloads = session.downloads ?: return
        viewModelScope.launch {
            val storage = try {
                downloads.storage()
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                null
            }
            extras.update { it.copy(storage = storage) }
        }
    }

    fun setAutoplayNext(on: Boolean) = account { session.account.setAutoplayNext(on) }

    fun setRememberTracks(on: Boolean) = account { session.account.setRememberTracks(on) }

    fun setAudioLanguage(language: String?) = account { session.account.setAudioLanguage(language) }

    fun setSubtitleMode(mode: SubtitleMode) = account { session.account.setSubtitleMode(mode) }

    fun setSubtitleLanguage(language: String?) = account { session.account.setSubtitleLanguage(language) }

    fun setMaxAudioChannels(channels: Int) = save { core.setMaxAudioChannels(channels) }

    fun setDialogueBoost(on: Boolean) = save { core.setDialogueBoost(on) }

    fun setLocalQuality(quality: Quality) = save { core.setLocalQuality(quality) }

    fun setRemoteQuality(quality: Quality) = save { core.setRemoteQuality(quality) }

    fun setDownloadQuality(quality: DownloadQuality) = save { core.setDownloadQuality(quality) }

    /** Lets downloads use mobile data, or waits for Wi-Fi: the downloads under way go on under the new rule at once. */
    fun setCellularDownloads(allowed: Boolean) = save { core.setCellularDownloads(allowed) }

    fun setSubtitleSize(size: SubtitleSize) = save { screen.setSubtitleSize(size) }

    fun setSubtitleBackground(background: SubtitleBackground) = save { screen.setSubtitleBackground(background) }

    /** Deletes every download of this server, those under way cancelled. */
    fun deleteAllDownloads() {
        val downloads = session.downloads ?: return
        saves.send {
            downloads.delete(downloads.items.first().map { it.id }).also { if (it is Done.Ok) readStorage() }.problemOrNull()
        }
    }

    fun retry() = saves.retry()

    private fun account(change: suspend () -> Done<CurrentUser>) = saves.send {
        change().also { done -> done.getOrNull()?.let { user.value = Load.Loaded(it) } }.problemOrNull()
    }

    /** Saves a device setting, which throws when it can't. */
    private fun save(change: suspend () -> Unit) = saves.send {
        try {
            change()
            null
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            RequestProblem.of(e)
        }
    }
}

/** A quality as Quality's menu names it, by the core's words. */
fun qualityName(option: QualityOption): String = Display.quality(option, null)
