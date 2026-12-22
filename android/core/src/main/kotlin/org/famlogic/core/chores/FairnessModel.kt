package org.famlogic.core.chores

import java.time.DayOfWeek
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.ChoreFairness
import org.famlogic.core.api.models.ChoreShare
import org.famlogic.core.session.ShellProblem

/** Plain words for the weekly fairness view: no ranking, no scores, and days away are not held against anyone. */
object FairnessLabels {
    val measures = linkedMapOf("count" to "Number of chores", "minutes" to "Time spent", "weight" to "Effort", "stars" to "Stars earned")

    fun valueText(measure: String, v: Int) = when (measure) {
        "minutes" -> "$v ${if (v == 1) "minute" else "minutes"}"
        "stars" -> "$v ${if (v == 1) "star" else "stars"}"
        "weight" -> "$v effort"
        else -> "$v ${if (v == 1) "chore" else "chores"}"
    }

    fun shareLine(s: ChoreShare) = buildList {
        add("${s.completed} of ${s.assigned} done")
        if (s.missed > 0) add("${s.missed} missed")
        if (s.excusedDays > 0) add("${s.excusedDays} ${if (s.excusedDays == 1) "day" else "days"} away")
    }.joinToString(", ")

    fun mondayOf(d: LocalDate): LocalDate = d.with(java.time.temporal.TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))
    fun weekTitle(from: LocalDate) = "Week of " + from.format(DateTimeFormatter.ofPattern("d MMMM", Locale.ENGLISH))
}

data class FairnessState(
    val canSee: Boolean = false,
    val week: LocalDate = FairnessLabels.mondayOf(LocalDate.now()),
    val data: ChoreFairness? = null,
    val loading: Boolean = true,
    val error: String = "",
    val names: Map<String, String> = emptyMap(),
)

class FairnessModel(
    private val backend: () -> ChoresBackend?,
    private val names: () -> Map<String, String>,
    private val scope: CoroutineScope,
    private val today: () -> LocalDate = { LocalDate.now() },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(FairnessState(week = FairnessLabels.mondayOf(today())))
    val state: StateFlow<FairnessState> = _state
    private var groupId: String? = null

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = FairnessState(week = FairnessLabels.mondayOf(today()))
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            val can = b.canSeeFairness(groupId, membershipId)
            _state.update { it.copy(canSee = can) }
            if (can) load("")
        }
    }

    fun clear() { groupId = null; _state.value = FairnessState(week = FairnessLabels.mondayOf(today())) }

    private suspend fun load(measure: String) {
        val b = backend() ?: return
        val g = groupId ?: return
        _state.update { it.copy(loading = true) }
        try {
            val d = b.fairness(g, _state.value.week.toString(), measure)
            _state.update { it.copy(data = d, names = names(), loading = false, error = "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = e.message ?: "Could not load this week.") }
        }
    }

    fun go(weeks: Long) {
        val next = _state.value.week.plusWeeks(weeks)
        if (next > FairnessLabels.mondayOf(today())) return
        _state.update { it.copy(week = next) }
        scope.launch { load(_state.value.data?.measure?.value ?: "") }
    }

    fun choose(measure: String) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.setMeasure(g, measure)
            } catch (e: ShellProblem) {
                _state.update { it.copy(error = e.message ?: "Could not save that.") }
            }
            load(measure)
        }
    }
}
