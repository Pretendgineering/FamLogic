package org.famlogic.feature.vault

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.VaultReview
import org.famlogic.core.api.models.VaultStatus
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.core.vault.NoVaultBackend
import org.famlogic.core.vault.VaultBackend
import org.famlogic.core.vault.VaultModel
import org.famlogic.core.vault.VaultPerson
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

class FakeVault(var editor: String = "", var offline: Boolean = false) : VaultBackend by NoVaultBackend {
    var reviews = mutableListOf(VaultReview("r1", "tasks", "Tasks/Dishes.md", "_Review/Dishes-1.md", "You cannot change the owner from a note.", "2026-12-22T01:00:00Z"))
    val log = mutableListOf<String>()
    override suspend fun status(groupId: String): VaultStatus {
        if (offline) throw ShellProblem("Cannot reach the server.", offline = true)
        return VaultStatus(editor, reviews.toList())
    }
    override suspend fun people(groupId: String) = listOf(VaultPerson("m-g1", "Mira Cedar"), VaultPerson("m-g2", "Joss Cedar"))
    override suspend fun setEditor(groupId: String, membershipId: String): VaultStatus { log += "editor $membershipId"; editor = membershipId; return status(groupId) }
    override suspend fun resolve(groupId: String, reviewId: String) { log += "resolve $reviewId"; reviews.removeAll { it.id == reviewId } }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class VaultTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: VaultBackend, admin: Boolean = true) =
        VaultModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", admin) }

    @Test fun choosingAnEditorSavesIt() {
        val b = FakeVault()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { VaultCard(m) } }
        rule.onNodeWithText("Nobody (read-only copy)", substring = true).assertExists()
        rule.onNodeWithText("Joss Cedar", substring = true).performClick()
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("editor m-g2"), b.log)
        rule.onNodeWithText("Currently Joss Cedar.").assertExists()
    }

    @Test fun reviewsCanBeMarkedHandled() {
        val b = FakeVault()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { VaultCard(m) } }
        rule.onNodeWithText("Tasks/Dishes.md").assertExists()
        rule.onNodeWithText("Your version is kept at _Review/Dishes-1.md").assertExists()
        rule.onNodeWithContentDescription("Mark handled: Tasks/Dishes.md").performClick()
        assertEquals(listOf("resolve r1"), b.log)
        rule.onNodeWithText("Nothing is waiting.").assertExists()
    }

    @Test fun aFailedLoadSaysSo() {
        val m = model(FakeVault(offline = true))
        rule.setContent { FamTheme(UiPrefs()) { VaultCard(m) } }
        rule.onNodeWithText("Cannot reach the server.").assertExists()
    }

    @Test fun nothingLoadsForAMemberWhoIsNotAnAdmin() {
        val m = model(FakeVault(), admin = false)
        assertTrue(!m.state.value.loaded)
    }
}
