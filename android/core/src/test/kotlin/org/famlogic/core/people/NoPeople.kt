package org.famlogic.core.people

import org.famlogic.core.api.models.GroupPreset
import org.famlogic.core.api.models.InvitationStatus
import org.famlogic.core.api.models.Member

/** For tests that never open People. */
object NoPeople : PeopleBackend {
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun presets(groupId: String): List<GroupPreset> = emptyList()
    override suspend fun invitations(groupId: String): List<InvitationStatus> = emptyList()
    override suspend fun invite(groupId: String, preset: String, needsApproval: Boolean): String = error("not used")
    override suspend fun revoke(invitationId: String) = error("not used")
    override suspend fun approve(groupId: String, membershipId: String) = error("not used")
    override suspend fun decline(groupId: String, membershipId: String) = error("not used")
    override suspend fun setPreset(groupId: String, membershipId: String, preset: String) = error("not used")
}
