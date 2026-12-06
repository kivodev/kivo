package com.mmcdole.kivo.core.session

import com.mmcdole.kivo.api.models.CastToken
import com.mmcdole.kivo.api.models.CastTokenCreate
import com.mmcdole.kivo.api.result
import com.mmcdole.kivo.core.auth.ServerConnection
import com.mmcdole.kivo.core.cast.CastLink
import com.mmcdole.kivo.core.cast.CastLoad
import com.mmcdole.kivo.core.cast.CastMessages
import com.mmcdole.kivo.core.cast.CastRequest
import com.mmcdole.kivo.core.cast.castLoad
import com.mmcdole.kivo.core.player.PlayChoice
import com.mmcdole.kivo.core.settings.DeviceSettings

/** Casting to a Cast device ([KivoSession.cast]). */
class SessionCast internal constructor(
    private val connection: ServerConnection,
    private val beforeLoad: suspend () -> DeviceSettings,
    private val autoplayCount: () -> Int,
    private val remoteOf: (CastLink) -> CastRemote,
) {
    internal constructor(session: KivoSession) : this(
        connection = session.connection,
        beforeLoad = {
            session.playback.stopBook()
            session.playback.playSettings()
        },
        autoplayCount = { session.core.autoplay.count },
        remoteOf = { CastRemote(session, it) },
    )

    /** The remote for the Cast session [link] reports, which it follows from now until it's closed. */
    fun remote(link: CastLink): CastRemote = remoteOf(link)

    /** A cast token for the Web Receiver on [receiverName], such as "Living Room TV". */
    internal suspend fun token(receiverName: String): CastToken =
        connection.sessions.createCastToken(CastTokenCreate(receiverName.take(RECEIVER_NAME_MAX), RECEIVER_WEB)).result()

    /**
     * The LOAD that casts [choice] to the Cast device [receiverName], with a
     * new cast token, this device's local and remote qualities and dialogue
     * boost, and the run of episodes this app's players played on without
     * input. A null [positionMs] starts at the resume position. A video cast
     * stops the book playing here, keeping its place.
     */
    internal suspend fun load(receiverName: String, choice: PlayChoice, positionMs: Long? = null): CastLoad {
        val settings = beforeLoad()
        return castLoad(
            token(receiverName),
            CastRequest(
                workId = choice.workId,
                versionId = choice.versionId,
                audioTrackId = choice.audioTrackId,
                subtitleTrackId = choice.subtitleTrackId,
                positionMs = positionMs,
                dialogueBoost = settings.dialogueBoost,
                localQuality = settings.localQuality.request(),
                remoteQuality = settings.remoteQuality.request(),
                autoplayCount = autoplayCount(),
            ),
        )
    }

    /** `kivo.token` with a new cast token for [receiverName], for a cast this app joins again. */
    internal suspend fun tokenMessage(receiverName: String): String = CastMessages.token(token(receiverName).token)

    private companion object {
        const val RECEIVER_WEB = "web"
        const val RECEIVER_NAME_MAX = 100
    }
}
