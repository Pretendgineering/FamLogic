package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class VoiceChoiceTest {
    @Test fun oldVoicesReadAsTheirNewChoices() {
        assertEquals("gb-m-mature", Voice.canon("butler"))
        assertEquals("us-m-young", Voice.canon("bright-male"))
        assertEquals("us-f-warm", Voice.canon("female"))
        assertEquals("gb-f-calm", Voice.canon("gb-f-calm"))
    }

    @Test fun unknownVoicesAreNone() {
        assertEquals("", Voice.canon(""))
        assertEquals("", Voice.canon("fr-f-calm"))
        assertEquals("", Voice.canon("us-x-calm"))
        assertNull(Voice.name(""))
    }

    @Test fun namesReadPlainly() {
        assertEquals("Mature, male, British", Voice.name("butler"))
        assertEquals("Young, female, American", Voice.name("us-f-young"))
    }
}

class CallPauseTest {
    private val rate = 16_000
    private fun tone(ms: Int, amp: Short) = ShortArray(rate * ms / 1000) { if (it % 2 == 0) amp else (-amp).toShort() }
    private fun feed(p: Voice.Pause, s: ShortArray): Boolean {
        var i = 0
        while (i < s.size) { val n = minOf(1600, s.size - i); if (p.add(s.copyOfRange(i, i + n), n)) return true; i += n }
        return false
    }

    @Test fun endsAtAPauseAfterSpeech() {
        val p = Voice.Pause(rate)
        assertEquals(false, feed(p, tone(1000, 0)))   // silence first: still waiting
        assertEquals(false, feed(p, tone(800, 8000)))  // speaking
        assertEquals(true, feed(p, tone(1200, 0)))     // a pause ends it
        val said = p.speech()!!
        assert(said.size >= rate * 2 * 800 / 1000) { "kept the speech" }
    }

    @Test fun aCoughIsNothing() {
        val p = Voice.Pause(rate)
        feed(p, tone(100, 8000))
        assertEquals(true, feed(p, tone(1200, 0)))
        assertNull(p.speech())
    }

    @Test fun longSpeechIsCut() {
        val p = Voice.Pause(rate, longestSecs = 2)
        assertEquals(true, feed(p, tone(3000, 8000)))
    }
}
