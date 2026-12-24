package org.famlogic.core.people

import java.io.IOException
import java.net.URLEncoder
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.PolicyApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateInvitationRequest
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.GroupPreset
import org.famlogic.core.api.models.InvitationStatus
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SetPresetRequest
import org.famlogic.core.api.models.SetSuspensionRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What the People card needs from the server. */
interface PeopleBackend {
    suspend fun members(groupId: String): List<Member>
    suspend fun presets(groupId: String): List<GroupPreset>
    suspend fun invitations(groupId: String): List<InvitationStatus>
    /** Makes an invitation and returns its code. */
    suspend fun invite(groupId: String, preset: String, needsApproval: Boolean): String
    suspend fun revoke(invitationId: String)
    suspend fun approve(groupId: String, membershipId: String)
    suspend fun decline(groupId: String, membershipId: String)
    suspend fun setPreset(groupId: String, membershipId: String, preset: String)
    /** Each person's own colour from their profile, by membership id, for their badge. */
    suspend fun colors(groupId: String): Map<String, String> = emptyMap()
}

class ApiPeopleBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : PeopleBackend {
    private val groups = GroupsApi(baseUrl, client)
    private val policy = PolicyApi(baseUrl, client)

    private val profiles = org.famlogic.core.api.apis.ProfilesApi(baseUrl, client)
    override suspend fun colors(groupId: String): Map<String, String> = guarded { profiles.listProfiles(groupId).profiles.filter { it.member.isNotEmpty() }.associate { it.member to it.color } }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun presets(groupId: String) = guarded { policy.listGroupPresets(groupId).presets }
    override suspend fun invitations(groupId: String) = guarded { groups.listInvitations(groupId).invitations }
    override suspend fun invite(groupId: String, preset: String, needsApproval: Boolean) =
        guarded { groups.createInvitation(groupId, CreateInvitationRequest(preset, needsApproval)).token }
    override suspend fun revoke(invitationId: String) = guarded { groups.revokeInvitation(invitationId) }
    override suspend fun approve(groupId: String, membershipId: String) =
        guarded { groups.setMembershipSuspension(groupId, membershipId, SetSuspensionRequest(suspended = false, confirmed = true)); Unit }
    override suspend fun decline(groupId: String, membershipId: String) = guarded { groups.removeMember(groupId, membershipId) }
    override suspend fun setPreset(groupId: String, membershipId: String, preset: String) =
        guarded { policy.setMemberPreset(groupId, membershipId, SetPresetRequest(preset)); Unit }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

/** A link a person can send: the same form the web makes, https://server/#/join/<code>. */
fun invitationLink(server: String, token: String): String = "${server.trimEnd('/')}/#/join/${URLEncoder.encode(token, "UTF-8").replace("+", "%20")}"

data class PeopleState(
    val members: List<Member> = emptyList(),
    val presets: List<GroupPreset> = emptyList(),
    val invitations: List<InvitationStatus> = emptyList(),
    val loading: Boolean = true,
    val error: String = "",
    val busy: Boolean = false,
    /** The newest link made, shown to be shared or copied. */
    val link: String = "",
    val startRole: String = "friend",
    val needsApproval: Boolean = false,
    /** The member whose role choices are open. */
    val choosingFor: String? = null,
    /** Each person's colour, by membership id. */
    val colors: Map<String, String> = emptyMap(),
    /** The person whose row is open. */
    val open: String? = null,
) {
    val pending: List<InvitationStatus> get() = invitations.filter { it.status == InvitationStatus.Status.InvitationPending }
    fun roleLabel(id: String?) = presets.firstOrNull { it.id == id }?.label ?: id.orEmpty()
}

/** Who is in the group, and for Group Admins: invite, approve or decline, and change roles. The server decides what is allowed. */
class PeopleModel(
    private val backend: () -> PeopleBackend?,
    private val scope: CoroutineScope,
    private val server: () -> String?,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(PeopleState())
    val state: StateFlow<PeopleState> = _state

    private var group: GroupMembership? = null

    fun open(g: GroupMembership) {
        if (group?.groupId != g.groupId) _state.value = PeopleState()
        group = g
        reload()
    }

    fun clear() { group = null; _state.value = PeopleState() }

    fun reload() {
        val g = group ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val members = b.members(g.groupId)
                val admin = g.isGroupAdmin
                val presets = if (admin) b.presets(g.groupId) else emptyList()
                val invites = if (admin) b.invitations(g.groupId) else emptyList()
                val colors = runCatching { b.colors(g.groupId) }.getOrDefault(emptyMap())
                _state.update { it.copy(members = members, presets = presets, invitations = invites, colors = colors, loading = false, error = "") }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(loading = false, error = p.message ?: "Something went wrong.") }
            }
        }
    }

    fun toggle(membershipId: String) = _state.update { it.copy(open = if (it.open == membershipId) null else membershipId, choosingFor = null) }
    fun startRole(id: String) = _state.update { it.copy(startRole = id) }
    fun needsApproval(on: Boolean) = _state.update { it.copy(needsApproval = on) }
    fun chooseRoleFor(membershipId: String?) = _state.update { it.copy(choosingFor = if (it.choosingFor == membershipId) null else membershipId) }

    private fun act(fallback: String, block: suspend (PeopleBackend, String) -> Unit) {
        val g = group ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                block(b, g.groupId)
                _state.update { it.copy(busy = false) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(busy = false, error = p.message ?: fallback) }
            }
            reload()
        }
    }

    fun invite() {
        val s = _state.value
        act("Could not make an invitation.") { b, g ->
            val token = b.invite(g, s.startRole, s.needsApproval)
            val base = server() ?: ""
            _state.update { it.copy(link = invitationLink(base, token)) }
        }
    }

    fun revoke(id: String) = act("Could not cancel that invitation.") { b, _ -> b.revoke(id); _state.update { it.copy(link = "") } }
    fun approve(m: Member) = act("Could not approve that person.") { b, g -> b.approve(g, m.membershipId) }
    fun decline(m: Member) = act("Could not decline that person.") { b, g -> b.decline(g, m.membershipId) }
    fun setRole(m: Member, preset: String) = act("Could not change that role.") { b, g ->
        b.setPreset(g, m.membershipId, preset)
        _state.update { it.copy(choosingFor = null) }
    }
}

