package org.famlogic.core.chores

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.PolicyApi
import org.famlogic.core.api.apis.RewardsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AddRewardRequest
import org.famlogic.core.api.models.AdjustStarsRequest
import org.famlogic.core.api.models.AddHabitRequest
import org.famlogic.core.api.models.DeclineRequest
import org.famlogic.core.api.models.Habit
import org.famlogic.core.api.models.HabitSettings
import org.famlogic.core.api.models.RecordHabitRequest
import org.famlogic.core.api.models.RequestRewardRequest
import org.famlogic.core.api.models.RewardEntry
import org.famlogic.core.api.models.RewardItem
import org.famlogic.core.api.models.RewardRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What a person may do with stars, as the server says: approve requests, manage the catalog, adjust balances. */
data class RewardPowers(val approve: Boolean = false, val manage: Boolean = false, val adjust: Boolean = false)

data class StarBook(val balance: Int, val entries: List<RewardEntry>, val items: List<RewardItem>, val requests: List<RewardRequest>, val powers: RewardPowers,
    val habitSettings: HabitSettings = HabitSettings(false, false), val habits: List<Habit> = emptyList())

interface RewardsBackend {
    suspend fun book(groupId: String, membershipId: String): StarBook
    suspend fun ask(groupId: String, itemId: String): RewardRequest
    suspend fun approve(groupId: String, requestId: String): RewardRequest
    suspend fun decline(groupId: String, requestId: String, reason: String): RewardRequest
    suspend fun cancel(groupId: String, requestId: String): RewardRequest
    suspend fun add(groupId: String, title: String, cost: Int, needsApproval: Boolean): RewardItem
    suspend fun remove(groupId: String, itemId: String)
    suspend fun adjust(groupId: String, member: String, amount: Int, reason: String): RewardEntry
    suspend fun setHabits(groupId: String, settings: HabitSettings)
    suspend fun addHabit(groupId: String, title: String, deduct: Boolean, points: Int)
    suspend fun recordHabit(groupId: String, habitId: String, member: String, reason: String): RewardEntry
    suspend fun retireHabit(groupId: String, habitId: String)
}

object NoRewardsBackend : RewardsBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun book(groupId: String, membershipId: String) = StarBook(0, emptyList(), emptyList(), emptyList(), RewardPowers())
    override suspend fun ask(groupId: String, itemId: String) = none()
    override suspend fun approve(groupId: String, requestId: String) = none()
    override suspend fun decline(groupId: String, requestId: String, reason: String) = none()
    override suspend fun cancel(groupId: String, requestId: String) = none()
    override suspend fun add(groupId: String, title: String, cost: Int, needsApproval: Boolean) = none()
    override suspend fun remove(groupId: String, itemId: String) = none()
    override suspend fun adjust(groupId: String, member: String, amount: Int, reason: String) = none()
    override suspend fun setHabits(groupId: String, settings: HabitSettings) = none()
    override suspend fun addHabit(groupId: String, title: String, deduct: Boolean, points: Int) = none()
    override suspend fun recordHabit(groupId: String, habitId: String, member: String, reason: String) = none()
    override suspend fun retireHabit(groupId: String, habitId: String) = none()
}

class ApiRewardsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : RewardsBackend {
    private val api = RewardsApi(baseUrl, client)
    private val policy = PolicyApi(baseUrl, client)

    override suspend fun book(groupId: String, membershipId: String) = guarded {
        val ledger = api.getStarLedger(groupId)
        val items = api.listRewardCatalog(groupId).items
        val requests = api.listRewardRequests(groupId).requests
        val perms = policy.effectivePermissions(groupId, membershipId).propertyEntries
        fun can(action: String) = perms.any { it.area == "rewards" && it.action == action && it.allowed }
        val settings = runCatching { api.getHabitSettings(groupId) }.getOrDefault(HabitSettings(false, false))
        val habits = if (settings.enabled) runCatching { api.listHabits(groupId).habits.filter { !it.retired } }.getOrDefault(emptyList()) else emptyList()
        StarBook(ledger.balance, ledger.propertyEntries, items, requests, RewardPowers(can("approve"), can("manage_catalog"), can("adjust")), settings, habits)
    }
    override suspend fun ask(groupId: String, itemId: String) = guarded { api.requestReward(groupId, RequestRewardRequest(itemId, newChangeId())) }
    override suspend fun approve(groupId: String, requestId: String) = guarded { api.approveRewardRequest(groupId, requestId) }
    override suspend fun decline(groupId: String, requestId: String, reason: String) = guarded { api.declineRewardRequest(groupId, requestId, DeclineRequest(reason)) }
    override suspend fun cancel(groupId: String, requestId: String) = guarded { api.cancelRewardRequest(groupId, requestId) }
    override suspend fun add(groupId: String, title: String, cost: Int, needsApproval: Boolean) = guarded {
        api.addReward(groupId, AddRewardRequest(title, cost, if (needsApproval) AddRewardRequest.Approval.required else AddRewardRequest.Approval.none))
    }
    override suspend fun remove(groupId: String, itemId: String) = guarded { api.retireReward(groupId, itemId) }
    override suspend fun adjust(groupId: String, member: String, amount: Int, reason: String) = guarded { api.adjustStars(groupId, AdjustStarsRequest(member, amount, reason, newChangeId())) }

    override suspend fun setHabits(groupId: String, settings: HabitSettings) {
        guarded { api.setHabitSettings(groupId, settings) }
    }
    override suspend fun addHabit(groupId: String, title: String, deduct: Boolean, points: Int) {
        guarded { api.addHabit(groupId, AddHabitRequest(title, if (deduct) AddHabitRequest.Kind.deduct else AddHabitRequest.Kind.build, points)) }
    }
    override suspend fun recordHabit(groupId: String, habitId: String, member: String, reason: String) = guarded {
        api.recordHabit(groupId, habitId, RecordHabitRequest(member, newChangeId(), reason.ifEmpty { null }))
    }
    override suspend fun retireHabit(groupId: String, habitId: String) = guarded { api.retireHabit(groupId, habitId) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}
