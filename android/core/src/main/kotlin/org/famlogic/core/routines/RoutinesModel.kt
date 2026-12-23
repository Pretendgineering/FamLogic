package org.famlogic.core.routines

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineHelp
import org.famlogic.core.api.models.RoutineHelpRequest
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.api.models.RoutineRunStep
import org.famlogic.core.session.ShellProblem

/** Plain words for routines, the same as the web (web/src/routines/labels.ts). Nothing here scores or blames anyone. */
object RoutineLabels {
    private val closeWords = mapOf(
        RoutineRun.CloseReason.scheduled_end to "Time was up", RoutineRun.CloseReason.all_done to "All done",
        RoutineRun.CloseReason.next_start to "A new one began", RoutineRun.CloseReason.manual to "Ended", RoutineRun.CloseReason.left_place to "Ended on leaving",
    )
    private val repeats = listOf(
        "FREQ=DAILY" to "Every day", "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR" to "Every weekday",
        "FREQ=WEEKLY;BYDAY=SA,SU" to "Every weekend", "FREQ=WEEKLY" to "Every week",
    )

    fun done(run: RoutineRun) = run.steps.count { it.doneAt != null }

    /** The first step still to do, which a guided view shows on its own. */
    fun current(run: RoutineRun): RoutineRunStep? = run.steps.firstOrNull { it.doneAt == null }

    fun duration(secs: Int): String {
        if (secs <= 0) return ""
        val m = secs / 60
        val s = secs % 60
        return when {
            m >= 60 -> "${m / 60} h" + if (m % 60 != 0) " ${m % 60} min" else ""
            m == 0 -> "$s sec"
            s != 0 -> "$m min $s sec"
            else -> "$m min"
        }
    }

    fun stepTime(s: RoutineRunStep): String {
        if (s.durationKind == RoutineRunStep.DurationKind.none || s.durationSecs <= 0) return ""
        val total = duration(s.durationSecs + s.extraSecs)
        return if (s.durationKind == RoutineRunStep.DurationKind.minimum) "At least $total" else "About $total"
    }

    private fun clock(iso: String, zone: ZoneId): String =
        runCatching { Instant.parse(iso).atZone(zone).format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT)) }.getOrDefault("")

    fun runNote(run: RoutineRun, zone: ZoneId = ZoneId.systemDefault()): String {
        if (run.closedAt == null) return run.endsAt?.let { "Until ${clock(it, zone)}" } ?: ""
        val left = run.steps.count { it.doneAt == null }
        val why = closeWords[run.closeReason ?: RoutineRun.CloseReason.manual] ?: "Ended"
        return if (left > 0 && !run.complete) "$why, $left ${if (left == 1) "step" else "steps"} left" else why
    }

    fun helpLine(h: RoutineHelp, who: String, step: String) =
        if (h.kind == RoutineHelp.Kind.more_time) "$who would like more time for $step" else "$who would like help with $step"

    /** How a routine is started, in words. */
    fun whenLine(r: Routine, names: Map<String, String>, zone: ZoneId = ZoneId.systemDefault()): String {
        val who = r.members.joinToString(", ") { names[it] ?: "Someone" }
        if (r.kind == Routine.Kind.reference) return "To read"
        val start = r.start
        if (start.isNullOrEmpty()) return if (who.isNotEmpty()) "Started by hand for $who" else "Started by hand"
        val how = repeats.firstOrNull { it.first == r.rule }?.second ?: if (!r.rule.isNullOrEmpty()) "On a repeat" else "Once"
        return "$how at ${clock(start, zone)}" + if (who.isNotEmpty()) " for $who" else ""
    }
}

data class StepRow(val id: String? = null, val text: String = "", val picture: String = "", val minutes: String = "", val kind: org.famlogic.core.api.models.RoutineStep.DurationKind = org.famlogic.core.api.models.RoutineStep.DurationKind.none)

