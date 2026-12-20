package com.mmcdole.kivo.android.mobile.downloads

import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.quietly
import watch.kivo.player.api.models.DownloadEstimate
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.Load
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.downloads.DownloadItem
import watch.kivo.player.core.downloads.downloadProblem
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.session.EpisodeDownloadResult
import watch.kivo.player.core.session.EpisodePlan
import watch.kivo.player.core.session.SessionDownloads
import watch.kivo.player.core.settings.DownloadQuality
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/** What a page's Download button downloads: a work, with the version and tracks chosen on its page; a book its original. */
data class DownloadTarget(val choice: PlayChoice, val pageKind: WorkKind)

/** A null season means the whole series. The plan updates while the sheet is open. */
data class EpisodesSheet(val season: WorkSummary?, val plan: EpisodePlan? = null)

data class DownloadProblem(val message: String, val batch: EpisodeDownloadResult? = null)

data class DownloadUiState(
    /** The page's work's download, once asked for. */
    val item: DownloadItem? = null,
    /** The button waits while the work or a batch of episodes is being requested. */
    val asking: Boolean = false,
    /** What downloading it would be at each quality, once the server says. */
    val estimate: DownloadEstimate? = null,
    /** The download quality setting, which a tap downloads at. */
    val setting: DownloadQuality? = null,
    val episodes: EpisodesSheet? = null,
    /** Why the last download couldn't start, until it's seen. */
    val problem: DownloadProblem? = null,
)

/**
 * A work's download for its page's view model: where its download is, what
 * each quality would come to, and downloading it, pausing, resuming,
 * retrying or removing it; and a season's or series' episodes at once. Each
 * runs on [scope]; a failure says why ([DownloadUiState.problem]).
 */
@OptIn(ExperimentalCoroutinesApi::class)
class WorkDownloads(
    private val downloads: SessionDownloads,
    target: Flow<DownloadTarget?>,
    setting: Flow<DownloadQuality?>,
    private val scope: CoroutineScope,
) {
    private val targets = target.distinctUntilChanged().stateIn(scope, SharingStarted.Eagerly, null)
    private val sheet = MutableStateFlow<EpisodesSheet?>(null)
    private var planning: Job? = null
    private val submitting = MutableStateFlow(false)
    private val problem = MutableStateFlow<DownloadProblem?>(null)

    private val estimate: Flow<DownloadEstimate?> = targets.flatMapLatest { t ->
        if (t == null || t.pageKind == WorkKind.Series) {
            flowOf(null)
        } else {
            flow {
                emit(null)
                emit(quietly { downloads.estimates(listOf(t.choice)).firstOrNull() })
            }
        }
    }

    private val item = combine(downloads.items, targets) { items, t -> t?.let { items.firstOrNull { it.workId == t.choice.workId } } }
    private val asking = combine(downloads.asking, targets, submitting) { asking, t, batch ->
        batch || (t != null && t.choice.workId in asking)
    }

    val state: StateFlow<DownloadUiState> = combine(
        combine(item, asking, estimate, ::Triple),
        setting,
        sheet,
        problem,
    ) { (item, asking, estimate), setting, sheet, problem ->
        DownloadUiState(item, asking, estimate, setting, sheet, problem)
    }.stateIn(scope, SharingStarted.WhileSubscribed(5_000), DownloadUiState())

    /** Downloads the page's work at [quality], or the setting's when null; a book downloads its original. */
    fun download(quality: DownloadQuality? = null) {
        val t = targets.value ?: return
        act {
            Display.downloadProblem(
                if (t.pageKind == WorkKind.Book) downloads.download(PlayChoice(t.choice.workId), DownloadQuality.Original) else downloads.download(t.choice, quality),
            )
        }
    }

    fun pause() = state.value.item?.let { act { downloads.pause(it.id).problemOrNull()?.let(::sentence) } }

    fun resume() = state.value.item?.let { act { downloads.resume(it.id).problemOrNull()?.let(::sentence) } }

    fun retry() = state.value.item?.let { act { Display.downloadProblem(downloads.retry(it.id)) } }

    fun remove() = state.value.item?.let { act { downloads.delete(it.id).problemOrNull()?.let(::sentence) } }

    /** Opens the episodes sheet for [seasons]' episodes, [season] naming the one season or null for the whole series. */
    fun chooseEpisodes(season: WorkSummary?, seasons: List<WorkSummary>) {
        if (submitting.value) return
        planning?.cancel()
        sheet.value = EpisodesSheet(season)
        val ids = season?.let { listOf(it.id) } ?: seasons.map { it.id }
        planning = scope.launch {
            downloads.episodePlan(ids).collect { load ->
                ensureActive()
                when (load) {
                    Load.Loading -> sheet.value = EpisodesSheet(season)
                    is Load.Loaded -> sheet.value = EpisodesSheet(season, load.value)
                    is Load.Failed -> {
                        sheet.value = null
                        problem.value = DownloadProblem(sentence(load.problem))
                    }
                }
            }
        }
    }

    fun downloadEpisodes(quality: DownloadQuality) {
        val plan = sheet.value?.plan ?: return
        if (plan.options.none { it.quality == quality }) return
        if (!submitting.compareAndSet(false, true)) return
        closeEpisodes()
        scope.launch {
            try {
                val result = downloads.downloadEpisodes(plan, quality)
                val message = result.problem?.let { Display.downloadProblem(it) } ?: return@launch
                problem.value = DownloadProblem(message, result)
            } finally {
                submitting.value = false
            }
        }
    }

    fun closeEpisodes() {
        planning?.cancel()
        planning = null
        sheet.value = null
    }

    fun problemSeen() {
        problem.value = null
    }

    /** Runs [call], showing the problem it words, when there's one. */
    private fun act(call: suspend () -> String?) {
        scope.launch { call()?.let { problem.value = DownloadProblem(it) } }
    }
}
