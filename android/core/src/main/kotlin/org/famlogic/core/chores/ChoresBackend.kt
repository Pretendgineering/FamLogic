package org.famlogic.core.chores

import okhttp3.Call
import org.famlogic.core.api.apis.ChoresApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.ChoreTrade
import org.famlogic.core.api.models.CompleteChoreRequest
import org.famlogic.core.api.models.DeclineRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.OfferChoreTradeRequest
import org.famlogic.core.api.models.PendingChoreCredit
import org.famlogic.core.api.models.ReasonRequest
import java.io.IOException
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

enum class TradeAnswer { Accept, Decline, Withdraw, Approve }

/** A chore to make: a repeating task plus who does it and how it is handed out. [start] is a wall-clock time like 2026-12-23T09:00:00. */
data class NewChoreSpec(
    val title: String, val mode: org.famlogic.core.api.models.ChoreSettings.Mode, val members: List<String>, val rule: String,
    val start: String, val zone: String, val dueAfterMinutes: Int, val stars: Int, val requiresApproval: Boolean,
    val onlyKinds: List<String> = emptyList(), val exceptKinds: List<String> = emptyList(), val essential: Boolean = false,
)

/** What the Chores tab needs from the server. Every permission is decided there; a refusal comes back in plain words. */
interface ChoresBackend {
    suspend fun members(groupId: String): List<Member>
    suspend fun occurrences(groupId: String, done: Boolean): List<ChoreOccurrence>
    suspend fun trades(groupId: String): List<ChoreTrade>
    /** What waits for a grown-up. Only people who may approve can read it; for everyone else it is simply empty. */
    suspend fun pending(groupId: String): List<PendingChoreCredit>
    suspend fun complete(groupId: String, occurrenceId: String): ChoreOccurrence
    /** Sends a completion that waited on the device; [changeId] is the id it was queued with, so a repeat is applied once. */
    suspend fun applyCompletion(groupId: String, occurrenceId: String, changeId: String) { throw ShellProblem("This cannot be sent yet.") }
    suspend fun undo(groupId: String, occurrenceId: String): ChoreOccurrence
    suspend fun claim(groupId: String, occurrenceId: String): ChoreOccurrence
    suspend fun release(groupId: String, occurrenceId: String): ChoreOccurrence
    suspend fun offer(groupId: String, occurrenceId: String, recipient: String, amount: Int): ChoreTrade
    suspend fun answer(groupId: String, tradeId: String, answer: TradeAnswer): ChoreTrade
    suspend fun approveCredit(groupId: String, occurrenceId: String): ChoreOccurrence
    suspend fun declineCredit(groupId: String, occurrenceId: String, reason: String): ChoreOccurrence
    suspend fun rejectTrade(groupId: String, tradeId: String, reason: String): ChoreTrade
    suspend fun makeChore(groupId: String, spec: NewChoreSpec)
    /** The week starting [week] (a Monday, YYYY-MM-DD) counted by [measure]; an empty measure is the group's own choice. */
    suspend fun fairness(groupId: String, week: String, measure: String): org.famlogic.core.api.models.ChoreFairness
    suspend fun setMeasure(groupId: String, measure: String)
    /** The kinds of day this group has, as id and name; empty when it has none or they cannot be read. */
    suspend fun dayKinds(groupId: String): List<Pair<String, String>> = emptyList()
    suspend fun choreSettings(groupId: String, choreId: String): org.famlogic.core.api.models.ChoreSettings = error("no server")
    suspend fun saveChoreSettings(groupId: String, choreId: String, settings: org.famlogic.core.api.models.ChoreSettings) { error("no server") }
    /** Only people who hand out chores see fairness. */
    suspend fun canSeeFairness(groupId: String, membershipId: String): Boolean
}

/** Used when no backend is connected. */
object NoChoresBackend : ChoresBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun occurrences(groupId: String, done: Boolean): List<ChoreOccurrence> = emptyList()
    override suspend fun trades(groupId: String): List<ChoreTrade> = emptyList()
    override suspend fun pending(groupId: String): List<PendingChoreCredit> = emptyList()
    override suspend fun complete(groupId: String, occurrenceId: String) = none()
    override suspend fun undo(groupId: String, occurrenceId: String) = none()
    override suspend fun claim(groupId: String, occurrenceId: String) = none()
    override suspend fun release(groupId: String, occurrenceId: String) = none()
    override suspend fun offer(groupId: String, occurrenceId: String, recipient: String, amount: Int) = none()
    override suspend fun answer(groupId: String, tradeId: String, answer: TradeAnswer) = none()
    override suspend fun approveCredit(groupId: String, occurrenceId: String) = none()
    override suspend fun declineCredit(groupId: String, occurrenceId: String, reason: String) = none()
    override suspend fun rejectTrade(groupId: String, tradeId: String, reason: String) = none()
    override suspend fun makeChore(groupId: String, spec: NewChoreSpec) = none()
    override suspend fun fairness(groupId: String, week: String, measure: String) = none()
    override suspend fun setMeasure(groupId: String, measure: String) = none()
    override suspend fun canSeeFairness(groupId: String, membershipId: String) = false
}

class ApiChoresBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : ChoresBackend {
    private val api = ChoresApi(baseUrl, client)
    private val rewards = org.famlogic.core.api.apis.RewardsApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)

    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun occurrences(groupId: String, done: Boolean) = guarded {
        api.listChoreOccurrences(groupId, if (done) ChoresApi.TabListChoreOccurrences.done else ChoresApi.TabListChoreOccurrences.`open`).occurrences
    }
    override suspend fun trades(groupId: String) = guarded { api.listChoreTrades(groupId).trades }
    override suspend fun pending(groupId: String) = runCatching { guarded { rewards.listPendingChoreCredits(groupId).credits } }.getOrDefault(emptyList())
    override suspend fun complete(groupId: String, occurrenceId: String) = guarded { api.completeChoreOccurrence(groupId, occurrenceId, CompleteChoreRequest(newChangeId())) }
    override suspend fun applyCompletion(groupId: String, occurrenceId: String, changeId: String) { guarded { api.completeChoreOccurrence(groupId, occurrenceId, CompleteChoreRequest(changeId)) } }
    override suspend fun undo(groupId: String, occurrenceId: String) = guarded { api.undoChoreCompletion(groupId, occurrenceId) }
    override suspend fun claim(groupId: String, occurrenceId: String) = guarded { api.claimChoreOccurrence(groupId, occurrenceId) }
    override suspend fun release(groupId: String, occurrenceId: String) = guarded { api.releaseChoreOccurrence(groupId, occurrenceId) }
    override suspend fun offer(groupId: String, occurrenceId: String, recipient: String, amount: Int) =
        guarded { api.offerChoreTrade(groupId, occurrenceId, OfferChoreTradeRequest(recipient, newChangeId(), amount)) }
    override suspend fun answer(groupId: String, tradeId: String, answer: TradeAnswer) = guarded {
        when (answer) {
            TradeAnswer.Accept -> api.acceptChoreTrade(groupId, tradeId)
            TradeAnswer.Decline -> api.declineChoreTrade(groupId, tradeId)
            TradeAnswer.Withdraw -> api.withdrawChoreTrade(groupId, tradeId)
            TradeAnswer.Approve -> api.approveChoreTrade(groupId, tradeId)
        }
    }
    override suspend fun approveCredit(groupId: String, occurrenceId: String) = guarded { api.approveChoreCredit(groupId, occurrenceId) }
    override suspend fun declineCredit(groupId: String, occurrenceId: String, reason: String) = guarded { api.declineChoreCredit(groupId, occurrenceId, DeclineRequest(reason)) }
    override suspend fun rejectTrade(groupId: String, tradeId: String, reason: String) = guarded { api.rejectChoreTrade(groupId, tradeId, ReasonRequest(reason)) }

    override suspend fun fairness(groupId: String, week: String, measure: String) = guarded {
        api.getChoreFairness(groupId, week, ChoresApi.MeasureGetChoreFairness.entries.firstOrNull { it.value == measure })
    }
    override suspend fun setMeasure(groupId: String, measure: String) {
        guarded {
            api.setChoreFairnessMeasure(groupId, org.famlogic.core.api.models.FairnessMeasure(org.famlogic.core.api.models.FairnessMeasure.Measure.entries.first { it.value == measure }))
        }
    }
    override suspend fun dayKinds(groupId: String) = runCatching { org.famlogic.core.api.apis.DayprofilesApi(baseUrl, client).listDayProfiles(groupId).profiles.map { it.id to it.name } }.getOrDefault(emptyList())
    override suspend fun choreSettings(groupId: String, choreId: String) = guarded { api.getChore(groupId, choreId) }
    override suspend fun saveChoreSettings(groupId: String, choreId: String, settings: org.famlogic.core.api.models.ChoreSettings) { guarded { api.configureChore(groupId, choreId, settings) } }
    override suspend fun canSeeFairness(groupId: String, membershipId: String) = runCatching {
        org.famlogic.core.api.apis.PolicyApi(baseUrl, client).effectivePermissions(groupId, membershipId).propertyEntries.any { it.area == "tasks" && it.action == "assign" && it.allowed }
    }.getOrDefault(false)

    override suspend fun makeChore(groupId: String, spec: NewChoreSpec) {
        guarded {
            val task = org.famlogic.core.api.apis.TasksApi(baseUrl, client).createTask(
                groupId,
                org.famlogic.core.api.models.CreateTaskRequest(
                    title = spec.title, changeId = newChangeId(), repeat = org.famlogic.core.api.models.TaskRepeat(spec.rule),
                    audience = org.famlogic.core.api.models.TaskAudience(org.famlogic.core.api.models.TaskAudience.Kind.everyone),
                ),
            )
            api.configureChore(
                groupId, task.id,
                org.famlogic.core.api.models.ChoreSettings(
                    mode = spec.mode, members = spec.members, zone = spec.zone, start = spec.start, rule = spec.rule,
                    dueAfterMinutes = spec.dueAfterMinutes, stars = spec.stars, requiresApproval = spec.requiresApproval,
                    onlyKinds = spec.onlyKinds.ifEmpty { null }, exceptKinds = spec.exceptKinds.ifEmpty { null }, essential = spec.essential.takeIf { it },
                ),
            )
        }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}
