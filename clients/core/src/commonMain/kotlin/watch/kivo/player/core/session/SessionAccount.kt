package watch.kivo.player.core.session

import watch.kivo.player.api.apis.SessionsApi
import watch.kivo.player.api.check
import watch.kivo.player.api.models.ClientPlatform
import watch.kivo.player.api.models.CurrentUser
import watch.kivo.player.api.models.CurrentUserPasswordChange
import watch.kivo.player.api.models.CurrentUserUpdate
import watch.kivo.player.api.models.LibraryLayoutItem
import watch.kivo.player.api.models.PlaybackPreferencesUpdate
import watch.kivo.player.api.models.SessionKind
import watch.kivo.player.api.models.SubtitleMode
import watch.kivo.player.api.result
import watch.kivo.player.core.Done
import watch.kivo.player.core.ProblemCode
import watch.kivo.player.core.RequestProblem
import watch.kivo.player.core.server.ServerConnection
import watch.kivo.player.core.done
import watch.kivo.player.core.server.Invalidation
import watch.kivo.player.core.player.Autoplay
import watch.kivo.player.core.quietly
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch

/**
 * The signed-in user's account on the server ([KivoSession.account]): who
 * they are, their playback preferences and libraries' order, their password,
 * and where they're signed in. Each answer naming the user updates who the
 * connection keeps as signed in.
 */
class SessionAccount internal constructor(
    private val connection: ServerConnection,
    private val autoplay: Autoplay,
    private val rereadLibraries: () -> Unit,
    private val scope: CoroutineScope,
) {
    @Throws(Exception::class)
    suspend fun currentUser(): CurrentUser = connection.users.getCurrentUser().result().also { connection.keep(it) }.also(::follow)

    /** Changes the audio and subtitle preferences [update] gives, leaving the rest; up next in every player follows its autoplay. */
    @Throws(CancellationException::class)
    suspend fun updatePlayback(update: PlaybackPreferencesUpdate): Done<CurrentUser> = done {
        connection.users.updateCurrentUser(CurrentUserUpdate(playback = update)).result()
            .also { connection.keep(it) }
            .also(::follow)
    }

    /** The preferred audio language (BCP 47), or null for the original language. */
    @Throws(CancellationException::class)
    suspend fun setAudioLanguage(language: String?): Done<CurrentUser> =
        updatePlayback(PlaybackPreferencesUpdate(audioLanguage = language.orEmpty()))

    /** `none`, `forced`, `smart` or `always`. */
    @Throws(CancellationException::class)
    suspend fun setSubtitleMode(mode: SubtitleMode): Done<CurrentUser> = updatePlayback(PlaybackPreferencesUpdate(subtitleMode = mode))

    /** The preferred subtitle language (BCP 47), or null for the server's metadata language. */
    @Throws(CancellationException::class)
    suspend fun setSubtitleLanguage(language: String?): Done<CurrentUser> =
        updatePlayback(PlaybackPreferencesUpdate(subtitleLanguage = language.orEmpty()))

    @Throws(CancellationException::class)
    suspend fun setRememberTracks(remember: Boolean): Done<CurrentUser> =
        updatePlayback(PlaybackPreferencesUpdate(rememberSeriesTracks = remember))

    /** Whether up next plays the next episode by itself. */
    @Throws(CancellationException::class)
    suspend fun setAutoplayNext(autoplay: Boolean): Done<CurrentUser> =
        updatePlayback(PlaybackPreferencesUpdate(autoplayNext = autoplay))

    /** Up next plays on by itself as [user]'s preferences say, in every player of the app. */
    private fun follow(user: CurrentUser) {
        autoplay.enabled = user.playback.autoplayNext
    }

    /** Reads the user again for up next, as its autoplay may have changed on another device; a failed read keeps the last. */
    internal fun readAutoplay() {
        scope.launch { quietly { currentUser() } }
    }

    /**
     * Reads the user again each time [invalidations] say everything may have
     * changed, as after a reconnect, until cancelled; a read that fails waits
     * for the next.
     */
    internal suspend fun refreshOn(invalidations: Flow<Invalidation>) {
        invalidations.collect {
            if (it != Invalidation.Everything) return@collect
            quietly { currentUser() }
        }
    }

    /** The libraries' order and which are pinned, every library the user sees; [SessionLibrary.libraries] reads them again. */
    @Throws(CancellationException::class)
    suspend fun setLibraryLayout(choices: List<LibraryLayoutItem>): Done<CurrentUser> = done {
        connection.users.updateCurrentUser(CurrentUserUpdate(libraryLayout = choices)).result()
            .also { connection.keep(it) }
            .also { rereadLibraries() }
    }

    /**
     * Changes the user's password, keeping this app signed in; with
     * [signOutOthers], every other browser and app of the user is signed out.
     * A wrong [current] password, however the server words it, fails with
     * [ProblemCode.WrongPassword], never a sign-out.
     */
    @Throws(CancellationException::class)
    suspend fun changePassword(current: String, password: String, signOutOthers: Boolean): Done<Unit> =
        when (val done = done { connection.users.changeCurrentUserPassword(CurrentUserPasswordChange(current, password, signOutOthers)).check() }) {
            is Done.Ok -> done
            is Done.Failed -> {
                val problem = done.problem
                val code = problem.knownCode
                // The server's refusal of the password, never of the session.
                val wrong = code == ProblemCode.WrongPassword || code == ProblemCode.InvalidCredentials ||
                    problem is RequestProblem.SignedOut || (problem as? RequestProblem.Refused)?.status == 401
                if (!wrong) {
                    done
                } else {
                    val refused = problem as? RequestProblem.Refused
                    Done.Failed(RequestProblem.Refused(refused?.status ?: 401, ProblemCode.WrongPassword.value, refused?.message, refused?.problem))
                }
            }
        }

    /** Where the user is signed in, most recently used first. */
    @Throws(Exception::class)
    suspend fun sessions(): List<SignedInDevice> = connection.sessions.listSessions().result().items.map {
        SignedInDevice(it.id, it.name, it.kind, it.device?.platform, it.lastUsedAt.toEpochMilliseconds(), it.current)
    }

    @Throws(CancellationException::class)
    suspend fun signOutSession(id: String): Done<Unit> = done { connection.sessions.deleteSession(id).check() }

    /** Signs every other session of the user out, keeping this app's. */
    @Throws(CancellationException::class)
    suspend fun signOutEverywhereElse(): Done<Unit> = done {
        connection.sessions.deleteOtherSessions(SessionsApi.ExceptDeleteOtherSessions.current).check()
    }

    companion object {
        /** The shortest new password the server takes. */
        const val MIN_PASSWORD_LENGTH = 8
    }
}

/** One of the browsers and apps the user is signed in on, as "Signed-in devices" lists them. */
data class SignedInDevice(
    val id: String,
    val name: String,
    val kind: SessionKind,
    /** Null when the client gave none. */
    val platform: ClientPlatform?,
    val lastUsedEpochMs: Long,
    /** This app's own. */
    val current: Boolean,
)
