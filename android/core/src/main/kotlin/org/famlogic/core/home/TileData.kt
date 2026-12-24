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
import org.famlogic.core.api.models.MaintenanceDueItem
import org.famlogic.core.api.models.Meal
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.WakeState
import org.famlogic.core.api.models.Routine
import org.famlogic.core.chores.ChoresBackend
import org.famlogic.core.maintenance.MaintenanceBackend
import org.famlogic.core.profiles.ProfilesBackend
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.tasks.TasksBackend
import org.famlogic.core.wake.WakeBackend
import org.famlogic.core.chores.RewardsBackend
import org.famlogic.core.calendar.CalendarBackend
import org.famlogic.core.meals.MealsBackend
import org.famlogic.core.routines.RoutinesBackend
import org.famlogic.core.session.ShellProblem

/** One tile's data: nothing yet, loaded, or failed (the tile then says so and Home carries on). */
data class TileLoad<T>(val loaded: Boolean = false, val failed: Boolean = false, val value: T)

/** One person sharing a position with me, in words only: who, where, and how fresh. */
data class WherePerson(val name: String, val where: String, val fresh: String)

/** What the Map and Locations tiles show: how many are sharing now, the saved place names, and each person in words. Never a coordinate on its own. */
data class WhereNow(val sharing: Int, val places: List<String>, val people: List<WherePerson>)

/** The next family meeting and who chairs it (their name, blank when no one does). [meeting] is null when none is planned. */
data class NextMeetingNow(val meeting: org.famlogic.core.api.models.Meeting?, val chair: String)

/** A Board note shown live on a Note tile: null when it is gone or the board refuses. */
data class NoteNow(val title: String, val text: String)

data class StarsNow(val balance: Int, val latest: String)

/** What the My chores, My stars, Meals today, My routines and Upcoming events tiles show, for the active group. */
data class TileData(
    val chores: TileLoad<List<ChoreOccurrence>> = TileLoad(value = emptyList()),
    val stars: TileLoad<StarsNow> = TileLoad(value = StarsNow(0, "")),
    val meals: TileLoad<List<Meal>> = TileLoad(value = emptyList()),
    val routines: TileLoad<List<Routine>> = TileLoad(value = emptyList()),
    val events: TileLoad<List<CalendarOccurrence>> = TileLoad(value = emptyList()),
    val checklists: TileLoad<List<Task>> = TileLoad(value = emptyList()),
    val people: TileLoad<List<Profile>> = TileLoad(value = emptyList()),
    val maintenance: TileLoad<List<MaintenanceDueItem>> = TileLoad(value = emptyList()),
    val wake: TileLoad<List<WakeState>> = TileLoad(value = emptyList()),
    /** Events up to a year ahead, for the Countdown tile. */
    val countdown: TileLoad<List<CalendarOccurrence>> = TileLoad(value = emptyList()),
    val where: TileLoad<WhereNow> = TileLoad(value = WhereNow(0, emptyList(), emptyList())),
    val nextMeeting: TileLoad<NextMeetingNow> = TileLoad(value = NextMeetingNow(null, "")),
    /** Board notes by "boardId/noticeId", read through the viewer's own access on each load; null when gone or refused. Never kept beyond this load. */
    val notes: Map<String, NoteNow?> = emptyMap(),
    /** Board notes this person can read, as (boardId/noticeId, label), for choosing one on a Note tile. */
    val notePicks: List<Pair<String, String>> = emptyList(),
    /** The person's latest searches (words only), for the Search tile. */
    val recentSearches: List<String> = emptyList(),
    /** Whether action badges are allowed for this group: false when the person has muted it. */
    val badges: Boolean = false,
    /** Required invitations still waiting on this person, for events that have not started. Zero unless [badges]. */
    val waiting: Int = 0,
)

/** One checklist as a tile shows it: its open lines only. */
data class ListView(val id: String, val title: String, val open: Int, val lines: List<String>)

/** The same rules as the web tiles, kept apart so they can be tested. */
object TileRules {
    /** A Note tile points at one Board note as "boardId/noticeId". */
    fun splitNotice(v: String?): Pair<String, String>? {
        if (v.isNullOrEmpty()) return null
        val i = v.indexOf('/')
        return if (i < 1 || i == v.length - 1) null else v.substring(0, i) to v.substring(i + 1)
    }
    fun joinNotice(boardId: String, noticeId: String) = "$boardId/$noticeId"

