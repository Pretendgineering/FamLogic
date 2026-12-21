package org.famlogic.core.session

import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.famlogic.core.api.infrastructure.ApiClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

class SessionManagerTest {
    private lateinit var server: MockWebServer
    private lateinit var store: InMemorySessionStore
    private lateinit var manager: SessionManager

    @Before
    fun setUp() {
        server = MockWebServer().also { it.start() }
        store = InMemorySessionStore()
        manager = SessionManager(server.url("/").toString().trimEnd('/'), store, deviceName = "Test phone")
    }

    @After
    fun tearDown() {
        ApiClient.accessToken = null
        server.shutdown()
    }

    private fun json(code: Int, body: String) = MockResponse().setResponseCode(code).setHeader("Content-Type", "application/json").setBody(body)

    @Test
    fun aFreshServerNeedsSetupOnlyWhenSetupIsEnabled() = runBlocking {
        server.enqueue(json(200, """{"needsSetup":true,"setupEnabled":true}"""))
        assertEquals(StartState.NeedsSetup, manager.start())
        server.enqueue(json(200, """{"needsSetup":true,"setupEnabled":false}"""))
        assertEquals(StartState.SetupOff, manager.start())
        server.enqueue(json(200, """{"needsSetup":false,"setupEnabled":true}"""))
        assertEquals(StartState.NeedsSignIn, manager.start())
    }

    @Test
    fun signInKeepsTheSessionAndSendsTheDeviceName() = runBlocking {
        server.enqueue(json(200, """{"token":"fls_abc","expiresAt":"2027-01-01T00:00:00Z","accountId":"acc_1","deviceId":"dev_1"}"""))
        server.enqueue(json(200, """{"accountId":"acc_1","username":"Jules","deviceId":"dev_1"}"""))
        val me = manager.signIn("  Jules ", "correct horse battery")
        assertEquals("Jules", me.username)
        assertEquals(StoredSession("fls_abc", "dev_1", "acc_1"), store.load())
        val login = server.takeRequest()
        assertEquals("/v1/session", login.path)
        assertTrue(login.body.readUtf8().contains(""""deviceName":"Test phone""""))
        assertEquals("Bearer fls_abc", server.takeRequest().getHeader("Authorization"))
    }

    @Test
    fun aWrongPasswordGivesAPlainMessageAndKeepsNothing() = runBlocking {
        server.enqueue(json(401, """{"error":"that username or password is not right"}"""))
        try {
            manager.signIn("Jules", "nope")
            fail("expected a refusal")
        } catch (e: SignInFailed) {
            assertEquals("That username or password is not right.", e.message)
        }
        assertNull(store.load())
    }

    @Test
    fun aSavedSessionThatNoLongerWorksIsForgotten() = runBlocking {
        store.save(StoredSession("fls_old", "dev_1", "acc_1"))
        server.enqueue(json(401, """{"error":"not signed in"}"""))
        server.enqueue(json(200, """{"needsSetup":false,"setupEnabled":true}"""))
        assertEquals(StartState.NeedsSignIn, manager.start())
        assertNull(store.load())
    }

    @Test
    fun aSavedSessionThatWorksStartsSignedIn() = runBlocking {
        store.save(StoredSession("fls_ok", "dev_1", "acc_1"))
        server.enqueue(json(200, """{"accountId":"acc_1","username":"Jules","deviceId":"dev_1"}"""))
        val s = manager.start()
        assertTrue(s is StartState.SignedIn && s.me.username == "Jules")
    }

    @Test
    fun anUnreachableServerIsReportedNotTreatedAsSignedOut() = runBlocking {
        store.save(StoredSession("fls_ok", "dev_1", "acc_1"))
        server.shutdown()
        assertTrue(manager.start() is StartState.Unreachable)
        assertEquals("fls_ok", store.load()?.token)
    }

    @Test
    fun signOutForgetsTheSessionEvenWhenTheServerIsGone() = runBlocking {
        store.save(StoredSession("fls_ok", "dev_1", "acc_1"))
        server.shutdown()
        manager.signOut()
        assertNull(store.load())
        assertNull(ApiClient.accessToken)
    }
}
