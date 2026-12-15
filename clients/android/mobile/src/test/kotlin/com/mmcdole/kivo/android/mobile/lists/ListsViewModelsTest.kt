package com.mmcdole.kivo.android.mobile.lists

import com.mmcdole.kivo.android.mobile.CoreTest
import com.mmcdole.kivo.android.mobile.awaitValue
import com.mmcdole.kivo.android.mobile.refuse
import com.mmcdole.kivo.android.mobile.reply
import com.mmcdole.kivo.android.mobile.ui.CardShape
import com.mmcdole.kivo.android.mobile.ui.listShapeOf
import com.mmcdole.kivo.android.mobile.ui.shapeOf
import com.mmcdole.kivo.android.mobile.work
import watch.kivo.player.api.models.ListKind
import watch.kivo.player.api.models.ListSort
import watch.kivo.player.api.models.RuleGroupMatch
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkField
import watch.kivo.player.api.models.WorkFieldList
import watch.kivo.player.api.models.WorkFieldOp
import watch.kivo.player.api.models.WorkFieldType
import watch.kivo.player.api.models.WorkFieldValueSource
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkLists
import watch.kivo.player.api.models.WorkSummaryPage
import com.mmcdole.kivo.android.mobile.waitFor
import io.ktor.http.content.OutgoingContent
import java.util.concurrent.CopyOnWriteArrayList
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpStatusCode
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ListsViewModelsTest : CoreTest() {
    private val myList = WorkList("my", "Watchlist", ListKind.Manual, builtIn = true, workCount = 2)
    private val dateNight = WorkList("d", "Date Night", ListKind.Manual, builtIn = false, workCount = 1)
    private var lists = listOf(myList, dateNight, WorkList("x", "Later", ListKind.Smart, builtIn = false, workCount = 9))
    private var held = listOf("my")

    init {
        server.get("/api/v1/lists", WorkLists.serializer()) { WorkLists(lists) }
        server.get("/api/v1/works/m1", WorkDetail.serializer()) {
            WorkDetail(
                id = "m1", kind = WorkKind.Movie, title = "m1", matchState = MatchState.Matched, available = true, images = WorkImages(),
                genres = emptyList(), studios = emptyList(), credits = emptyList(), externalIds = emptyList(), versions = emptyList(),
                extras = emptyList(), collections = emptyList(), listIds = held,
            )
        }
        server.on("POST", "/api/v1/lists/d/works") { respond("", HttpStatusCode.NoContent) }
        server.on("DELETE", "/api/v1/lists/my/works/m1") { respond("", HttpStatusCode.NoContent) }
        server.on("POST", "/api/v1/lists") {
            reply(WorkList.serializer(), WorkList("n", "Road Trip", ListKind.Manual, builtIn = false, workCount = 0), HttpStatusCode.Created)
        }
        server.on("POST", "/api/v1/lists/n/works") { respond("", HttpStatusCode.NoContent) }
        server.on("PATCH", "/api/v1/lists/d") { refuse(HttpStatusCode.Conflict, "nameTaken") }
    }

    @Test
    fun theTabShelvesEveryListInItsOrderWithItsFirstWorks() {
        val smart = WorkList("x", "Later", ListKind.Smart, builtIn = false, workCount = 9)
        lists = listOf(myList.copy(previewWorks = listOf(work("m1"), work("m2"))), dateNight, smart, WorkList("y", "Other", ListKind.Unknown, builtIn = false, workCount = 1))
        val model = held { ListsViewModel(signIn()) }
        val state = awaitValue(model.state) { it.lists != null }
        assertEquals(listOf("my", "d", "x"), state.shelves.map { it.id })
        assertEquals(listOf("m1", "m2"), state.shelves.first().previewWorks?.map { it.id })
        assertTrue("GET /api/v1/lists?previews=true" in server.seen, server.seen.toString())
    }

    @Test
    fun anEmptyMyListIsLeftOut() {
        lists = listOf(myList.copy(workCount = 0), dateNight.copy(workCount = 0))
        val model = held { ListsViewModel(signIn()) }
        val state = awaitValue(model.state) { it.lists != null }
        assertEquals(listOf(dateNight.copy(workCount = 0)), state.shelves)
    }

    @Test
    fun theChooserTicksTheListsHoldingTheWorkAndAddsOrRemovesAsTapped() {
        val model = held { AddToListViewModel(signIn(), "m1") }
        val choices = awaitValue(model.choices) { it != null }!!
        assertEquals(listOf("my" to true, "d" to false), choices.map { it.list.id to it.holding })
        model.toggle(choices.first { it.list.id == "my" })
        model.toggle(choices.first { it.list.id == "d" })
        runBlocking {
            withTimeout(5_000) { while ("DELETE /api/v1/lists/my/works/m1" !in server.seen || "POST /api/v1/lists/d/works" !in server.seen) delay(10) }
        }
    }

    @Test
    fun aTapShowsAtOnceAndARefusedOneGoesBackAndSaysWhy() {
        val answer = CompletableDeferred<Unit>()
        server.on("POST", "/api/v1/lists/d/works") {
            answer.await()
            refuse(HttpStatusCode.Conflict, "nameTaken")
        }
        val model = held { AddToListViewModel(signIn(), "m1") }
        val choices = awaitValue(model.choices) { it != null }!!
        model.toggle(choices.first { it.list.id == "d" })
        awaitValue(model.choices) { shown -> shown!!.first { it.list.id == "d" }.holding }
        answer.complete(Unit)
        assertEquals("nameTaken", awaitValue(model.problem) { it != null }?.code)
        awaitValue(model.choices) { shown -> !shown!!.first { it.list.id == "d" }.holding }
        model.dismissProblem()
        assertNull(model.problem.value)
    }

    @Test
    fun aNewRuleWaitsForItsFieldAndOpensOnIt() {
        val genre = WorkField("genre", "Genre", WorkFieldType.Choice, listOf(WorkFieldOp("anyOf", -1)), listOf(WorkKind.Movie), sortable = false, valueSource = WorkFieldValueSource.Inline)
        server.get("/api/v1/work-fields", WorkFieldList.serializer()) { WorkFieldList(listOf(genre)) }
        val model = held { SmartListBuilderViewModel(signIn(), null, "", null) }
        awaitValue(model.state) { it.draft != null }
        model.chooseField(BuilderPage.NewRule(null))
        assertEquals(BuilderPage.NewRule(null), model.state.value.page)
        assertTrue(model.state.value.draft!!.rules.isEmpty())
        model.addRule(genre, null)
        val state = model.state.value
        val rule = state.draft!!.rules.single()
        assertEquals("genre", rule.field)
        assertEquals("anyOf", rule.op)
        assertEquals(BuilderPage.EditingRule(rule.id), state.page)
    }

    @Test
    fun aNewGroupWaitsForItsFieldThenMatchesAnyWithOneBlankRuleOpen() {
        val genre = WorkField("genre", "Genre", WorkFieldType.Choice, listOf(WorkFieldOp("anyOf", -1)), listOf(WorkKind.Movie), sortable = false, valueSource = WorkFieldValueSource.Inline)
        server.get("/api/v1/work-fields", WorkFieldList.serializer()) { WorkFieldList(listOf(genre)) }
        val model = held { SmartListBuilderViewModel(signIn(), null, "", null) }
        awaitValue(model.state) { it.draft != null }
        model.chooseField(BuilderPage.NewGroup)
        assertEquals(BuilderPage.NewGroup, model.state.value.page)
        assertTrue(model.state.value.draft!!.groups.isEmpty())
        model.addGroup(genre)
        val state = model.state.value
        val group = state.draft!!.groups.single()
        val rule = group.rules.single()
        assertEquals(RuleGroupMatch.Any, group.match)
        assertEquals("genre", rule.field)
        assertTrue(rule.values.isEmpty())
        assertEquals(BuilderPage.EditingRule(rule.id), state.page)
    }

    @Test
    fun anEpisodeIsAPosterInAListAndLandscapeElsewhere() {
        val episode = work("e1", kind = WorkKind.Episode)
        assertEquals(CardShape.Poster, listShapeOf(episode))
        assertEquals(CardShape.Landscape, shapeOf(episode))
        assertEquals(CardShape.Landscape, listShapeOf(work("v1", kind = WorkKind.Video)))
    }

    @Test
    fun newListMakesTheListWithTheWorkOnIt() {
        val model = held { AddToListViewModel(signIn(), "m1") }
        assertNull(runBlocking { model.create("Road Trip") })
        assertTrue("POST /api/v1/lists" in server.seen)
        assertTrue("POST /api/v1/lists/n/works" in server.seen)
    }

    /** A model of Date Night, whose custom order is a, b, c, with every move's body in [moves]. */
    private fun reordering(moves: MutableList<String>, answer: suspend () -> Boolean = { true }): ListViewModel {
        server.get("/api/v1/lists/d/works", WorkSummaryPage.serializer()) { WorkSummaryPage(listOf(work("a"), work("b"), work("c")), total = 3) }
        server.on("POST", "/api/v1/lists/d/move") { request ->
            moves += (request.body as OutgoingContent.ByteArrayContent).bytes().decodeToString()
            if (answer()) respond("", HttpStatusCode.NoContent) else refuse(HttpStatusCode.Conflict, "conflict")
        }
        return held { ListViewModel(signIn(), "d") }
    }

    private fun rows(model: ListViewModel) = model.reorder.value?.works?.map { it.id }

    @Test
    fun reorderShowsTheCustomOrderAndSavesARowWhereItIsLetGo() {
        val moves = CopyOnWriteArrayList<String>()
        val model = reordering(moves)
        assertNull(model.reorder.value)
        model.startReorder()
        awaitValue(model.reorder) { it?.works != null }
        assertTrue(server.seen.any { it.startsWith("GET /api/v1/lists/d/works?") && "sort=custom" in it }, server.seen.toString())

        // A drag passes over rows, and only letting go is sent.
        model.moveRow(2, 1)
        model.moveRow(1, 0)
        assertEquals(listOf("c", "a", "b"), rows(model))
        assertTrue(moves.isEmpty())
        model.saveMove("c")
        model.step(1, 1)
        assertEquals(listOf("c", "b", "a"), rows(model))
        model.step(2, 1)
        waitFor { moves.size == 2 }
        assertEquals(listOf("""{"workIds":["c"]}""", """{"workIds":["a"],"afterWorkId":"b"}"""), moves.toList())

        model.endReorder()
        assertNull(model.reorder.value)
    }

    @Test
    fun aRefusedMoveReadsTheOrderAgainAndSaysWhy() {
        val answer = CompletableDeferred<Unit>()
        val model = reordering(CopyOnWriteArrayList()) {
            answer.await()
            false
        }
        model.startReorder()
        awaitValue(model.reorder) { it?.works != null }
        model.step(0, 1)
        assertEquals(listOf("b", "a", "c"), rows(model))
        answer.complete(Unit)
        assertEquals("conflict", awaitValue(model.problem) { it != null }?.code)
        awaitValue(model.reorder) { state -> state?.works?.map { it.id } == listOf("a", "b", "c") }
    }

    @Test
    fun aManualListsSortShowsAsChosenAndARefusedOneGoesBack() {
        lists = listOf(myList, dateNight.copy(sort = ListSort.Title), WorkList("x", "Later", ListKind.Smart, builtIn = false, workCount = 9))
        val answer = CompletableDeferred<Unit>()
        server.on("PATCH", "/api/v1/lists/d") {
            answer.await()
            refuse(HttpStatusCode.Conflict, "conflict")
        }
        val model = held { ListViewModel(signIn(), "d") }
        assertEquals(ListSort.Title, awaitValue(model.sort) { it != null })
        model.chooseSort(ListSort.Rating)
        assertEquals(ListSort.Rating, awaitValue(model.sort) { it != ListSort.Title })
        answer.complete(Unit)
        assertEquals("conflict", awaitValue(model.problem) { it != null }?.code)
        assertEquals(ListSort.Title, awaitValue(model.sort) { it != ListSort.Rating })

    }

    @Test
    fun aNameInUseIsSaidSo() {
        val model = held { ListViewModel(signIn(), "d") }
        assertEquals("nameTaken", runBlocking { model.rename("Date Night") }?.code)
    }
}
