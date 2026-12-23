package org.famlogic.core.meetings

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.MeetingsApi
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateMeetingRequest
import org.famlogic.core.api.models.EndMeetingRequest
import org.famlogic.core.api.models.Meeting
import org.famlogic.core.api.models.MeetingChangeRequest
import org.famlogic.core.api.models.MeetingItem
import org.famlogic.core.api.models.MeetingItemInput
import org.famlogic.core.api.models.MeetingJobInput
import org.famlogic.core.api.models.MeetingPreview
import org.famlogic.core.api.models.MeetingSettings
import org.famlogic.core.api.models.MeetingStanding
import org.famlogic.core.api.models.SaveMeetingSettingsRequest
import org.famlogic.core.api.apis.ChoresApi
import org.famlogic.core.api.models.UpdateMeetingRequest
import org.famlogic.core.api.models.VolunteerRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId
import okhttp3.Call

/** What Family Meetings need from the server. The server decides who may run a meeting and who may take a job. */
interface MeetingsBackend {
    suspend fun list(groupId: String): List<Meeting>
    /** The next family meeting that has not ended, or null when none is planned. */
    suspend fun next(groupId: String): Meeting? = null
    suspend fun members(groupId: String): Map<String, String>
    suspend fun create(groupId: String, title: String, scheduled: String, topics: List<String>): Meeting
    suspend fun start(groupId: String, meetingId: String): Meeting
    suspend fun update(groupId: String, meeting: Meeting, items: List<MeetingItemInput>? = null, minutes: String? = null): Meeting
    suspend fun volunteer(groupId: String, meetingId: String, jobId: String, take: Boolean): Meeting
    suspend fun preview(groupId: String, meetingId: String): MeetingPreview
    suspend fun end(groupId: String, meetingId: String, accept: List<String>): Meeting
    suspend fun delete(groupId: String, meetingId: String)
    suspend fun setChair(groupId: String, meeting: Meeting, chair: String): Meeting
    suspend fun settings(groupId: String): MeetingSettings
    suspend fun saveSettings(groupId: String, base: MeetingSettings, chairChore: String, standing: List<MeetingStanding>): MeetingSettings
    /** Chores a rotating chair can follow; empty when chores are off for this person. */
    suspend fun choreChoices(groupId: String): List<Pair<String, String>>
}

object NoMeetingsBackend : MeetingsBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun list(groupId: String): List<Meeting> = emptyList()
    override suspend fun members(groupId: String): Map<String, String> = emptyMap()
    override suspend fun create(groupId: String, title: String, scheduled: String, topics: List<String>) = none()
    override suspend fun start(groupId: String, meetingId: String) = none()
    override suspend fun update(groupId: String, meeting: Meeting, items: List<MeetingItemInput>?, minutes: String?) = none()
    override suspend fun volunteer(groupId: String, meetingId: String, jobId: String, take: Boolean) = none()
    override suspend fun preview(groupId: String, meetingId: String) = none()
    override suspend fun end(groupId: String, meetingId: String, accept: List<String>) = none()
    override suspend fun delete(groupId: String, meetingId: String) = none()
    override suspend fun setChair(groupId: String, meeting: Meeting, chair: String) = none()
    override suspend fun settings(groupId: String) = none()
    override suspend fun saveSettings(groupId: String, base: MeetingSettings, chairChore: String, standing: List<MeetingStanding>) = none()
    override suspend fun choreChoices(groupId: String): List<Pair<String, String>> = emptyList()
}

class ApiMeetingsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : MeetingsBackend {
    private val api = MeetingsApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    private val chores = ChoresApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listMeetings(groupId).meetings }
    override suspend fun next(groupId: String) = guarded { api.getNextMeeting(groupId).meeting }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun create(groupId: String, title: String, scheduled: String, topics: List<String>) = guarded {
        api.createMeeting(groupId, CreateMeetingRequest(title, newChangeId(), scheduled.ifBlank { null }, topics.map { MeetingItemInput(title = it) }))
    }
    override suspend fun start(groupId: String, meetingId: String) = guarded { api.startMeeting(groupId, meetingId, MeetingChangeRequest(newChangeId())) }
    override suspend fun update(groupId: String, meeting: Meeting, items: List<MeetingItemInput>?, minutes: String?) = guarded {
        api.updateMeeting(groupId, meeting.id, UpdateMeetingRequest(meeting.revision, newChangeId(), minutes = minutes, items = items))
    }
    override suspend fun volunteer(groupId: String, meetingId: String, jobId: String, take: Boolean) = guarded { api.volunteerForMeetingJob(groupId, meetingId, jobId, VolunteerRequest(take, newChangeId())) }
    override suspend fun preview(groupId: String, meetingId: String) = guarded { api.previewMeetingEnd(groupId, meetingId) }
    override suspend fun end(groupId: String, meetingId: String, accept: List<String>) = guarded { api.endMeeting(groupId, meetingId, EndMeetingRequest(accept, newChangeId())) }
    override suspend fun delete(groupId: String, meetingId: String) = guarded { api.deleteMeeting(groupId, meetingId) }
    override suspend fun setChair(groupId: String, meeting: Meeting, chair: String) = guarded {
        api.updateMeeting(groupId, meeting.id, UpdateMeetingRequest(meeting.revision, newChangeId(), chair = chair))
    }
    override suspend fun settings(groupId: String) = guarded { api.getMeetingSettings(groupId) }
    override suspend fun saveSettings(groupId: String, base: MeetingSettings, chairChore: String, standing: List<MeetingStanding>) = guarded {
        api.saveMeetingSettings(groupId, SaveMeetingSettingsRequest(base.revision, standing, newChangeId(), chairChore))
    }
    override suspend fun choreChoices(groupId: String) = runCatching {
        guarded { chores.listChoreOccurrences(groupId, ChoresApi.TabListChoreOccurrences.`open`).occurrences.associate { it.choreId to it.title }.toList() }
    }.getOrDefault(emptyList())

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

/** The same wording as the web (web/src/meetings/Meetings.svelte). */
object MeetingWords {
    fun state(m: Meeting) = when (m.state) {
        Meeting.State.ended -> "Finished"
        Meeting.State.running -> "Under way"
        else -> if (m.scheduled.isNotEmpty()) "Planned for ${m.scheduled}" else "Planned"
    }

    /** The lower-case form shown beside a title in the list. */
    fun listState(m: Meeting) = when (m.state) {
        Meeting.State.ended -> "finished"
        Meeting.State.running -> "under way"
        else -> m.scheduled.ifEmpty { "planned" }
    }

    /** One line per standing topic, as typed in the set-up box. */
    fun standingText(s: MeetingSettings) = s.standing.joinToString("\n") { it.title }

    /** Keeps the id of a topic whose title is unchanged, so a rename is not a new topic. */
    fun standingFrom(text: String, old: List<MeetingStanding>): List<MeetingStanding> {
        val byTitle = old.associateBy { it.title }
        return text.lines().map { it.trim() }.filter { it.isNotEmpty() }.map { byTitle[it] ?: MeetingStanding(title = it) }
    }

    fun canRun(m: Meeting) = "run" in m.can
    fun canTake(m: Meeting) = "volunteer" in m.can
}

data class PlanDraft(val title: String = "", val date: String = "", val topics: String = "")

/** The set-up box: topics for every meeting and the chore whose rotation picks the chair. */
data class SetupDraft(val settings: MeetingSettings, val standing: String, val chairChore: String, val choices: List<Pair<String, String>>)

