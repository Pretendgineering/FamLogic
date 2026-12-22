package org.famlogic.core.store

import javax.crypto.KeyGenerator
import org.famlogic.core.session.StoredSession
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SessionSealerTest {
    private fun key() = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
    private val session = StoredSession("tok-cedar-1", "dev-1", "acct-1")

    @Test fun roundTrips() {
        val s = SessionSealer(key())
        assertEquals(session, s.open(s.seal(session)))
    }

    @Test fun sealedTextHoldsNoToken() {
        assertFalse(SessionSealer(key()).seal(session).contains("tok-cedar-1"))
    }

    @Test fun eachSealingUsesAFreshNonce() {
        val s = SessionSealer(key())
        assertNotEquals(s.seal(session), s.seal(session))
    }

    @Test fun anotherKeyOrDamagedTextIsNoSignIn() {
        val sealed = SessionSealer(key()).seal(session)
        assertNull(SessionSealer(key()).open(sealed))
        assertNull(SessionSealer(key()).open("garbage"))
        assertNull(SessionSealer(key()).open(""))
    }
}
