package org.famlogic.core.maintenance

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class HeldCardsTest {
    @Test fun linesSurviveAsTextAndOnlyForTheirOwnAsset() {
        var stored: String? = null
        val a = SettingsHeldCards({ stored }, { stored = it })
        a.put("a1", listOf(HeldLine("Insurer", "Cedar Mutual")))
        a.put("a2", listOf(HeldLine("Plate", "CED 123")))
        val b = SettingsHeldCards({ stored }, { stored = it })
        assertEquals(listOf(HeldLine("Insurer", "Cedar Mutual")), b.get("a1"))
        assertEquals(listOf(HeldLine("Plate", "CED 123")), b.get("a2"))
        assertNull(b.get("a3"))
    }

    @Test fun unreadableTextIsTreatedAsNothingHeld() {
        assertNull(SettingsHeldCards({ "not json" }, {}).get("a1"))
    }
}
