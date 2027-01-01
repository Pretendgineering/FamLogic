package io.github.pretendgineering.famlogic

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import io.github.pretendgineering.famlogic.pebble.PebbleBridge

/**
 * Turns alerts from the server into Android notifications.
 *
 * Alerts arrive over the background service's open connection (within seconds),
 * with location uploads, and with map refreshes, so all of those call [handle].
 * The cursor makes sure each alert is shown once.
 */
object Alerts {
    const val CHANNEL_ALERTS = "alerts"
    const val CHANNEL_SOS = "sos"

    /** Intent extra: open the map centered on this member. */
    const val EXTRA_FOCUS_MEMBER = "focus_member"
    const val EXTRA_OPEN_UPKEEP = "open_upkeep"
    /** "pantry" or "fillup": what a shop or fuel-station question opens. */
    const val EXTRA_OPEN_SCREEN = "open_screen"

    /** Bumped whenever alerts arrive, so an open map refreshes straight away. */
    @Volatile
    var lastArrival = 0L

    @Synchronized
    fun handle(context: Context, batch: EventBatch?) {
        if (batch == null) return
        val prefs = Prefs(context)
        val seen = prefs.eventCursor
        if (batch.cursor < batch.sentSince) {
            // The server's data was reset and its alert numbering started over.
            prefs.eventCursor = batch.cursor
            return
        }
        val fresh = if (seen >= 0) batch.events.filter { it.id > seen } else emptyList()
        fresh.forEach {
            show(context, prefs, it)
            // The watch: SOS alarm screen, timeline pins (mutes apply, except to SOS).
            if (it.type != "chat" && it.type != "unlock" && (it.type == "sos" || it.memberId !in prefs.mutedPeople)) PebbleBridge.onAlert(context, it)
        }
        // Only ever move forward: replies from the service and the map can arrive out of order.
        if (batch.cursor > seen) prefs.eventCursor = batch.cursor
        if (fresh.isNotEmpty()) lastArrival = System.currentTimeMillis()
    }

