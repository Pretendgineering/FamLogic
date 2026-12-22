package org.famlogic.core.profiles

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.ProfilesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientError
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateProfileRequest
import org.famlogic.core.api.models.CreateProfileSectionRequest
import org.famlogic.core.api.models.EditProfileRequest
import org.famlogic.core.api.models.EditProfileSectionRequest
import org.famlogic.core.api.models.LogPetCareRequest
import org.famlogic.core.api.models.PetCareConflict
import org.famlogic.core.api.models.PetCareEntry
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileDetail
import org.famlogic.core.api.models.ProfileFieldInput
import org.famlogic.core.api.models.ProfileKind
import org.famlogic.core.api.models.ProfileMemorialRequest
import org.famlogic.core.api.models.ProfileSection
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What the card form holds. Empty means not set. */
data class CardForm(
    val name: String = "", val preferredName: String = "", val pronouns: String = "", val birthday: String = "",
    val emoji: String = "", val species: String = "",
)

sealed interface CareResult {
    data class Logged(val entry: PetCareEntry) : CareResult
    /** Someone logged the same thing a moment ago; the person decides whether to log it again. */
    data class Recent(val entry: PetCareEntry) : CareResult
}

interface ProfilesBackend {
    suspend fun members(groupId: String): Map<String, String>
    suspend fun list(groupId: String): List<Profile>
    suspend fun detail(groupId: String, profileId: String): ProfileDetail
    suspend fun create(groupId: String, form: CardForm): Profile
    suspend fun edit(groupId: String, current: Profile, form: CardForm): Profile
    suspend fun delete(groupId: String, profileId: String)
    suspend fun memorial(groupId: String, pet: Profile, on: Boolean): Profile
    suspend fun addSection(groupId: String, profileId: String, kind: ProfileKind, title: String, fields: List<Pair<String, String>>): ProfileSection
    suspend fun editSection(groupId: String, section: ProfileSection, title: String, fields: List<ProfileFieldInput>): ProfileSection
    suspend fun deleteSection(groupId: String, sectionId: String)
    suspend fun care(groupId: String, profileId: String): List<PetCareEntry>
    suspend fun logCare(groupId: String, profileId: String, kind: PetCareEntry.Kind, confirm: Boolean): CareResult
    suspend fun careCards(groupId: String, profileId: String): List<org.famlogic.core.api.models.CareCard>
    suspend fun makeCareCard(groupId: String, profileId: String, recipient: String, template: String, picks: List<org.famlogic.core.api.models.CareCardPick>, days: Int, allowPrint: Boolean): MadeCareCard
    suspend fun lookAtCareCard(groupId: String, card: org.famlogic.core.api.models.CareCard): CareLook
    suspend fun stopCareCard(groupId: String, cardId: String)
    /** Give a card a photo (a square JPEG, already cropped), or take it off with null. Returns the card after the change. */
    suspend fun setPhoto(groupId: String, current: Profile, jpeg: ByteArray?): Profile
    /** The stored picture for a photo id, or null if it cannot be fetched. */
    suspend fun photo(groupId: String, blobId: String): ByteArray?
}

/** A card just made: [link] is shown once, because the server keeps only a fingerprint of the secret. */
data class MadeCareCard(val link: String, val recipient: String)

/** What the recipient sees, and when the card was opened. */
data class CareLook(val card: org.famlogic.core.api.models.CareCard, val view: org.famlogic.core.api.models.CareCardView, val openings: List<java.time.OffsetDateTime>)

object NoProfilesBackend : ProfilesBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun members(groupId: String): Map<String, String> = emptyMap()
    override suspend fun list(groupId: String): List<Profile> = emptyList()
    override suspend fun detail(groupId: String, profileId: String) = none()
    override suspend fun create(groupId: String, form: CardForm) = none()
    override suspend fun edit(groupId: String, current: Profile, form: CardForm) = none()
    override suspend fun delete(groupId: String, profileId: String) = none()
    override suspend fun memorial(groupId: String, pet: Profile, on: Boolean) = none()
    override suspend fun addSection(groupId: String, profileId: String, kind: ProfileKind, title: String, fields: List<Pair<String, String>>) = none()
    override suspend fun editSection(groupId: String, section: ProfileSection, title: String, fields: List<ProfileFieldInput>) = none()
    override suspend fun deleteSection(groupId: String, sectionId: String) = none()
    override suspend fun care(groupId: String, profileId: String): List<PetCareEntry> = emptyList()
    override suspend fun logCare(groupId: String, profileId: String, kind: PetCareEntry.Kind, confirm: Boolean) = none()
    override suspend fun careCards(groupId: String, profileId: String): List<org.famlogic.core.api.models.CareCard> = emptyList()
    override suspend fun makeCareCard(groupId: String, profileId: String, recipient: String, template: String, picks: List<org.famlogic.core.api.models.CareCardPick>, days: Int, allowPrint: Boolean) = none()
    override suspend fun lookAtCareCard(groupId: String, card: org.famlogic.core.api.models.CareCard) = none()
    override suspend fun stopCareCard(groupId: String, cardId: String) = none()
    override suspend fun setPhoto(groupId: String, current: Profile, jpeg: ByteArray?) = none()
    override suspend fun photo(groupId: String, blobId: String): ByteArray? = null
}

