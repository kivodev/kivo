package watch.kivo.player.core.server

import watch.kivo.player.api.ProblemException
import watch.kivo.player.api.check
import watch.kivo.player.api.infrastructure.HttpResponse
import watch.kivo.player.api.models.CurrentUser
import watch.kivo.player.api.models.DeviceCodePoll
import watch.kivo.player.api.models.DeviceCodeCreate
import watch.kivo.player.api.models.Session
import watch.kivo.player.api.models.SessionCreate
import watch.kivo.player.api.models.SessionKind
import watch.kivo.player.api.result
import watch.kivo.player.core.UntrustedSignIn
import watch.kivo.player.core.quietly
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.withContext
import kotlin.time.Duration.Companion.seconds

/**
 * Signing this app in to a server: by username and password, or by a
 * device code another signed-in client approves, either way as an app
 * session whose token the [connection] keeps. [name] is the session's name,
 * which "Signed-in devices" lists, such as "Living Room"; what the app runs
 * on goes in its identity headers. [clientId] is this
 * install's [ClientId], so signing in again replaces this install's session
 * rather than adding one.
 */
internal class SignIn(
    private val connection: ServerConnection,
    private val name: String,
    private val clientId: String,
) {
    /** Signs in with a password; a wrong one is a [ProblemException]. */
    suspend fun withPassword(username: String, password: String): CurrentUser {
        val session = connection.sessions
            .createSession(SessionCreate(username, password, kind = SessionKind.App, name = name, clientId = clientId))
            .result()
        return signedIn(session)
    }

    /**
     * Starts a link code and polls until it's approved, denied or expires,
     * as often as the server says, or later after a throttled poll when the
     * server says. Collecting again starts a new code; cancelling stops
     * polling. A poll that fails to reach the server is tried again at the
     * next interval.
     */
    fun link(): Flow<LinkState> = flow {
        val link = connection.sessions.createDeviceCode(DeviceCodeCreate(name, clientId = clientId)).result()
        emit(LinkState.Waiting(link.code, link.linkUrl))
        val interval = link.pollIntervalSeconds.seconds
        while (true) {
            var wait = interval
            var approved: HttpResponse<Session>? = null
            val done: LinkState? = try {
                val poll = connection.sessions.pollDeviceCode(DeviceCodePoll(link.secret))
                poll.check()
                if (poll.status == 201) approved = poll
                null
            } catch (e: ProblemException) {
                when (e.code) {
                    "expired" -> LinkState.Expired
                    "denied" -> LinkState.Denied
                    "throttled" -> {
                        e.problem?.retryAfterSeconds?.let { wait = maxOf(wait, it.seconds) }
                        null
                    }
                    else -> throw e
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                null // The server can't be reached: poll again at the next interval.
            }
            if (approved != null) {
                emit(LinkState.SignedIn(signedIn(approved.body())))
                return@flow
            }
            if (done != null) {
                emit(done)
                return@flow
            }
            delay(wait)
        }
    }


    private suspend fun signedIn(session: Session): CurrentUser {
        val token = session.token ?: throw IllegalStateException("an app session came without its token")
        connection.signIn(token, session.serverKey)
        return try {
            connection.users.getCurrentUser().result().also { connection.keep(it) }
        } catch (t: Throwable) {
            withContext(NonCancellable) { quietly { connection.signOut() } }
            if (t is UntrustedAddress) throw UntrustedSignIn()
            throw t
        }
    }
}

/** Where a link code is. */
internal sealed interface LinkState {
    /** Show [code], and [linkUrl] as text and as a QR code, until someone answers it. */
    data class Waiting(val code: String, val linkUrl: String) : LinkState

    /** Approved: this app is signed in. */
    data class SignedIn(val user: CurrentUser) : LinkState

    /** Denied on the other device; collect again for a new code. */
    data object Denied : LinkState

    /** The code expired unanswered; collect again for a new one. */
    data object Expired : LinkState
}
