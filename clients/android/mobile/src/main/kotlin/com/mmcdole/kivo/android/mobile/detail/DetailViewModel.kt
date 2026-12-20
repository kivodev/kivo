package com.mmcdole.kivo.android.mobile.detail

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.mmcdole.kivo.android.mobile.downloads.DownloadTarget
import com.mmcdole.kivo.android.mobile.downloads.DownloadUiState
import com.mmcdole.kivo.android.mobile.downloads.WorkDownloads
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.catalog.SeasonRef
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.session.KivoSession
import watch.kivo.player.core.session.WorkPage
import watch.kivo.player.core.session.WorkPageState
import watch.kivo.player.core.settings.DownloadQuality
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn

data class DetailUiState(
    val page: WorkPageState,
    /** The work's download, and a season's or series' episodes to download; null on a device that keeps none. */
    val download: DownloadUiState? = null,
) {
    /**
     * Why the server refused the work's page, as for a work it no longer
     * has, while what was known of the work shows: under its title, with Retry.
     */
    val refusal: RequestProblem? = page.problem?.takeIf { page.head != null && page.work == null && it !is RequestProblem.Unreachable }
}

/**
 * A work's page: the core's [page], open on the season [openOn] names, as
 * Go to series asks, and on a device that keeps downloads, the work's
 * download, at the download quality [setting] unless another is chosen.
 */
class DetailViewModel(
    session: KivoSession,
    id: String,
    openOn: SeasonRef? = null,
    setting: Flow<DownloadQuality?> = flowOf(null),
) : ViewModel() {
    val page: WorkPage = session.library.workPage(id, openOn = openOn)

    val workActions = session.workActions

    /** The server's name, for a page that can't reach it. */
    val serverName: String = session.savedServer.value.name

    /** Series offer Next Up directly alongside the season and series pickers. */
    val downloads: WorkDownloads? = session.downloads?.let { downloads ->
        val target = page.state.map { state ->
            val work = state.work ?: return@map null
            when (work.kind) {
                WorkKind.Season -> null
                WorkKind.Series -> work.series?.nextUp?.let { DownloadTarget(PlayChoice(it.id), work.kind) }
                else -> DownloadTarget(state.choice, work.kind)
            }
        }
        WorkDownloads(downloads, target, setting, viewModelScope)
    }

    val state: StateFlow<DetailUiState> = combine(page.state, downloads?.state ?: flowOf(null), ::DetailUiState)
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), DetailUiState(page.state.value))

    fun setPlayed(work: WorkSummary, played: Boolean) = workActions.setPlayed(work.id, played)

    /** Adds [work] to My List or takes it off; the live event redraws the page. */
    fun setOnMyList(work: WorkSummary, on: Boolean) {
        page.state.value.myListId?.let { workActions.setOnList(it, work.id, on) }
    }

    override fun onCleared() {
        page.close()
    }
}
