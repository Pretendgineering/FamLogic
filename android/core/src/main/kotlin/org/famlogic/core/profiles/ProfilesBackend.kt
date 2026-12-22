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
}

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
}

class ApiProfilesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : ProfilesBackend {
    private val api = ProfilesApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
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
