package org.famlogic.feature.pantry

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.AddPantryItemRequest
import org.famlogic.core.api.models.AdjustPantryRequest
import org.famlogic.core.api.models.PantryAdjustment
import org.famlogic.core.api.models.PantryItem
import org.famlogic.core.api.models.PurchaseLine
import org.famlogic.core.pantry.NoPantryBackend
import org.famlogic.core.pantry.PantryBackend
import org.famlogic.core.pantry.PantryModel
import org.famlogic.core.pantry.PantryWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

class FakePantry : PantryBackend by NoPantryBackend {
    val log = mutableListOf<String>()
    val all = mutableListOf(PantryItem("p1", "Pasta", 500.0, "g", "cupboard"), PantryItem("p2", "Tinned tomatoes", 3.0, "tins", null))
    override suspend fun items(groupId: String) = all.toList()
    override suspend fun history(groupId: String, itemId: String) = listOf(PantryAdjustment("h1", itemId, 2.0, "purchase", "m-g1", "2026-12-20T10:00:00Z"))
    override suspend fun add(groupId: String, request: AddPantryItemRequest) { log += "add ${request.name} ${request.unit} ${request.location}" }
    override suspend fun adjust(groupId: String, itemId: String, request: AdjustPantryRequest) { log += "adjust $itemId ${request.delta} ${request.reason.value}" }
    override suspend fun purchase(groupId: String, line: PurchaseLine) { log += "buy ${line.name} ${line.quantity} ${line.unit}" }
    override suspend fun retire(groupId: String, itemId: String) { log += "retire $itemId"; all.removeAll { it.id == itemId } }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class PantryTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: PantryBackend) = PantryModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }

    @Test fun wordsMatchTheWeb() {
        assertEquals("Pasta 500 g, cupboard", PantryWords.line(FakePantry().all[0]))
        assertEquals("3 tins", PantryWords.onHand(FakePantry().all[1]))
        assertEquals(-2.0, PantryWords.delta(AdjustPantryRequest.Reason.used, 2.0), 0.0)
        assertEquals(2.0, PantryWords.delta(AdjustPantryRequest.Reason.correction, 2.0), 0.0)
    }

    @Test fun listsStockAndAnEmptyPantrySaysSo() {
        val m = model(FakePantry())
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Pasta").assertExists()
        rule.onNodeWithText("500 g, cupboard", substring = true).assertExists()
        val empty = model(FakePantry().also { it.all.clear() })
        assertTrue(empty.state.value.items.isEmpty())
    }

    @Test fun addingAndRecordingAPurchase() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Add a stock item").performClick()
        assertFalse(m.canSave(m.state.value.form))
        rule.onNodeWithContentDescription("Name").performTextReplacement("Rice")
        rule.onNodeWithContentDescription("Unit, such as g or tins").performTextReplacement("g")
        rule.onNodeWithText("Add").performClick()
        rule.onNodeWithText("Record a purchase").performClick()
        rule.onNodeWithContentDescription("What").performTextReplacement("Pasta")
        rule.onNodeWithContentDescription("How much").performTextReplacement("0.5")
        rule.onNodeWithText("Add to the pantry").performClick()
        assertEquals(listOf("add Rice g null", "buy Pasta 0.5 null"), b.log)
    }

    @Test fun aBadQuantityAsksAgainAndSavesNothing() {
        val b = FakePantry()
        val m = model(b)
        m.startBuy()
        m.edit(org.famlogic.core.pantry.PantryForm.Buy("Pasta", "lots", ""))
        m.save()
        assertEquals("Enter how much came home, such as 2 or 0.5.", m.state.value.error)
        assertTrue(b.log.isEmpty())
    }

    @Test fun anItemOpensWithHistoryAndAdjustsWithAReason() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Pasta").performClick()
        rule.onNodeWithText("On hand: 500 g").assertExists()
        rule.onNodeWithText("+2, purchase  2026-12-20").assertExists()
        rule.onNodeWithText("Thrown away").performClick()
        rule.onNodeWithContentDescription("How much").performTextReplacement("100")
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("adjust p1 -100.0 discarded"), b.log)
    }

    @Test fun anItemCanBeRemoved() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Tinned tomatoes").performClick()
        rule.onNodeWithText("Remove this item").performClick()
        assertEquals(listOf("retire p2"), b.log)
        rule.onNodeWithText("Tinned tomatoes").assertDoesNotExist()
    }
}
