package org.famlogic.core.store

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyStore
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import org.famlogic.core.session.SessionStore
import org.famlogic.core.session.StoredSession
import org.famlogic.core.sync.CursorStore

/** AES keys that live in the Android Keystore and never leave it. */
object KeystoreKeys {
    fun key(alias: String): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(alias, null) as? SecretKey)?.let { return it }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return gen.generateKey()
    }
}

/** Where each group's change feed got to on this device. */
class SharedPrefsCursors(context: Context) : CursorStore {
    private val p = context.getSharedPreferences("famlogic.cursors", Context.MODE_PRIVATE)
    override fun get(group: String) = p.getLong(group, 0L)
    override fun set(group: String, cursor: Long) { p.edit().putLong(group, cursor).apply() }
}

/** The sign-in, sealed with a Keystore key. A token that cannot be opened is treated as no sign-in. */
class KeystoreSessionStore(context: Context) : SessionStore {
    private val prefs = context.getSharedPreferences("famlogic.session", Context.MODE_PRIVATE)
    private val sealer = SessionSealer(keystoreKey())

    override fun load(): StoredSession? = prefs.getString(KEY, null)?.let(sealer::open)
    override fun save(session: StoredSession) { prefs.edit().putString(KEY, sealer.seal(session)).apply() }
    override fun clear() { prefs.edit().remove(KEY).apply() }

    private fun keystoreKey(): SecretKey = KeystoreKeys.key(ALIAS)

    private companion object {
        const val KEY = "session"
        const val ALIAS = "famlogic.session.key"
    }
}
