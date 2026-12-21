package com.mmcdole.kivo.android.mobile.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.settings.ScreenSettings
import com.mmcdole.kivo.android.settings.ScreenSettingsStore
import com.mmcdole.kivo.android.settings.SubtitleBackground
import com.mmcdole.kivo.android.settings.SubtitleSize
import watch.kivo.player.api.models.CurrentUser
import com.mmcdole.kivo.android.mobile.home.shownKinds
import com.mmcdole.kivo.android.settings.moved
import com.mmcdole.kivo.android.settings.movedRow
import watch.kivo.player.api.models.HomeRowChange
import watch.kivo.player.api.models.HomeLayoutRow
import watch.kivo.player.api.models.Library
import watch.kivo.player.api.models.LibraryLayoutItem
import watch.kivo.player.api.models.SubtitleMode
import watch.kivo.player.core.Done
import watch.kivo.player.core.Load
import watch.kivo.player.core.ProblemCode
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.quality
import watch.kivo.player.core.downloads.DownloadStorage
import watch.kivo.player.core.session.KivoClient
import watch.kivo.player.core.session.KivoSession
import watch.kivo.player.core.session.SessionAccount
import watch.kivo.player.core.session.SignedInDevice
import watch.kivo.player.core.settings.DeviceSettings
import watch.kivo.player.core.settings.DownloadQuality
import watch.kivo.player.core.settings.Quality
import watch.kivo.player.core.settings.QualityOption
import watch.kivo.player.core.settings.VolumeBoost
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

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
    private val loadAccount: Boolean = true,
    private val loadQualities: Boolean = true,
    private val loadStorage: Boolean = true,
) : ViewModel() {
    private val user = MutableStateFlow<Load<CurrentUser>>(Load.Loading)
    private val extras = MutableStateFlow(PreferencesUiState(downloads = session.downloads != null))
    private var retry: (() -> Unit)? = null
    private var userJob: Job? = null
    private var qualitiesJob: Job? = null
    private var storageJob: Job? = null

    val state: StateFlow<PreferencesUiState> = combine(user, core.settings, screen.values, extras) { user, device, screen, extras ->
        extras.copy(user = user, device = device, screen = screen)
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), extras.value)

    init {
        load()
    }

    /** Reads whichever server and storage details this page displays. */
    fun load() {
        if (loadAccount) {
            userJob?.cancel()
            userJob = viewModelScope.launch {
                user.value = Load.Loading
                user.value = try {
                    Load.Loaded(session.account.currentUser())
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    Load.Failed(RequestProblem.of(e))
                }
            }
        }
        if (loadQualities) {
            qualitiesJob?.cancel()
            qualitiesJob = viewModelScope.launch {
                extras.update { it.copy(qualitiesFailed = null) }
                try {
                    val qualities = session.playback.qualityMenu()
                    extras.update { it.copy(qualities = qualities, qualitiesFailed = null) }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    extras.update { it.copy(qualitiesFailed = sentence(RequestProblem.of(e))) }
                }
            }
        }
        if (loadStorage) readStorage()
    }

    private fun readStorage() {
        val downloads = session.downloads ?: return
        storageJob?.cancel()
        storageJob = viewModelScope.launch {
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

    fun setBookVolumeBoost(boost: VolumeBoost) = save { core.setBookVolumeBoost(boost) }

    fun setLocalQuality(quality: Quality) = save { core.setLocalQuality(quality) }

    fun setRemoteQuality(quality: Quality) = save { core.setRemoteQuality(quality) }

    fun setDownloadQuality(quality: DownloadQuality) = save { core.setDownloadQuality(quality) }

    /** Lets downloads use mobile data, or waits for Wi-Fi: the downloads under way go on under the new rule at once. */
    fun setCellularDownloads(allowed: Boolean) = save { core.setCellularDownloads(allowed) }

    fun setSubtitleSize(size: SubtitleSize) = save { screen.setSubtitleSize(size) }

    fun setSubtitleBackground(background: SubtitleBackground) = save { screen.setSubtitleBackground(background) }

    fun removeDownloads(deviceWide: Boolean) {
        val downloads = session.downloads ?: return
        report {
            val result = if (deviceWide) core.clearDeviceDownloads() else downloads.removeAll()
            readStorage()
            result.problemOrNull()
        }
    }

    fun retry() {
        retry?.invoke()
    }

    private fun account(change: suspend () -> Done<CurrentUser>) = report {
        change().also { done -> done.getOrNull()?.let { user.value = Load.Loaded(it) } }.problemOrNull()
    }

    /** Saves a device setting, which throws when it can't. */
    private fun save(change: suspend () -> Unit) = report {
        try {
            change()
            null
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            RequestProblem.of(e)
        }
    }

    /** Makes [change], keeping it for Retry, and says why when it fails. */
    private fun report(change: suspend () -> RequestProblem?) {
        retry = { report(change) }
        extras.update { it.copy(failure = null) }
        viewModelScope.launch {
            val problem = change()
            extras.update { it.copy(failure = problem?.let(::sentence)) }
        }
    }
}

data class SessionsUiState(
    val sessions: Load<List<SignedInDevice>> = Load.Loading,
    /** The session whose sign-out failed, and why. */
    val failure: Pair<String?, String>? = null,
)

/**
 * Signed-in devices: the user's sessions, one for each browser and app
 * they're signed in on, most recently used first, each signing out, and
 * signing out everywhere else; [signOutHere] signs this app out.
 */
class SessionsViewModel(private val session: KivoSession, private val signOutHere: () -> Unit) : ViewModel() {
    private val mutableState = MutableStateFlow(SessionsUiState())
    val state: StateFlow<SessionsUiState> = mutableState.asStateFlow()
    private var reading: Job? = null

    init {
        load()
    }

    fun load() {
        reading?.cancel()
        if (mutableState.value.sessions is Load.Failed) {
            mutableState.update { it.copy(sessions = Load.Loading) }
        }
        reading = viewModelScope.launch {
            mutableState.update {
                it.copy(
                    sessions = try {
                        Load.Loaded(session.account.sessions())
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Exception) {
                        Load.Failed(RequestProblem.of(e))
                    },
                )
            }
        }
    }

    /** Signs [device] out: this app goes to sign-in, another has to sign in again. */
    fun signOut(device: SignedInDevice) {
        if (device.current) {
            signOutHere()
            return
        }
        act(device.id) { session.account.signOutSession(device.id) }
    }

    fun signOutEverywhereElse() = act(null) { session.account.signOutEverywhereElse() }

    private fun act(id: String?, call: suspend () -> Done<Unit>) {
        viewModelScope.launch {
            when (val done = call()) {
                is Done.Ok -> {
                    mutableState.update { it.copy(failure = null) }
                    load()
                }
                is Done.Failed -> mutableState.update { it.copy(failure = id to sentence(done.problem)) }
            }
        }
    }
}

data class ChangePasswordUiState(
    val changing: Boolean = false,
    /** The current password given isn't the user's. */
    val wrongPassword: Boolean = false,
    val failure: String? = null,
    /** Changed: the page closes. */
    val changed: Boolean = false,
)

/**
 * Change password: the current password and a new one of at least
 * [SessionAccount.MIN_PASSWORD_LENGTH] characters, and whether to sign out the user's other
 * browsers and apps. This app stays signed in.
 */
class ChangePasswordViewModel(private val session: KivoSession) : ViewModel() {
    private val mutableState = MutableStateFlow(ChangePasswordUiState())
    val state: StateFlow<ChangePasswordUiState> = mutableState.asStateFlow()

    fun change(current: String, password: String, signOutOthers: Boolean) {
        if (current.isEmpty() || password.length < SessionAccount.MIN_PASSWORD_LENGTH || state.value.changing) return
        mutableState.value = ChangePasswordUiState(changing = true)
        viewModelScope.launch {
            mutableState.value = when (val done = session.account.changePassword(current, password, signOutOthers)) {
                is Done.Ok -> ChangePasswordUiState(changed = true)
                is Done.Failed -> if (done.problem.knownCode == ProblemCode.WrongPassword) {
                    ChangePasswordUiState(wrongPassword = true)
                } else {
                    ChangePasswordUiState(failure = sentence(done.problem))
                }
            }
        }
    }

    /** The current password was changed, so it may be right now. */
    fun edited() = mutableState.update { it.copy(wrongPassword = false) }
}

data class HomeSettingsUiState(
    /** Every row of Home, in order, shown or not. */
    val rows: List<HomeLayoutRow> = emptyList(),
    /** Why the rows couldn't be read, if they couldn't. */
    val rowsFailure: String? = null,
    val failure: String? = null,
)

/**
 * Home: its rows in order, each shown or not; the same server settings the
 * TV and iPhone show. Each change is sent at once; a refused one says why,
 * with Retry.
 */
class HomeSettingsViewModel(private val session: KivoSession) : ViewModel() {
    private val mutableState = MutableStateFlow(HomeSettingsUiState())
    val state: StateFlow<HomeSettingsUiState> = mutableState.asStateFlow()

    /** Sends the last change again, for Retry. */
    private var retrying: (suspend () -> RequestProblem?)? = null

    private var readingRows: Job? = null

    init {
        loadRows()
    }

    /** Reads Home's rows, and again as they change. */
    fun loadRows() {
        readingRows?.cancel()
        mutableState.update { it.copy(rowsFailure = null) }
        readingRows = viewModelScope.launch {
            session.home.rows().collect { load ->
                when (load) {
                    Load.Loading -> Unit
                    is Load.Failed -> mutableState.update { it.copy(rowsFailure = sentence(load.problem)) }
                    is Load.Loaded -> mutableState.update { it.copy(rows = load.value, rowsFailure = null) }
                }
            }
        }
    }

    fun show(id: String, shown: Boolean) = changeRows { rows -> rows.map { if (it.id == id) it.copy(shown = shown) else it } }

    /** Moves the row [id] up ([by] -1) or down (1) past the next one listed, the others staying where they are. */
    fun moveRow(id: String, by: Int) = changeRows { rows -> movedRow(rows, rows.filter { it.kind in shownKinds }, id, by) }

    /** Clears Home's order and hidden rows, and shows the layout as the server has it. */
    fun resetHome() = send {
        session.home.resetRows().also { done -> done.getOrNull()?.let { rows -> mutableState.update { it.copy(rows = rows) } } }.problemOrNull()
    }

    fun retry() {
        val again = retrying ?: return
        send(again)
    }

    private fun changeRows(transform: (List<HomeLayoutRow>) -> List<HomeLayoutRow>) {
        val after = transform(state.value.rows)
        mutableState.update { it.copy(rows = after) }
        send { session.home.setRows(after.map { HomeRowChange(it.id, it.shown) }).problemOrNull() }
    }

    private fun send(call: suspend () -> RequestProblem?) {
        retrying = call
        mutableState.update { it.copy(failure = null) }
        viewModelScope.launch {
            val problem = call()
            mutableState.update { it.copy(failure = problem?.let(::sentence)) }
        }
    }
}

data class LibrariesUiState(
    /** Every library the user sees, in their order. */
    val libraries: List<Library> = emptyList(),
    /** Why the libraries couldn't be read, if they couldn't. */
    val librariesFailure: String? = null,
    val failure: String? = null,
)

/**
 * Libraries: every library the user sees, in their order, each pinned or
 * not; the same server settings the TV and iPhone show. Pinned libraries
 * are in the sidebar. Each change is sent at once; a refused one says why,
 * with Retry.
 */
class LibrariesSettingsViewModel(private val session: KivoSession) : ViewModel() {
    private val mutableState = MutableStateFlow(LibrariesUiState())
    val state: StateFlow<LibrariesUiState> = mutableState.asStateFlow()

    /** Sends the last change again, for Retry. */
    private var retrying: (suspend () -> RequestProblem?)? = null

    private var reading: Job? = null

    init {
        load()
    }

    /** Reads the libraries, and again as they change. */
    fun load() {
        reading?.cancel()
        mutableState.update { it.copy(librariesFailure = null) }
        reading = viewModelScope.launch {
            session.library.libraries().collect { load ->
                when (load) {
                    Load.Loading -> Unit
                    is Load.Failed -> mutableState.update { it.copy(librariesFailure = sentence(load.problem)) }
                    is Load.Loaded -> mutableState.update { it.copy(libraries = load.value, librariesFailure = null) }
                }
            }
        }
    }

    fun pin(id: String, pinned: Boolean) = change { all -> all.map { if (it.id == id) it.copy(pinned = pinned) else it } }

    /** Moves the library [id] up ([by] -1) or down (1). */
    fun move(id: String, by: Int) = change { all -> all.moved(by = by) { it.id == id } }

    fun retry() {
        val again = retrying ?: return
        send(again)
    }

    private fun change(transform: (List<Library>) -> List<Library>) {
        val after = transform(state.value.libraries)
        mutableState.update { it.copy(libraries = after) }
        send { session.account.setLibraryLayout(after.map { LibraryLayoutItem(it.id, it.pinned) }).problemOrNull() }
    }

    private fun send(call: suspend () -> RequestProblem?) {
        retrying = call
        mutableState.update { it.copy(failure = null) }
        viewModelScope.launch {
            val problem = call()
            mutableState.update { it.copy(failure = problem?.let(::sentence)) }
        }
    }
}

/** A quality as Quality's menu names it, by the core's words. */
fun qualityName(option: QualityOption): String = Display.quality(option, null)
