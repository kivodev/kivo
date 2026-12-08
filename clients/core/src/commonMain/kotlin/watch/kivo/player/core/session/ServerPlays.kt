package watch.kivo.player.core.session

import watch.kivo.player.api.apis.PlaysApi
import watch.kivo.player.api.check
import watch.kivo.player.api.models.PlayCreate
import watch.kivo.player.api.models.PlayFallback
import watch.kivo.player.api.models.PlayStarted
import watch.kivo.player.api.models.PlayStop
import watch.kivo.player.api.models.PlayUpdate
import watch.kivo.player.api.result
import watch.kivo.player.core.server.Reachability
import watch.kivo.player.core.player.PlaySource

/** The server's plays. */
internal class ServerPlays(private val api: PlaysApi, private val reachability: Reachability) : PlaySource {
    override suspend fun start(request: PlayCreate): PlayStarted = api.startPlay(request).result()

    override suspend fun heartbeat(id: String, heartbeat: PlayUpdate) = api.updatePlay(id, heartbeat).check()

    override suspend fun reconnect(id: String, heartbeat: PlayUpdate) = reachability.untilAnswered { heartbeat(id, heartbeat) }

    override suspend fun stop(id: String, stop: PlayStop) = api.stopPlay(id, stop).check()

    override suspend fun fallback(id: String, request: PlayFallback): PlayStarted = api.fallbackPlay(id, request).result()
}
