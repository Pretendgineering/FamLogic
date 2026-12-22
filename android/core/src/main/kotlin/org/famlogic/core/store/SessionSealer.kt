package org.famlogic.core.store

import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import org.famlogic.core.session.StoredSession

/**
 * Seals the sign-in for storage: AES-GCM with a fresh nonce each time. The key comes from the Android Keystore
 * and never leaves it, so a copy of the app's data folder alone holds no usable token.
 */
class SessionSealer(private val key: SecretKey) {
    fun seal(s: StoredSession): String {
        val cipher = Cipher.getInstance(ALGORITHM).apply { init(Cipher.ENCRYPT_MODE, key) }
        val body = cipher.doFinal("${s.token}\n${s.deviceId}\n${s.accountId}".toByteArray())
        val enc = Base64.getEncoder()
        return enc.encodeToString(cipher.iv) + ":" + enc.encodeToString(body)
    }

    /** The sign-in, or null when the text is not something this key sealed. */
    fun open(sealed: String): StoredSession? = try {
        val (iv, body) = sealed.split(":", limit = 2).map { Base64.getDecoder().decode(it) }
        val cipher = Cipher.getInstance(ALGORITHM).apply { init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, iv)) }
        val parts = String(cipher.doFinal(body)).split("\n")
        if (parts.size == 3) StoredSession(parts[0], parts[1], parts[2]) else null
    } catch (_: Exception) {
        null
    }

    private companion object {
        const val ALGORITHM = "AES/GCM/NoPadding"
    }
}
