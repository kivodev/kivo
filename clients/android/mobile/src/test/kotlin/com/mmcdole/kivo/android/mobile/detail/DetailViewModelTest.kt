package com.mmcdole.kivo.android.mobile.detail

import com.mmcdole.kivo.android.mobile.CoreTest
import com.mmcdole.kivo.android.mobile.awaitValue
import com.mmcdole.kivo.android.mobile.work
import watch.kivo.player.api.models.SearchResults
import watch.kivo.player.core.ProblemCode
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals

class DetailViewModelTest : CoreTest() {
    init {
        server.get("/api/v1/search", SearchResults.serializer()) { SearchResults(listOf(watch.kivo.player.api.models.SearchSection("movie", false)), listOf(work("m1", "Charade")), emptyList(), emptyList()) }
    }

    @Test
    fun aWorkTheServerNoLongerHasIsRefusedUnderItsCard() {
        val session = signIn()
        runBlocking { session.library.searchScreen("cha", limit = null, immediate = true).states.first { it.answer != null } }
        val model = held { DetailViewModel(session, "m1") }
        val state = awaitValue(model.state) { it.page.problem != null }
        assertEquals("Charade", state.page.head?.title)
        assertEquals(ProblemCode.NotFound, state.refusal?.knownCode)
    }
}
