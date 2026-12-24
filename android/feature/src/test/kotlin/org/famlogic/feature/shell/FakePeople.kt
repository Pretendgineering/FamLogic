package org.famlogic.feature.shell

import java.time.OffsetDateTime
import org.famlogic.core.api.models.GroupPreset
import org.famlogic.core.api.models.InvitationStatus
import org.famlogic.core.api.models.Member
import org.famlogic.core.people.PeopleBackend
import org.famlogic.core.session.ShellProblem

val cedarPresets = listOf("friend" to "Friend", "older_child" to "Older child", "teenager" to "Teenager", "adult" to "Adult", "grandparent" to "Grandparent")
    .map { (id, label) -> GroupPreset(id, label, emptyList()) }

/** Made-up Cedar people, one of them waiting for approval. */
class FakePeople(
    var members: List<Member> = listOf(
        Member("m-g1", "Mira", true, false, null, null),
        Member("m-2", "Jonas", false, false, "adult", null),
        Member("m-3", "Ada", false, false, "older_child", null),
        Member("m-4", "Noor", false, true, "friend", true),
    ),
    var invitations: List<InvitationStatus> = listOf(InvitationStatus("friend", true, "inv-1", InvitationStatus.Status.InvitationPending, OffsetDateTime.parse("2026-12-30T00:00:00Z"))),
) : PeopleBackend {
    var failWith: ShellProblem? = null
    val calls = mutableListOf<String>()
    private fun check() { failWith?.let { throw it } }

    var colors = mapOf("m-3" to "#26c6da")
    override suspend fun colors(groupId: String) = colors
    override suspend fun members(groupId: String) = members.also { check() }
    override suspend fun presets(groupId: String) = cedarPresets
    override suspend fun invitations(groupId: String) = invitations
    override suspend fun invite(groupId: String, preset: String, needsApproval: Boolean): String { check(); calls += "invite $preset $needsApproval"; return "tok en/1" }
    override suspend fun revoke(invitationId: String) { check(); calls += "revoke $invitationId"; invitations = invitations.filter { it.id != invitationId } }
    override suspend fun approve(groupId: String, membershipId: String) {
        check(); calls += "approve $membershipId"
        members = members.map { if (it.membershipId == membershipId) it.copy(suspended = false, awaitingApproval = false) else it }
    }
    override suspend fun decline(groupId: String, membershipId: String) { check(); calls += "decline $membershipId"; members = members.filter { it.membershipId != membershipId } }
    override suspend fun setPreset(groupId: String, membershipId: String, preset: String) {
        check(); calls += "role $membershipId $preset"
        members = members.map { if (it.membershipId == membershipId) it.copy(preset = preset) else it }
    }
}
