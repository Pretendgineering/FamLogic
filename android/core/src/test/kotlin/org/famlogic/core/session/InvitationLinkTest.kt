package org.famlogic.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class InvitationLinkTest {
    @Test fun `a whole link gives the token and the server`() {
        assertEquals(InvitationLink.Parsed("abc123", "https://family.example.com"), InvitationLink.parse("https://family.example.com/#/join/abc123"))
        assertEquals(InvitationLink.Parsed("abc123", "http://192.168.1.20:8090"), InvitationLink.parse("  http://192.168.1.20:8090/#/join/abc123  "))
    }

    @Test fun `a token with encoded characters is decoded`() {
        assertEquals("a b+c", InvitationLink.parse("https://s.example/#/join/a%20b%2Bc")?.token)
    }

    @Test fun `a bare code has no server`() {
        assertEquals(InvitationLink.Parsed("abc123", null), InvitationLink.parse("abc123"))
    }

    @Test fun `anything else is not an invitation`() {
        assertNull(InvitationLink.parse(""))
        assertNull(InvitationLink.parse("   "))
        assertNull(InvitationLink.parse("hello there"))
        assertNull(InvitationLink.parse("https://family.example.com/"))
        assertNull(InvitationLink.parse("https://family.example.com/#/join/"))
    }
}
