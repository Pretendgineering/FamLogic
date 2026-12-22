package org.famlogic.launcher

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyStore
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import org.famlogic.core.session.DeviceSettings
import org.famlogic.core.session.SessionStore
import org.famlogic.core.session.StoredSession
import org.famlogic.core.ui.UiPrefs

/** The sign-in, sealed with a Keystore key. A token that cannot be opened is treated as no sign-in. */
class KeystoreSessionStore(context: Context) : SessionStore {
    private val prefs = context.getSharedPreferences("famlogic.session", Context.MODE_PRIVATE)
    private val sealer = SessionSealer(keystoreKey())

    override fun load(): StoredSession? = prefs.getString(KEY, null)?.let(sealer::open)
    override fun save(session: StoredSession) { prefs.edit().putString(KEY, sealer.seal(session)).apply() }
    override fun clear() { prefs.edit().remove(KEY).apply() }

    private fun keystoreKey(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(
            KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return gen.generateKey()
    }

    private companion object {
        const val KEY = "session"
        const val ALIAS = "famlogic.session.key"
    }
}

/** Server address, remembered group and the chosen look, in the app's private preferences. */
class SharedPrefsSettings(context: Context) : DeviceSettings {
    private val p = context.getSharedPreferences("famlogic.settings", Context.MODE_PRIVATE)

    override var serverUrl: String?
        get() = p.getString("serverUrl", null)
        set(v) { p.edit().putString("serverUrl", v).apply() }

    override var activeGroupId: String?
        get() = p.getString("activeGroupId", null)
        set(v) { p.edit().putString("activeGroupId", v).apply() }
    override var calendarView: String?
        get() = p.getString("calendarView", null)
        set(v) { p.edit().putString("calendarView", v).apply() }

    override var heldCards: String?
        get() = p.getString("heldCards", null)
        set(v) { p.edit().putString("heldCards", v).apply() }

    override fun load() = UiPrefs.from(p.getString("mode", null), p.getString("theme", null), p.getString("scheme", null))

    override fun save(prefs: UiPrefs) {
        p.edit().putString("mode", prefs.mode.id).putString("theme", prefs.theme).putString("scheme", prefs.scheme.id).apply()
    }
}
