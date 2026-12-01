package com.mmcdole.kivo.android.mobile.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.mmcdole.kivo.android.mobile.home.shownKinds
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.settings.movedRow
import com.mmcdole.kivo.api.models.HomeRowChange
import com.mmcdole.kivo.api.models.HomeRowInfo
import com.mmcdole.kivo.api.models.Library
import com.mmcdole.kivo.api.models.LibraryChoice
import com.mmcdole.kivo.core.Done
import com.mmcdole.kivo.core.Load
import com.mmcdole.kivo.core.ProblemCode
import com.mmcdole.kivo.core.RequestProblem
import com.mmcdole.kivo.core.answer
import com.mmcdole.kivo.core.session.KivoSession
import com.mmcdole.kivo.core.session.SignedInDevice
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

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

    init {
        load()
    }

    fun load() {
        viewModelScope.launch {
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
 * [MINIMUM_LENGTH] characters, and whether to sign out the user's other
 * browsers and apps. This app stays signed in.
 */
class ChangePasswordViewModel(private val session: KivoSession) : ViewModel() {
    private val mutableState = MutableStateFlow(ChangePasswordUiState())
    val state: StateFlow<ChangePasswordUiState> = mutableState.asStateFlow()

    fun change(current: String, password: String, signOutOthers: Boolean) {
        if (current.isEmpty() || password.length < MINIMUM_LENGTH || state.value.changing) return
        mutableState.value = ChangePasswordUiState(changing = true)
        viewModelScope.launch {
            mutableState.value = when (val done = session.account.changePassword(current, password, signOutOthers)) {
                is Done.Ok -> ChangePasswordUiState(changed = true)
                is Done.Failed -> {
                    val problem = done.problem
                    val code = problem.knownCode
                    // A wrong current password is the server's refusal of the password, never of the session.
                    if (code == ProblemCode.WrongPassword || code == ProblemCode.InvalidCredentials || problem is RequestProblem.SignedOut || (problem as? RequestProblem.Refused)?.status == 401) {
                        ChangePasswordUiState(wrongPassword = true)
                    } else {
                        ChangePasswordUiState(failure = sentence(problem))
                    }
                }
            }
        }
    }

    /** The current password was changed, so it may be right now. */
    fun edited() = mutableState.update { it.copy(wrongPassword = false) }

    companion object {
        const val MINIMUM_LENGTH = 8
    }
}

data class HomeSettingsUiState(
    /** Every row of Home, in order, shown or not. */
    val rows: List<HomeRowInfo> = emptyList(),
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

    private val saves = RetryableSave(viewModelScope) { failure -> mutableState.update { it.copy(failure = failure) } }
    private var readingRows: Job? = null

    init {
        loadRows()
    }

    /** Reads Home's rows, and again as they change. */
    fun loadRows() {
        readingRows?.cancel()
        mutableState.update { it.copy(rowsFailure = null) }
        readingRows = viewModelScope.launch {
            session.library.homeRows().collect { load ->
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
    fun resetHome() = saves.send {
        session.library.resetHomeRows().also { done -> done.getOrNull()?.let { rows -> mutableState.update { it.copy(rows = rows) } } }.problemOrNull()
    }

    fun retry() = saves.retry()

    private fun changeRows(transform: (List<HomeRowInfo>) -> List<HomeRowInfo>) {
        val after = transform(state.value.rows)
        mutableState.update { it.copy(rows = after) }
        saves.send { session.library.setHomeRows(after.map { HomeRowChange(it.id, it.shown) }).problemOrNull() }
    }
}

data class LibrariesUiState(
    /** Every library the user sees, in their order. */
    val libraries: List<Library> = emptyList(),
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

    private val saves = RetryableSave(viewModelScope) { failure -> mutableState.update { it.copy(failure = failure) } }

    init {
        viewModelScope.launch {
            val libraries = session.library.libraries().answer().orEmpty()
            mutableState.update { it.copy(libraries = libraries) }
        }
    }

    fun pin(id: String, pinned: Boolean) = change { all -> all.map { if (it.id == id) it.copy(pinned = pinned) else it } }

    /** Moves the library [id] up ([by] -1) or down (1). */
    fun move(id: String, by: Int) = change { all -> moved(all, all.indexOfFirst { it.id == id }, by) }

    fun retry() = saves.retry()

    private fun change(transform: (List<Library>) -> List<Library>) {
        val after = transform(state.value.libraries)
        mutableState.update { it.copy(libraries = after) }
        saves.send { session.account.setLibraries(after.map { LibraryChoice(it.id, it.pinned) }).problemOrNull() }
    }
}

/** [all] with the item at [from] swapped with its neighbour up ([by] -1) or down (1); [all] itself past either end. */
private fun <T> moved(all: List<T>, from: Int, by: Int): List<T> {
    val to = from + by
    return if (from < 0 || to !in all.indices) all else all.toMutableList().apply { add(to, removeAt(from)) }
}
