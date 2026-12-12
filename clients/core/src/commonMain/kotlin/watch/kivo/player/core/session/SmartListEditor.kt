package watch.kivo.player.core.session

import watch.kivo.player.api.models.WorkField
import watch.kivo.player.api.models.WorkFieldType
import watch.kivo.player.api.models.WorkFieldValue
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.core.Done
import watch.kivo.player.core.catalog.SmartListDraft
import watch.kivo.player.core.catalog.SmartListRefusal
import watch.kivo.player.core.catalog.SmartLists
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay

/** The editable catalog and either a draft or the reason the saved list must be left alone. */
class SmartListStart internal constructor(val fields: List<WorkField>, name: String, query: WorkQuery?) {
    val refusal: SmartListRefusal? = query?.let { SmartLists.refusal(it, fields) }
    val draft: SmartListDraft? = if (refusal == null) SmartLists.draft(name, query, fields) else null
}

/** The native forms own the draft and cancel obsolete reads when their inputs change. */
class SmartListEditor internal constructor(private val library: SessionLibrary) {
    @Throws(Exception::class)
    suspend fun load(name: String, query: WorkQuery?): SmartListStart =
        SmartListStart(library.workFields().filter { it.type != WorkFieldType.Unknown }, name, query)

    /** Called with the draft's previewQuery, so editing its name doesn't restart a count. */
    @Throws(Exception::class)
    suspend fun count(query: WorkQuery): Int {
        delay(READ_DELAY_MS)
        return library.countMatching(query)
    }

    @Throws(Exception::class)
    suspend fun values(field: String, search: String): List<WorkFieldValue> {
        if (search.isNotEmpty()) delay(READ_DELAY_MS)
        return library.workFieldValues(field, search.trim().ifEmpty { null }, null)
    }

    /** No request for an incomplete draft. An edit replaces the name and query together. */
    @Throws(CancellationException::class)
    suspend fun save(listId: String?, draft: SmartListDraft): Done<WorkList>? {
        if (!draft.isReady) return null
        val name = draft.name.trim()
        return if (listId == null) library.createSmartList(name, draft.query) else library.updateList(listId, name, draft.query)
    }
}

private const val READ_DELAY_MS = 350L
