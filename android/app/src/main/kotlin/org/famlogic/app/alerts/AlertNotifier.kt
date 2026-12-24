package org.famlogic.app.alerts

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import org.famlogic.app.MainActivity
import org.famlogic.app.R
import org.famlogic.core.alerts.Alert
import org.famlogic.core.alerts.AlertChannel
import org.famlogic.core.alerts.AlertWords

/** Turns an alert into a system notification on the channel its priority uses. Says only what [AlertWords] allows. */
class AlertNotifier(private val context: Context) {
    private val manager get() = context.getSystemService(NotificationManager::class.java)

    fun createChannels() {
        for (c in AlertChannel.entries) {
            manager.createNotificationChannel(NotificationChannel(c.id, c.label, c.importance).apply {
                description = c.about
                if (c == AlertChannel.Sos) {
                    // Rings as an alarm and shows on the lock screen; the person can still let it through Do Not Disturb.
                    setSound(android.provider.Settings.System.DEFAULT_ALARM_ALERT_URI, android.media.AudioAttributes.Builder()
                        .setUsage(android.media.AudioAttributes.USAGE_ALARM).setContentType(android.media.AudioAttributes.CONTENT_TYPE_SONIFICATION).build())
                    enableVibration(true)
                    vibrationPattern = longArrayOf(0, 600, 300, 600, 300, 600)
                    lockscreenVisibility = Notification.VISIBILITY_PUBLIC
                    setBypassDnd(true)
                }
            })
        }
        manager.createNotificationChannel(NotificationChannel(LISTENING_CHANNEL, "Listening for alerts", NotificationManager.IMPORTANCE_MIN).apply {
            description = "The quiet notice that this device is listening to your family's server."
        })
    }

    fun show(alert: Alert) {
        if (alert.isSos) return showSos(alert)
        // Without the permission (Android 13 and later) the system drops the notification; nothing else breaks.
        val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = Notification.Builder(context, AlertChannel.of(alert).id)
            .setSmallIcon(R.drawable.ic_stat_alert)
            .setContentTitle(AlertWords.title(alert))
            .setContentText(AlertWords.body(alert))
            .setContentIntent(open)
            .setAutoCancel(true)
            .setCategory(if (alert.urgent) Notification.CATEGORY_ALARM else Notification.CATEGORY_MESSAGE)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .build()
        manager.notify(AlertWords.notificationId(alert), n)
    }

    /**
     * An SOS rings until answered: its notification repeats the alarm sound, cannot be swiped away, and opens the SOS page
     * over the lock screen. The text says nothing about who or where. It leaves by itself after a quarter of an hour at most.
     */
    private fun showSos(alert: Alert) {
        val id = AlertWords.notificationId(alert)
        val page = PendingIntent.getActivity(context, id, SosAlertActivity.intent(context, alert.groupId, alert.recordRef, id), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = Notification.Builder(context, AlertChannel.Sos.id)
            .setSmallIcon(R.drawable.ic_stat_alert)
            .setContentTitle(AlertWords.title(alert))
            .setContentText(AlertWords.body(alert))
            .setContentIntent(page)
            .setFullScreenIntent(page, true)
            .setOngoing(true)
            .setTimeoutAfter(SOS_TIMEOUT_MS)
            .setCategory(Notification.CATEGORY_ALARM)
            .setVisibility(Notification.VISIBILITY_PUBLIC)
            .build()
        n.flags = n.flags or Notification.FLAG_INSISTENT
        manager.notify(id, n)
    }

    /** Takes an SOS notification away, which stops the repeating sound. */
    fun clear(alert: Alert) = manager.cancel(AlertWords.notificationId(alert))

    /** The notice a foreground service must show. It is as quiet as the system allows. */
    fun listening(): Notification {
        val open = PendingIntent.getActivity(context, 1, Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        return Notification.Builder(context, LISTENING_CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_alert)
            .setContentTitle("FamLogic is listening for alerts")
            .setContentText("Only your own server is contacted.")
            .setContentIntent(open)
            .setOngoing(true)
            .build()
    }

    companion object {
        const val LISTENING_CHANNEL = "alerts_listening"
        const val LISTENING_ID = 4101
        const val SOS_TIMEOUT_MS = 15 * 60 * 1000L
    }
}
