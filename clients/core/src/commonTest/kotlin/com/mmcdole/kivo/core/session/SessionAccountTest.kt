package com.mmcdole.kivo.core.session

import com.mmcdole.kivo.api.models.Session
import com.mmcdole.kivo.api.models.SessionKind
import com.mmcdole.kivo.api.models.SessionList
import com.mmcdole.kivo.core.Done
import com.mmcdole.kivo.core.FakeServer
import com.mmcdole.kivo.core.MemoryStore
import com.mmcdole.kivo.core.ProblemCode
import com.mmcdole.kivo.core.empty
import com.mmcdole.kivo.core.json
import com.mmcdole.kivo.core.player.Autoplay
import com.mmcdole.kivo.core.problem
import io.ktor.http.HttpStatusCode
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue
import kotlin.time.Instant

class SessionAccountTest {
    @Test
    fun listsWhereTheUserIsSignedInAndSignsOneOut() = runTest {
        val server = FakeServer()
        val at = Instant.fromEpochSeconds(1_800_000_000)
        val sessions = listOf(
            Session("d1", SessionKind.App, "Anna's iPhone", at, at, current = true),
            Session("d2", SessionKind.App, "Living Room", at, at, current = false),
        )
        server.on("GET", "/api/v1/sessions") { json(SessionList.serializer(), SessionList(sessions)) }
        server.on("DELETE", "/api/v1/sessions/d2") { empty() }
        server.on("DELETE", "/api/v1/sessions") { empty() }
        val account = SessionAccount(server.connection(), Autoplay(), {}, backgroundScope)

        assertEquals(
            listOf(
                SignedInDevice("d1", "Anna's iPhone", SessionKind.App, null, at.toEpochMilliseconds(), current = true),
                SignedInDevice("d2", "Living Room", SessionKind.App, null, at.toEpochMilliseconds(), current = false),
            ),
            account.sessions(),
        )
        assertEquals(Done.Ok(Unit), account.signOutSession("d2"))
        assertEquals(Done.Ok(Unit), account.signOutEverywhereElse())

        assertEquals(1, server.to("DELETE", "/api/v1/sessions/d2").size)
        assertEquals("except=current", server.to("DELETE", "/api/v1/sessions").single().query)
    }

    @Test
    fun aWrongCurrentPasswordKeepsThisSessionSignedIn() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val connection = server.connection(MemoryStore(mutableMapOf("kivo.token.server-1" to "tok")))
        assertTrue(connection.restore())
        val account = SessionAccount(connection, Autoplay(), {}, backgroundScope)

        for (status in listOf(HttpStatusCode.Unauthorized, HttpStatusCode.BadRequest)) {
            server.on("POST", "/api/v1/users/me/change-password") { problem(status, "wrongPassword") }
            val failed = assertIs<Done.Failed>(account.changePassword("wrong", "a new password", signOutOthers = true))
            assertEquals(ProblemCode.WrongPassword, failed.problem.knownCode)
            assertTrue(connection.signedIn.value)
        }

        server.on("POST", "/api/v1/users/me/change-password") { empty() }
        assertEquals(Done.Ok(Unit), account.changePassword("right", "a new password", signOutOthers = false))
        assertEquals(
            """{"currentPassword":"right","password":"a new password","signOutOthers":false}""",
            server.to("POST", "/api/v1/users/me/change-password").last().body,
        )
    }
}
