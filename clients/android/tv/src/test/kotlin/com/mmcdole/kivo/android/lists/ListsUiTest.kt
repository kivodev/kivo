package com.mmcdole.kivo.android.lists

import com.mmcdole.kivo.android.tv.R
import watch.kivo.player.api.models.FieldError
import watch.kivo.player.api.models.ListKind
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.SmartListRules
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.api.models.WorkSummary
import kotlin.test.Test
import kotlin.test.assertEquals

class ListsUiTest {
    private fun work(id: String, kind: WorkKind) =
        WorkSummary(id = id, kind = kind, title = id, matchState = MatchState.Matched, available = true, images = WorkImages())

    @Test
    fun listsAreShelvesInTheirOrderWithoutBooks() {
        val myList = WorkList("my", "Watchlist", ListKind.Manual, builtIn = true, workCount = 2, previewWorks = listOf(work("m1", WorkKind.Movie), work("b1", WorkKind.Book)))
        val smart = WorkList("s", "90s comedies", ListKind.Smart, builtIn = false, workCount = 3, previewWorks = listOf(work("m2", WorkKind.Movie)))
        val made = WorkList("d", "Date Night", ListKind.Manual, builtIn = false, workCount = 0, previewWorks = emptyList())
        val later = WorkList("x", "Later", ListKind.Unknown, builtIn = false, workCount = 1)
        assertEquals(
            listOf(Shelf(myList, listOf(work("m1", WorkKind.Movie))), Shelf(smart, smart.previewWorks.orEmpty())),
            shelves(listOf(myList, smart, made, later)),
        )
    }

    @Test
    fun aListWithNothingTheTvPlaysHasNoShelf() {
        val myList = WorkList("my", "Watchlist", ListKind.Manual, builtIn = true, workCount = 1, previewWorks = listOf(work("b1", WorkKind.Book)))
        assertEquals(emptyList(), shelves(listOf(myList)))
        assertEquals(emptyList(), shelves(listOf(myList.copy(workCount = 0, previewWorks = emptyList()))))
    }

    @Test
    fun anEmptyListSaysWhy() {
        val manual = WorkList("d", "Date Night", ListKind.Manual, builtIn = false, workCount = 0)
        val rules = SmartListRules(WorkQuery(listOf(WorkKind.Movie)))
        val smart = WorkList("s", "90s comedies", ListKind.Smart, builtIn = false, workCount = 0, smart = rules)
        val broken = smart.copy(smart = rules.copy(errors = listOf(FieldError("genre", "unknownField"))))
        assertEquals(R.string.list_empty, emptyListMessage(manual))
        assertEquals(R.string.list_nothing_matches, emptyListMessage(smart))
        assertEquals(R.string.list_rules_broken, emptyListMessage(broken))
    }
}
