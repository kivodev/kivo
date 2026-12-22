package watch.kivo.player.core.session

import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.api.models.SeriesTrackPreferencesUpdate
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.core.Load
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.done
import watch.kivo.player.core.catalog.SeasonRef
import watch.kivo.player.core.catalog.Seasons
import watch.kivo.player.core.catalog.summary
import watch.kivo.player.core.player.PlayChoice
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * A work's page behind its screen ([SessionLibrary.workPage]): the work,
 * shown at once from its card or what the session read of it, then as
 * read; a series' or an episode's series' seasons, the one open and its
 * episodes; the play choices; and whether it's on My List. Every read follows
 * the live events, so a change made through [KivoSession.workActions] shows
 * once the server has it.
 *
 * A season's page is its series', open on that season: one known as a
 * season reads its series at once, and one that isn't reads the season,
 * then its series. A series opens on the season [openOn] names, else on the
 * season holding Next Up, and stays on the season it opened on, or the one
 * chosen, as Next Up moves. An episode opens on its own season.
 *
 * Called on the main thread, as the core's work runs; [close] it when the
 * screen goes.
 */
class WorkPage internal constructor(
    id: String,
    card: WorkSummary?,
    openOn: SeasonRef?,
    private val source: WorkPageSource,
    private val sessionScope: CoroutineScope,
) {
    private val scope = CoroutineScope(sessionScope.coroutineContext + SupervisorJob(sessionScope.coroutineContext[Job]))
    private val trackUpdates = Mutex()

    /** The work whose page is read: a season's series. */
    private var target: String

    /** The season asked for, by Go to series or by opening a season. */
    private var asked: SeasonRef? = openOn

    private var workRead: Job? = null
    private var seasonsRead: Pair<String, Job>? = null
    private var episodesRead: Pair<String, Job>? = null

    private val mutableState: MutableStateFlow<WorkPageState>

    /** The page as its screen shows it. */
    val state: StateFlow<WorkPageState>

    init {
        val seed = card ?: source.known(id)
        val season = seed?.season
        target = season?.seriesId ?: id
        if (seed != null && season != null) asked = SeasonRef(seed.id, season.number)
        val head = if (seed != null && season != null) seriesOf(seed) else seed
        mutableState = MutableStateFlow(
            WorkPageState(
                head = head,
                work = null,
                problem = null,
                seasons = null,
                selectedSeason = null,
                episodes = null,
                choice = PlayChoice(target),
                myListId = null,
            ),
        )
        state = mutableState.asStateFlow()
        readWork()
        // What's known says which reads the page needs, so they start beside the work's.
        if (head?.kind == WorkKind.Series) readSeasons(target)
        head?.episode?.let(::readSeasonsOf)
        asked?.id?.let(::readEpisodes)
        this.scope.launch { source.myListId.collect { listId -> show { it.copy(myListId = listId) } } }
    }

    /** Opens the season [id], which then stays open. */
    fun chooseSeason(id: String) {
        reopen(chosen = id)
    }

    /** Plays the version [id]: its tracks are its own, so the track choices go back to the server's. */
    fun chooseVersion(id: String) = show { it.copy(choice = PlayChoice(it.choice.workId, versionId = id)) }

    /** A null choice restores Automatic for just this kind of track. */
    fun chooseAudio(id: String?) {
        show { it.copy(choice = it.choice.copy(audioTrackId = id)) }
        saveTracks(SeriesTrackPreferencesUpdate(audioTrackId = id ?: "automatic"))
    }

    /** Subtitles off is an explicit choice, distinct from Automatic. */
    fun chooseSubtitle(id: String?) {
        show { it.copy(choice = it.choice.copy(subtitleTrackId = id)) }
        saveTracks(SeriesTrackPreferencesUpdate(subtitleTrackId = id ?: "automatic"))
    }

    // A pick works immediately for Play, even offline. Save episode preferences in tap order,
    // including when the user leaves for playback before the write finishes.
    private fun saveTracks(update: SeriesTrackPreferencesUpdate) {
        val work = state.value.work ?: return
        if (work.rememberSeriesTracks != true) return
        sessionScope.launch {
            trackUpdates.withLock {
                val saved = done { source.saveTracks(work.id, update) }.getOrNull() ?: return@withLock
                // The series remembers a language, but this play needs the exact track (e.g. commentary).
                show { it.copy(work = saved) }
            }
        }
    }

    /** Asks the server again now, and reads again what failed, keeping what's shown meanwhile. */
    fun retry() {
        source.retryNow()
        readWork()
        seasonsRead?.let { (id, job) -> job.cancel(); seasonsRead = null; readSeasons(id) }
        episodesRead?.let { (id, job) -> job.cancel(); episodesRead = null; readEpisodes(id) }
    }

    /** Stops reading: the screen is gone. */
    fun close() {
        scope.cancel()
    }

    private fun show(change: (WorkPageState) -> WorkPageState) {
        mutableState.value = change(mutableState.value)
    }

    private fun readWork() {
        workRead?.cancel()
        val id = target
        workRead = scope.launch {
            source.work(id).collect { load ->
                when (load) {
                    is Load.Loaded -> read(load.value)
                    is Load.Failed -> {
                        show { it.copy(problem = load.problem) }
                        reopen()
                    }
                    Load.Loading -> Unit
                }
            }
        }
    }

    private fun read(work: WorkDetail) {
        val season = work.season
        if (work.kind == WorkKind.Season && season != null) {
            // Read without its card: its series' page, open on it.
            asked = SeasonRef(work.id, season.number)
            target = season.seriesId
            show { it.copy(head = seriesOf(work.summary()), choice = PlayChoice(target)) }
            readSeasons(target)
            readEpisodes(work.id)
            readWork()
            return
        }
        show { it.copy(head = work.summary(), work = work, problem = null) }
        when (work.kind) {
            WorkKind.Series -> readSeasons(work.id)
            WorkKind.Episode -> work.episode?.let(::readSeasonsOf)
            else -> Unit
        }
        reopen()
    }

    /** An episode's series' seasons, open on its own, whose episodes are read beside them. */
    private fun readSeasonsOf(episode: EpisodeInfo) {
        if (asked == null) asked = SeasonRef(episode.seasonId, episode.seasonNumber)
        if (state.value.selectedSeason == null) episode.seasonId?.let(::readEpisodes)
        readSeasons(episode.seriesId)
    }

    private fun readSeasons(seriesId: String) {
        if (seasonsRead?.first == seriesId) return
        seasonsRead?.second?.cancel()
        if (state.value.seasons == null) show { it.copy(seasons = Load.Loading) }
        seasonsRead = seriesId to scope.launch {
            source.children(seriesId).collect { load ->
                if (load == Load.Loading) return@collect
                if (load is Load.Loaded) reopen(load) else show { it.copy(seasons = load) }
            }
        }
    }

    /** Publish the season list, selection and surviving episodes together. */
    private fun reopen(
        seasons: Load<List<WorkSummary>>? = state.value.seasons,
        chosen: String? = state.value.selectedSeason?.id,
    ) {
        val now = state.value
        val available = seasons?.getOrNull() ?: return
        val selected = available.firstOrNull { it.id == chosen }
            ?: Seasons.openSeason(available, asked, now.work?.series?.nextUp?.episode, seriesRead = now.work != null || now.problem != null)
        // Keep previous rows during a switch, but discard removed seasons and other seasons' errors.
        val episodes = now.episodes?.takeIf { row ->
            row.seasonId == selected?.id || (row.items != null && available.any { it.id == row.seasonId })
        }
        show { it.copy(seasons = seasons, selectedSeason = selected, episodes = episodes) }
        if (selected == null) {
            episodesRead?.second?.cancel()
            episodesRead = null
        } else {
            readEpisodes(selected.id)
        }
    }

    private fun readEpisodes(seasonId: String) {
        if (state.value.episodes == null) show { it.copy(episodes = SeasonEpisodes(seasonId)) }
        if (episodesRead?.first == seasonId) return
        episodesRead?.second?.cancel()
        episodesRead = seasonId to scope.launch {
            source.children(seasonId).collect { load ->
                if (load != Load.Loading) {
                    val episodes = SeasonEpisodes(seasonId, load.getOrNull(), load.problemOrNull())
                    show { it.copy(episodes = episodes) }
                }
            }
        }
    }

    /**
     * A season's series, as known, else as much as the season's card says
     * of it: its title, and the season's backdrop and logo, which are its
     * series' where it has none of its own.
     */
    private fun seriesOf(season: WorkSummary): WorkSummary {
        val info = season.season ?: return season
        return source.known(info.seriesId) ?: WorkSummary(
            id = info.seriesId,
            kind = WorkKind.Series,
            title = info.seriesTitle,
            matchState = season.matchState,
            available = season.available,
            images = WorkImages(backdrop = season.images.backdrop, logo = season.images.logo),
            contentRating = season.contentRating,
            libraryId = season.libraryId,
        )
    }
}