    private val mealOrder = listOf("Breakfast", "Lunch", "Dinner")

    /** Action badges mark only what is overdue or waiting on this person, as on the web (06D, IDEA-024). */
    fun late(allowed: Boolean, count: Int) = if (allowed) count else 0
    fun choresLate(list: List<ChoreOccurrence>, now: OffsetDateTime) = list.count { runCatching { OffsetDateTime.parse(it.dueAt).isBefore(now) }.getOrDefault(false) }
    fun tasksLate(list: List<org.famlogic.core.api.models.Task>, now: OffsetDateTime) = list.count { it.due.isNotEmpty() && runCatching { OffsetDateTime.parse(it.due).isBefore(now) }.getOrDefault(false) }
    fun maintenanceLate(list: List<MaintenanceDueItem>) = list.count { it.overdue }
    /** Required invitations not yet answered, for events that have not started. Optional invitations never badge. */
    fun awaitingReply(list: List<org.famlogic.core.api.models.CalendarInvitation>, now: OffsetDateTime) =
        list.count { it.response.value == "awaiting" && it.required && startOf(it.start, it.zone)?.isAfter(now) == true }

    /** An invitation's start is a wall time in its zone ("2026-12-23T09:00:00"), or already an instant. */
    private fun startOf(start: String, zone: String): OffsetDateTime? =
        runCatching { OffsetDateTime.parse(start) }.getOrNull()
            ?: runCatching { java.time.LocalDateTime.parse(start).atZone(java.time.ZoneId.of(zone.ifEmpty { "UTC" })).toOffsetDateTime() }.getOrNull()
    fun badgeWords(count: Int, what: String) = "$count $what"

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

    /** Whole calendar days from today to the day an event starts (0 is today). */
    fun daysUntil(o: CalendarOccurrence, today: LocalDate, zone: ZoneId = ZoneId.systemDefault()): Long =
        java.time.temporal.ChronoUnit.DAYS.between(today, o.start.atZoneSameInstant(zone).toLocalDate())

    /** "Today", "Tomorrow", "5 days" or, in sleeps, "1 sleep" or "5 sleeps". */
    fun countdownText(days: Long, sleeps: Boolean): String = when {
        days <= 0 -> "Today"
        sleeps -> if (days == 1L) "1 sleep" else "$days sleeps"
        days == 1L -> "Tomorrow"
        else -> "$days days"
    }

    /** The next occurrence of each event that has not finished, soonest first, at most [limit]. */
    fun countdownRows(all: List<CalendarOccurrence>, now: OffsetDateTime, limit: Int): List<CalendarOccurrence> {
        val seen = mutableSetOf<String>()
        return all.filter { it.end.isAfter(now) }.sortedBy { it.start }.filter { seen.add(it.eventId) }.take(limit)
    }

    /** How many countdowns a tile of this size shows. */
    fun countdownRoom(w: Int, h: Int) = if (h < 2) 1 else if (w >= 4) 5 else 3

