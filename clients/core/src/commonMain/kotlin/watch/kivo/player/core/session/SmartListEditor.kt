package watch.kivo.player.core.session

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import watch.kivo.player.api.models.ListCreate
import watch.kivo.player.api.models.ListUpdate
import watch.kivo.player.api.models.SmartListRulesInput
import watch.kivo.player.api.models.WorkField
import watch.kivo.player.api.models.WorkFieldType
import watch.kivo.player.api.models.WorkFieldValue
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.api.models.WorkQueryRequest
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.catalog.SmartListDraft
import watch.kivo.player.core.catalog.SmartListRefusal
import watch.kivo.player.core.catalog.SmartLists
import watch.kivo.player.core.done
import watch.kivo.player.core.quietly
import watch.kivo.player.core.server.ServerConnection

/** The editable catalog and either a draft or the reason the saved list must be left alone. */
class SmartListStart internal constructor(val fields: List<WorkField>, name: String, query: WorkQuery?) {
    val refusal: SmartListRefusal? = query?.let { SmartLists.refusal(it, fields) }
    val draft: SmartListDraft? = if (refusal == null) SmartLists.draft(name, query, fields) else null
}

/** The native forms own the draft and cancel obsolete reads when their inputs change. */
class SmartListEditor internal constructor(private val connection: ServerConnection) {
    @Throws(Exception::class)
    suspend fun load(name: String, query: WorkQuery?): SmartListStart =
        SmartListStart(fields().filter { it.type != WorkFieldType.Unknown }, name, query)

    /** Called with the draft's previewQuery, so editing its name doesn't restart a count. */
    @Throws(Exception::class)
    suspend fun count(query: WorkQuery): Int {
        delay(READ_DELAY_MS)
        return connection.works.queryWorks(WorkQueryRequest(query, limit = 1)).result().total ?: 0
    }

    @Throws(Exception::class)
    suspend fun values(field: String, search: String): List<WorkFieldValue> {
        if (search.isNotEmpty()) delay(READ_DELAY_MS)
        return workFieldValues(field, search.trim().ifEmpty { null }, null)
    }

    /** The fields a rule can use, for a builder. */
    @Throws(Exception::class)
    suspend fun fields(): List<WorkField> = connection.works.listWorkFields().result().items

    /** A field's values the user can see: those matching [search], or the ones named by [ids]. */
    private suspend fun workFieldValues(field: String, search: String?, ids: List<String>?): List<WorkFieldValue> =
        connection.works.listWorkFieldValues(field, search, ids = ids).result().items

    /** The names of [query]'s chosen values, by `SmartLists.nameKey`, as far as they can be read. */
    @Throws(Exception::class)
    suspend fun names(query: WorkQuery, fields: List<WorkField>): Map<String, String> = buildMap {
        for ((field, values) in SmartLists.valuesToName(query, fields)) {
            quietly {
                for (found in workFieldValues(field, null, values.toList())) put(SmartLists.nameKey(field, found.value), found.name)
            }
        }
    }

    /** No request for an incomplete draft. An edit replaces the name and query together. */
    @Throws(CancellationException::class)
    suspend fun save(listId: String?, draft: SmartListDraft): Done<WorkList>? {
        if (!draft.isReady) return null
        val name = draft.name.trim()
        val query = SmartListRulesInput(draft.query)
        return done {
            if (listId == null) connection.works.createList(ListCreate(name, query)).result()
            else connection.works.updateList(listId, ListUpdate(name, query)).result()
        }
    }
}

private const val READ_DELAY_MS = 350L
