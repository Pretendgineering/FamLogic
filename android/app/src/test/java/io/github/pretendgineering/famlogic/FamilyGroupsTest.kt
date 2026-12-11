package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Test

class FamilyGroupsTest {
    @Test fun groupsFollowRoleOrderAndSkipEmptyAndDisplays() {
        val people = listOf("Sam" to "younger_child", "Alex" to "parent", "Kitchen" to "display", "Robin" to "admin", "Jo" to "parent")
        val got = groupByAccess(people) { it.second }.map { (g, ps) -> g to ps.map { it.first } }
        assertEquals(listOf("admin" to listOf("Robin"), "parent" to listOf("Alex", "Jo"), "younger_child" to listOf("Sam")), got)
    }
}
