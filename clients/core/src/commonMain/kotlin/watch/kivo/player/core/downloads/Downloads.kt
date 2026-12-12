package watch.kivo.player.core.downloads

import app.cash.sqldelight.coroutines.asFlow
import app.cash.sqldelight.coroutines.mapToList
import app.cash.sqldelight.coroutines.mapToOneOrNull
import watch.kivo.player.api.check
import watch.kivo.player.api.models.Capabilities
import watch.kivo.player.api.models.DownloadEstimateItem
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.downloads.db.DownloadDatabase
import watch.kivo.player.core.kivoJson
import watch.kivo.player.core.quietly
import watch.kivo.player.core.settings.DeviceSettings
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import okio.FileSystem
import okio.SYSTEM
import kotlin.coroutines.CoroutineContext
import kotlin.time.Clock
import watch.kivo.player.core.downloads.db.Download_file as FileRow

/**
 * Coordinates device downloads for the attached server.
 *
 * [DownloadRequests] deduplicates requests by server and work. [DownloadSync]
 * reconciles remote plans with [DownloadStore] before [Transfers] schedules
 * files. [Availability] checks access when the device reconnects.
 *
 * Pauses survive a restart. [DownloadItem] derives waiting from current
 * network conditions, settings and available transfer slots.
 */
