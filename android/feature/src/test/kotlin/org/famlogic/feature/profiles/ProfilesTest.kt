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
import org.famlogic.core.api.models.CareCard
import org.famlogic.core.api.models.CareCardPick
import org.famlogic.core.api.models.CareCardView
import org.famlogic.core.api.models.CareCardViewSectionsInner
import org.famlogic.core.api.models.CareCardViewSectionsInnerFieldsInner
import org.famlogic.core.api.models.PetCareEntry
import org.famlogic.core.profiles.CareCardsModel
import org.famlogic.core.profiles.CareLook
import org.famlogic.core.profiles.MadeCareCard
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
    Profile(id = id, revision = 1, name = name, preferredName = "", pronouns = "", photo = "", photoRevision = 0, birthday = birthday, emoji = "", color = "", member = member, species = species, memorial = memorial, mine = mine, createdAt = at, updatedAt = at)

class FakeProfiles : ProfilesBackend by NoProfilesBackend {
    var profiles = listOf(profile("p1", "Mira", member = "m-g1", mine = true, birthday = "1988-04-09"), profile("p2", "Ada"), profile("p3", "Biscuit", species = "Dog"))
    var sections = mutableListOf(
        ProfileSection("s1", "p1", 1, ProfileKind.sizes, "", listOf(ProfileField("f1", "Shoe size", "8", "2026-11-01T00:00:00Z")), TaskAudience(TaskAudience.Kind.everyone), false, "m-g1", at),
    )
    val log = mutableListOf<String>()
    var recentOnce = false
    var cards = listOf(CareCard("k1", "p1", "Noor the sitter", "babysitter", listOf(CareCardPick("s1", listOf("f1"))), false, "m-g1", at, at.plusDays(2), "", true, 1, "2026-12-22T07:30:00Z"))
    override suspend fun careCards(groupId: String, profileId: String) = cards
    override suspend fun makeCareCard(groupId: String, profileId: String, recipient: String, template: String, picks: List<CareCardPick>, days: Int, allowPrint: Boolean): MadeCareCard {
        log += "card $recipient $template $days $allowPrint ${picks.map { it.section to it.fields }}"
        return MadeCareCard("http://home.test/#/care/abc", recipient)
    }
    var hiddenSections: Int? = null
    private fun hide(v: CareCardView) = v.copy(hidden = hiddenSections)
    override suspend fun lookAtCareCard(groupId: String, card: CareCard) = CareLook(card, hide(CareCardView("Mira", card.recipient, card.expiresAt, false, listOf(CareCardViewSectionsInner(ProfileKind.sizes, "", listOf(CareCardViewSectionsInnerFieldsInner("Shoe size", "8")))))), listOf(at.plusMinutes(30)))
    override suspend fun stopCareCard(groupId: String, cardId: String) { log += "stop $cardId" }
    override suspend fun setPhoto(groupId: String, current: Profile, jpeg: ByteArray?): Profile {
        log += "photo ${current.id} ${jpeg?.size ?: "off"}"
        val saved = current.copy(photo = if (jpeg == null) "" else "b1", revision = current.revision + 1)
        profiles = profiles.map { if (it.id == saved.id) saved else it }
        return saved
    }
    override suspend fun photo(groupId: String, blobId: String): ByteArray? = null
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
    private fun show(m: ProfilesModel, cc: CareCardsModel? = null) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ProfilesCard(m, { LocalDate.of(2026, 12, 22) }, cc) } } }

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

    @Test fun `a photo is kept at once and taken off again, apart from the rest of the card`() {
        val b = FakeProfiles()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Ada").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Change Ada").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Add a photo").assertExists()
        rule.onNodeWithText("Remove photo").assertDoesNotExist()
        m.keepPhoto(m.state.value.editingCard!!.profile!!, ByteArray(10))
        rule.waitForIdle()
        assertEquals("photo p2 10", b.log.last())
        rule.onNodeWithText("Change photo").assertExists()
        rule.onNodeWithText("Remove photo").performClick()
        rule.waitForIdle()
        assertEquals("photo p2 off", b.log.last())
        rule.onNodeWithText("Add a photo").assertExists()
        // The rest of the card is still being edited, not saved.
        assertEquals(false, b.log.any { it.startsWith("edit") })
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

    @Test fun `a care card is made from ticked details and the link is shown once`() {
        val b = FakeProfiles()
        val cc = CareCardsModel({ b }, CoroutineScope(Dispatchers.Unconfined), { at })
        show(model(b), cc)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Mira").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Noor the sitter").assertExists()
        rule.onNodeWithText("Works for 2 more days \u00B7 opened 1 time").assertExists()
        rule.onNodeWithText("New care card").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Make card").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Say who this card is for.").assertExists()
        rule.onNodeWithContentDescription("Who is it for").performTextInput("Gran")
        rule.onNodeWithText("Relative looking after them").performClick()
        rule.onNodeWithText("Make card").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Tick at least one detail to include.").assertExists()
        rule.onNodeWithText("Shoe size: 8").performClick()
        rule.onNodeWithText("Make card").performClick()
        rule.waitForIdle()
        assertEquals("card Gran relative 7 false [(s1, [f1])]", b.log.last())
        rule.onNodeWithText("http://home.test/#/care/abc").assertExists()
        rule.onNodeWithText("Done").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Noor the sitter").assertExists()
    }

    @Test fun `a manager's preview says how many sections they cannot read themselves`() {
        val b = FakeProfiles().also { it.hiddenSections = 2 }
        val cc = CareCardsModel({ b }, CoroutineScope(Dispatchers.Unconfined), { at })
        show(model(b), cc)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Mira").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Noor the sitter").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("This is what Noor the sitter sees, except 2 sections you cannot read yourself.").assertExists()
    }

    @Test fun `a care card can be previewed as the recipient sees it and stopped`() {
        val b = FakeProfiles()
        val cc = CareCardsModel({ b }, CoroutineScope(Dispatchers.Unconfined), { at })
        show(model(b), cc)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Mira").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Noor the sitter").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Care information for Noor the sitter.", substring = true).assertExists()
        rule.onNodeWithText("Printing is turned off for this card.").assertExists()
        rule.onNodeWithText("Stop this card").performClick()
        rule.waitForIdle()
        assertEquals("stop k1", b.log.last())
    }

    @Test fun `gift ideas are never offered on a care card`() {
        val b = FakeProfiles()
        b.sections += ProfileSection("s3", "p1", 1, ProfileKind.gifts, "", listOf(ProfileField("g1", "Wants", "A bike", "")), TaskAudience(TaskAudience.Kind.everyone), false, "m-g1", at)
        val cc = CareCardsModel({ b }, CoroutineScope(Dispatchers.Unconfined), { at })
        cc.open("g1", "p1", b.sections)
        assertEquals(listOf("s1"), cc.offered().map { it.id })
    }
}
