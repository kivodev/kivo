package watch.kivo.player.core.downloads

import app.cash.sqldelight.coroutines.asFlow
import app.cash.sqldelight.coroutines.mapToList
import kotlin.coroutines.CoroutineContext
import kotlin.time.Clock
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.channels.Channel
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
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import okio.FileSystem
import okio.SYSTEM
import watch.kivo.player.api.check
import watch.kivo.player.api.models.DownloadEstimateItem
import watch.kivo.player.api.models.PlaybackCapabilities
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.downloads.db.Download as Row
import watch.kivo.player.core.downloads.db.DownloadDatabase
import watch.kivo.player.core.downloads.db.Download_file as FileRow
import watch.kivo.player.core.quietly
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.settings.DeviceSettings

/**
 * Coordinates device downloads for the attached server.
 *
 * [DownloadRequests] deduplicates requests by account and work. [DownloadSync]
 * reconciles remote plans with [DownloadStore] before [Transfers] schedules
 * files. Only explicit deletion removes a local copy.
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
    private val fs: FileSystem = FileSystem.SYSTEM,
) {
    private val q = database.downloadsQueries
    private val lock = Mutex()

    private val server = MutableStateFlow<DownloadServer?>(null)

    private val store = DownloadStore(q, lock, now, server)
    private val transfers = Transfers(
        q, lock, disk, transport, server, settings, scope, now, background,
        reread = { updates.reread(it) },
        reask = { updates.reask(it) },
        completed = { updates.forgetFetched() },
    )
    internal val outbox = ProgressOutbox(q, now, scope)
    private val room = Storage(q, disk, server, transfers::received)

    private val updates: DownloadSync = DownloadSync(store, server, transfers, now, background)
    private val requests = DownloadRequests(store, server, settings, room, transfers, updates, background)

    /** Only the calling session can observe its downloads. */
    fun itemsFor(connection: ServerConnection): Flow<List<DownloadItem>> = server.flatMapLatest { s ->
        if (s == null || connection !== s.connection) {
            flowOf(emptyList())
        } else {
            combine(
                // Each row's stored JSON is read as the rows change, not on every progress tick.
                q.downloads(s.connection.serverId, s.accountId).asFlow().mapToList(background)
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

    fun askingFor(connection: ServerConnection) = requests.askingFor(connection)

    fun requestedWorks(connection: ServerConnection) = server.flatMapLatest { s ->
        if (s == null || s.connection !== connection) flowOf(emptySet()) else requests.requestedWorks(s)
    }

    fun requireAttached(connection: ServerConnection): DownloadServer =
        checkNotNull(server.value?.takeIf { it.connection === connection && connection.signedIn.value }) { "download session ended" }

    suspend fun estimate(items: List<DownloadEstimateItem>) = requests.estimate(items)

    suspend fun download(request: DownloadRequest) = requests.download(request)

    suspend fun retry(id: String) = requests.retry(id)

    /**
     * Looks after [server]'s downloads: picks up where each is, and syncs
     * with the server. When the server moves to another of its addresses,
     * every file still to come goes on from there ([Transfers.restartAll]).
     */
    fun attach(server: DownloadServer) {
        this.server.value?.let { detach(it.connection) }
        this.server.value = server
        scope.launch {
            quietly { transfers.followCellular() }
            quietly { pickUp() }
            sync()
        }
    }

    /** Lets go of [connection]'s server as its session closes; another attached since stays. */
    internal fun detach(connection: ServerConnection) {
        val current = server.value ?: return
        if (current.connection === connection && server.compareAndSet(current, null)) transfers.stopAll()
    }

    private val progressUpdates = Channel<DownloadServer>(Channel.CONFLATED)

    init {
        scope.launch {
            for (s in progressUpdates) {
                s.reached()
                if (server.value === s) quietly { outbox.send(s) }
            }
        }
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
     * after a failure, the progress outbox and remote cleanup.
     * While the app's reads get no answer from the server, it waits until
     * they do. Failures wait for the next sync.
     */
    suspend fun sync() {
        server.value?.reached()
        quietly { updates.refresh() }
        quietly { pickUp() }
        quietly { sendOutbox() }
        quietly { updates.forgetFetched() }
    }

    /**
     * Deletes a download from the device: its transfers stop, its files go,
     * and the server forgets its copy.
     */
    suspend fun delete(id: String) = remove(id, deviceWide = false)

    suspend fun removeAll(connection: ServerConnection) {
        val owner = requireAttached(connection)
        val ids = withContext(background) { q.downloadIds(connection.serverId, owner.accountId).executeAsList() }
        for (id in ids) {
            check(server.value === owner) { "download session ended" }
            delete(id)
        }
    }

    suspend fun clearDevice() {
        val ids = withContext(background) { q.downloadOwners().executeAsList().map { it.id } }
        for (id in ids) remove(id, deviceWide = true)
    }

    private suspend fun remove(id: String, deviceWide: Boolean) {
        val row = lock.withLock {
            val existing = q.download(id).executeAsOneOrNull() ?: return
            if (!deviceWide && server.value?.owns(existing) != true) return
            transfers.cancel(q.files(id).executeAsList())
            // Until the files are gone the owner must still be able to find and retry this removal.
            withContext(NonCancellable) {
                withContext(background) { fs.deleteRecursively(dir(id)) }
                q.transaction {
                    q.deleteFiles(id)
                    q.deleteDownload(id)
                }
                transfers.forget(id)
            }
            existing
        }
        withContext(NonCancellable) { transfers.release(id) }
        val remote = row.remote_id ?: return
        quietly { server.value?.takeIf { it.owns(row) }?.connection?.downloads?.deleteDownload(remote)?.check() }
    }

    /**
     * Deletes several downloads at once, as Downloads deletes a show or a
     * selection: each as [delete] does, so one still in line,
     * converting or coming here stops, and the server forgets it.
     */
    suspend fun delete(ids: List<String>) {
        for (id in ids) delete(id)
    }

    suspend fun has(connection: ServerConnection): Boolean {
        val accountId = connection.user.value?.id ?: return false
        return withContext(background) { q.hasDownloads(connection.serverId, accountId).executeAsOneOrNull() != null }
    }

    /** The space downloads take, and what's free beside them, read off the main thread. */
    suspend fun storage(): DownloadStorage = room.storage()

    /** From the platform's transport: how a transfer is going. Any thread. */
    fun transferred(event: TransferEvent) = transfers.transferred(event)

    /**
     * Picks up where each download is, after a relaunch, back on a network
     * or with the server reached ([Transfers.pickUp]).
     */
    suspend fun pickUp() = transfers.pickUp()

    /** Records where offline play of a download is, in the outbox and on the download. */
    fun record(id: String, positionMs: Long, baseRevision: Long, playId: String? = null) {
        val row = store.row(id) ?: return
        outbox.record(row, plan(row).versionId, positionMs, baseRevision, playId)
    }

    /** Sends the outbox ([ProgressOutbox]). */
    suspend fun sendOutbox() {
        server.value?.let { outbox.send(it) }
    }

    /** Use the local position immediately offline and wait at most [CATCH_UP_WAIT] otherwise. */
    suspend fun offline(id: String): OfflinePlay {
        var row = store.row(id) ?: throw NoSuchElementException("no download $id")
        check(row.state == READY) { "download $id isn't ready" }
        val s = server.value?.takeIf { it.owns(row) }
        if (s != null) {
            val catchUp = outbox.catchUp(s, row)
            if (!s.unreachable.value) withTimeoutOrNull(CATCH_UP_WAIT) { catchUp.join() }
            row = store.row(id) ?: throw NoSuchElementException("download $id is no longer available")
        }
        val work = checkNotNull(readableWork(row))
        val position = work.userState?.positionMs?.toLong() ?: 0
        val plan = plan(row)
        return OfflinePlay(this, id, startedOffline(row, plan, position), work, plan)
    }

    /** [workId] with its local position, when the attached server's download of it is ready; null otherwise. */
    suspend fun storedWork(workId: String): WorkDetail? {
        val s = server.value ?: return null
        val row = withContext(background) { q.downloadByWork(s.connection.serverId, s.accountId, workId).executeAsOneOrNull() }
            ?.takeIf { it.state == READY } ?: return null
        return readableWork(row)
    }

    /** Warm the restored player's position. Play can join this same read. */
    suspend fun refreshPosition(workId: String): Long? {
        val s = server.value ?: return null
        val row = q.downloadByWork(s.connection.serverId, s.accountId, workId).executeAsOneOrNull()
            ?.takeIf { it.state == READY } ?: return null
        outbox.catchUp(s, row).join()
        return store.row(row.id)?.position_ms
    }

    /** Prefer a readable local copy when ready. */
    suspend fun playable(workId: String): OfflinePlay? {
        val s = server.value ?: return null
        val row = q.downloadByWork(s.connection.serverId, s.accountId, workId).executeAsOneOrNull()
            ?.takeIf { it.state == READY && readablePlan(it) != null && readableWork(it) != null } ?: return null
        return try {
            offline(row.id)
        } catch (_: NoSuchElementException) {
            null
        }
    }

    /** Offline play of a download paused or ended: where it got to goes to the server. */
    internal fun played() {
        val s = server.value ?: return
        progressUpdates.trySend(s)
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
    val accountId: String,
    val capabilities: suspend () -> PlaybackCapabilities,
    val unreachable: StateFlow<Boolean> = MutableStateFlow(false),
    val awaitReachable: suspend () -> Unit = {},
) {
    fun owns(row: Row): Boolean =
        connection.serverId == row.server_id && accountId == row.account_id

    /** Returns once it answers: at once unless the app's reads are getting no answer from it. */
    suspend fun reached() {
        if (unreachable.value) quietly { awaitReachable() }
    }
}