data class MeetingsState(
    val meetings: List<Meeting> = emptyList(),
    val names: Map<String, String> = emptyMap(),
    val loading: Boolean = true,
    val current: Meeting? = null,
    val step: Int = 0,
    val notes: String = "",
    val minutes: String = "",
    val jobText: String = "",
    val jobWho: String = "",
    val planning: PlanDraft? = null,
    val setup: SetupDraft? = null,
    val preview: MeetingPreview? = null,
    val accepted: Set<String> = emptySet(),
    val busy: Boolean = false,
    val error: String = "",
) {
    fun nameOf(id: String) = names[id] ?: "Someone"
    val item: MeetingItem? get() = current?.items?.takeIf { it.isNotEmpty() }?.let { it[minOf(step, it.size - 1)] }
}

class MeetingsModel(
    private val backend: () -> MeetingsBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(MeetingsState())
    val state: StateFlow<MeetingsState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = MeetingsState()
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            runCatching { b.members(groupId) }.onSuccess { n -> _state.update { it.copy(names = n) } }  // naming people is optional
            load()
        }
    }

    fun clear() { groupId = null; _state.value = MeetingsState() }

    private suspend fun load() {
        val g = groupId ?: return
        val b = backend() ?: return
        try {
            val list = b.list(g)
            _state.update { s ->
                val cur = s.current?.let { c -> list.firstOrNull { it.id == c.id } }
                s.copy(meetings = list, current = cur, loading = false)
            }
        } catch (p: ShellProblem) {
            if (p.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = p.message ?: "Could not load meetings.") }
        }
    }

    /** Runs one server call, shows its plain-words refusal on failure, and reads the list again either way. */
    private fun run(fallback: String, call: suspend (MeetingsBackend, String) -> Unit) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            _state.update { it.copy(busy = true) }
            try {
                call(b, g)
                _state.update { it.copy(error = "") }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: fallback) }
            } finally {
                _state.update { it.copy(busy = false) }
                load()
            }
        }
    }

    private fun setCurrent(m: Meeting) = _state.update { it.copy(current = m) }

    fun openMeeting(m: Meeting) = _state.update { it.copy(current = m, step = 0, minutes = m.minutes, notes = m.items.firstOrNull()?.notes ?: "", error = "", jobText = "", jobWho = "") }
    fun back() = _state.update { it.copy(current = null, preview = null, error = "") }

    fun goTo(n: Int) {
        val s = _state.value
        val m = s.current ?: return
        saveNotes()
        val to = n.coerceIn(0, maxOf(0, m.items.size - 1))
        _state.update { it.copy(step = to, notes = m.items.getOrNull(to)?.notes ?: "") }
    }

    fun typeNotes(v: String) = _state.update { it.copy(notes = v) }
    fun typeMinutes(v: String) = _state.update { it.copy(minutes = v) }
    fun typeJob(v: String) = _state.update { it.copy(jobText = v) }
    fun pickWho(v: String) = _state.update { it.copy(jobWho = v) }

    fun startPlanning() = _state.update { it.copy(planning = PlanDraft(), error = "") }
    fun editPlan(p: PlanDraft) = _state.update { it.copy(planning = p) }
    fun cancelPlan() = _state.update { it.copy(planning = null) }

    fun openSetup() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            _state.update { it.copy(busy = true) }
            try {
                val cfg = b.settings(g)
                val choices = b.choreChoices(g)
                _state.update { it.copy(setup = SetupDraft(cfg, MeetingWords.standingText(cfg), cfg.chairChore, choices), error = "") }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: "Could not load the meeting setup.") }
            } finally {
                _state.update { it.copy(busy = false) }
            }
        }
    }
    fun editSetup(d: SetupDraft) = _state.update { it.copy(setup = d) }
    fun cancelSetup() = _state.update { it.copy(setup = null) }

    fun saveSetup() {
        val d = _state.value.setup ?: return
        run("Could not save the meeting setup.") { b, g ->
            b.saveSettings(g, d.settings, d.chairChore, MeetingWords.standingFrom(d.standing, d.settings.standing))
            _state.update { it.copy(setup = null) }
        }
    }

    fun setChair(id: String) {
        val m = _state.value.current ?: return
        run("Could not change the chair.") { b, g -> setCurrent(b.setChair(g, m, id)) }
    }

    fun plan() {
        val p = _state.value.planning ?: return
        if (p.title.isBlank()) return
        run("Could not plan this meeting.") { b, g ->
            val m = b.create(g, p.title.trim(), p.date, p.topics.lines().map { it.trim() }.filter { it.isNotEmpty() })
            _state.update { it.copy(planning = null) }
            openMeeting(m)
        }
    }

    fun start() {
        val m = _state.value.current ?: return
        run("Could not start the meeting.") { b, g -> setCurrent(b.start(g, m.id)) }
    }

    private fun asInput(items: List<MeetingItem>) = items.map { i ->
        MeetingItemInput(title = i.title, id = i.id, text = i.text, notes = i.notes, jobs = i.jobs.map { j -> MeetingJobInput(text = j.text, id = j.id, assignee = j.assignee, due = j.due) })
    }

    /** Keeps the notes of the topic on screen, only when they changed. */
    fun saveNotes() {
        val s = _state.value
        val m = s.current ?: return
        val item = s.item ?: return
        if (s.notes == item.notes || !MeetingWords.canRun(m) || m.state == Meeting.State.ended) return
        val items = asInput(m.items).map { if (it.id == item.id) it.copy(notes = s.notes) else it }
        run("Could not save the notes.") { b, g -> setCurrent(b.update(g, m, items = items)) }
    }

    fun addJob() {
        val s = _state.value
        val m = s.current ?: return
        val item = s.item ?: return
        if (s.jobText.isBlank()) return
        val items = asInput(m.items).map {
            if (it.id == item.id) it.copy(jobs = (it.jobs ?: emptyList()) + MeetingJobInput(text = s.jobText.trim(), assignee = s.jobWho.ifEmpty { null })) else it
        }
        run("Could not add the job.") { b, g ->
            setCurrent(b.update(g, m, items = items))
            _state.update { it.copy(jobText = "") }
        }
    }

    fun take(jobId: String, on: Boolean) {
        val m = _state.value.current ?: return
        run("Could not change that job.") { b, g -> setCurrent(b.volunteer(g, m.id, jobId, on)) }
    }

    fun saveMinutes() {
        val s = _state.value
        val m = s.current ?: return
        if (s.minutes == m.minutes) return
        run("Could not save the minutes.") { b, g -> setCurrent(b.update(g, m, minutes = s.minutes)) }
    }

    /** Saves what was typed, then asks the server what closing would do; nothing is made until it is confirmed. */
    fun finish() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            val s0 = _state.value
            val m0 = s0.current ?: return@launch
            _state.update { it.copy(busy = true) }
            try {
                var m = m0
                val item = s0.item
                if (item != null && s0.notes != item.notes) {
                    m = b.update(g, m, items = asInput(m.items).map { if (it.id == item.id) it.copy(notes = s0.notes) else it })
                }
                if (s0.minutes != m.minutes) m = b.update(g, m, minutes = s0.minutes)
                val p = b.preview(g, m.id)
                _state.update { it.copy(current = m, preview = p, accepted = p.planned.filter { x -> !x.done }.map { x -> x.job }.toSet(), error = "") }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: "Could not prepare the summary.") }
            } finally {
                _state.update { it.copy(busy = false) }
            }
        }
    }

    fun accept(jobId: String, on: Boolean) = _state.update { it.copy(accepted = if (on) it.accepted + jobId else it.accepted - jobId) }
    fun keepGoing() = _state.update { it.copy(preview = null) }

    fun confirm() {
        val s = _state.value
        val m = s.current ?: return
        run("Could not close the meeting.") { b, g ->
            setCurrent(b.end(g, m.id, s.accepted.toList()))
            _state.update { it.copy(preview = null) }
        }
    }

    fun remove() {
        val m = _state.value.current ?: return
        run("Could not remove the meeting.") { b, g ->
            b.delete(g, m.id)
            _state.update { it.copy(current = null) }
        }
    }
}
