package org.famlogic.core.polls

import java.io.IOException
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.roundToInt
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.PollsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AddPollOptionRequest
import org.famlogic.core.api.models.ClosePollRequest
import org.famlogic.core.api.models.CreatePollRequest
import org.famlogic.core.api.models.Poll
import org.famlogic.core.api.models.PollList
import org.famlogic.core.api.models.PollVoteRequest
import org.famlogic.core.api.models.SendPollRequest
import org.famlogic.core.api.apis.CalendarApi
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.tasks.newChangeId

/** The words the polls show, the same as the web's (web/src/polls/polls.ts). */
object PollWords {
    /** The share of voters who chose an option, as a whole percent (0 when nobody has voted). */
    /** The option with the most votes, when it is alone at the top and results are visible. */
    fun winner(p: Poll): String? {
        if (!p.resultsVisible) return null
        val top = p.options.maxOfOrNull { it.votes ?: 0 } ?: return null
        val tops = p.options.filter { (it.votes ?: 0) == top }
        return if (top > 0 && tops.size == 1) tops.first().id else null
    }

    fun sentText(sentTo: List<String>): String =
        if (sentTo.isEmpty()) "" else "Sent to " + sentTo.joinToString(" and ") { mapOf("meal" to "the meal plan", "calendar" to "the calendar")[it] ?: it } + "."

    fun percent(votes: Int?, voters: Int?): Int = if (votes == null || votes == 0 || voters == null || voters == 0) 0 else (votes * 100.0 / voters).roundToInt()

    /** The choices after tapping one option: a single-choice poll holds one, a multiple-choice poll toggles it. */
    fun nextChoices(multiple: Boolean, current: List<String>, id: String): List<String> =
        if (!multiple) (if (current.size == 1 && current[0] == id) emptyList() else listOf(id))
        else if (id in current) current - id else current + id

    private val day: DateTimeFormatter = DateTimeFormatter.ofPattern("EEE d MMM, h:mm a", Locale.getDefault())

    /** One plain line about when the poll ends or ended. */
    fun whenText(p: Poll, now: OffsetDateTime = OffsetDateTime.now(), zone: ZoneId = ZoneId.systemDefault()): String {
        fun at(t: OffsetDateTime) = t.atZoneSameInstant(zone).format(day)
        return when {
            p.closed -> p.closedAt?.let { "Closed ${at(it)}" } ?: "Closed"
            p.closes != null && p.closes.isAfter(now) -> "Closes ${at(p.closes)}"
            else -> "Open until its maker closes it"
        }
    }

    /** What to say about results the reader cannot see yet. */
    fun hidden(p: Poll): String =
        if (p.resultsVisible) "" else if (p.results == Poll.Results.after_close) "Results show when the poll closes." else "Results show after you vote."

    /** A line under the options: how many people voted and whether it is anonymous. */
    fun voters(p: Poll): String {
        val n = p.voterCount
        val anon = if (p.anonymous) " Votes are anonymous." else ""
        return if (n == null) (if (p.anonymous) "Votes are anonymous." else "") else "${if (n == 1) "1 person has" else "$n people have"} voted.$anon"
    }
}

interface PollsBackend {
    suspend fun list(groupId: String, hostId: String, hostKind: String): PollList
    suspend fun create(groupId: String, hostId: String, hostKind: String, form: PollForm): Poll
    suspend fun vote(groupId: String, pollId: String, choices: List<String>): Poll
    suspend fun addOption(groupId: String, pollId: String, text: String): Poll
    suspend fun close(groupId: String, pollId: String): Poll
    suspend fun send(groupId: String, pollId: String, request: SendPollRequest): Poll = error("no server")
    suspend fun calendars(groupId: String): List<Pair<String, String>> = emptyList()
}

object NoPollsBackend : PollsBackend {
    override suspend fun list(groupId: String, hostId: String, hostKind: String) = PollList(canMake = false, polls = emptyList())
    override suspend fun create(groupId: String, hostId: String, hostKind: String, form: PollForm): Poll = error("no server")
    override suspend fun vote(groupId: String, pollId: String, choices: List<String>): Poll = error("no server")
    override suspend fun addOption(groupId: String, pollId: String, text: String): Poll = error("no server")
    override suspend fun close(groupId: String, pollId: String): Poll = error("no server")
}

class ApiPollsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : PollsBackend {
    private val api = PollsApi(baseUrl, client)
    private val calendarApi = CalendarApi(baseUrl, client)

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    override suspend fun list(groupId: String, hostId: String, hostKind: String) = guarded { api.listPolls(groupId, hostId, hostKind.ifEmpty { null }) }
    override suspend fun create(groupId: String, hostId: String, hostKind: String, form: PollForm) = guarded {
        api.createPoll(
            groupId,
            CreatePollRequest(
                hostId = hostId, question = form.question.trim(), options = form.options.map { it.trim() }.filter { it.isNotEmpty() }, changeId = newChangeId(),
                hostKind = hostKind.ifEmpty { null }, multiple = form.multiple, anonymous = form.anonymous,
                results = CreatePollRequest.Results.entries.first { it.value == form.results.value }, allowAdd = form.allowAdd,
                closes = form.closes.takeIf { it.isNotBlank() }?.let { TaskTime.toServer(it) }?.takeIf { it.isNotEmpty() }?.let { OffsetDateTime.parse(it) },
            ),
        )
    }
    override suspend fun vote(groupId: String, pollId: String, choices: List<String>) = guarded { api.votePoll(groupId, pollId, PollVoteRequest(choices)) }
    override suspend fun addOption(groupId: String, pollId: String, text: String) = guarded { api.addPollOption(groupId, pollId, AddPollOptionRequest(text.trim(), newChangeId())) }
    override suspend fun send(groupId: String, pollId: String, request: SendPollRequest) = guarded { api.sendPollResult(groupId, pollId, request) }
    override suspend fun calendars(groupId: String) = guarded { calendarApi.listCalendars(groupId).calendars.map { it.id to it.name } }
    override suspend fun close(groupId: String, pollId: String) = guarded { api.closePoll(groupId, pollId, ClosePollRequest(newChangeId())) }
}

enum class ShowResults(val value: String, val label: String) {
    AfterVote("after_vote", "After someone votes"), Always("always", "Always"), AfterClose("after_close", "Only when it closes"),
}

/** A poll being made. */
data class PollForm(
    val question: String = "",
    val options: List<String> = listOf("", ""),
    val multiple: Boolean = false,
    val anonymous: Boolean = false,
    val allowAdd: Boolean = false,
    val results: ShowResults = ShowResults.AfterVote,
    val closes: String = "",
) {
    val canSave: Boolean get() = question.isNotBlank() && options.count { it.isNotBlank() } >= 2
}

/** Sending a closed poll's result on: to a meal's servings, the meal plan or a calendar. */
data class PollSend(
    val pollId: String,
    val optionId: String = "",
    val to: String = "meal",
    val day: String = "",
    val slot: String = "Dinner",
    val calendars: List<Pair<String, String>> = emptyList(),
    val calendarId: String = "",
    val start: String = "",
    val end: String = "",
) {
    val canSend: Boolean get() = optionId.isNotEmpty() && when (to) {
        "meal_servings" -> true
        "meal" -> day.isNotEmpty()
        else -> calendarId.isNotEmpty() && start.isNotEmpty()
    }
}

data class PollsState(
    val loaded: Boolean = false,
    val polls: List<Poll> = emptyList(),
    val canMake: Boolean = false,
    val making: PollForm? = null,
    val sending: PollSend? = null,
    val adding: Map<String, String> = emptyMap(),
    /** The poll being saved, or "new". */
    val busy: String = "",
    val error: String = "",
)

