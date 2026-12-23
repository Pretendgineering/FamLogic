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
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Contact
import org.famlogic.core.api.models.ContactDetail
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.profiles.ContactForm
import org.famlogic.core.profiles.ContactSaved
import org.famlogic.core.profiles.ContactsBackend
import org.famlogic.core.profiles.ContactsModel
import org.famlogic.core.profiles.NoContactsBackend
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun contact(id: String, name: String, relationship: String = "", owner: String = "m-g1", shared: Boolean = false, notes: String = "", emergency: Boolean = false) =
    Contact(id, 1, name, "", "", "", relationship, emergency, "", "", "", listOf(ContactDetail(ContactDetail.Kind.phone, "07700 900456", label = "Mobile")), emptyList(), notes, shared, TaskAudience(if (shared) TaskAudience.Kind.everyone else TaskAudience.Kind.private), owner, notes.isNotEmpty())

class FakeContacts : ContactsBackend by NoContactsBackend {
    var contacts = listOf(contact("c1", "Dr Lake", "Vet", shared = true, emergency = true), contact("c2", "Pat Cedar", "Plumber", notes = "Ask for Pat"))
    val log = mutableListOf<String>()
    var similarOnce = false
    override suspend fun list(groupId: String) = contacts.map { it.copy(notes = "") }
    override suspend fun get(groupId: String, contactId: String) = contacts.first { it.id == contactId }
    override suspend fun save(groupId: String, existing: Contact?, mine: Boolean, form: ContactForm, changeId: String, confirm: Boolean): ContactSaved {
        log += "save ${existing?.id} ${form.name} ${form.rows.map { it.kind.value to it.value }} mine=$mine confirm=$confirm"
        if (similarOnce && !confirm) return ContactSaved.Similar(listOf(contacts.first()))
        return ContactSaved.Saved(contact("c9", form.name).also { contacts = contacts + it })
    }
    override suspend fun setPhoto(groupId: String, current: Contact, jpeg: ByteArray?): Contact {
        log += "photo ${current.id} ${jpeg?.size ?: "off"}"
        return current.copy(photo = if (jpeg == null) "" else "b1", revision = current.revision + 1).also { saved -> contacts = contacts.map { if (it.id == saved.id) saved else it } }
    }
    override suspend fun photo(groupId: String, blobId: String): ByteArray? = null
    override suspend fun delete(groupId: String, contactId: String) { log += "delete $contactId" }
    override suspend fun setShared(groupId: String, contact: Contact, shared: Boolean) { log += "shared ${contact.id} $shared" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class ContactsTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeContacts) = ContactsModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "m-g1") }
    private fun show(m: ContactsModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ContactsCard(m) } } }

    @Test fun `a contact photo is kept at once and taken off again, apart from the rest of the contact`() {
        val b = FakeContacts()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Pat Cedar").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Change").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Add a photo").assertExists()
        rule.onNodeWithText("Remove photo").assertDoesNotExist()
        m.keepPhoto(m.state.value.editing!!.contact!!, ByteArray(10))
        rule.waitForIdle()
        assertEquals("photo c2 10", b.log.last())
        rule.onNodeWithText("Change photo").assertExists()
        rule.onNodeWithText("Remove photo").performClick()
        rule.waitForIdle()
        assertEquals("photo c2 off", b.log.last())
        rule.onNodeWithText("Add a photo").assertExists()
        assertEquals(false, b.log.any { it.startsWith("save") })
    }

    @Test fun `a contact asked for by id opens with its details`() {
        val m = ContactsModel({ FakeContacts() }, CoroutineScope(Dispatchers.Unconfined))
        m.reveal("c2")
        m.open("g1", "m-g1")
        assertEquals("c2", m.state.value.open?.id)
        val other = model(FakeContacts())
        other.reveal("missing")
        assertEquals(null, other.state.value.open)
    }

    @Test fun `contacts are listed, found by typing, and open with their details and my notes`() {
        show(model(FakeContacts()))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Dr Lake").assertExists()
        rule.onNodeWithContentDescription("Find a contact").performTextInput("plum")
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Dr Lake").assertDoesNotExist()
        rule.onNodeWithContentDescription("Open Pat Cedar").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Mobile").assertExists()
        rule.onNodeWithText("07700 900456").assertExists()
        rule.onNodeWithText("Ask for Pat").assertExists()
        rule.onNodeWithText("Save with my notes").assertExists()
        File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }.let { rule.onRoot().captureRoboImage(File(it, "contact-phone.png").path) }
    }

    @Test fun `a new contact saves its details, and a look-alike asks before adding anyway`() {
        val b = FakeContacts().apply { similarOnce = true }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("New contact").performClick()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Give them a name.").assertExists()
        rule.onNodeWithContentDescription("Name").performTextInput("Dr Lake Junior")
        rule.onNodeWithContentDescription("Value 1").performTextInput("07700 900111")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Add anyway").assertExists()
        rule.onNodeWithText("Add anyway").performClick()
        rule.waitForIdle()
        assertEquals("save null Dr Lake Junior [(phone, 07700 900111)] mine=true confirm=true", b.log.last())
        rule.onNodeWithText("Dr Lake Junior", substring = true).assertExists()
    }

    @Test fun `someone else's contact can be changed but its notes are not sent`() {
        val b = FakeContacts().apply { contacts = listOf(contact("c3", "Sam Lake", owner = "m-2", shared = true)) }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Sam Lake").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Change").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("My notes").assertDoesNotExist()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertTrue(b.log.last().contains("mine=false"))
    }

    @Test fun `sharing and deleting a contact`() {
        val b = FakeContacts()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Open Pat Cedar").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Share with the group").performClick()
        rule.waitForIdle()
        assertEquals("shared c2 true", b.log.last())
        rule.onNodeWithText("Change").performClick()
        rule.onNodeWithText("Delete").performClick()
        rule.onNodeWithText("Yes, delete").performClick()
        rule.waitForIdle()
        assertEquals("delete c2", b.log.last())
    }
}
