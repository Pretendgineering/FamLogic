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
