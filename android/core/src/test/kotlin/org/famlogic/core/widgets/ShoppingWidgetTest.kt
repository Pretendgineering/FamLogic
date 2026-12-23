package org.famlogic.core.widgets

import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.TaskItem
import org.famlogic.core.api.models.TaskWaiting
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ShoppingWidgetTest {
    private fun list(title: String, vararg items: Pair<String, Boolean>, kind: Task.Kind = Task.Kind.checklist) = Task(
        id = title, revision = 1, kind = kind, title = title, notes = "", priority = Task.Priority.normal, status = Task.Status.`open`, start = "", due = "",
        assignees = emptyList(), items = items.mapIndexed { i, (t, done) -> TaskItem("i$i", t, done) }, prerequisites = emptyList(),
        waiting = TaskWaiting(false, emptyList(), 0), owner = "jules", `private` = false,
        audience = TaskAudience(TaskAudience.Kind.entries.first()), completedAt = "", completedBy = "", history = emptyList(),
    )

    @Test fun theShoppingListWithItemsLeftInOrderAndTickedOnesLeftOut() {
        val b = ShoppingWidget.body(listOf(list("Chores list", "x" to false), list("Weekly shopping", "Milk" to false, "Eggs" to true, "Bread" to false)), showItems = true) as ShoppingBody.List
        assertEquals("Weekly shopping", b.title)
        assertEquals(listOf("Milk", "Bread"), b.items)
        assertEquals(2, b.open)
    }

    @Test fun hidingTheItemsKeepsOnlyHowManyAreLeft() {
        val b = ShoppingWidget.body(listOf(list("Groceries", "Milk" to false, "Bread" to false)), showItems = false) as ShoppingBody.List
        assertTrue(b.items.isEmpty())
        assertEquals("2 items to buy", ShoppingWidget.countWords(b.open))
        assertEquals("1 item to buy", ShoppingWidget.countWords(1))
    }

    @Test fun moreThanSixSaysHowManyAreLeft() {
        val b = ShoppingWidget.body(listOf(list("Shopping", *(1..9).map { "I$it" to false }.toTypedArray())), true) as ShoppingBody.List
        assertEquals(6, b.items.size)
        assertEquals(3, b.more)
    }

    @Test fun nothingLeftOrNoListIsNothing() {
        assertEquals(ShoppingBody.Nothing, ShoppingWidget.body(listOf(list("Shopping", "Milk" to true)), true))
        assertEquals(ShoppingBody.Nothing, ShoppingWidget.body(emptyList(), true))
        assertTrue(ShoppingWidget.empty(ShoppingBody.Offline).endsWith("try again."))
    }
}