/** A routine being made or changed. [start] is typed like 2026-12-23 19:00. */
data class RoutineEditing(
    val id: String? = null,
    val title: String = "",
    val emoji: String = "",
    val reference: Boolean = false,
    val who: Set<String> = emptySet(),
    val scheduled: Boolean = true,
    val repeat: String = "FREQ=DAILY",
    val start: String = "",
    val lengthMin: String = "120",
    val endWhenDone: Boolean = true,
    val carryover: Boolean = false,
    val guided: Boolean = false,
    val essential: Boolean = false,
    val onlyKinds: Set<String> = emptySet(),
    val exceptKinds: Set<String> = emptySet(),
    val steps: List<StepRow> = listOf(StepRow()),
    val zone: String = java.time.ZoneId.systemDefault().id,
) {
    val filled get() = steps.filter { it.text.isNotBlank() }
    val valid get() = title.isNotBlank() && filled.isNotEmpty() && (reference || !scheduled || (start.isNotBlank() && who.isNotEmpty()))
}

data class RoutinesState(
    val loading: Boolean = true,
    val book: RoutineBook = RoutineBook(emptyList(), emptyList(), emptyList(), false),
    val names: Map<String, String> = emptyMap(),
    val busy: String = "",
    val error: String = "",
    val editing: RoutineEditing? = null,
    val dayKinds: List<Pair<String, String>> = emptyList(),
)

