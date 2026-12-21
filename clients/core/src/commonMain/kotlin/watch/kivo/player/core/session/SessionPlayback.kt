package watch.kivo.player.core.session

import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import co.touchlab.skie.configuration.annotations.DefaultArgumentInterop
import io.ktor.client.call.body
import io.ktor.client.request.get
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import watch.kivo.player.api.apis.PlaysApi
import watch.kivo.player.api.check
import watch.kivo.player.api.models.FileSubtitleAdd
import watch.kivo.player.api.models.PlayCreate
import watch.kivo.player.api.models.PlayFallbackRequest
import watch.kivo.player.api.models.PlayHeartbeat
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayStop
import watch.kivo.player.api.models.PlaybackPreferencesUpdate
import watch.kivo.player.api.models.PreviewManifest
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.api.models.SubtitleResult
import watch.kivo.player.api.models.Track
import watch.kivo.player.api.models.Version
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.result
import watch.kivo.player.core.Load
import watch.kivo.player.core.catalog.subtitleSearchFile
import watch.kivo.player.core.player.PlayChoice
import watch.kivo.player.core.player.PlaySource
import watch.kivo.player.core.player.PlayerEngine
import watch.kivo.player.core.player.PlayerStatus
import watch.kivo.player.core.player.ProgressConflict
import watch.kivo.player.core.player.conflict
import watch.kivo.player.core.quietly
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.server.Reachability
import watch.kivo.player.core.settings.DeviceSettings
import watch.kivo.player.core.settings.QualityOption
import watch.kivo.player.core.settings.qualityMenu

/**
 * Playing on this device ([KivoSession.playback]): the video player and the
 * book player, each started with this device's settings, the server's
 * quality ladder, and the subtitle search the player offers.
 */
class SessionPlayback internal constructor(private val session: KivoSession) {
    private val connection = session.connection
    private val core = session.core

    /**
     * A work for the player: as it was downloaded at once, when it's
     * downloaded, so it shows without the server; then the server's, as
     * it answers and as it changes.
     */
    internal fun playableWork(id: String): Flow<Load<WorkDetail>> = flow {
        core.downloads?.storedWork(id)?.let { emit(Load.Loaded(it)) }
        emitAll(session.library.work(id))
    }

    /** The subtitle search's results for [version]'s file, best first; a failure's `SubtitleSearch.problem` says why. */
    @Throws(Exception::class)
    suspend fun subtitleResults(version: Version): List<SubtitleResult> =
        connection.files.searchFileSubtitles(subtitleFileOf(version)).result().items

    /** Adds a subtitle result to [version]'s file on the server; the track it adds. */
    @Throws(Exception::class)
    suspend fun addSubtitle(version: Version, resultId: String): Track =
        connection.files.addFileSubtitle(subtitleFileOf(version), FileSubtitleAdd(resultId)).result()

    private fun subtitleFileOf(version: Version): String =
        requireNotNull(version.subtitleSearchFile) { "version ${version.id} has no file to search subtitles for" }

    private val rungsLock = Mutex()
    private var rungs: List<QualityRung>? = null

    /** The server's quality ladder, highest first, read once while the session is open. */
    @Throws(Exception::class)
    suspend fun qualityLadder(): List<QualityRung> = rungsLock.withLock {
        rungs ?: session.serverInfo().qualityLadder.orEmpty().also { rungs = it }
    }

    /** Auto, Original and the server's ladder. */
    @Throws(Exception::class)
    suspend fun qualityMenu(): List<QualityOption> = qualityMenu(qualityLadder())

    /**
     * This device's settings for a play of this server's: a quality the
     * server's ladder doesn't have is Auto; as they are when the ladder
     * can't be read.
     */
    internal suspend fun playSettings(): DeviceSettings {
        val settings = core.settingsNow()
        return quietly { settings.onLadder(qualityLadder()) } ?: settings
    }

    /** The play's preview thumbnails once they're ready; null while they aren't, and the bar shows the time alone. */
    internal suspend fun previews(play: PlayStarted): ScrubPreviews? {
        val relative = play.previews?.takeIf { it.ready }?.url ?: return null
        val url = session.mediaUrl(relative)
        return ScrubPreviews(url, connection.http.get(url).body())
    }

    /**
     * A video player on [engine] playing [choice] at once: from the ready
     * download [downloadId] on the device, with no server, or else from the
     * server. A null [positionMs] starts at the resume position, 0 at the
     * start. Its controls hide [hideControlsAfterMs] after the last input
     * while playing. A video stops the book playing, keeping its place.
     */
    @DefaultArgumentInterop.Enabled
    fun videoPlayer(
        engine: PlayerEngine,
        choice: PlayChoice,
        hideControlsAfterMs: Long,
        downloadId: String? = null,
        positionMs: Long? = null,
    ): VideoPlayer {
        stopBook()
        return VideoPlayer(session, engine, choice, downloadId, positionMs, hideControlsAfterMs.milliseconds)
    }