/** The polls on one host (a board, a planned meal): vote, add an option, close, make a poll. Every permission is the server's. */
class PollsModel(
    private val backend: () -> PollsBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(PollsState())
    val state: StateFlow<PollsState> = _state
    private var groupId = ""
    private var hostId = ""
    private var hostKind = ""
    val onMeal: Boolean get() = hostKind == "meal"

    fun open(groupId: String, hostId: String, hostKind: String = "") {
        if (this.groupId != groupId || this.hostId != hostId || this.hostKind != hostKind) _state.value = PollsState()
        this.groupId = groupId; this.hostId = hostId; this.hostKind = hostKind
        scope.launch { load() }
    }

    fun clear() { groupId = ""; hostId = ""; hostKind = ""; _state.value = PollsState() }

    private suspend fun load() {
        val b = backend() ?: return
        if (hostId.isEmpty()) return
        try {
            val r = b.list(groupId, hostId, hostKind)
            _state.update { it.copy(polls = r.polls, canMake = r.canMake, loaded = true, error = "") }
        } catch (e: ShellProblem) { fail(e, "Could not load the polls.") }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(loaded = true, busy = "", error = e.message ?: fallback) }
    }

    private fun replace(p: Poll) = _state.update { s -> s.copy(polls = s.polls.map { if (it.id == p.id) p else it }, busy = "", error = "") }

    private fun run(id: String, fallback: String, block: suspend (PollsBackend) -> Poll) {
        _state.update { it.copy(busy = id, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try { replace(block(b)) } catch (e: ShellProblem) { fail(e, fallback); load() }
        }
    }

    fun choose(p: Poll, optionId: String) = run(p.id, "Could not save your vote.") { it.vote(groupId, p.id, PollWords.nextChoices(p.multiple, p.myChoices, optionId)) }
    fun typeOption(pollId: String, text: String) = _state.update { it.copy(adding = it.adding + (pollId to text.take(100))) }
    fun addOption(p: Poll) {
        val text = _state.value.adding[p.id].orEmpty().trim()
        if (text.isEmpty()) return
        run(p.id, "Could not add that option.") { b -> b.addOption(groupId, p.id, text).also { _state.update { s -> s.copy(adding = s.adding + (p.id to "")) } } }
    }
    fun close(p: Poll) = run(p.id, "Could not close the poll.") { it.close(groupId, p.id) }

    fun startSend(p: Poll) {
        _state.update { it.copy(sending = PollSend(p.id, optionId = PollWords.winner(p).orEmpty())) }
        scope.launch {
            val list = runCatching { backend()?.calendars(groupId).orEmpty() }.getOrDefault(emptyList())
            _state.update { s -> s.copy(sending = s.sending?.takeIf { it.pollId == p.id }?.copy(calendars = list, calendarId = list.firstOrNull()?.first.orEmpty()) ?: s.sending) }
        }
    }
    fun editSend(f: (PollSend) -> PollSend) = _state.update { s -> s.copy(sending = s.sending?.let(f)) }
    fun cancelSend() = _state.update { it.copy(sending = null) }
    fun send() {
        val f = _state.value.sending?.takeIf { it.canSend } ?: return
        val zone = ZoneId.systemDefault().id
        fun local(v: String) = v.trim().replace(' ', 'T') + ":00"
        val request = SendPollRequest(
            destination = SendPollRequest.Destination.entries.first { it.value == f.to },
            optionId = f.optionId,
            day = f.day.takeIf { f.to == "meal" }, slot = f.slot.takeIf { f.to == "meal" },
            calendarId = f.calendarId.takeIf { f.to == "calendar" },
            start = local(f.start).takeIf { f.to == "calendar" },
            end = local(f.end.ifEmpty { f.start }).takeIf { f.to == "calendar" },
            zone = zone.takeIf { f.to == "calendar" },
        )
        run(f.pollId, "Could not send the result.") { b -> b.send(groupId, f.pollId, request).also { _state.update { s -> s.copy(sending = null) } } }
    }

    fun startMaking() = _state.update { it.copy(making = PollForm()) }
    fun edit(f: PollForm) = _state.update { it.copy(making = f) }
    fun cancelMaking() = _state.update { it.copy(making = null) }
    fun make() {
        val f = _state.value.making?.takeIf { it.canSave } ?: return
        _state.update { it.copy(busy = "new", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val p = b.create(groupId, hostId, hostKind, f)
                _state.update { it.copy(polls = it.polls + p, making = null, busy = "", error = "") }
            } catch (e: ShellProblem) { fail(e, "Could not make the poll.") }
        }
    }
}