class RoutinesModel(
    private val backend: () -> RoutinesBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(RoutinesState())
    val state: StateFlow<RoutinesState> = _state
    private var groupId: String? = null
    var me: String = ""
        private set

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = RoutinesState()
        this.groupId = groupId
        me = membershipId
        scope.launch {
            val b = backend() ?: return@launch
            runCatching { b.members(groupId) }.onSuccess { n -> _state.update { it.copy(names = n) } }
            load()
        }
    }

    fun clear() { groupId = null; _state.value = RoutinesState() }
    fun reload() { scope.launch { load() } }

    fun who(id: String) = if (id == me) "You" else _state.value.names[id] ?: "Someone"
    fun stepText(runId: String, position: Int) = _state.value.book.runs.firstOrNull { it.id == runId }?.steps?.getOrNull(position)?.text ?: "a step"

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val book = b.book(g, me)
            _state.update { it.copy(book = book, loading = false, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = e.message ?: "Could not load routines.") }
        }
    }

    private fun act(key: String, block: suspend (RoutinesBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                block(b, g)
            } catch (e: ShellProblem) {
                failed = true
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(error = e.message ?: "Could not do that.") }
            }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    fun tick(run: RoutineRun, position: Int, done: Boolean) = act(run.id + position) { b, g -> b.step(g, run.id, position, done) }
    fun ask(run: RoutineRun, position: Int, kind: RoutineHelpRequest.Kind) = act("a" + run.id + kind.value) { b, g -> b.ask(g, run.id, position, kind) }
    fun end(run: RoutineRun) = act("e" + run.id) { b, g -> b.end(g, run.id) }
    fun answer(h: RoutineHelp, extraSecs: Int) = act(h.id) { b, g -> b.answer(g, h.id, extraSecs) }
    fun bank(r: Routine) = act("b" + r.id) { b, g -> b.bank(g, r.id) }
    fun start(r: Routine) = act("s" + r.id) { b, g -> b.start(g, r.id, once = r.members.isNotEmpty() && me !in r.members) }
    fun asked(run: RoutineRun, position: Int) = run.help.orEmpty().filter { it.position == position }.map { it.kind }

    fun startNew(defaultStart: String) { _state.update { it.copy(editing = RoutineEditing(start = defaultStart)) }; loadKinds() }
    fun toggleKind(id: String, only: Boolean) = _state.value.editing?.let { e ->
        fun flip(s: Set<String>) = if (id in s) s - id else s + id
        edit(if (only) e.copy(onlyKinds = flip(e.onlyKinds)) else e.copy(exceptKinds = flip(e.exceptKinds)))
    }
    private fun loadKinds() {
        val g = groupId ?: return
        scope.launch { _state.update { it.copy(dayKinds = runCatching { backend()?.dayKinds(g).orEmpty() }.getOrDefault(emptyList())) } }
    }

    fun change(r: Routine) {
        val e = RoutineEditing(
            id = r.id, title = r.title, emoji = r.emoji.orEmpty(), reference = r.kind == Routine.Kind.reference, who = r.members.toSet(),
            scheduled = !r.start.isNullOrEmpty(), repeat = r.rule?.takeIf { it.isNotEmpty() } ?: "FREQ=DAILY",
            start = r.start?.let { org.famlogic.core.calendar.WallTime.toInput(it, false) }.orEmpty(), lengthMin = r.endsAfterMin.toString(),
            endWhenDone = r.endWhenDone, carryover = r.carryover, guided = r.guided, essential = r.essential == true, onlyKinds = r.onlyKinds.orEmpty().toSet(), exceptKinds = r.exceptKinds.orEmpty().toSet(), zone = r.zone?.takeIf { it.isNotEmpty() } ?: java.time.ZoneId.systemDefault().id,
            steps = r.steps.map { StepRow(it.id, it.text, it.picture.orEmpty(), it.durationSecs?.takeIf { s -> s > 0 }?.let { s -> (Math.round(s / 6.0) / 10.0).toString().removeSuffix(".0") }.orEmpty(), it.durationKind ?: org.famlogic.core.api.models.RoutineStep.DurationKind.none) }.ifEmpty { listOf(StepRow()) },
        )
        _state.update { it.copy(editing = e) }
        loadKinds()
    }

    fun edit(e: RoutineEditing) = _state.update { it.copy(editing = e.copy(lengthMin = e.lengthMin.filter { c -> c.isDigit() }.take(5), emoji = e.emoji.take(8))) }
    fun cancelEdit() = _state.update { it.copy(editing = null, error = "") }
    fun toggleWho(id: String) = _state.value.editing?.let { e -> edit(e.copy(who = if (id in e.who) e.who - id else e.who + id)) }
    fun addStep() = _state.value.editing?.let { e -> edit(e.copy(steps = e.steps + StepRow())) }
    fun editStep(i: Int, row: StepRow) = _state.value.editing?.let { e -> edit(e.copy(steps = e.steps.toMutableList().also { it[i] = row.copy(minutes = row.minutes.filter { c -> c.isDigit() || c == '.' }.take(5)) })) }
    fun removeStep(i: Int) = _state.value.editing?.let { e -> edit(e.copy(steps = e.steps.filterIndexed { j, _ -> j != i }.ifEmpty { listOf(StepRow()) })) }

    /** Moves a step up (-1) or down (1); the screen offers this as an accessibility action on each step. */
    fun moveStep(i: Int, by: Int) {
        val e = _state.value.editing ?: return
        val j = i + by
        if (j !in e.steps.indices) return
        edit(e.copy(steps = e.steps.toMutableList().also { val t = it[i]; it[i] = it[j]; it[j] = t }))
    }

    fun saveEdit() {
        val e = _state.value.editing ?: return
        if (!e.valid) return
        val wall = if (!e.reference && e.scheduled) org.famlogic.core.calendar.WallTime.fromInput(e.start, false) ?: run {
            _state.update { it.copy(error = "Choose the start as a date and time, for example 2026-12-23 19:00.") }
            return
        } else null
        val input = org.famlogic.core.api.models.RoutineInput(
            title = e.title.trim(), kind = if (e.reference) org.famlogic.core.api.models.RoutineInput.Kind.reference else org.famlogic.core.api.models.RoutineInput.Kind.routine,
            steps = e.filled.map { r ->
                val secs = (r.minutes.toDoubleOrNull() ?: 0.0) * 60
                val timed = r.kind != org.famlogic.core.api.models.RoutineStep.DurationKind.none && secs > 0
                org.famlogic.core.api.models.RoutineStep(r.text.trim(), r.id, r.picture.trim(), if (timed) r.kind else org.famlogic.core.api.models.RoutineStep.DurationKind.none, if (timed) Math.round(secs).toInt() else 0)
            },
            id = e.id, emoji = e.emoji.trim(), members = e.who.toList(), endWhenDone = e.endWhenDone, carryover = e.carryover, guided = e.guided, essential = e.essential,
            onlyKinds = e.onlyKinds.toList().takeIf { wall != null || it.isEmpty() }, exceptKinds = e.exceptKinds.toList().takeIf { wall != null || it.isEmpty() },
            start = wall, zone = wall?.let { e.zone }, rule = wall?.let { e.repeat }, endsAfterMin = wall?.let { (e.lengthMin.toIntOrNull() ?: 0).coerceAtLeast(0) },
        )
        _state.update { it.copy(editing = null) }
        act("save") { b, g -> b.save(g, input) }
    }
}
