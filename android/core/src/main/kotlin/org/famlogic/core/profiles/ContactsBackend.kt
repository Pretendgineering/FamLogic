package org.famlogic.core.profiles

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.ProfilesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientError
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Contact
import org.famlogic.core.api.models.ContactDetail
import org.famlogic.core.api.models.ContactDuplicate
import org.famlogic.core.api.models.ContactImportItem
import org.famlogic.core.api.models.ContactImportResult
import org.famlogic.core.api.models.ContactRequest
import org.famlogic.core.api.models.EditContactRequest
import org.famlogic.core.api.models.ImportContactsRequest
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileAudienceRequest
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.VcardRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

data class DetailRow(val kind: ContactDetail.Kind = ContactDetail.Kind.phone, val label: String = "", val value: String = "")

/** A contact being written. [notes] are only sent for contacts the person wrote themselves. */
data class ContactForm(
    val name: String = "",
    val organization: String = "",
    val relationship: String = "",
    val emergency: Boolean = false,
    val shared: Boolean = false,
    val notes: String = "",
    val links: Set<String> = emptySet(),
    val rows: List<DetailRow> = listOf(DetailRow()),
)

sealed interface ContactSaved {
    data class Saved(val contact: Contact) : ContactSaved
    /** The server found contacts that look the same; adding anyway needs a second go with confirm. */
    data class Similar(val similar: List<Contact>) : ContactSaved
}

interface ContactsBackend {
    suspend fun list(groupId: String): List<Contact>
    suspend fun cards(groupId: String): List<Profile>
    /** One contact with the reader's own notes, which the list leaves out. */
    suspend fun get(groupId: String, contactId: String): Contact
    suspend fun save(groupId: String, existing: Contact?, mine: Boolean, form: ContactForm, changeId: String, confirm: Boolean): ContactSaved
    suspend fun delete(groupId: String, contactId: String)
    suspend fun setShared(groupId: String, contact: Contact, shared: Boolean)
    suspend fun vcard(groupId: String, contactId: String, notes: Boolean): String
    /** Give a contact a photo (a square JPEG, already cropped), or take it off with null. Returns the contact after the change. */
    suspend fun setPhoto(groupId: String, current: Contact, jpeg: ByteArray?): Contact
    /** The stored picture for a photo id, or null if it cannot be fetched. */
    suspend fun photo(groupId: String, blobId: String): ByteArray?
    suspend fun previewImport(groupId: String, vcard: String): List<ContactImportItem>
    suspend fun import(groupId: String, vcard: String, picks: List<Int>, shared: Boolean, addDuplicates: Boolean, changeId: String): ContactImportResult
}

object NoContactsBackend : ContactsBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun list(groupId: String): List<Contact> = emptyList()
    override suspend fun cards(groupId: String): List<Profile> = emptyList()
    override suspend fun get(groupId: String, contactId: String) = none()
    override suspend fun save(groupId: String, existing: Contact?, mine: Boolean, form: ContactForm, changeId: String, confirm: Boolean) = none()
    override suspend fun delete(groupId: String, contactId: String) = none()
    override suspend fun setShared(groupId: String, contact: Contact, shared: Boolean) = none()
    override suspend fun vcard(groupId: String, contactId: String, notes: Boolean) = none()
    override suspend fun setPhoto(groupId: String, current: Contact, jpeg: ByteArray?) = none()
    override suspend fun photo(groupId: String, blobId: String): ByteArray? = null
    override suspend fun previewImport(groupId: String, vcard: String) = none()
    override suspend fun import(groupId: String, vcard: String, picks: List<Int>, shared: Boolean, addDuplicates: Boolean, changeId: String) = none()
}

class ApiContactsBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : ContactsBackend {
    private val api = ProfilesApi(baseUrl, client)
    private val contactsApi = org.famlogic.core.api.apis.ContactsApi(baseUrl, client)
    private val files = org.famlogic.core.api.apis.FilesApi(baseUrl, client)
    private val duplicate = org.famlogic.core.api.infrastructure.Serializer.moshi.adapter(ContactDuplicate::class.java)

