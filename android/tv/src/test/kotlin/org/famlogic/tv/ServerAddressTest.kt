package org.famlogic.tv

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerAddressTest {
    @Test
    fun keepsOnlyThePlaceAndDefaultsToHttps() {
        assertEquals("https://famlogic.home", ServerAddress.parse("  famlogic.home ", false))
        assertEquals("https://famlogic.home", ServerAddress.parse("https://FamLogic.Home/some/path?x=1#y", false))
        assertEquals("https://famlogic.home:8443", ServerAddress.parse("famlogic.home:8443", false))
        assertEquals("https://famlogic.home", ServerAddress.parse("https://famlogic.home:443", false))
        assertEquals("https://[fd00::5]:8443", ServerAddress.parse("https://[fd00::5]:8443", false))
    }

    @Test
    fun plainHttpOnlyWhenAllowed() {
        assertNull(ServerAddress.parse("http://192.168.1.20:8090", false))
        assertEquals("http://192.168.1.20:8090", ServerAddress.parse("http://192.168.1.20:8090", true))
    }

    @Test
    fun refusesWhatIsNotAnAddress() {
        for (bad in listOf("", "   ", "ftp://x.example", "file:///etc/passwd", "javascript:alert(1)", "https://user:pw@x.example", "https://", "https://x.example:99999", "a b", "https://x" + "a".repeat(300))) {
            assertNull("accepted '$bad'", ServerAddress.parse(bad, true))
        }
    }

    @Test
    fun theScreenIsAlwaysTheScreenPage() {
        assertEquals("https://famlogic.home/#/screen", ServerAddress.screenPage("https://famlogic.home"))
    }

    @Test
    fun linksStayOnTheServersOwnAddress() {
        val a = "https://famlogic.home"
        assertTrue(ServerAddress.sameOrigin(a, "https://famlogic.home/v1/display/screen"))
        assertTrue(ServerAddress.sameOrigin(a, "https://famlogic.home:443/#/screen"))
        assertFalse(ServerAddress.sameOrigin(a, "https://evil.example/"))
        assertFalse(ServerAddress.sameOrigin(a, "https://famlogic.home.evil.example/"))
        assertFalse(ServerAddress.sameOrigin(a, "http://famlogic.home/"))
        assertFalse(ServerAddress.sameOrigin(a, "https://famlogic.home:8443/"))
        assertFalse(ServerAddress.sameOrigin(a, "https://" + "who" + "@famlogic.home/"))
        assertFalse(ServerAddress.sameOrigin(a, "javascript:alert(1)"))
    }
}
