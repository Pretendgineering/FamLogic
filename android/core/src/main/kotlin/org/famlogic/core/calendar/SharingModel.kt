package org.famlogic.core.calendar

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarShareRule
import org.famlogic.core.api.models.Member
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What one row can hold. [Custom] is a rule this screen keeps exactly as it is. */
enum class Choice(val label: String, val help: String = "") {
    Inherit("Same as everyone"), None("No access"), View("View", "Can see events."), Contribute("Contribute", "Can also add events."),
    Edit("Edit", "Can also change and remove any event."),
    Manage("Manage", "Can also rename the calendar, change who it is shared with and delete it."), Custom("Custom (kept as it is)");

    val level: CalendarShareRule.Level? get() = when (this) {
        View -> CalendarShareRule.Level.view; Contribute -> CalendarShareRule.Level.contribute
        Edit -> CalendarShareRule.Level.edit; Manage -> CalendarShareRule.Level.manage; else -> null
    }

    companion object {
        val levels = listOf(View, Contribute, Edit, Manage)
        fun of(l: CalendarShareRule.Level?) = levels.firstOrNull { it.level == l } ?: View
    }
}

/** Calendar sharing as the screen shows it, the same as the web (web/src/calendar/sharing.ts). */
data class ShareDraft(val everyone: Choice = Choice.None, val people: Map<String, Choice> = emptyMap(), val custom: Map<String, CalendarShareRule> = emptyMap()) {
    fun choiceOf(member: String) = people[member] ?: Choice.Inherit

    /** A sentence about what a person ends up with, for the line under each row. */
    fun effective(member: String): String {
        val c = choiceOf(member).let { if (it == Choice.Inherit) everyone else it }
        return when (c) { Choice.None -> "No access"; Choice.Custom -> "Custom permissions"; Choice.Inherit -> "No access"; else -> c.label }
    }

    fun rules(): List<CalendarShareRule> = buildList {
        fun one(member: String, c: Choice) {
            when (c) {
                Choice.Inherit -> {}
                Choice.Custom -> custom[member]?.let { add(it) }
                Choice.None -> if (member != "*") add(CalendarShareRule(member, noAccess = true))
                else -> add(CalendarShareRule(member, level = c.level))
            }
        }
        one("*", everyone)
        for ((m, c) in people) one(m, c)
    }

    companion object {
        private fun asChoice(r: CalendarShareRule) = if (r.noAccess == true) Choice.None else if (r.custom != null) Choice.Custom else Choice.of(r.level)
        fun of(rules: List<CalendarShareRule>): ShareDraft {
            var everyone = Choice.None
            val people = mutableMapOf<String, Choice>()
            val custom = mutableMapOf<String, CalendarShareRule>()
            for (r in rules) {
                if (r.custom != null) custom[r.member] = r
                if (r.member == "*") everyone = asChoice(r) else people[r.member] = asChoice(r)
            }
            return ShareDraft(everyone, people, custom)
        }
    }
}

data class SharingState(
    val calendar: Calendar,
    val loading: Boolean = true,
    val members: List<Member> = emptyList(),
    val draft: ShareDraft = ShareDraft(),
    val busy: Boolean = false,
    val error: String = "",
) {
    /** An outside calendar can only be shown to people to look at. */
    val levels: List<Choice> get() = if (calendar.source == "ics") listOf(Choice.View) else Choice.levels
    val others: List<Member> get() = members.filter { it.membershipId != calendar.owner }
}

class SharingModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    calendar: Calendar,
    private val onSaved: () -> Unit,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(SharingState(calendar))
    val state: StateFlow<SharingState> = _state

    init {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val members = b.members(groupId)
                val rules = b.sharing(groupId, calendar.id)
                _state.update { it.copy(loading = false, members = members, draft = ShareDraft.of(rules)) }
            } catch (p: ShellProblem) {
                fail(p, "Could not load the sharing.", loading = false)
            }
        }
    }

    private fun fail(p: ShellProblem, fallback: String, loading: Boolean = false) {
        if (p.signedOut) onSignedOut()
        _state.update { it.copy(loading = loading, busy = false, error = p.message ?: fallback) }
    }

    fun everyone(c: Choice) = _state.update { it.copy(draft = it.draft.copy(everyone = c)) }
    fun person(member: String, c: Choice) = _state.update { it.copy(draft = it.draft.copy(people = it.draft.people + (member to c))) }

    fun save() {
        val s = _state.value
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.setSharing(groupId, s.calendar.id, s.draft.rules(), newChangeId())
                _state.update { it.copy(busy = false) }
                onSaved()
            } catch (p: ShellProblem) {
                fail(p, "Could not save the sharing.")
            }
        }
    }
}