    /**
     * Someone is watching: an input outside a player, such as a cast's Try
     * again, starts up next's run of episodes played on without input again,
     * as any input in a player does.
     */
    internal fun confirmStillWatching() {
        core.autoplay.reset()
    }

    private var books: BookPlayerModel? = null

    /**
     * The book player, one for the session, on the app's audio [engine] and
     * [audio]: each book from its download here when one is ready, else
     * streamed. It stops when its play ends elsewhere, when a video starts,
     * and as the session closes.
     */
    fun bookPlayer(engine: PlayerEngine, audio: BookAudio): BookPlayerModel {
        books?.let { return it }
        val preferences = core.device.preferences
        val key = connection.user.value?.let { stringPreferencesKey("kivo.book.${connection.serverId}.${it.id}") }
        val model = BookPlayerModel(
            engine = engine,
            audio = audio,
            open = { openBook(it, connection, core.downloads) },
            capabilities = { core.report.report() },
            readSpeed = { session.account.currentUser().playback.bookSpeed },
            saveSpeed = { session.account.updatePlayback(PlaybackPreferencesUpdate(bookSpeed = it)) },
            scope = core.scope,
            remember = { id ->
                if (key != null) preferences.edit {
                    if (id == null) it.remove(key) else it[key] = id
                }
            },
        )
        if (key != null) model.restore {
            val id = preferences.data.first()[key] ?: return@restore null
            core.downloads?.storedWork(id) ?: connection.works.getWork(id).result()
        }
        val downloads = core.downloads
        if (downloads != null) session.scope.launch {
            model.state.map { if (it.player.status == PlayerStatus.Idle) it.workId else null }
                .distinctUntilChanged().collectLatest { id ->
                    if (id == null) return@collectLatest
                    refreshing(session.invalidations, { this is Invalidation.UserStateChanged && id in workIds }) {
                        downloads.refreshPosition(id)
                    }.collect { position -> position?.let { model.refreshPosition(id, it) } }
                }
        }
        session.scope.launch { session.playsEnded.collect { model.playEnded(it.playId, it.message) } }
        session.scope.launch {
            model.state.map { !it.downloaded && it.player.live && !it.player.paused }.distinctUntilChanged()
                .collect { connection.address.streaming(model, it) }
        }
        books = model
        return model
    }

    /** The book playing stops, keeping its place, as a video starts or the session closes. */
    internal fun stopBook() {
        books?.stop()
    }
}

/** A play's scrub previews: the manifest, and its URL, which its sheets resolve against. */
data class ScrubPreviews(val url: String, val manifest: PreviewManifest)

/** The server's plays. */
internal class ServerPlays(private val api: PlaysApi, private val reachability: Reachability) : PlaySource {
    override val conflicts = kotlinx.coroutines.flow.MutableStateFlow<ProgressConflict?>(null)
    private var current: PlayStarted? = null
    private var starting: PlayCreate? = null
    private var choice: Long? = null

    override suspend fun start(request: PlayCreate): PlayStarted {
        val previous = current?.takeIf { it.workId == request.workId && request.positionMs != null }
        if (previous == null) {
            conflicts.value = null
            choice = null
        }
        starting = request
        return api.startPlay(request, previous?.id).result().also {
            if (starting === request) current = it
        }
    }

    override suspend fun resolve(conflict: ProgressConflict, useSaved: Boolean) {
        if (!useSaved || !conflict.finished) choice = conflict.revision
        conflicts.value = null
    }

    override suspend fun heartbeat(id: String, heartbeat: PlayHeartbeat) {
        if (current?.id != id) return
        val revision = choice
        try {
            api.sendPlayHeartbeat(id, heartbeat, revision).check()
            if (current?.id == id && choice == revision) choice = null
        } catch (e: watch.kivo.player.api.ProblemException) {
            val conflict = e.problem?.progress?.conflict() ?: throw e
            if (current?.id != id || choice != revision) return
            choice = null
            if (conflicts.value != null || conflict.needsChoice(heartbeat.positionMs.toLong())) conflicts.value = conflict
            else if (heartbeat.state == "playing") choice = conflict.revision
        }
    }

    override suspend fun reconnect(id: String, heartbeat: PlayHeartbeat) = reachability.untilAnswered { heartbeat(id, heartbeat) }

    override suspend fun stop(id: String, stop: PlayStop) = api.stopPlay(id, stop).check()

    override suspend fun fallback(id: String, request: PlayFallbackRequest): PlayStarted =
        api.retryPlayWithTranscoding(id, request).result().also {
            if (current?.id == id) current = it
        }
}
