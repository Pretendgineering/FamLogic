package org.famlogic.core.session

import org.junit.Test
import org.junit.Assert.assertEquals

class GroupFeatureTest {
    private fun names(admin: Boolean, viewable: Set<String>) = GroupFeature.visible(admin, viewable).map { it.name }

    @Test fun `a person who may view nothing sees only the parts everyone has`() {
        assertEquals(listOf("People", "Contacts", "Cameras", "Notifications", "Export", "Appearance"), names(false, emptySet()))
    }

    @Test fun `a part appears once its area may be viewed, in the web's order`() {
        assertEquals(
            listOf("People", "Meals", "Pantry", "Contacts", "Cameras", "Notifications", "Export", "Appearance"),
            names(false, setOf("pantry", "meals")),
        )
    }

    @Test fun `a group admin sees every part including the vault`() {
        assertEquals(
            listOf("People", "Chat", "Meals", "Recipes", "Pantry", "Tools", "Map", "Safety", "DayProfiles", "Profiles", "Health", "Contacts", "Maintenance", "Trips", "Cameras", "ScreenTime", "Vault", "Notifications", "Export", "Appearance"),
            names(true, emptySet()),
        )
    }

    @Test fun `the vault is never shown to someone who is not a group admin`() {
        assertEquals(false, "Vault" in names(false, setOf("meals", "recipes", "pantry", "tools", "profiles", "maintenance")))
    }

    @Test fun `parts are listed under four headings in the web's order, empty headings left out`() {
        val all = GroupFeature.grouped(true, emptySet())
        assertEquals(listOf("Household", "People", "Safety and screens", "You and this server"), all.map { it.first.label })
        assertEquals(listOf("Meals", "Recipes", "Pantry", "Maintenance", "Trips"), all[0].second.map { it.name })
        assertEquals(listOf("People", "Chat", "DayProfiles", "Profiles", "Health", "Contacts"), all[1].second.map { it.name })
        assertEquals(listOf("Tools", "Map", "Safety", "Cameras", "ScreenTime"), all[2].second.map { it.name })
        assertEquals(listOf("Vault", "Notifications", "Export", "Appearance"), all[3].second.map { it.name })
        assertEquals(listOf("People", "You and this server"), GroupFeature.grouped(false, emptySet()).map { it.first.label }.let { l -> l.filter { it == "People" || it == "You and this server" } })
        assertEquals(false, "Household" in GroupFeature.grouped(false, emptySet()).map { it.first.label })
    }
}
