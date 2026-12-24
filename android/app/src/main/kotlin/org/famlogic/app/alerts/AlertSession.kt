package org.famlogic.app.alerts

import android.content.Context
import org.famlogic.app.SharedPrefsSettings
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.StartState
import org.famlogic.core.store.KeystoreSessionStore

/** Opens this device's signed-in session with the family's own server, for the pieces that run without the app's screens. */
object AlertSession {
    /** Returns null when there is no server, no sign-in, or the server cannot be reached right now. */
    suspend fun open(context: Context): ApiBackend? {
        val url = SharedPrefsSettings(context).serverUrl ?: return null
        val sessions = KeystoreSessionStore(context)
        if (sessions.load() == null) return null
        val backend = ApiBackend(url, sessions, deviceName = android.os.Build.MODEL ?: "Android device")
        return if (backend.start() is StartState.SignedIn) backend else null
    }
}