    /** A meeting's start (an ISO time such as 2026-12-27T10:00:00) as "Today, 10:00 AM", "Tomorrow" or the weekday and date. */
    fun whenOf(scheduled: String, today: LocalDate, zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()): String {
        val at = runCatching { OffsetDateTime.parse(scheduled).atZoneSameInstant(zone).toLocalDateTime() }.getOrNull()
            ?: runCatching { java.time.LocalDateTime.parse(scheduled) }.getOrNull() ?: return scheduled
        val diff = java.time.temporal.ChronoUnit.DAYS.between(today, at.toLocalDate())
        val day = when {
            diff <= 0 -> "Today"
            diff == 1L -> "Tomorrow"
            else -> at.format(DateTimeFormatter.ofPattern("EEE d MMM", locale))
        }
        return "$day, " + at.format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale))
    }

    /** What is on today, in time order; all-day events lead. */
    fun onToday(all: List<CalendarOccurrence>, today: LocalDate, zone: ZoneId = ZoneId.systemDefault()) =
        all.filter { it.start.atZoneSameInstant(zone).toLocalDate() == today }.sortedWith(compareBy({ !it.allDay }, { it.start }))

    /** The clock time of an event today, or "All day". */
    fun todayTime(o: CalendarOccurrence, zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()) =
        if (o.allDay) "All day" else o.start.atZoneSameInstant(zone).format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale))

    /** How many rows the Locations and Today tiles show. */
    fun listRows(w: Int, h: Int) = if (h < 2) 1 else if (w >= 4) 6 else 4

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


    private fun viewOf(t: Task) = t.items.filter { !it.done }.map { it.text }.let { ListView(t.id, t.title, it.size, it) }

    /** The checklists that still have something to do, in the order the server gave. */
    fun openLists(tasks: List<Task>) =
        tasks.filter { it.kind == Task.Kind.checklist && it.status == Task.Status.open }.map(::viewOf).filter { it.open > 0 }

    /** The shopping list: the one the tile was set to, else the first checklist whose title mentions shopping or groceries, else the first checklist. */
    fun shoppingList(tasks: List<Task>, chosen: String): ListView? {
        val lists = tasks.filter { it.kind == Task.Kind.checklist && it.status == Task.Status.open }
        val pick = (if (chosen.isNotEmpty()) lists.firstOrNull { it.id == chosen } else null)
            ?: lists.firstOrNull { Regex("shop|grocer", RegexOption.IGNORE_CASE).containsMatchIn(it.title) } ?: lists.firstOrNull()
        return pick?.let(::viewOf)
    }

    /** Lines a shopping tile has room for: two on a short tile, five on a tall one, eight on a tall wide one. */
    fun shoppingRoom(w: Int, h: Int) = if (h >= 2) (if (w >= 4) 8 else 5) else 2

    /** Living people only: not pets or remembered cards. */
    fun peopleShown(all: List<Profile>) = all.filter { it.species.isEmpty() && !it.memorial }
    fun badgeOf(p: Profile) = p.emoji.ifEmpty { (p.preferredName.ifEmpty { p.name }).trim().firstOrNull()?.uppercase() ?: "?" }
    fun shownName(p: Profile) = p.preferredName.ifEmpty { p.name }
    fun peopleRoom(w: Int, h: Int) = if (h >= 2) (if (w >= 4) 12 else 6) else 8

    /** Overdue first, then soon, then the rest; within a kind by date, jobs by use last. */
    fun sortDue(rows: List<MaintenanceDueItem>) = rows.sortedWith(compareBy<MaintenanceDueItem>({ if (it.overdue) 0 else if (it.soon) 1 else 2 }, { it.dueOn ?: "9999" }))

    fun dueText(d: MaintenanceDueItem): String {
        d.dueOn?.let { return (if (d.overdue) "overdue, was due " else "due ") + it }
        d.remaining?.let {
            val left = Math.round(it)
            return if (d.overdue) "overdue by ${Math.abs(left)} ${d.unit}".trim() else "$left ${d.unit} left".trim()
        }
        return if (d.overdue) "overdue" else "due"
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
    private val tasks: () -> TasksBackend? = { null },
    private val profiles: () -> ProfilesBackend? = { null },
    private val maintenance: () -> MaintenanceBackend? = { null },
    private val wake: () -> WakeBackend? = { null },
    private val meetings: () -> org.famlogic.core.meetings.MeetingsBackend? = { null },
    private val board: () -> org.famlogic.core.board.BoardBackend? = { null },
    private val search: () -> org.famlogic.core.search.SearchBackend? = { null },
    private val map: () -> org.famlogic.core.map.MapBackend? = { null },
    private val allowBadges: suspend (String) -> Boolean = { false },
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
    fun refresh(groupId: String, membershipId: String, days: Long = 14, countdown: Boolean = false, nextMeeting: Boolean = false, notices: Set<String> = emptySet(), recent: Boolean = false, pickNotes: Boolean = false, where: Boolean = false) {
        scope.launch {
            val notes = if (notices.isEmpty()) emptyMap() else readNotes(groupId, notices)
            val picks = if (pickNotes) readPicks(groupId) else emptyList()
            val searches = if (recent) runCatching { search()?.recent()?.map { it.text } }.getOrNull() ?: _state.value.recentSearches else emptyList()
            val allowed = runCatching { allowBadges(groupId) }.getOrDefault(false)
            val waiting = if (allowed) runCatching { calendar()?.invitations(groupId)?.let { TileRules.awaitingReply(it, now()) } }.getOrNull() ?: 0 else 0
            _state.value = _state.value.copy(
                chores = load { chores()?.occurrences(groupId, done = false)?.let { TileRules.choresMine(it, membershipId) } }.orFailed(_state.value.chores),
                stars = load { rewards()?.book(groupId, membershipId)?.let { TileRules.starsNow(it.balance, it.entries) } }.orFailed(_state.value.stars),
                meals = load { meals()?.meals(groupId, today(), 1)?.let { TileRules.mealsToday(it) } }.orFailed(_state.value.meals),
                routines = load { routines()?.book(groupId, membershipId)?.let { TileRules.routinesMine(it.bank, membershipId) } }.orFailed(_state.value.routines),
                events = load { calendar()?.occurrences(groupId, now(), now().plusDays(days)) }.orFailed(_state.value.events),
                checklists = load { tasks()?.list(groupId, TaskTab.Checklists) }.orFailed(_state.value.checklists),
                people = load { profiles()?.list(groupId)?.let { TileRules.peopleShown(it) } }.orFailed(_state.value.people),
                maintenance = load { maintenance()?.due(groupId)?.let { TileRules.sortDue(it) } }.orFailed(_state.value.maintenance),
                wake = load { wake()?.states(groupId) }.orFailed(_state.value.wake),
                countdown = if (countdown) load { calendar()?.occurrences(groupId, now(), now().plusDays(366)) }.orFailed(_state.value.countdown) else _state.value.countdown,
                where = if (where) load { map()?.let { m -> readWhere(m, groupId) } }.orFailed(_state.value.where) else _state.value.where,
                nextMeeting = if (nextMeeting) load { meetings()?.let { m -> m.next(groupId).let { mt -> NextMeetingNow(mt, mt?.chair?.takeIf { it.isNotEmpty() }?.let { id -> runCatching { m.members(groupId)[id] }.getOrNull().orEmpty() }.orEmpty()) } } }.orFailed(_state.value.nextMeeting) else _state.value.nextMeeting,
                notes = notes, notePicks = picks, recentSearches = searches,
                badges = allowed, waiting = waiting,
            )
        }
    }

    /** The server decides who is shown and how closely; this only words what it returned. */
    private suspend fun readWhere(m: org.famlogic.core.map.MapBackend, groupId: String): WhereNow {
        val people = m.people(groupId)
        val places = runCatching { m.places(groupId) }.getOrDefault(emptyList())
        val names = runCatching { m.members(groupId).associate { it.membershipId to it.displayName } }.getOrDefault(emptyMap())
        val shown = people.map { WherePerson(names[it.membershipId] ?: "Someone", org.famlogic.core.map.MapWords.whereLine(it, places), org.famlogic.core.map.MapWords.stateLine(it)) }
        val sharing = people.count { it.state == org.famlogic.core.api.models.LocationPerson.State.live || it.state == org.famlogic.core.api.models.LocationPerson.State.recent }
        return WhereNow(sharing, places.map { it.name }, shown)
    }

    /** Each note is read from its board now; a board that refuses or a note that is gone reads as null, never as a stale copy. */
    private suspend fun readNotes(groupId: String, refs: Set<String>): Map<String, NoteNow?> {
        val b = board() ?: return refs.associateWith { null }
        val boards = refs.mapNotNull { TileRules.splitNotice(it)?.first }.toSet().associateWith { id -> runCatching { b.notices(groupId, id) }.getOrNull() }
        return refs.associateWith { ref ->
            val (boardId, noticeId) = TileRules.splitNotice(ref) ?: return@associateWith null
            boards[boardId]?.firstOrNull { it.id == noticeId }?.let { NoteNow(it.title, it.text) }
        }
    }

    private suspend fun readPicks(groupId: String): List<Pair<String, String>> {
        val b = board() ?: return emptyList()
        return runCatching {
            val boards = b.boards(groupId).boards
            boards.take(8).flatMap { bd -> b.notices(groupId, bd.id).map { n -> TileRules.joinNotice(bd.id, n.id) to ((if (boards.size > 1) bd.name + ": " else "") + n.title.ifEmpty { n.text.take(40) }) } }
        }.getOrDefault(emptyList())
    }

    private fun <T> TileLoad<T>?.orFailed(old: TileLoad<T>): TileLoad<T> = this ?: old.copy(loaded = true, failed = true)

    fun clear() { _state.value = TileData() }
}
