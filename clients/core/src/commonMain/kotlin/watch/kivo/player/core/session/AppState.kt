package watch.kivo.player.core.session

import watch.kivo.player.core.server.Compatibility
import watch.kivo.player.core.server.SavedServer
import watch.kivo.player.core.server.SignedInUser

/** Where the app is ([KivoClient.state]), which its root shows: starting, signing in, unable to reach its server, or signed in to one. */
sealed interface AppState {
    /** Opening the server last signed in to, when there is one. */
    data object Starting : AppState

    /** Signing in: to [server] when the session on it ended, else to one the person chooses. */
    data class SignedOut(val server: SavedServer?) : AppState

    /** The saved server answers at none of its addresses, and the device keeps no downloads of it to open it for. */
    data class Unreachable(val server: SavedServer) : AppState

    /** Signed in to [session]'s server, until it's signed out or left for another. */
    data class SignedIn(val session: KivoSession) : AppState
}

/**
 * A session as its screens show it ([KivoSession.state]): the [server] as
 * saved, who's signed in ([user]), whether the server isn't answering
 * ([unreachable]), whether the app and it work together ([compatibility]),
 * and the base URL it's reached at ([address]).
 */
data class SessionState(
    val server: SavedServer,
    val user: SignedInUser?,
    val unreachable: Boolean,
    val compatibility: Compatibility,
    val address: String,
)
