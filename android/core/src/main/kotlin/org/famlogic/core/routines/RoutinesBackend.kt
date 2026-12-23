package org.famlogic.core.routines

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.PolicyApi
import org.famlogic.core.api.apis.RoutinesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AnswerRoutineHelpRequest
import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineHelp
import org.famlogic.core.api.models.RoutineHelpRequest
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.api.models.StartRoutineRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

data class RoutineBook(val runs: List<RoutineRun>, val bank: List<Routine>, val help: List<RoutineHelp>, val canManage: Boolean)

interface RoutinesBackend {
    suspend fun book(groupId: String, membershipId: String): RoutineBook
    suspend fun members(groupId: String): Map<String, String>
    suspend fun start(groupId: String, routineId: String, once: Boolean): RoutineRun
    suspend fun step(groupId: String, runId: String, position: Int, done: Boolean): RoutineRun
    suspend fun ask(groupId: String, runId: String, position: Int, kind: RoutineHelpRequest.Kind): RoutineHelp
    suspend fun end(groupId: String, runId: String): RoutineRun
    suspend fun answer(groupId: String, helpId: String, extraSecs: Int): RoutineHelp
    suspend fun bank(groupId: String, routineId: String)
    /** Makes a routine, or changes the one named by [RoutineInput.id]. */
    suspend fun save(groupId: String, input: org.famlogic.core.api.models.RoutineInput): Routine
    /** The kinds of day a routine can be limited to, as (id, name). */
    suspend fun dayKinds(groupId: String): List<Pair<String, String>> = emptyList()
}

object NoRoutinesBackend : RoutinesBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun book(groupId: String, membershipId: String) = RoutineBook(emptyList(), emptyList(), emptyList(), false)
    override suspend fun members(groupId: String): Map<String, String> = emptyMap()
    override suspend fun start(groupId: String, routineId: String, once: Boolean) = none()
    override suspend fun step(groupId: String, runId: String, position: Int, done: Boolean) = none()
    override suspend fun ask(groupId: String, runId: String, position: Int, kind: RoutineHelpRequest.Kind) = none()
    override suspend fun end(groupId: String, runId: String) = none()
    override suspend fun answer(groupId: String, helpId: String, extraSecs: Int) = none()
    override suspend fun bank(groupId: String, routineId: String) = none()
    override suspend fun save(groupId: String, input: org.famlogic.core.api.models.RoutineInput) = none()
}

class ApiRoutinesBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : RoutinesBackend {
    private val api = RoutinesApi(baseUrl, client)
    private val policy = PolicyApi(baseUrl, client)
    private val groups = org.famlogic.core.api.apis.GroupsApi(baseUrl, client)

    override suspend fun book(groupId: String, membershipId: String) = guarded {
        val manage = runCatching { policy.effectivePermissions(groupId, membershipId).propertyEntries }.getOrDefault(emptyList())
            .any { it.area == "tasks" && it.action == "assign" && it.allowed }
        val runs = api.listRoutineRuns(groupId, all = manage).runs
        val bank = api.listRoutines(groupId).routines
        val help = if (manage) runCatching { api.listRoutineHelp(groupId).help }.getOrDefault(emptyList()) else emptyList()
        RoutineBook(runs, bank, help, manage)
    }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun start(groupId: String, routineId: String, once: Boolean) = guarded { api.startRoutine(groupId, routineId, StartRoutineRequest(once = once)) }
    override suspend fun step(groupId: String, runId: String, position: Int, done: Boolean) =
        guarded { if (done) api.completeRoutineStep(groupId, runId, position) else api.undoRoutineStep(groupId, runId, position) }
    override suspend fun ask(groupId: String, runId: String, position: Int, kind: RoutineHelpRequest.Kind) = guarded { api.requestRoutineHelp(groupId, runId, position, RoutineHelpRequest(kind)) }
    override suspend fun end(groupId: String, runId: String) = guarded { api.endRoutineRun(groupId, runId) }
    override suspend fun answer(groupId: String, helpId: String, extraSecs: Int) = guarded { api.answerRoutineHelp(groupId, helpId, AnswerRoutineHelpRequest(extraSecs)) }
    override suspend fun bank(groupId: String, routineId: String) = guarded { api.retireRoutine(groupId, routineId) }
    override suspend fun save(groupId: String, input: org.famlogic.core.api.models.RoutineInput) = guarded {
        if (input.id == null) api.createRoutine(groupId, input) else api.updateRoutine(groupId, input.id, input)
    }

    override suspend fun dayKinds(groupId: String) = guarded { org.famlogic.core.api.apis.DayprofilesApi(baseUrl, client).listDayProfiles(groupId).profiles.map { it.id to it.name } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}
