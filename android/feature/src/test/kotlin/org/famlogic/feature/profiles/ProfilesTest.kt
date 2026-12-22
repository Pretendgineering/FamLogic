package org.famlogic.feature.profiles

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.LocalDate
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.PetCareEntry
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileDetail
import org.famlogic.core.api.models.ProfileField
import org.famlogic.core.api.models.ProfileFieldInput
import org.famlogic.core.api.models.ProfileKind
import org.famlogic.core.api.models.ProfileSection
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.profiles.CardForm
import org.famlogic.core.profiles.CareResult
import org.famlogic.core.profiles.NoProfilesBackend
import org.famlogic.core.profiles.ProfileKinds
import org.famlogic.core.profiles.ProfilesBackend
import org.famlogic.core.profiles.ProfilesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.cedarMembers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val at = OffsetDateTime.parse("2026-12-22T07:00:00Z")

private fun profile(id: String, name: String, species: String = "", member: String = "", mine: Boolean = false, birthday: String = "", memorial: Boolean = false) =
    Profile(id, 1, name, "", "", birthday, "", "", member, species, memorial, mine, at, at)

class FakeProfiles : ProfilesBackend by NoProfilesBackend {
    var profiles = listOf(profile("p1", "Mira", member = "m-g1", mine = true, birthday = "1988-04-09"), profile("p2", "Ada"), profile("p3", "Biscuit", species = "Dog"))
    var sections = mutableListOf(
        ProfileSection("s1", "p1", 1, ProfileKind.sizes, "", listOf(ProfileField("f1", "Shoe size", "8", "2026-11-01T00:00:00Z")), TaskAudience(TaskAudience.Kind.everyone), false, "m-g1", at),
    )
    val log = mutableListOf<String>()
    var recentOnce = false
    override suspend fun members(groupId: String) = cedarMembers.associate { it.membershipId to it.displayName }
    override suspend fun list(groupId: String) = profiles
    override suspend fun detail(groupId: String, profileId: String) = ProfileDetail(profiles.first { it.id == profileId }, if (profileId == "p1") sections.toList() else emptyList())
    override suspend fun create(groupId: String, form: CardForm): Profile { log += "create ${form.name} ${form.species}"; return profile("p9", form.name, form.species).also { profiles = profiles + it } }
    override suspend fun edit(groupId: String, current: Profile, form: CardForm): Profile { log += "edit ${current.id} ${form.name}"; return current }
    override suspend fun delete(groupId: String, profileId: String) { log += "delete $profileId"; profiles = profiles.filter { it.id != profileId } }
    override suspend fun addSection(groupId: String, profileId: String, kind: ProfileKind, title: String, fields: List<Pair<String, String>>): ProfileSection {
        log += "add ${kind.value} $fields"
        val s = ProfileSection("s2", profileId, 1, kind, title, fields.mapIndexed { i, (l, v) -> ProfileField("n$i", l, v, "") }, TaskAudience(TaskAudience.Kind.everyone), false, "m-g1", at)
        sections += s; return s
    }
    override suspend fun editSection(groupId: String, section: ProfileSection, title: String, fields: List<ProfileFieldInput>): ProfileSection { log += "editSection ${fields.map { it.label to it.value }}"; return section }
    override suspend fun care(groupId: String, profileId: String) = emptyList<PetCareEntry>()
    override suspend fun logCare(groupId: String, profileId: String, kind: PetCareEntry.Kind, confirm: Boolean): CareResult {
        log += "care ${kind.value} $confirm"
        val e = PetCareEntry("c1", kind, "", "m-2", at)
        if (recentOnce && !confirm) return CareResult.Recent(e)
        return CareResult.Logged(e)
    }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class ProfilesTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeProfiles) = ProfilesModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }
    private fun show(m: ProfilesModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ProfilesCard(m) { LocalDate.of(2026, 12, 22) } } } }

    @Test fun `people and pets are listed and a card opens with its sections`() {
        val b = FakeProfiles()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Mira (You)").assertExists()
        rule.onNodeWithText("Ada (No account)").assertExists()
        rule.onNodeWithText("Biscuit (Dog)").assertExists()
        rule.onNodeWithContentDescription("Open Mira").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Born 9 April 1988 (age 38)").assertExists()
        rule.onNodeWithText("Shoe size").assertExists()
        rule.onNodeWithText("8").assertExists()
        File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }.let { rule.onRoot().captureRoboImage(File(it, "profile-phone.png").path) }
    }

    @Test fun `a new section starts with its suggested labels and saves what was filled in`() {
        val b = FakeProfiles()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Mira").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Add a section").performClick()
        rule.onNodeWithText("Contact details").performClick()
        rule.onNodeWithContentDescription("Detail 1").performTextInput("07700 900123")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("add contact [(Phone, 07700 900123), (Email, ), (Address, )]", b.log.last())
    }

    @Test fun `a pet is logged as fed and a recent log asks before doubling up`() {
        val b = FakeProfiles().apply { recentOnce = true }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Biscuit").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Log: Fed").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Jonas logged \"fed\" a moment ago.").assertExists()
        rule.onNodeWithText("Log it again").performClick()
        rule.waitForIdle()
        assertEquals(listOf("care fed false", "care fed true"), b.log)
    }

    @Test fun `a profile is made and deleting asks first`() {
        val b = FakeProfiles()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("New profile").performClick()
        rule.onNodeWithContentDescription("Name").performTextInput("Noor")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("create Noor ", b.log.last())
        rule.onNodeWithContentDescription("Change Noor").performClick()
        rule.onNodeWithText("Delete").performClick()
        rule.onNodeWithText("Delete this profile and everything in it?").assertExists()
        rule.onNodeWithText("Delete").performClick()
        rule.waitForIdle()
        assertEquals("delete p9", b.log.last())
    }

    @Test fun `ages count whole years and unknown years give none`() {
        val today = LocalDate.of(2026, 12, 22)
        assertEquals(38, ProfileKinds.age("1988-04-09", today))
        assertEquals(37, ProfileKinds.age("1988-12-23", today))
        assertNull(ProfileKinds.age("--04-09", today))
        assertEquals("9 April", ProfileKinds.birthdayText("--04-09"))
        assertEquals("9 April 1988", ProfileKinds.birthdayText("1988-04-09"))
    }
}
