package org.famlogic.core.home

import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.Meal
import org.famlogic.core.api.models.Routine
import org.famlogic.core.chores.ChoresBackend
import org.famlogic.core.chores.RewardsBackend
import org.famlogic.core.calendar.CalendarBackend
import org.famlogic.core.meals.MealsBackend
import org.famlogic.core.routines.RoutinesBackend
import org.famlogic.core.session.ShellProblem

/** One tile's data: nothing yet, loaded, or failed (the tile then says so and Home carries on). */
data class TileLoad<T>(val loaded: Boolean = false, val failed: Boolean = false, val value: T)

data class StarsNow(val balance: Int, val latest: String)

/** What the My chores, My stars, Meals today, My routines and Upcoming events tiles show, for the active group. */
data class TileData(
    val chores: TileLoad<List<ChoreOccurrence>> = TileLoad(value = emptyList()),
    val stars: TileLoad<StarsNow> = TileLoad(value = StarsNow(0, "")),
    val meals: TileLoad<List<Meal>> = TileLoad(value = emptyList()),
    val routines: TileLoad<List<Routine>> = TileLoad(value = emptyList()),
    val events: TileLoad<List<CalendarOccurrence>> = TileLoad(value = emptyList()),
)

/** The same rules as the web tiles, kept apart so they can be tested. */
object TileRules {
    private val mealOrder = listOf("Breakfast", "Lunch", "Dinner")

    /** My open chores, soonest due first. */
    fun choresMine(all: List<ChoreOccurrence>, membershipId: String) =
        all.filter { it.assignee == membershipId }.sortedBy { it.dueAt }

    /** Rows shown on a chores, meals or routines tile: four on a tile two rows or taller, else one. */
    fun rows(h: Int) = if (h >= 2) 4 else 1

    fun starsNow(balance: Int, entries: List<org.famlogic.core.api.models.RewardEntry>): StarsNow {
        val e = entries.firstOrNull() ?: return StarsNow(balance, "")
        val sign = if (e.amount > 0) "+" else ""
        return StarsNow(balance, "$sign${e.amount}" + (e.reason?.takeIf { it.isNotBlank() }?.let { " $it" } ?: ""))
    }

    fun starsLabel(balance: Int) = if (balance == 1) "star" else "stars"

    /** Today's meals in Breakfast, Lunch, Dinner order (other slots first, as on the web). */
    fun mealsToday(all: List<Meal>) = all.sortedBy { mealOrder.indexOf(it.slot) }

    /** Routines that are mine and not retired, earliest start first. */
    fun routinesMine(all: List<Routine>, membershipId: String) =
        all.filter { it.kind == Routine.Kind.routine && !it.retired && membershipId in it.members }.sortedBy { it.start ?: "" }

    /** Occurrences that have not finished yet, soonest first, at most [limit]. */
    fun nextUp(all: List<CalendarOccurrence>, now: OffsetDateTime, limit: Int) =
        all.filter { it.end.isAfter(now) }.sortedBy { it.start }.take(limit)

    /** How many events a tile of this size shows. */
    fun eventRows(w: Int, h: Int) = if (h < 2) 1 else if (w >= 4) 5 else 3

    /** "Today", "Tomorrow" or the weekday and date, then the time unless it is an all-day event. */
    fun whenText(o: CalendarOccurrence, today: LocalDate, zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()): String {
        val d = o.start.atZoneSameInstant(zone)
        val diff = java.time.temporal.ChronoUnit.DAYS.between(today, d.toLocalDate())
        val day = when {
            diff <= 0 -> "Today"
            diff == 1L -> "Tomorrow"
            else -> d.format(DateTimeFormatter.ofPattern("EEE d MMM", locale))
        }
        return if (o.allDay) day else "$day, " + d.format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale))
    }

    /** How many days ahead the Upcoming events tile looks (its Look ahead setting, 14 when unset). */
    fun lookAhead(settings: Map<String, Any>): Long = (settings["days"] as? String)?.toLongOrNull()?.coerceIn(1, 366) ?: 14
}

/** Loads the data behind the Home tiles for the active group. A failure here only makes that tile say so. */
class TileDataModel(
    private val chores: () -> ChoresBackend?,
    private val rewards: () -> RewardsBackend?,
    private val meals: () -> MealsBackend?,
    private val routines: () -> RoutinesBackend?,
    private val calendar: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit,
    private val today: () -> LocalDate = { LocalDate.now() },
    private val now: () -> OffsetDateTime = { OffsetDateTime.now() },
) {
    private val _state = MutableStateFlow(TileData())
    val state: StateFlow<TileData> = _state

    private suspend fun <T> load(read: suspend () -> T?): TileLoad<T>? {
        try {
            val v = read() ?: return null
            return TileLoad(loaded = true, value = v)
        } catch (p: ShellProblem) {
            if (p.signedOut) onSignedOut()
            return null
        } catch (_: Exception) {
            return null
        }
    }

    /** Read every tile's data for this group again. [days] is the Upcoming events look-ahead. */
    fun refresh(groupId: String, membershipId: String, days: Long = 14) {
        scope.launch {
            _state.value = _state.value.copy(
                chores = load { chores()?.occurrences(groupId, done = false)?.let { TileRules.choresMine(it, membershipId) } }.orFailed(_state.value.chores),
                stars = load { rewards()?.book(groupId, membershipId)?.let { TileRules.starsNow(it.balance, it.entries) } }.orFailed(_state.value.stars),
                meals = load { meals()?.meals(groupId, today(), 1)?.let { TileRules.mealsToday(it) } }.orFailed(_state.value.meals),
                routines = load { routines()?.book(groupId, membershipId)?.let { TileRules.routinesMine(it.bank, membershipId) } }.orFailed(_state.value.routines),
                events = load { calendar()?.occurrences(groupId, now(), now().plusDays(days)) }.orFailed(_state.value.events),
            )
        }
    }

    private fun <T> TileLoad<T>?.orFailed(old: TileLoad<T>): TileLoad<T> = this ?: old.copy(loaded = true, failed = true)

    fun clear() { _state.value = TileData() }
}