@OptIn(ExperimentalCoroutinesApi::class)
internal class Downloads(
    database: DownloadDatabase,
    private val disk: DownloadDisk,
    transport: DownloadTransport,
    settings: suspend () -> DeviceSettings,
    private val scope: CoroutineScope,
    now: () -> Long = { Clock.System.now().toEpochMilliseconds() },
    private val background: CoroutineContext = Dispatchers.Default,
) {
    private val q = database.downloadsQueries
    private val fs = FileSystem.SYSTEM
    private val lock = Mutex()

    private val server = MutableStateFlow<DownloadServer?>(null)

    private val store = DownloadStore(q, lock, now)
    private val transfers = Transfers(
        q, lock, disk, transport, server, settings, scope, now, background,
        reread = { updates.reread(it) },
        reask = { updates.reask(it) },
        checkNow = { availability.checkNow() },
        completed = { updates.forgetFetched() },
    )
    private val outbox = ProgressOutbox(q, now)
    private val availability = Availability(q, lock, server, outbox, scope, now, ::deleteRow)
    private val room = Storage(q, disk, server, transfers::received)

    private val updates: DownloadSync = DownloadSync(store, server, transfers, availability, now, background)
    private val requests = DownloadRequests(store, server, settings, room, transfers, updates, background)

    /** The attached server's downloads, newest first. */
    val items: Flow<List<DownloadItem>> = server.flatMapLatest { s ->
        if (s == null) {
            flowOf(emptyList())
        } else {
            combine(
                // Each row's stored JSON is read as the rows change, not on every progress tick.
                q.downloads(s.connection.serverId).asFlow().mapToList(background)
                    .map { rows -> rows.map(::StoredDownload) }.flowOn(background),
                q.everyFile().asFlow().mapToList(background),
                transfers.live,
                transfers.conditions,
                transfers.slots,
            ) { rows, files, live, conditions, slots ->
                val byDownload = files.groupBy { it.download_id }
                rows.map { it.item(disk, byDownload[it.row.id].orEmpty(), live[it.row.id], conditions, it.row.id in slots) }
            }
        }
    }

    val asking = requests.asking

    fun requestedWorks(serverId: String) = requests.requestedWorks(serverId)

    suspend fun estimate(items: List<DownloadEstimateItem>) = requests.estimate(items)

    suspend fun download(request: DownloadRequest) = requests.download(request)

    suspend fun retry(id: String) = requests.retry(id)

    /** How many downloads the last checks deleted because the user may no longer have them, until [deletionsSeen]. */
    val deleted: Flow<Int> = server.flatMapLatest { s ->
        if (s == null) flowOf(0) else q.serverCheck(s.connection.serverId).asFlow().mapToOneOrNull(background).map { it?.removed?.toInt() ?: 0 }
    }

    /**
     * Looks after [server]'s downloads: picks up where each is, and syncs
     * with the server. When the server moves to another of its addresses,
     * every file still to come goes on from there ([Transfers.restartAll]).
     */
    fun attach(server: DownloadServer) {
        this.server.value = server
        scope.launch {
            quietly { transfers.followCellular() }
            quietly { pickUp() }
            sync()
        }
    }

    /** Lets go of [connection]'s server as its session closes; another attached since stays. */
    internal fun detach(connection: ServerConnection) {
        server.update { s -> s?.takeUnless { it.connection === connection } }
    }

    init {
        scope.launch {
            server.flatMapLatest { s -> s?.connection?.address?.current?.drop(1) ?: emptyFlow() }.collect { quietly { transfers.restartAll() } }
        }
        // Transfers from a plain-HTTP address stop when it's no longer trusted, as on a new network, and go on once it's proven again.
        scope.launch {
            server.flatMapLatest { s -> s?.connection?.address?.trusted?.drop(1) ?: emptyFlow() }.collect { trusted ->
                quietly { if (trusted) transfers.restartAll() else transfers.holdUntrusted() }
            }
        }
    }

    /**
     * The device's network changed, as the platform sees it. On a network
     * again, or a different one, every transfer that isn't under way, as
     * one waiting to start again after a failure, starts now.
     */
    fun network(path: NetworkPath) {
        if (transfers.network(path)) scope.launch { quietly { pickUp() } }
    }

    /**
     * The device's settings changed. When cellular downloads are allowed or
     * no longer are, every file still to come is handed to the transport
     * again under the new rule ([Transfers.restartAll]).
     */
    suspend fun settingsChanged() {
        if (transfers.followCellular()) transfers.restartAll()
    }

    /**
     * Pauses a download coming here: its transfers stop, keeping what they
     * fetched, until [resume], and its slot goes to the next. One the server
     * is preparing goes on there.
     */
    suspend fun pause(id: String) {
        val paused = lock.withLock {
            val row = store.row(id) ?: return@withLock false
            if (row.state != DOWNLOADING) return@withLock false
            q.setState(PAUSED, null, id)
            true
        }
        if (!paused) return
        transfers.halt(id)
        transfers.release(id)
    }

    /** Resumes a paused download, each file from where it stopped, once it has a slot. */
    suspend fun resume(id: String) {
        val resumed = lock.withLock {
            val row = store.row(id) ?: return@withLock false
            if (row.state != PAUSED) return@withLock false
            q.setState(DOWNLOADING, null, id)
            true
        }
        if (!resumed) return
        transfers.startTransfers(id)
    }

    /** What the server hears from the live events: the user's downloads moved. */
    fun onServerDownloadsChanged() {
        scope.launch { quietly { updates.refresh() } }
    }

    suspend fun followPreparing() = updates.followPreparing()

    suspend fun startReady() = updates.startReady()

    /**
     * Everything that needs the server, once it's reached: where the
     * downloads it's preparing are, the transfers waiting to start again
     * after a failure, the progress outbox, the availability check (at
     * most hourly), and forgetting the copies of downloads the device has.
     * While the app's reads get no answer from the server, it waits until
     * they do. Failures wait for the next sync.
     */
    suspend fun sync() {
        server.value?.reached()
        quietly { updates.refresh() }
        quietly { pickUp() }
        quietly { sendOutbox() }
        quietly { availability.checkIfDue() }
        quietly { updates.forgetFetched() }
    }

    /**
     * Deletes a download from the device: its transfers stop, its files go,
     * and the server forgets its copy.
     */
    suspend fun delete(id: String) {
        deleteRow(id)
    }

    private suspend fun deleteRow(id: String): Boolean {
        val row = lock.withLock {
            val existing = store.row(id) ?: return@withLock null
            transfers.cancel(q.files(id).executeAsList())
            q.transaction {
                q.deleteFiles(id)
                q.deleteDownload(id)
            }
            transfers.forget(id)
            existing
        } ?: return false
        transfers.release(id)
        withContext(background) { fs.deleteRecursively(dir(id)) }
        val remote = row.remote_id ?: return true
        quietly { server.value?.takeIf { it.connection.serverId == row.server_id }?.connection?.downloads?.deleteDownload(remote)?.check() }
        return true
    }

    /**
     * Deletes several downloads at once, as Downloads deletes a show or a
     * selection: each as [delete] does, so one still in line,
     * converting or coming here stops, and the server forgets it.
     */
    suspend fun delete(ids: List<String>) {
        for (id in ids) delete(id)
    }

    /** Whether the device keeps downloads of the server [serverId]. */
    suspend fun has(serverId: String): Boolean = withContext(background) { q.hasDownloads(serverId).executeAsOneOrNull() != null }

    /** Deletes every download of a server the app signed out of, with its outbox. */
    suspend fun forget(serverId: String) {
        delete(q.downloads(serverId).executeAsList().map { it.id })
        lock.withLock {
            q.clearOutbox(serverId)
            q.forgetServer(serverId)
        }
    }

    /** The space downloads take, and what's free beside them, read off the main thread. */
    suspend fun storage(): DownloadStorage = room.storage()

    /** The list has said how many downloads the checks deleted. */
    fun deletionsSeen() {
        server.value?.let { q.deletionsSeen(it.connection.serverId) }
    }

    /** From the platform's transport: how a transfer is going. Any thread. */
    fun transferred(event: TransferEvent) = transfers.transferred(event)

    /**
     * Picks up where each download is, after a relaunch, back on a network
     * or with the server reached ([Transfers.pickUp]).
     */
    suspend fun pickUp() = transfers.pickUp()

    /** Records where offline play of a download is, in the outbox and on the download. */
    fun record(id: String, positionMs: Long) {
        val row = store.row(id) ?: return
        outbox.record(row, plan(row).versionId, positionMs)
    }

    /** Sends the outbox ([ProgressOutbox]). */
    suspend fun sendOutbox() {
        server.value?.let { outbox.send(it) }
    }

    /**
     * A download ready to play with no server: its play as the player
     * plays it, from its files here, starting where the user last left
     * the work, as stored here.
     *
     * Catching up with the server goes on beside it: the outbox is sent,
     * the server's position is read and kept on the download, and the
     * availability check runs when it's due. While the server is answering
     * the app's reads, play waits up to [CATCH_UP_WAIT] for that, so a work
     * continued on another device resumes from there; past it, or while the
     * server doesn't answer, play starts at once and the position the server
     * gives later is the next play's.
     */
    suspend fun offline(id: String): OfflinePlay {
        var row = store.row(id) ?: throw NoSuchElementException("no download $id")
        check(row.state == READY) { "download $id isn't ready" }
        val s = server.value?.takeIf { it.connection.serverId == row.server_id }
        if (s != null) {
            val catchUp = availability.catchUp(s, row)
            if (!s.unreachable.value) withTimeoutOrNull(CATCH_UP_WAIT) { catchUp.join() }
            // The availability check catching up may have deleted it.
            row = store.row(id) ?: throw NoSuchElementException("download $id is no longer available")
        }
        val work = kivoJson.decodeFromString(WorkDetail.serializer(), row.work)
        val position = row.position_ms ?: work.userState?.positionMs?.toLong() ?: 0
        val plan = plan(row)
        return OfflinePlay(this, id, startedOffline(row, plan, position), work, plan)
    }

    /** [workId] as it was downloaded, when the attached server's download of it is ready; null otherwise. */
    suspend fun storedWork(workId: String): WorkDetail? {
        val s = server.value ?: return null
        val row = withContext(background) { q.downloadByWork(s.connection.serverId, workId).executeAsOneOrNull() }
            ?.takeIf { it.state == READY } ?: return null
        return readableWork(row)
    }

    /**
     * A work's download, to play rather than stream, when one of the
     * attached server's is ready; null otherwise, as for one the
     * availability check deleted as play began.
     */
    suspend fun playable(workId: String): OfflinePlay? {
        val s = server.value ?: return null
        val row = q.downloadByWork(s.connection.serverId, workId).executeAsOneOrNull()
            ?.takeIf { it.state == READY && readablePlan(it) != null && readableWork(it) != null } ?: return null
        return try {
            offline(row.id)
        } catch (_: NoSuchElementException) {
            null
        }
    }

    /** Offline play of a download ended: where it got to goes to the server. */
    internal fun played() {
        val s = server.value ?: return
        scope.launch {
            s.reached()
            quietly { outbox.send(s) }
        }
    }

    /** Offline play of a download paused: where it is goes to the server now, when it's answering, for the user's other devices. */
    internal fun paused() {
        val s = server.value ?: return
        if (s.unreachable.value) return
        scope.launch { quietly { outbox.send(s) } }
    }

    internal fun dir(id: String) = disk.dir(id)

    internal fun path(f: FileRow) = disk.path(f)

    internal fun files(id: String) = q.files(id).executeAsList()

}

/**
 * A signed-in server whose downloads [Downloads] looks after, with what this
 * app plays: [unreachable] while the app's reads get no answer from it, and
 * [awaitReachable], which returns once it answers again.
 */
internal class DownloadServer(
    val connection: ServerConnection,
    val capabilities: suspend () -> Capabilities,
    val unreachable: StateFlow<Boolean> = MutableStateFlow(false),
    val awaitReachable: suspend () -> Unit = {},
) {
    /** Returns once it answers: at once unless the app's reads are getting no answer from it. */
    suspend fun reached() {
        if (unreachable.value) quietly { awaitReachable() }
    }
}
