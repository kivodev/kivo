package com.mmcdole.kivo.core.session

import com.mmcdole.kivo.api.apis.PlaysApi
import com.mmcdole.kivo.api.check
import com.mmcdole.kivo.api.models.PlayCreate
import com.mmcdole.kivo.api.models.PlayFallback
import com.mmcdole.kivo.api.models.PlayStarted
import com.mmcdole.kivo.api.models.PlayStop
import com.mmcdole.kivo.api.models.PlayUpdate
import com.mmcdole.kivo.api.result
import com.mmcdole.kivo.core.Reachability
import com.mmcdole.kivo.core.player.PlaySource

/** The server's plays. */
internal class ServerPlays(private val api: PlaysApi, private val reachability: Reachability) : PlaySource {
    override suspend fun start(request: PlayCreate): PlayStarted = api.startPlay(request).result()

    override suspend fun heartbeat(id: String, heartbeat: PlayUpdate) = api.updatePlay(id, heartbeat).check()

    override suspend fun reconnect(id: String, heartbeat: PlayUpdate) = reachability.untilAnswered { heartbeat(id, heartbeat) }

    override suspend fun stop(id: String, stop: PlayStop) = api.stopPlay(id, stop).check()

    override suspend fun fallback(id: String, request: PlayFallback): PlayStarted = api.fallbackPlay(id, request).result()
}