    override suspend fun setPhoto(groupId: String, current: Contact, jpeg: ByteArray?) = guarded {
        val blobId = if (jpeg == null) "" else {
            val f = java.io.File.createTempFile("photo", ".jpg")
            try {
                f.writeBytes(jpeg)
                files.uploadBlob(groupId, "profile_photo", f, "photo.jpg").id
            } finally { f.delete() }
        }
        contactsApi.setContactPhoto(groupId, current.id, org.famlogic.core.api.models.SetProfilePhotoRequest(baseRevision = current.revision, blobId = blobId, changeId = newChangeId()))
    }

    override suspend fun photo(groupId: String, blobId: String): ByteArray? = try {
        val f = files.downloadBlob(groupId, blobId)
        try { f.readBytes() } finally { f.delete() }
    } catch (e: Exception) { null }

    override suspend fun list(groupId: String) = guarded { api.listContacts(groupId).contacts }
    override suspend fun get(groupId: String, contactId: String) = guarded { api.getContact(groupId, contactId) }
    /** Linking to a profile is optional, so a failure here just means nothing to link to. */
    override suspend fun cards(groupId: String) = runCatching { api.listProfiles(groupId).profiles }.getOrDefault(emptyList())

    override suspend fun save(groupId: String, existing: Contact?, mine: Boolean, form: ContactForm, changeId: String, confirm: Boolean): ContactSaved {
        val body = ContactRequest(
            name = form.name.trim(), changeId = changeId, organization = form.organization, relationship = form.relationship,
            emergency = form.emergency, shared = form.shared, links = form.links.toList(), confirm = confirm,
            notes = if (mine) form.notes else null,
            details = form.rows.filter { it.value.isNotBlank() }.map { ContactDetail(it.kind, it.value.trim(), label = it.label) },
        )
        return try {
            ContactSaved.Saved(if (existing == null) api.createContact(groupId, body) else api.editContact(groupId, existing.id, EditContactRequest(existing.revision, body)))
        } catch (e: ClientException) {
            val similar = if (e.statusCode == 409) (e.response as? ClientError<*>)?.body?.let { it as? String }?.let { runCatching { duplicate.fromJson(it)?.similar }.getOrNull() } else null
            if (!similar.isNullOrEmpty()) ContactSaved.Similar(similar) else throw problem(e)
        } catch (e: IOException) {
            throw offline()
        }
    }

    override suspend fun delete(groupId: String, contactId: String) {
        guarded { api.deleteContact(groupId, contactId) }
    }
    override suspend fun setShared(groupId: String, contact: Contact, shared: Boolean) {
        guarded { api.setContactAudience(groupId, contact.id, ProfileAudienceRequest(TaskAudience(if (shared) TaskAudience.Kind.everyone else TaskAudience.Kind.private))) }
    }
    /** The generated client cannot read a text/vcard body, so this one call goes through the same HTTP client directly. */
    override suspend fun vcard(groupId: String, contactId: String, notes: Boolean): String = guarded {
        val url = baseUrl.trimEnd('/') + "/v1/groups/$groupId/contacts/$contactId/vcard" + if (notes) "?notes=true" else ""
        val request = okhttp3.Request.Builder().url(url).header("Accept", "text/vcard").apply { ApiClient.accessToken?.let { header("Authorization", "Bearer $it") } }.build()
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            client.newCall(request).execute().use { r ->
                if (!r.isSuccessful) throw ClientException("HTTP ${r.code}", r.code)
                r.body?.string().orEmpty()
            }
        }
    }
    override suspend fun previewImport(groupId: String, vcard: String) = guarded { api.previewContactImport(groupId, VcardRequest(vcard)).items }
    override suspend fun import(groupId: String, vcard: String, picks: List<Int>, shared: Boolean, addDuplicates: Boolean, changeId: String) = guarded {
        api.importContacts(groupId, ImportContactsRequest(vcard, picks, changeId, shared, addDuplicates))
    }

    private fun problem(e: ClientException) =
        if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    private fun offline() = ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw problem(e)
    } catch (e: IOException) {
        throw offline()
    }
}
