package org.famlogic.core.session

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.IdentityApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.LoginRequest
import org.famlogic.core.api.models.Me
import org.famlogic.core.api.models.SetupRequest

/** The sign-in that is kept on this device. The token is the credential: never log it. */
data class StoredSession(val token: String, val deviceId: String, val accountId: String)

/** Where the session is kept. The app supplies one backed by encrypted storage. */
interface SessionStore {
    fun load(): StoredSession?
    fun save(session: StoredSession)
    fun clear()
}

class InMemorySessionStore : SessionStore {
    private var s: StoredSession? = null
    override fun load() = s
    override fun save(session: StoredSession) { s = session }
    override fun clear() { s = null }
}

/** What the app should show first. */
sealed interface StartState {
    data class SignedIn(val me: Me) : StartState
    data object NeedsSetup : StartState
    /** The server has no setup password, so setup is turned off until its operator sets one. */
    data object SetupOff : StartState
    data object NeedsSignIn : StartState
    data class Unreachable(val message: String) : StartState
}

/** A sign-in that did not work, in words that are safe to show. */
class SignInFailed(message: String) : Exception(message)

class SessionManager(
    private val baseUrl: String,
    private val store: SessionStore,
    client: Call.Factory = ApiClient.defaultClient,
    private val deviceName: String = "Android device",
) {
    private val identity = IdentityApi(baseUrl, client)

    private fun useToken(token: String?) { ApiClient.accessToken = token }

    /** Work out what to show: an existing sign-in that still works, or setup, or sign-in. */
    suspend fun start(): StartState {
        store.load()?.let { saved ->
            useToken(saved.token)
            try {
                return StartState.SignedIn(identity.me())
            } catch (e: IOException) {
                return StartState.Unreachable(UNREACHABLE)
            } catch (e: ClientException) {
                // Signed out or revoked elsewhere: forget it and carry on to sign-in.
                store.clear()
                useToken(null)
            }
        }
        return try {
            val s = identity.setupStatus()
            when {
                s.needsSetup && s.setupEnabled -> StartState.NeedsSetup
                s.needsSetup -> StartState.SetupOff
                else -> StartState.NeedsSignIn
            }
        } catch (e: IOException) {
            StartState.Unreachable(UNREACHABLE)
        }
    }

    suspend fun signIn(username: String, password: String): Me {
        try {
            val r = identity.login(LoginRequest(username.trim(), password, deviceName, LoginRequest.DeviceKind.DeviceKindPhone))
            store.save(StoredSession(r.token, r.deviceId, r.accountId))
            useToken(r.token)
            return identity.me()
        } catch (e: ClientException) {
            throw SignInFailed(if (e.statusCode == 429) "Too many tries. Wait a minute and try again." else "That username or password is not right.")
        } catch (e: IOException) {
            throw SignInFailed(UNREACHABLE)
        }
    }

    /** First-run setup: the first account and the family's first group. The server's own words are shown if it refuses. */
    suspend fun setup(setupPassword: String, username: String, password: String, groupName: String): Me {
        try {
            val r = identity.setup(
                SetupRequest(
                    username = username.trim(),
                    password = password,
                    setupPassword = setupPassword,
                    groupName = groupName.trim(),
                    deviceName = deviceName,
                    deviceKind = SetupRequest.DeviceKind.SetupDeviceKindPhone,
                ),
            )
            store.save(StoredSession(r.token, r.deviceId, r.accountId))
            useToken(r.token)
            return identity.me()
        } catch (e: ClientException) {
            throw SignInFailed(ApiProblem.message(e))
        } catch (e: IOException) {
            throw SignInFailed(UNREACHABLE)
        }
    }

    suspend fun signOut() {
        try {
            identity.logout()
        } catch (_: Exception) {
            // The session may already be gone; forgetting it here is what matters.
        }
        store.clear()
        useToken(null)
    }

    private companion object {
        const val UNREACHABLE = "Cannot reach the server. Check the connection and try again."
    }
}
