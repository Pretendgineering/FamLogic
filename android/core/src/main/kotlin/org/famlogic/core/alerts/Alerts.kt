package org.famlogic.core.alerts

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.DeliveryApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.NotificationConfirm
import org.famlogic.core.session.ShellProblem

/**
 * One alert the server has decided this device should show. What it carries follows the person's preview level
 * for the group: hidden gives the group only, sender adds the category, full adds the record too.
 */
data class Alert(
    val id: String,
    val groupId: String,
    val priority: String,
    val createdAt: String,
    val category: String? = null,
    val recordRef: String? = null,
    /** For a chat alert: how many messages in the conversation are unread. Null when the server did not say. */
    val count: Int? = null,
) {
    val urgent: Boolean get() = priority == "urgent"

    /** An SOS is only known as one when the preview level gave the category; at hidden it shows as an ordinary urgent alert. */
    val isSos: Boolean get() = urgent && category == "sos"
}

/** The device's own notification outbox on the family's server. Nothing here talks to any other service. */
interface AlertsBackend {
    /** The alerts waiting for this device, oldest first. Reading settles nothing. */
    suspend fun waiting(limit: Int = PAGE): List<Alert>

    /** Says these alerts reached this device. Returns how many were newly settled. */
    suspend fun confirm(ids: List<String>): Int

    companion object {
        const val PAGE = 50
    }
}

object NoAlertsBackend : AlertsBackend {
    override suspend fun waiting(limit: Int) = emptyList<Alert>()
    override suspend fun confirm(ids: List<String>) = 0
}

class ApiAlertsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : AlertsBackend {
    private val api = DeliveryApi(baseUrl, client)

    override suspend fun waiting(limit: Int): List<Alert> = try {
        api.listNotifications(limit).items.map {
            Alert(it.id, it.groupId, it.priority.value, it.createdAt.toString(), it.category, it.recordRef, it.count)
        }
    } catch (e: ClientException) {
        throw problem(e)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    override suspend fun confirm(ids: List<String>): Int = try {
        api.confirmNotifications(NotificationConfirm(ids)).confirmed
    } catch (e: ClientException) {
        throw problem(e)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    private fun problem(e: ClientException) =
        if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem("Could not read the alerts.")
}

/**
 * Takes what is waiting and shows each alert, then tells the server they arrived. An alert is shown before it is
 * confirmed, so a lost connection can show one twice but never lose one; the system notification for an alert
 * has a stable number, so showing it again replaces the first.
 */
class AlertPump(private val backend: () -> AlertsBackend?, private val show: (Alert) -> Unit) {
    /** Shows everything waiting and returns how many alerts were shown. Throws what the backend throws. */
    suspend fun drain(): Int {
        val b = backend() ?: return 0
        var shown = 0
        while (true) {
            val page = b.waiting(AlertsBackend.PAGE)
            if (page.isEmpty()) break
            page.forEach(show)
            shown += page.size
            // A page the server will not settle would come back for ever; stop and try again at the next prompt.
            if (b.confirm(page.map { it.id }) == 0 || page.size < AlertsBackend.PAGE) break
        }
        return shown
    }
}
