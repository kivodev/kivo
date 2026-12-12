package com.mmcdole.kivo.android.mobile.search

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import watch.kivo.player.core.session.KivoSession
import watch.kivo.player.core.session.SearchState
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.stateIn

class SearchViewModel(session: KivoSession, initial: String = "") : ViewModel() {
    private val search = session.library.searchScreen(initial, limit = null, immediate = false)
    val state = search.states.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), SearchState(initial))
    val workActions = session.workActions
    val serverName = session.savedServer.value.name

    fun setQuery(text: String) = search.setQuery(text)
    fun retry() = search.retry()
}
