package watch.kivo.player.core.session

import watch.kivo.player.api.check
import watch.kivo.player.api.models.PendingDevice
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.done
import kotlinx.coroutines.CancellationException

/**
 * Link a device ([KivoSession.link]): answering another device's link code,
 * as [watch.kivo.player.core.server.LinkCode.parseOrNull] reads it, signing that device
 * in as this user.
 */
class SessionLink internal constructor(private val connection: ServerConnection) {
    /**
     * The device waiting on [code], to ask before approving: what it says it
     * is, whether it's on the server's local networks, and when it asked.
     */
    @Throws(Exception::class)
    suspend fun pendingDevice(code: String): PendingDevice = connection.sessions.getDeviceCode(code).result()

    @Throws(CancellationException::class)
    suspend fun approve(code: String): Done<Unit> = done { connection.sessions.approveDeviceCode(code).check() }

    @Throws(CancellationException::class)
    suspend fun deny(code: String): Done<Unit> = done { connection.sessions.denyDeviceCode(code).check() }
}
