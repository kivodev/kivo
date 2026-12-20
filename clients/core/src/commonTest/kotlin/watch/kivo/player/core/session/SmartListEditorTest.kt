package watch.kivo.player.core.session

import watch.kivo.player.api.infrastructure.ApiClient
import watch.kivo.player.api.models.ListCreate
import watch.kivo.player.api.models.ListKind
import watch.kivo.player.api.models.ListUpdate
import watch.kivo.player.api.models.SmartListRulesInput
import watch.kivo.player.api.models.WorkFieldList
import watch.kivo.player.api.models.WorkFieldValueList
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.core.FakeServer
import watch.kivo.player.core.catalog.SmartListDraft
import watch.kivo.player.core.catalog.SmartListRefusal
import watch.kivo.player.core.json
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SmartListEditorTest {
    private fun editor(server: FakeServer) = SmartListEditor(server.connection())

    @Test
    fun choicesUseTheSelectedKinds() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val path = "/api/v1/work-fields/tag/values"
        server.on("GET", path) { json(WorkFieldValueList.serializer(), WorkFieldValueList(emptyList())) }
        editor(server).values("tag", "", listOf(WorkKind.Movie, WorkKind.Series))
        assertEquals("kinds=movie&kinds=series", server.to("GET", path).single().query)
    }

    @Test
    fun aNewerQueryNeverOpensAsAnEditableDraft() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("GET", "/api/v1/work-fields") { json(WorkFieldList.serializer(), WorkFieldList(emptyList())) }
        val start = editor(server).load("Future", WorkQuery(listOf(WorkKind.Movie), version = 3))
        assertEquals(SmartListRefusal.NewerVersion, start.refusal)
        assertNull(start.draft)
    }

    @Test
    fun cancellingAStalePreviewBeforeItSettlesSkipsItsRequest() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("POST", "/api/v1/works/query") { json(WorkSummaryPage.serializer(), WorkSummaryPage(emptyList(), total = 4)) }
        val editor = editor(server)
        val stale = launch { editor.count(WorkQuery(listOf(WorkKind.Series))) }
        runCurrent()
        assertTrue(server.seen.isEmpty())
        stale.cancel()
        assertEquals(4, editor.count(WorkQuery(listOf(WorkKind.Movie))))
        assertEquals(1, server.to("POST", "/api/v1/works/query").size)
    }

    @Test
    fun savingRequiresACompleteDraftAndSendsTheTrimmedNameAndQueryTogether() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val list = WorkList("s", "Mine", ListKind.Smart, builtIn = false)
        server.on("POST", "/api/v1/lists") { json(WorkList.serializer(), list) }
        server.on("PATCH", "/api/v1/lists/s") { json(WorkList.serializer(), list) }
        val editor = editor(server)
        val draft = SmartListDraft(" Mine ", listOf(WorkKind.Movie), maxWorks = 10)
        assertNull(editor.save(null, draft.named(" ")))
        assertNull(editor.save("s", draft.showing(emptyList())))
        assertTrue(server.seen.isEmpty())

        assertEquals(list, editor.save(null, draft)?.getOrNull())
        val changed = draft.togglingLibrary("l1")
        assertEquals(list, editor.save("s", changed)?.getOrNull())
        val create = server.to("POST", "/api/v1/lists").single().body
        val update = server.to("PATCH", "/api/v1/lists/s").single().body
        assertEquals(ListCreate("Mine", SmartListRulesInput(draft.query)), ApiClient.JSON_DEFAULT.decodeFromString(ListCreate.serializer(), create))
        assertEquals(ListUpdate("Mine", SmartListRulesInput(changed.query)), ApiClient.JSON_DEFAULT.decodeFromString(ListUpdate.serializer(), update))
    }
}
