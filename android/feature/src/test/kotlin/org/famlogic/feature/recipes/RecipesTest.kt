package org.famlogic.feature.recipes

import androidx.compose.foundation.layout.Column
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Recipe
import org.famlogic.core.api.models.RecipeIngredient
import org.famlogic.core.api.models.SaveRecipeRequest
import org.famlogic.core.recipes.IngredientRow
import org.famlogic.core.recipes.NoRecipesBackend
import org.famlogic.core.recipes.RecipeDraft
import org.famlogic.core.recipes.RecipeWords
import org.famlogic.core.recipes.RecipesBackend
import org.famlogic.core.recipes.RecipesModel
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val pasta = Recipe(
    "rc1", "m-g1", Recipe.Audience.group, 2, 2, "Tomato pasta", 4,
    listOf(RecipeIngredient("Pasta", quantity = 200.0, unit = "g"), RecipeIngredient("Salt", toTaste = true), RecipeIngredient("Olive oil", quantity = 1.5, unit = "tbsp", note = "good quality")),
    listOf("Boil the pasta.", "Make the sauce."), true,
)
private val soup = pasta.copy(id = "rc2", ownerId = "m-g2", audience = Recipe.Audience.`private`, title = "Joss's soup", canEdit = false, rev = 1)

class FakeRecipes(var offline: Boolean = false) : RecipesBackend by NoRecipesBackend {
    val log = mutableListOf<String>()
    var recipes = listOf(pasta, soup)
    override suspend fun list(groupId: String): List<Recipe> {
        if (offline) throw ShellProblem("Cannot reach the server.", offline = true)
        return recipes
    }
    override suspend fun scale(groupId: String, recipeId: String, servings: Int): List<RecipeIngredient> {
        log += "scale $recipeId $servings"
        return listOf(RecipeIngredient("Pasta", quantity = 200.0 * servings / 4, unit = "g"), RecipeIngredient("Salt", toTaste = true), RecipeIngredient("Olive oil", quantity = 1.5 * servings / 4, unit = "tbsp", note = "good quality"))
    }
    override suspend fun save(groupId: String, existing: Recipe?, request: SaveRecipeRequest) {
        log += "save ${existing?.id} ${request.title} serves=${request.servings} shared=${request.shared} ${request.ingredients.map { "${it.name}:${it.quantity}:${it.unit}:${it.toTaste}" }} ${request.steps}"
    }
    override suspend fun retire(groupId: String, recipeId: String) { log += "retire $recipeId" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class RecipesTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: RecipesBackend) = RecipesModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }

    @Test fun wordsMatchTheWeb() {
        assertEquals("200 g Pasta", RecipeWords.line(pasta.ingredients[0]))
        assertEquals("Salt, to taste", RecipeWords.line(pasta.ingredients[1]))
        assertEquals("1.5 tbsp Olive oil, good quality", RecipeWords.line(pasta.ingredients[2]))
        assertEquals("1.5", RecipeWords.amount(1.5))
        assertEquals("200", RecipeWords.amount(200.0))
        assertEquals("0.33", RecipeWords.amount(0.333))
        assertNull(RecipeWords.parseQuantity("  "))
        assertEquals(2.5, RecipeWords.parseQuantity("2,5")!!, 0.0)
        assertEquals(RecipeWords.BAD, RecipeWords.parseQuantity("lots")!!, 0.0)
        assertEquals(RecipeWords.BAD, RecipeWords.parseQuantity("-1")!!, 0.0)
        assertEquals(listOf("Boil", "Drain"), RecipeWords.stepsFrom("Boil\n\n  Drain  \n"))
        assertEquals("Serves 4 \u00b7 Shown to the group \u00b7 Version 2", RecipeWords.meta(pasta))
    }

    @Test fun aRecipeNeedsATitleServingsAndNamedIngredients() {
        assertFalse(RecipeDraft().valid)
        assertTrue(RecipeDraft(title = "Toast", rows = listOf(IngredientRow(name = "Bread", qty = "2"))).valid)
        assertFalse(RecipeDraft(title = "Toast", servings = "0", rows = listOf(IngredientRow(name = "Bread"))).valid)
        assertFalse(RecipeDraft(title = "Toast", rows = listOf(IngredientRow(name = "Bread", qty = "lots"))).valid)
        assertFalse(RecipeDraft(title = "Toast", rows = listOf(IngredientRow(name = ""))).valid)
    }

    @Test fun aRecipeAskedForByIdOpensAndAMissingOneDoesNothing() {
        val m = RecipesModel({ FakeRecipes() }, CoroutineScope(Dispatchers.Unconfined))
        m.reveal(pasta.id)
        m.open("g1")
        assertEquals(pasta.id, m.state.value.openId)
        val other = model(FakeRecipes())
        other.reveal("missing")
        assertEquals("", other.state.value.openId)
    }

    @Test fun openingARecipeShowsItsIngredientsAndSteps() {
        val m = model(FakeRecipes())
        rule.setContent { FamTheme(UiPrefs()) { Column { RecipesCard(m) } } }
        rule.onNodeWithText("Serves 4 \u00b7 Shown to the group \u00b7 Version 2").assertExists()
        rule.onNodeWithText("Open Tomato pasta").performClick()
        rule.onNodeWithText("\u2022 200 g Pasta").assertExists()
        rule.onNodeWithText("\u2022 Salt, to taste").assertExists()
        rule.onNodeWithText("1. Boil the pasta.").assertExists()
        rule.onNodeWithText("Edit Tomato pasta").assertExists()
        rule.onNodeWithText("Close Tomato pasta").performClick()
        assertEquals(0, rule.onAllNodesWithText("Boil the pasta.", substring = true).fetchSemanticsNodes().size)
    }

    @Test fun scalingIsAPreviewAndNeverSaves() {
        val b = FakeRecipes()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { Column { RecipesCard(m) } } }
        rule.onNodeWithText("Open Tomato pasta").performClick()
        rule.onNodeWithText("More servings").performClick()
        rule.onNodeWithText("\u2022 250 g Pasta").assertExists()
        rule.onNodeWithText("\u2022 Salt, to taste").assertExists()
        rule.onNodeWithText("This is a preview. The saved recipe still serves 4.").assertExists()
        rule.onNodeWithText("Fewer servings").performClick()
        assertEquals(0, rule.onAllNodesWithText("This is a preview", substring = true).fetchSemanticsNodes().size)
        assertEquals(listOf("scale rc1 5"), b.log)
    }

    @Test fun someoneElsesRecipeCannotBeEdited() {
        val m = model(FakeRecipes())
        rule.setContent { FamTheme(UiPrefs()) { Column { RecipesCard(m) } } }
        rule.onNodeWithText("Open Joss's soup").performClick()
        assertEquals(0, rule.onAllNodesWithText("Edit Joss's soup").fetchSemanticsNodes().size)
        rule.onNodeWithText("Serves 4 \u00b7 Private \u00b7 Version 1").assertExists()
    }

    @Test fun makingARecipe() {
        val b = FakeRecipes()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { Column { RecipesCard(m) } } }
        rule.onNodeWithText("New recipe").performClick()
        rule.onNodeWithContentDescription("Title").performTextReplacement("Toast")
        rule.onNodeWithContentDescription("Name").performTextReplacement("Bread")
        rule.onNodeWithContentDescription("Amount (blank for none)").performTextReplacement("2")
        rule.onNodeWithContentDescription("Unit").performTextReplacement("slices")
        rule.onNodeWithContentDescription("Steps, one on each line").performTextReplacement("Toast it.\n\nButter it.")
        rule.onNodeWithText("Save recipe").performClick()
        assertEquals(listOf("save null Toast serves=4 shared=false [Bread:2.0:slices:null] [Toast it., Butter it.]"), b.log)
    }

    @Test fun editingAndRetiring() {
        val b = FakeRecipes()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { Column { RecipesCard(m) } } }
        rule.onNodeWithText("Open Tomato pasta").performClick()
        rule.onNodeWithText("Edit Tomato pasta").performClick()
        rule.onNodeWithContentDescription("Servings").performTextReplacement("6")
        rule.onNodeWithText("Save recipe").performClick()
        assertTrue(b.log[0].startsWith("save rc1 Tomato pasta serves=6 shared=true"))
        rule.onNodeWithText("Open Tomato pasta").performClick()
        rule.onNodeWithText("Retire Tomato pasta").performClick()
        assertEquals("retire rc1", b.log[1])
    }

    @Test fun aFailedLoadSaysSo() {
        val m = model(FakeRecipes(offline = true))
        rule.setContent { FamTheme(UiPrefs()) { Column { RecipesCard(m) } } }
        rule.onNodeWithText("Cannot reach the server.").assertExists()
    }
}
