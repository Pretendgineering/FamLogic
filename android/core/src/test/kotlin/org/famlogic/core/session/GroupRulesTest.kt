package org.famlogic.core.session

import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.GroupMembership.DeletionState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class GroupRulesTest {
    private fun g(id: String, suspended: Boolean = false, archived: Boolean = false, deletion: DeletionState = DeletionState.DeletionNone) =
        GroupMembership(id, id, "m_$id", "Jules", false, archived, suspended, deletion)

    @Test
    fun rememberedGroupWinsWhenUsable() {
        assertEquals("lake", GroupRules.chooseActive(listOf(g("cedar"), g("lake")), "lake")?.groupId)
    }

    @Test
    fun unusableOrForgottenFallsBackToFirstUsable() {
        assertEquals("lake", GroupRules.chooseActive(listOf(g("cedar", suspended = true), g("lake")), "cedar")?.groupId)
        assertEquals("cedar", GroupRules.chooseActive(listOf(g("cedar"), g("lake")), "gone")?.groupId)
        assertNull(GroupRules.chooseActive(listOf(g("cedar", archived = true)), null))
    }

    @Test
    fun everyUnavailableStateHasItsOwnReason() {
        assertTrue(GroupRules.usable(g("a")))
        assertNull(GroupRules.whyUnavailable(g("a")))
        assertTrue(GroupRules.whyUnavailable(g("a", suspended = true))!!.contains("suspended"))
        assertTrue(GroupRules.whyUnavailable(g("a", archived = true))!!.contains("archived"))
        assertTrue(GroupRules.whyUnavailable(g("a", deletion = DeletionState.DeletionRequested))!!.contains("second admin"))
        assertTrue(GroupRules.whyUnavailable(g("a", deletion = DeletionState.DeletionRecovering))!!.contains("restored"))
    }
}