/** How the family page groups people, the same as the web: by kind of person, then everyone else. */
object PeopleWords {
    class Section(val title: String, val note: String, val ids: List<String>)

    val sections = listOf(
        Section("Adults", "Everything for themselves; others' personal things only when shared with them.", listOf("adult", "grandparent")),
        Section("Older children", "Sign in with a password. A parent sets what they can use.", listOf("teenager", "older_child")),
        Section("Younger children", "Use the family's devices. A parent sets what they can use.", listOf("younger_child")),
    )
    val rest = Section("Friends and others", "People who see only what is shared with them.", emptyList())

    fun bucket(m: Member): String {
        if (m.isGroupAdmin) return "Adults"
        val hit = sections.firstOrNull { m.preset != null && m.preset in it.ids }
        return hit?.title ?: if (m.preset != null) rest.title else "Adults"
    }

    /** The sections that have someone in them, in order. */
    fun grouped(members: List<Member>): List<Pair<Section, List<Member>>> =
        (sections + rest).map { s -> s to members.filter { bucket(it) == s.title } }.filter { it.second.isNotEmpty() }

    private val fallback = listOf("#8e24aa", "#d81bd8", "#26c6da", "#ef6c00", "#2e7d32", "#1565c0", "#c62828", "#6d4c41")
    private val hex = Regex("^#[0-9a-fA-F]{6}$")

    /** A person's own colour, or one of the set when they have not chosen. */
    fun colorOf(own: String?, index: Int): String = if (own != null && hex.matches(own)) own else fallback[index % fallback.size]

    /** Dark letters on a light badge, white on a dark one. */
    fun lightInk(color: String): Boolean {
        val n = color.removePrefix("#").toInt(16)
        return 0.2126 * ((n shr 16) and 255) + 0.7152 * ((n shr 8) and 255) + 0.0722 * (n and 255) > 150
    }

    fun letter(name: String): String = name.trim().codePoints().findFirst().let { if (it.isPresent) String(Character.toChars(it.asInt)).uppercase() else "?" }
}
