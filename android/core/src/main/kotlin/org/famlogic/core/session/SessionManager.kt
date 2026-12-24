package org.famlogic.core.session

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.IdentityApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AcceptInvitationRequest
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.InvitationToken
import org.famlogic.core.api.models.JoinWithInvitationRequest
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
    private val groups = GroupsApi(baseUrl, client)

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

    /** The group name an invitation is for, before anyone signs in. */
    suspend fun previewInvitation(token: String): String {
        try {
            return groups.previewInvitation(InvitationToken(token)).groupName
        } catch (e: ClientException) {
            throw SignInFailed(
                if (e.statusCode == 404) "This invitation does not work. It may have been used, cancelled or have expired. Ask the person who invited you for a new one."
                else ApiProblem.message(e),
            )
        } catch (e: IOException) {
            throw SignInFailed(UNREACHABLE)
        }
    }

    /** A new person: one step makes the account, uses the invitation and signs in. */
    suspend fun join(token: String, username: String, password: String, displayName: String): Joined {
        try {
            useToken(null)
            val r = groups.joinWithInvitation(
                JoinWithInvitationRequest(
                    token = token, username = username.trim(), password = password,
                    displayName = displayName.trim().ifEmpty { null }, deviceName = deviceName,
                    deviceKind = JoinWithInvitationRequest.DeviceKind.JoinDeviceKindPhone,
                ),
            )
            store.save(StoredSession(r.token, r.deviceId, r.accountId))
            useToken(r.token)
            return Joined(identity.me(), r.membership)
        } catch (e: ClientException) {
            throw SignInFailed(ApiProblem.message(e))
        } catch (e: IOException) {
            throw SignInFailed(UNREACHABLE)
        }
    }

    /** Someone with an account signs in and joins with it. When joining fails the sign-in is forgotten again, as on the web. */
    suspend fun signInAndAccept(token: String, username: String, password: String, displayName: String): Joined {
        val me = signIn(username, password)
        try {
            return Joined(me, groups.acceptInvitation(AcceptInvitationRequest(token, displayName.trim().ifEmpty { me.username })))
        } catch (e: ClientException) {
            signOut()
            throw SignInFailed(ApiProblem.message(e))
        } catch (e: IOException) {
            signOut()
            throw SignInFailed(UNREACHABLE)
        }
    }

    /** Someone already signed in joins another group. */
    suspend fun accept(token: String, displayName: String): GroupMembership = try {
        groups.acceptInvitation(AcceptInvitationRequest(token, displayName.trim()))
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem(UNREACHABLE)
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

    /**
     * Ends the sign-in on the server first and only then forgets it here, so the sign-in is never left alive on the
     * server with nothing on the device to end it later. A session the server says is already gone counts as ended.
     * Anything else (no connection) is reported and nothing is forgotten.
     */
    suspend fun signOutStrict() {
        try {
            identity.logout()
        } catch (e: ClientException) {
            if (e.statusCode != 401) throw ShellProblem(ApiProblem.message(e))
        } catch (e: IOException) {
            throw ShellProblem(UNREACHABLE, offline = true)
        }
        store.clear()
        useToken(null)
    }

    private companion object {
        const val UNREACHABLE = "Cannot reach the server. Check the connection and try again."
    }
}

/** Who joined, and the membership it made. */
data class Joined(val me: Me, val membership: GroupMembership)