/**
 * A work's page as its screen shows it ([WorkPage.state]). A season's page
 * is its series', open on that season.
 */
@ConsistentCopyVisibility
data class WorkPageState internal constructor(
    /** What shows of the work at once: as read, else as its card or the session knew it; null while nothing is known. */
    val head: WorkSummary?,
    /** The work's page, once read. */
    val work: WorkDetail?,
    /** Why the page couldn't be read when it last tried; null once it is. */
    val problem: RequestProblem?,
    /** A series' seasons, or an episode's series', as the server orders them; null for any other work. */
    val seasons: Load<List<WorkSummary>>?,
    /** The picker's selection, even while its episodes load. */
    val selectedSeason: WorkSummary?,
    /** The episode rows on a series or episode page. */
    val episodes: SeasonEpisodes?,
    /** The work with the version and tracks chosen here for its next play. */
    val choice: PlayChoice,
    /** My List's ID, once the lists are read. */
    val myListId: String?,
) {
    /** The season to name above the rows and target with season actions. */
    val displayedSeason: WorkSummary?
        get() {
            val id = episodes?.seasonId ?: selectedSeason?.id ?: return null
            return seasons?.getOrNull()?.firstOrNull { it.id == id }
        }

    /** Whether the work is on My List, once its page and the lists are read. */
    val onMyList: Boolean = myListId != null && work?.listIds?.contains(myListId) == true

    /** Whether the work is marked played. */
    val played: Boolean = head?.userState?.played == true
}

/** A season's rows and their owner. Both items and problem are null during the initial read. */
@ConsistentCopyVisibility
data class SeasonEpisodes internal constructor(
    val seasonId: String,
    val items: List<WorkSummary>? = null,
    val problem: RequestProblem? = null,
)

/** The session operations used by a [WorkPage]. */
internal class WorkPageSource(
    val work: (String) -> Flow<Load<WorkDetail>>,
    val children: (String) -> Flow<Load<List<WorkSummary>>>,
    val known: (String) -> WorkSummary?,
    val myListId: Flow<String?>,
    val retryNow: () -> Unit,
    val saveTracks: suspend (String, SeriesTrackPreferencesUpdate) -> WorkDetail,
)
