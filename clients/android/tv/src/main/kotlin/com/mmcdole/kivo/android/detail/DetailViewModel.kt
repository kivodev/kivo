package com.mmcdole.kivo.android.detail

import androidx.lifecycle.ViewModel
import com.mmcdole.kivo.android.ServerSession
import watch.kivo.player.api.models.EpisodeInfo
import watch.kivo.player.core.catalog.SeasonRef
import watch.kivo.player.core.session.WorkPage

/**
 * A detail page: the core's [page], a series' open on the season of the
 * [episode] Go to series came from.
 */
class DetailViewModel(session: ServerSession, id: String, episode: EpisodeInfo?) : ViewModel() {
    val page: WorkPage = session.session.library.workPage(id, openOn = episode?.let { SeasonRef(it.seasonId, it.seasonNumber) })

    val workActions = session.session.workActions

    /** Marks played or unplayed; the live events refresh every screen showing it. */
    fun setPlayed(workId: String, played: Boolean) = workActions.setPlayed(workId, played)

    /** Adds the work to My List or takes it off; the live event redraws the page. */
    fun setOnMyList(workId: String, on: Boolean) {
        val id = page.state.value.myListId ?: return
        workActions.setOnList(id, workId, on)
    }

    override fun onCleared() {
        page.close()
    }
}
