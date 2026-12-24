package org.famlogic.feature.pantry

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.foundation.background
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.AddPantryItemRequest
import org.famlogic.core.api.models.AdjustPantryRequest
import org.famlogic.core.api.models.PantryAdjustment
import org.famlogic.core.api.models.AddPantryLotRequest
import org.famlogic.core.api.models.ClosePantryLotRequest
import org.famlogic.core.api.models.PantryItem
import org.famlogic.core.api.models.PantryLot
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
    override suspend fun retire(groupId: String, itemId: String) { log += "retire $itemId"; all.removeAll { it.id == itemId }; lots.removeAll { it.itemId == itemId } }
    var lots = mutableListOf(
        PantryLot("l1", "p2", "Tinned tomatoes", 2.0, -1, "tins", "2026-12-23", null, null, null, null, "2026-12-23", PantryLot.DueKind.use_by),
        PantryLot("l2", "p1", "Pasta", 500.0, 40, "g", null, "2027-02-02", null, null, null, "2027-02-02", PantryLot.DueKind.best_before),
    )
    var days = 0
    override suspend fun lots(groupId: String) = lots.toList()
    override suspend fun addLot(groupId: String, itemId: String, request: AddPantryLotRequest) { log += "lot $itemId ${request.quantity} ${request.useBy} ${request.bestBefore} ${request.openedOn}" }
    override suspend fun closeLot(groupId: String, lotId: String, how: ClosePantryLotRequest.How) { log += "close $lotId ${how.value}"; lots.removeAll { it.id == lotId } }
    override suspend fun reminder(groupId: String) = days
    override suspend fun setReminder(groupId: String, days: Int) { log += "remind $days"; this.days = days }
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
        rule.onAllNodesWithText("Thrown away").onFirst().performClick()
        rule.onNodeWithContentDescription("How much").performTextReplacement("100")
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("adjust p1 -100.0 discarded"), b.log)
    }

    @Test fun anItemCanBeRemoved() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onAllNodesWithText("Tinned tomatoes").onLast().performClick()
        rule.onNodeWithText("Remove this item").performClick()
        assertEquals(listOf("retire p2"), b.log)
        rule.onNodeWithText("Tinned tomatoes", substring = true).assertDoesNotExist()
    }

    @Test fun foodDueSoonIsListedWithoutSayingItIsSafeOrUnsafe() {
        val m = model(FakePantry())
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Use soon", ignoreCase = true).assertExists()
        rule.onNodeWithText("2 tins. Use by Wed 23 Dec, 1 day ago. The date has passed: check it yourself before you use it.").assertExists()
        // A batch with a far date is not in the list.
        assertEquals(listOf("l1"), PantryWords.dueSoon(FakePantry().lots).map { it.id })
        assertTrue(PantryWords.DATE_NOTE.contains("cannot tell you a food is safe"))
    }

    @Test fun sayingWhatHappenedToABatchClosesIt() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithContentDescription("Thrown away Tinned tomatoes").performClick(); rule.waitForIdle()
        assertEquals(listOf("close l1 discarded"), b.log)
        rule.onNodeWithText("Use soon", ignoreCase = true).assertDoesNotExist()
    }

    @Test fun anItemShowsItsBatchesAndTakesANewOne() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Pasta").performClick()
        rule.onNodeWithText("500 g. Best before Tue 2 Feb, in 40 days").assertExists()
        rule.onNodeWithText("Add the batch").performClick()
        assertEquals("Enter how much is in this batch, such as 1 or 0.5.", m.state.value.error)
        rule.onNodeWithContentDescription("How much is in the batch").performTextReplacement("1")
        rule.onNodeWithText("Add the batch").performClick()
        assertEquals("Give a use-by day or a best-before day.", m.state.value.error)
        rule.onNodeWithContentDescription("Best before").performTextReplacement("2027-01-05")
        rule.onNodeWithText("Add the batch").performClick(); rule.waitForIdle()
        assertEquals(listOf("lot p1 1.0 null 2027-01-05 null"), b.log)
    }

    @Test fun theReminderIsChosenInDays() {
        val b = FakePantry()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { PantryCard(m) } }
        rule.onNodeWithText("Within 3 days").performClick(); rule.waitForIdle()
        assertEquals(listOf("remind 3"), b.log)
        assertEquals(3, m.state.value.remind)
        assertEquals("Within 1 day", PantryWords.reminderWords(1))
        assertEquals("Never", PantryWords.reminderWords(0))
    }

    @Test fun picturesOfThePantry() {
        val dir = java.io.File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        val m = model(FakePantry().also { it.days = 3 })
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column(androidx.compose.ui.Modifier.then(androidx.compose.ui.Modifier).background(org.famlogic.core.ui.Fam.colors.bg)) { PantryCard(m) } } }
        rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(dir, "pantry-use-soon-phone.png").path)
        rule.onNodeWithText("Pasta").performClick(); rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(dir, "pantry-item-batches-phone.png").path)
    }
}