class ApiProfilesBackend(private val baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : ProfilesBackend {
    private val api = ProfilesApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    private val files = org.famlogic.core.api.apis.FilesApi(baseUrl, client)
    private val conflict = org.famlogic.core.api.infrastructure.Serializer.moshi.adapter(PetCareConflict::class.java)


    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun list(groupId: String) = guarded { api.listProfiles(groupId).profiles }
    override suspend fun detail(groupId: String, profileId: String) = guarded { api.getProfile(groupId, profileId) }
    override suspend fun create(groupId: String, form: CardForm) = guarded {
        api.createProfile(
            groupId,
            CreateProfileRequest(
                name = form.name.trim(), changeId = newChangeId(), preferredName = form.preferredName.trim(), pronouns = form.pronouns.trim(),
                birthday = form.birthday.trim(), emoji = form.emoji.trim(), species = form.species.trim(),
            ),
        )
    }
    override suspend fun edit(groupId: String, current: Profile, form: CardForm) = guarded {
        api.editProfile(
            groupId, current.id,
            EditProfileRequest(
                baseRevision = current.revision, changeId = newChangeId(), name = form.name.trim(), preferredName = form.preferredName.trim(),
                pronouns = form.pronouns.trim(), birthday = form.birthday.trim(), emoji = form.emoji.trim(),
            ),
        )
    }
    override suspend fun delete(groupId: String, profileId: String) = guarded { api.deleteProfile(groupId, profileId) }
    override suspend fun memorial(groupId: String, pet: Profile, on: Boolean) = guarded { api.setProfileMemorial(groupId, pet.id, ProfileMemorialRequest(pet.revision, on, newChangeId())) }
    override suspend fun addSection(groupId: String, profileId: String, kind: ProfileKind, title: String, fields: List<Pair<String, String>>) = guarded {
        api.addProfileSection(groupId, profileId, CreateProfileSectionRequest(kind, newChangeId(), title.trim(), fields.map { (l, v) -> ProfileFieldInput(l.trim(), v.trim()) }))
    }
    override suspend fun editSection(groupId: String, section: ProfileSection, title: String, fields: List<ProfileFieldInput>) = guarded {
        api.editProfileSection(groupId, section.id, EditProfileSectionRequest(section.revision, newChangeId(), title.trim(), fields))
    }
    override suspend fun deleteSection(groupId: String, sectionId: String) = guarded { api.deleteProfileSection(groupId, sectionId) }
    override suspend fun care(groupId: String, profileId: String) = guarded { api.listPetCare(groupId, profileId).propertyEntries }

    override suspend fun logCare(groupId: String, profileId: String, kind: PetCareEntry.Kind, confirm: Boolean): CareResult {
        val k = LogPetCareRequest.Kind.entries.first { it.value == kind.value }
        return try {
            CareResult.Logged(api.logPetCare(groupId, profileId, LogPetCareRequest(k, newChangeId(), confirm = confirm.takeIf { it })))
        } catch (e: ClientException) {
            val recent = if (e.statusCode == 409) (e.response as? ClientError<*>)?.body?.let { it as? String }?.let { runCatching { conflict.fromJson(it)?.recent }.getOrNull() } else null
            if (recent != null) CareResult.Recent(recent) else throw problem(e)
        } catch (e: IOException) {
            throw offline()
        }
    }

    /** People who may not share just do not get care cards. */
    override suspend fun careCards(groupId: String, profileId: String) = guarded {
        try {
            api.listCareCards(groupId, profileId).cards
        } catch (e: ClientException) {
            if (e.statusCode == 403) emptyList() else throw e
        }
    }
    override suspend fun makeCareCard(groupId: String, profileId: String, recipient: String, template: String, picks: List<org.famlogic.core.api.models.CareCardPick>, days: Int, allowPrint: Boolean) = guarded {
        val r = api.createCareCard(groupId, profileId, org.famlogic.core.api.models.CreateCareCardRequest(recipient, picks, java.time.OffsetDateTime.now().plusDays(days.toLong()), template, allowPrint))
        // The secret sits after the # so it is never sent in a page request or kept in server logs.
        MadeCareCard(baseUrl.trimEnd('/') + "/#/care/" + java.net.URLEncoder.encode(r.secret, "UTF-8").replace("+", "%20"), r.card.recipient)
    }
    override suspend fun lookAtCareCard(groupId: String, card: org.famlogic.core.api.models.CareCard) = guarded {
        CareLook(card, api.previewCareCard(groupId, card.id), api.listCareCardAccess(groupId, card.id).openings)
    }
    override suspend fun stopCareCard(groupId: String, cardId: String) {
        guarded { api.revokeCareCard(groupId, cardId) }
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

    override suspend fun setPhoto(groupId: String, current: Profile, jpeg: ByteArray?) = guarded {
        val blobId = if (jpeg == null) "" else {
            val f = java.io.File.createTempFile("photo", ".jpg")
            try {
                f.writeBytes(jpeg)
                files.uploadBlob(groupId, "profile_photo", f, "photo.jpg").id
            } finally { f.delete() }
        }
        api.setProfilePhoto(groupId, current.id, org.famlogic.core.api.models.SetProfilePhotoRequest(baseRevision = current.revision, blobId = blobId, changeId = newChangeId()))
    }

    override suspend fun photo(groupId: String, blobId: String): ByteArray? = try {
        val f = files.downloadBlob(groupId, blobId)
        try { f.readBytes() } finally { f.delete() }
    } catch (e: Exception) { null }
}
