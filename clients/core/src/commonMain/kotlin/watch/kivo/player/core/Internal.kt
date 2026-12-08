package watch.kivo.player.core

import io.ktor.http.URLBuilder
import io.ktor.http.takeFrom
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.Json

/** How the core reads and writes the API's JSON: compact, and keys this version doesn't know are ignored. */
internal val kivoJson = Json { ignoreUnknownKeys = true }

/** [block]'s answer; null when it fails. A cancellation still cancels. */
internal suspend fun <T> quietly(block: suspend () -> T): T? = try {
    block()
} catch (e: CancellationException) {
    throw e
} catch (_: Exception) {
    null
}

/**
 * [relative] resolved against [base]: an absolute URL as it is, a path from
 * the root on its host, or another beside it, with its own query and none of
 * [base]'s.
 */
internal fun resolveUrl(base: String, relative: String): String =
    URLBuilder(base).apply {
        parameters.clear()
        fragment = ""
    }.takeFrom(relative).buildString()
