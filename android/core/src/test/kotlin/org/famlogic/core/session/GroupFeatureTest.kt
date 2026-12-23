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
            listOf("People", "Meals", "Recipes", "Pantry", "Tools", "Map", "Safety", "DayProfiles", "Profiles", "Contacts", "Maintenance", "Trips", "Cameras", "ScreenTime", "Vault", "Notifications", "Export", "Appearance"),
            names(true, emptySet()),
        )
    }

    @Test fun `the vault is never shown to someone who is not a group admin`() {
        assertEquals(false, "Vault" in names(false, setOf("meals", "recipes", "pantry", "tools", "profiles", "maintenance")))
    }
}
