package org.famlogic.feature.dietary

import androidx.compose.foundation.layout.Column
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.github.takahirom.roborazzi.captureRoboImage
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.background
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.performTextReplacement
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CreateDietaryTagRequest
import org.famlogic.core.api.models.DietaryCheckResult
import org.famlogic.core.api.models.DietaryConflict
import org.famlogic.core.api.models.DietaryTag
import org.famlogic.core.api.models.Profile
import org.famlogic.core.dietary.DietaryBackend
import org.famlogic.core.dietary.DietaryChecked
import org.famlogic.core.dietary.DietaryModel
import org.famlogic.core.dietary.NoDietaryBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val at = OffsetDateTime.parse("2026-12-22T10:00:00Z")
private fun profile(id: String, name: String, mine: Boolean = false, species: String = "") =
    Profile(id = id, revision = 1, name = name, preferredName = "", pronouns = "", photo = "", photoRevision = 0, birthday = "", emoji = "", color = "", member = "", species = species, memorial = false, mine = mine, createdAt = at, updatedAt = at)

class FakeDietary(var hidden: Boolean = false, var checkFails: String = "") : DietaryBackend by NoDietaryBackend {
    val log = mutableListOf<String>()
    var swapList = mutableListOf(org.famlogic.core.api.models.DietarySwap("w1", "peanut butter", "sunflower seed butter", "Check the label for nuts.", "m1"))
    override suspend fun swaps(groupId: String) = swapList.toList() to "Swaps are only ever suggestions."
    override suspend fun addSwap(groupId: String, insteadOf: String, use: String, note: String) { log += "addswap $insteadOf|$use|$note"; swapList += org.famlogic.core.api.models.DietarySwap("w${swapList.size + 2}", insteadOf, use, note, "m1") }
    override suspend fun removeSwap(groupId: String, swapId: String) { log += "removeswap $swapId"; swapList.removeAll { it.id == swapId } }
    var tags = mutableListOf(DietaryTag("t1", 1, "p2", DietaryTag.Kind.allergy, "Peanuts", DietaryTag.Level.required, "", DietaryTag.Source.planner))
    override suspend fun tags(groupId: String, person: String): List<DietaryTag>? = if (hidden) null else tags.filter { it.person == person }
    override suspend fun add(groupId: String, person: String, kind: CreateDietaryTagRequest.Kind, label: String, level: CreateDietaryTagRequest.Level, until: String, mine: Boolean) {
        log += "add $person $kind $label $level until=$until mine=$mine"
        tags += DietaryTag("t${tags.size + 1}", 1, person, DietaryTag.Kind.valueOf(kind.name), label, DietaryTag.Level.valueOf(level.name), until, if (mine) DietaryTag.Source.self else DietaryTag.Source.planner)
    }
    override suspend fun remove(groupId: String, tagId: String) { log += "remove $tagId"; tags.removeAll { it.id == tagId } }
    override suspend fun check(groupId: String, ingredients: List<String>): DietaryChecked {
        if (checkFails.isNotEmpty()) throw ShellProblem(checkFails)
        log += "check $ingredients"
        return DietaryChecked(
            DietaryCheckResult(listOf(DietaryConflict("peanut butter", "p2", "t1", "Peanuts", "allergy", "required", swapList)), listOf("secret spice"), 2, "Matching is by name only. Always read the labels.", if (swapList.isEmpty()) null else "A swap sits beside a flagged ingredient and never clears it."),
            mapOf("p2" to "Ada Cedar"),
        )
    }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class DietaryTest {
    @get:Rule val rule = createComposeRule()

    private fun food(fake: FakeDietary, p: Profile): DietaryModel {
        val model = DietaryModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { FoodBlock(model, "g1", p) } } }
        rule.waitForIdle()
        return model
    }

    @Test fun foodListsTagsAddsOneAndRemovesOne() {
        val fake = FakeDietary()
        food(fake, profile("p2", "Ada"))
        rule.onNodeWithText("Peanuts").assertExists()
        rule.onNodeWithText("Allergy \u00B7 Must avoid").assertExists()
        rule.onNodeWithText("Add a food tag").performClick()
        rule.onNodeWithContentDescription("What").performTextReplacement("Shellfish")
        rule.onNodeWithText("Intolerance").performClick()
        rule.onNodeWithText("Prefer to avoid").performClick()
        rule.onNodeWithText("Add").performClick()
        rule.waitForIdle()
        assertEquals("add p2 intolerance Shellfish ordinary until= mine=false", fake.log.last())
        rule.onNodeWithText("Shellfish").assertExists()
        rule.onNodeWithText("Remove Peanuts").performClick()
        rule.waitForIdle()
        assertEquals("remove t1", fake.log.last())
    }

    @Test fun ownCardTagsCountAsSelfAdded() {
        val fake = FakeDietary()
        food(fake, profile("p2", "Ada", mine = true))
        rule.onNodeWithText("Add a food tag").performClick()
        rule.onNodeWithContentDescription("What").performTextReplacement("Mushrooms")
        rule.onNodeWithText("Add").performClick()
        rule.waitForIdle()
        assertEquals(true, fake.log.last().endsWith("mine=true"))
    }

    @Test fun theSectionStaysOutOfTheWayWhenTagsMayNotBeSeen() {
        food(FakeDietary(hidden = true), profile("p2", "Ada"))
        rule.onNodeWithText("Food").assertDoesNotExist()
        rule.onNodeWithText("Add a food tag").assertDoesNotExist()
    }

    @Test fun petsHaveNoFoodSection() {
        food(FakeDietary(), profile("p3", "Biscuit", species = "Dog"))
        rule.onNodeWithText("Food").assertDoesNotExist()
    }

    private fun meal(fake: FakeDietary, ingredients: List<String>): DietaryModel {
        val model = DietaryModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { MealCheck(model, "g1", "m1", ingredients) } } }
        rule.waitForIdle()
        return model
    }

    @Test fun theMealCheckNamesConflictsAndWhatItCouldNotPlaceNeverCallingAnythingSafe() {
        meal(FakeDietary(), listOf("peanut butter", "secret spice"))
        rule.onNodeWithText("Check this meal against food tags").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Checked for 2 people with a card.").assertExists()
        rule.onNodeWithText("Ada Cedar: Must avoid Peanuts, in peanut butter").assertExists()
        rule.onNodeWithText("Not checked, so not clear: secret spice.").assertExists()
        rule.onNodeWithText("Matching is by name only. Always read the labels.").assertExists()
        rule.onNodeWithText("safe", substring = true, ignoreCase = true).assertDoesNotExist()
    }

    @Test fun aMealWithoutARecipeCannotBeChecked() {
        meal(FakeDietary(), emptyList())
        rule.onNodeWithText("Add a recipe to this meal to check it against food tags.").assertExists()
        rule.onNodeWithText("Check this meal against food tags").assertDoesNotExist()
    }

    @Test fun whenTheCheckCannotRunItSaysSoInsteadOfShowingNothing() {
        meal(FakeDietary(checkFails = "Not checked: you do not have access to food tags here."), listOf("rice"))
        rule.onNodeWithText("Check this meal against food tags").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Not checked: you do not have access to food tags here.").assertExists()
        rule.onNodeWithText("No tag matched these ingredients by name.").assertDoesNotExist()
    }

    @Test fun aSwapSitsBesideAFlaggedIngredientAndNeverClearsIt() {
        val used = mutableListOf<String>()
        val model = DietaryModel({ FakeDietary() }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { MealCheck(model, "g1", "m1", listOf("peanut butter"), onUse = { a, b -> used += "$a>$b" }) } } }
        rule.onNodeWithText("Check this meal against food tags").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Ada Cedar: Must avoid Peanuts, in peanut butter").assertExists()
        rule.onNodeWithText("From your list: use sunflower seed butter. Check the label for nuts.").assertExists()
        rule.onNodeWithText("A swap sits beside a flagged ingredient and never clears it.").assertExists()
        rule.onNodeWithContentDescription("Use sunflower seed butter for this meal only, instead of peanut butter").performClick()
        assertEquals(listOf("peanut butter>sunflower seed butter"), used)
    }

    @Test fun theGroupKeepsItsOwnListOfFoodSwaps() {
        val fake = FakeDietary()
        val model = DietaryModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { MealCheck(model, "g1", "m1", listOf("rice")) } } }
        rule.onNodeWithText("Food swaps").performClick(); rule.waitForIdle()
        rule.onNodeWithText(org.famlogic.core.dietary.DietaryWords.SWAPS_NOTE).assertExists()
        rule.onNodeWithText("Instead of peanut butter, use sunflower seed butter. Check the label for nuts.").assertExists()
        rule.onNodeWithText("Add the swap").assertIsNotEnabled()
        rule.onNodeWithContentDescription("Instead of").performTextInput("milk")
        rule.onNodeWithContentDescription("Use").performTextInput("oat drink")
        rule.onNodeWithText("Add the swap").performClick(); rule.waitForIdle()
        assertEquals("addswap milk|oat drink|", fake.log.last())
        rule.onNodeWithText("Instead of milk, use oat drink").assertExists()
        rule.onNodeWithContentDescription("Remove the swap for peanut butter").performClick(); rule.waitForIdle()
        assertEquals("removeswap w1", fake.log.last())
        rule.onNodeWithText("Instead of peanut butter, use sunflower seed butter. Check the label for nuts.").assertDoesNotExist()
    }

    @Test fun pictureOfTheMealCheckWithSwaps() {
        val dir = java.io.File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        val model = DietaryModel({ FakeDietary() }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column(androidx.compose.ui.Modifier.background(org.famlogic.core.ui.Fam.colors.bg).padding(16.dp)) { MealCheck(model, "g1", "m1", listOf("peanut butter"), onUse = { _, _ -> }) } } }
        rule.onNodeWithText("Check this meal against food tags").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Food swaps").performClick(); rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(dir, "meal-check-swaps-phone.png").path)
    }
}