    private fun show(context: Context, prefs: Prefs, e: AppEvent) {
        when (e.type) {
            "unlock" -> {
                // A parent opened settings on this device for a while (from their phone or the console).
                val until = System.currentTimeMillis() + e.duration
                android.os.Handler(android.os.Looper.getMainLooper()).post { Access.unlockedUntil = until }
                notify(context, CHANNEL_ALERTS, eventId(e), "Settings are open", "${e.name} opened settings on this device for ${e.duration / 60_000} minutes.", "")
            }
            "battery_low" -> {
                // The server raises one alert at 15% and one at 10%; show the one this phone asked for.
                if (!prefs.notifyLowBattery || e.level != prefs.lowBatteryThreshold || e.memberId in prefs.mutedPeople) return
                val pct = if (e.battery >= 0) "${e.battery}%" else "low"
                notify(context, CHANNEL_ALERTS, eventId(e), "${e.name}'s battery is at $pct", "Their phone may turn off soon.", e.memberId, callFor = e.memberId)
            }
            "sos" -> {
                if (!prefs.notifySos) return
                val where = if (e.lat != 0.0 || e.lon != 0.0) "Tap to see where they are." else "Their location isn't known yet."
                val from = when (e.kind) {
                    "ring" -> " (from their ring)"
                    "watch" -> " (from their watch)"
                    "fall" -> " (their watch detected a fall)"
                    else -> ""
                }
                val said = if (e.note.isNotEmpty()) " They said: \u201c${e.note}\u201d" else ""
                val hr = if (e.heartRate > 0) " Heart rate ${e.heartRate}." else ""
                notify(
                    context, CHANNEL_SOS, sosId(e.memberId), "SOS from ${e.name}$from",
                    "${e.name} needs help.$said$hr $where", e.memberId, sos = true, seenFor = e.memberId,
                    comingFor = e.memberId, callFor = e.memberId,
                    fullScreen = SosAlertActivity.intent(context, e.memberId, e.name),
                )
            }
            "sos_remote" -> {
                // Our own SOS, raised from the ring: switch this phone to SOS updates.
                if (!prefs.sosActive) {
                    prefs.sosActive = true
                    LocationService.start(context)
                }
                notify(
                    context, CHANNEL_ALERTS, 2_200_000, "SOS sent from your ring",
                    "Your family has been alerted. Open FamLogic and tap I'm OK when you're safe.", "",
                )
            }
            "sos_seen" -> {
                notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} has seen your SOS", "They know you need help.", e.memberId)
            }
            "request" -> {
                if (e.memberId in prefs.mutedPeople) return
                val (title, text) = requestText(e)
                notify(context, CHANNEL_ALERTS, eventId(e), title, text, e.memberId, hereFor = if (e.kind == "where") e.memberId else "",
                    comingFor = if (e.kind == "pickup") e.memberId else "", callFor = if (e.kind == "pickup" || e.kind == "call") e.memberId else "")
            }
            "chat" -> ChatNotify.show(context, e)
            "reminder" -> {
                val at = if (e.kind == "leave") "Leaving ${e.place}" else "At ${e.place}"
                notify(context, CHANNEL_ALERTS, eventId(e), e.note, "Reminder · $at", "", snooze = e)
            }
            // Just left a shop or a fuel station (only to the one who left).
            "place_prompt" -> if (e.kind == "fuel")
                notify(context, CHANNEL_ALERTS, eventId(e), "Did you just fill up?", "Tap to log it for ${e.place.ifEmpty { "the car" }}.", "", open = "fillup", snooze = e)
            else
                notify(context, CHANNEL_ALERTS, eventId(e), "Just been shopping?", "Tap to tick off what you got and add it to the pantry.", "", open = "pantry", snooze = e)
            // Your own day, at the time you chose.
            "morning" -> notify(context, CHANNEL_ALERTS, eventId(e), e.title.ifEmpty { "Your day" }, e.note, "")
            // The end-of-day note for grown-ups.
            "wrap_up" -> notify(context, CHANNEL_ALERTS, eventId(e), e.title.ifEmpty { "How today went" }, e.note, "")
            "notice" -> notify(context, CHANNEL_ALERTS, eventId(e), e.name, e.note, "")
            // A Bulletin Board post for you (never your own).
            "board" -> notify(context, CHANNEL_ALERTS, eventId(e), "📌 ${e.name} posted on the Bulletin Board", e.note, "", open = "board", snooze = e)
            "sos_end" -> {
                // Replaces (and silences) that person's SOS notification.
                if (!prefs.notifySos) return
                notify(context, CHANNEL_ALERTS, sosId(e.memberId), "${e.name} is OK", "They ended their SOS.", e.memberId)
            }
            // Chores: a chore for you, or (for parents) one someone did.
            // A child asked for something through Assistant (to parents).
            "ask_parent" -> notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} asks", e.title, e.memberId, snooze = e)
            "chore" -> {
                if (e.kind == "done") {
                    if (e.memberId in prefs.mutedPeople) return
                    val stars = if (e.level > 0) "  ★ ${e.level}" else ""
                    notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} did a chore", e.title + stars, e.memberId, choreBoard = true)
                } else if (e.kind == "barter") {
                    notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} wants to trade", "“${e.title}” for ★ ${e.level}. Yes or no?", e.memberId, choreBoard = true, snooze = e)
                } else if (e.kind == "due") {
                    val stars = if (e.level > 0) "  ★ ${e.level}" else ""
                    notify(context, CHANNEL_ALERTS, eventId(e), "Time for a job", e.title + stars, "", choreBoard = true, snooze = e)
                } else {
                    notify(context, CHANNEL_ALERTS, eventId(e), "A job for you", e.title + " (from ${e.name})", e.memberId, choreBoard = true, snooze = e)
                }
            }
            // Rewards: a child asked (to parents), or a parent answered (to the child).
            "reward" -> when (e.kind) {
                "asked" -> notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} asked for a reward", "${e.title} (★ ${e.level})", e.memberId, choreBoard = true, snooze = e)
                "approved" -> notify(context, CHANNEL_ALERTS, eventId(e), "Yes: ${e.title}", "${e.name} said yes. ★ ${e.level} spent.", "", choreBoard = true)
                else -> notify(context, CHANNEL_ALERTS, eventId(e), "Not this time", "${e.name} said no to ${e.title}.", "", choreBoard = true)
            }
            // A parent took points off for a habit to work on.
            "points_taken" -> notify(context, CHANNEL_ALERTS, eventId(e), "★ ${e.level} taken away", "${e.title} (from ${e.name})", "", choreBoard = true)
            // Safety: check-in windows and rides.
            "checkin_remind" -> notify(context, CHANNEL_ALERTS, eventId(e), "Check in when you get to ${e.place}", "Tap Check in on FamLogic when you're there.", "")
            "checkin_missed" -> notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} hasn't got to ${e.place} yet", "Their check-in time has passed. Tap to see where they are.", e.memberId, callFor = e.memberId)
            "ride_here" -> notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} is here", "Your ride has arrived.", e.memberId)
            "checkin" -> {
                if (!prefs.notifyCheckIn || e.memberId in prefs.mutedPeople) return
                val text = e.note.ifBlank { "Tap to see where." }
                // 👍 and ❤️ buttons reply to the check-in with a nudge.
                notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} checked in", text, e.memberId, nudgeFor = if (e.memberId != prefs.memberId) e.memberId else "")
            }
            "arrived", "left" -> {
                val arriving = e.type == "arrived"
                if (arriving && !prefs.notifyArrivals || !arriving && !prefs.notifyDepartures) return
                if (e.placeId in prefs.mutedPlaces || e.memberId in prefs.mutedPeople || e.circleId in prefs.mutedGroups) return
                val title = if (arriving) "${e.name} arrived at ${e.place}" else "${e.name} left ${e.place}"
                notify(context, CHANNEL_ALERTS, eventId(e), title, "Tap to see the map.", e.memberId)
            }
            "trip" -> {
                if (!prefs.notifyTrips || e.memberId in prefs.mutedPeople) return
                val names = prefs.fenceNames
                val from = names[e.fromPlaceId]
                val to = names[e.placeId]
                val route = when {
                    from != null && to != null -> "$from → $to"
                    to != null -> "to $to"
                    from != null -> "from $from"
                    else -> "a trip"
                }
                notify(
                    context, CHANNEL_ALERTS, eventId(e), "${e.name} finished $route",
                    "${Units.duration(e.duration)} · ${Units.distance(e.distance)}. Tap to see where.", e.memberId,
                )
            }
            "drive_start" -> {
                if (!prefs.notifyDriving || e.memberId in prefs.mutedPeople) return
                notify(context, CHANNEL_ALERTS, eventId(e), "${e.name} started driving", "Tap to see where.", e.memberId)
            }
            "silent" -> {
                if (!prefs.notifySilent || e.memberId in prefs.mutedPeople) return
                val battery = if (e.battery >= 0) " Their battery was at ${e.battery}%." else ""
                notify(
                    context, CHANNEL_ALERTS, eventId(e), "${e.name}'s phone hasn't been in touch for a while",
                    "It may be off, out of battery or offline, or FamLogic was stopped.$battery Tap to see where it was last.", e.memberId,
                    callFor = e.memberId,
                )
            }
            // Unknown types come from a newer server: ignore them.
        }
    }

    /** Your own SOS couldn't be sent: say so loudly, so you try another way. */
    fun notifySosFailed(context: Context) {
        notify(
            context, CHANNEL_SOS, 2_100_000, "SOS was NOT sent",
            "Your family's FamLogic server is too old for SOS. Call or message someone directly.", "", sos = true,
        )
    }

    /** Requests ("pick me up", "call me") and nudges (where are you, heart, thumbs up, here I am). */
    /** A sample alert, so people can check alerts reach them. */
    fun test(context: Context, title: String, text: String) = notify(context, CHANNEL_ALERTS, 999_999, title, text, "")

    fun requestText(e: AppEvent): Pair<String, String> = when (e.kind) {
        "call" -> "${e.name} asks you to call them" to "Tap to see where they are."
        "where" -> "${e.name} asks where you are" to "Tap \"Send where I am\" to tell just them."
        "comehome" -> "${e.name}: come home" to "Tap to see where they are."
        "coming" -> "${e.name} is on the way" to "Tap to see how far away they are."
        in Nudges.all.map { it.kind } -> "${e.name} sent you ${Nudges.byKind(e.kind)!!.emoji}" to "Just a nudge."
        "here" -> "${e.name}: here I am" to (if (e.place.isNotEmpty()) "At ${e.place}. " else "") + "Tap to see them on the map."
        else -> "${e.name} asks you to pick them up" to "Tap to see where they are."
    }

    private fun eventId(e: AppEvent) = (e.id % 1_000_000).toInt() + 1000

    /** One notification slot per person for SOS, so "is OK" replaces their SOS. */
    fun sosId(memberId: String) = 2_000_000 + (memberId.hashCode() and 0xffff)

    fun ensureChannels(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_ALERTS, "Family alerts", NotificationManager.IMPORTANCE_DEFAULT).apply {
                description = "Check-ins, low battery and other alerts about your family"
            },
        )
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_SOS, "SOS", NotificationManager.IMPORTANCE_HIGH).apply {
                description = "When someone in your family presses SOS. Rings like an alarm until you look."
                val alarm = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM)
                    ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
                setSound(
                    alarm,
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_ALARM)
                        .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                        .build(),
                )
                enableVibration(true)
                vibrationPattern = longArrayOf(0, 800, 400, 800, 400, 800)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            },
        )
    }

    /** Opens the map centered on [memberId]. */
    fun clearChat(context: Context, conv: String) = ChatNotify.clear(context, conv)

    fun openMapIntent(context: Context, memberId: String?, requestCode: Int, choreBoard: Boolean = false, open: String = ""): PendingIntent =
        PendingIntent.getActivity(
            context, requestCode,
            Intent(context, MainActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
                .apply { if (open.isNotEmpty()) putExtra(EXTRA_OPEN_SCREEN, open) else if (choreBoard) putExtra(EXTRA_OPEN_UPKEEP, true) else putExtra(EXTRA_FOCUS_MEMBER, memberId) },
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )

    private fun notify(
        context: Context,
        channel: String,
        id: Int,
        title: String,
        text: String,
        memberId: String,
        sos: Boolean = false,
        /** Adds an "I've seen it" button that tells this person (their SOS). */
        seenFor: String = "",
        /** Adds a "Send where I am" button that answers this person's "where are you?". */
        hereFor: String = "",
        /** Adds 👍 and ❤️ buttons that send this person a nudge. */
        nudgeFor: String = "",
        /** Tapping opens Chores instead of the map. */
        choreBoard: Boolean = false,
        /** Adds an "On my way" button (to their SOS or pick-up request). */
        comingFor: String = "",
        /** Adds a "Call" button, if they've given their number. */
        callFor: String = "",
        /** Opens full screen, even over the lock screen (an SOS). */
        fullScreen: Intent? = null,
        /** Opens a screen: "pantry" or "fillup". */
        open: String = "",
        /** Adds the snooze buttons, for an alert that can wait. */
        snooze: AppEvent? = null,
    ) {
        if (Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) return
        ensureChannels(context)
        val b = NotificationCompat.Builder(context, channel)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(text))
            .setContentIntent(openMapIntent(context, memberId, id, choreBoard, open))
            .setAutoCancel(true)
            .setWhen(System.currentTimeMillis())
        if (sos) {
            b.setPriority(NotificationCompat.PRIORITY_MAX)
                .setCategory(NotificationCompat.CATEGORY_ALARM)
                .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
                .setColor(0xFFC7354B.toInt())
        } else {
            b.setCategory(NotificationCompat.CATEGORY_STATUS)
        }
        if (seenFor.isNotEmpty()) {
            val seen = PendingIntent.getBroadcast(
                context, id, Intent(context, SeenReceiver::class.java).putExtra(SeenReceiver.EXTRA_MEMBER, seenFor),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            b.addAction(0, "I've seen it", seen)
        }
        if (nudgeFor.isNotEmpty() && Access.can("nudges")) {
            listOf("thumbs", "heart").forEachIndexed { i, kind ->
                val reply = PendingIntent.getBroadcast(
                    context, id * 4 + i + 1,
                    Intent(context, SeenReceiver::class.java).setAction(SeenReceiver.ACTION_NUDGE)
                        .putExtra(SeenReceiver.EXTRA_MEMBER, nudgeFor).putExtra(SeenReceiver.EXTRA_ID, id).putExtra(SeenReceiver.EXTRA_KIND, kind),
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                )
                b.addAction(0, Nudges.byKind(kind)!!.emoji, reply)
            }
        }
        if (comingFor.isNotEmpty()) {
            val coming = PendingIntent.getBroadcast(
                context, id * 4 + 3, Intent(context, SeenReceiver::class.java)
                    .setAction(SeenReceiver.ACTION_COMING).putExtra(SeenReceiver.EXTRA_MEMBER, comingFor).putExtra(SeenReceiver.EXTRA_ID, id).putExtra(SeenReceiver.EXTRA_SOS, sos),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            b.addAction(0, "On my way", coming)
        }
        Directory.phones[callFor]?.let { phone ->
            val call = PendingIntent.getActivity(
                context, id * 4 + 2, Intent(Intent.ACTION_DIAL, android.net.Uri.parse("tel:$phone")),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            b.addAction(0, "Call", call)
        }
        fullScreen?.let {
            b.setFullScreenIntent(PendingIntent.getActivity(context, id, it, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE), true)
        }
        if (hereFor.isNotEmpty()) {
            val here = PendingIntent.getBroadcast(
                context, id, Intent(context, SeenReceiver::class.java)
                    .setAction(SeenReceiver.ACTION_HERE).putExtra(SeenReceiver.EXTRA_MEMBER, hereFor).putExtra(SeenReceiver.EXTRA_ID, id),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            b.addAction(0, "Send where I am", here)
        }
        snooze?.let { Snooze.addButtons(context, b, it, id) }
        val n = b.build()
        // SOS keeps ringing until the notification is opened or swiped away.
        if (sos) n.flags = n.flags or Notification.FLAG_INSISTENT
        NotificationManagerCompat.from(context).notify(id, n)
    }
}
