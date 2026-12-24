package org.famlogic.core.alerts

/** The three notification channels. Urgent safety alerts get the highest importance the system offers. */
enum class AlertChannel(val id: String, val label: String, val about: String, val importance: Int) {
    Urgent("alerts_urgent", "Urgent alerts", "Safety alerts that must reach you. They come through quiet hours and muting.", 4),
    Important("alerts_important", "Important alerts", "Things that need you soon.", 3),
    Normal("alerts_normal", "Other alerts", "Everything else you chose to be alerted about.", 3),
    ;

    companion object {
        fun of(a: Alert) = when (a.priority) {
            "urgent" -> Urgent
            "important" -> Important
            else -> Normal
        }
    }
}

/**
 * What a notification says. It only ever uses what the server sent for the person's preview level, so a hidden
 * alert says nothing about its subject, and a category is only named when the server gave it.
 */
object AlertWords {
    const val TITLE = "FamLogic"
    const val URGENT_TITLE = "Urgent"

    fun title(a: Alert) = if (a.urgent) URGENT_TITLE else TITLE

    fun body(a: Alert): String {
        val c = a.category ?: return "You have a new alert."
        return when (c) {
            "safety" -> "A safety alert needs you."
            "chat" -> "You have a new message."
            "calendar" -> "Something changed on the calendar."
            "tasks" -> "Something changed in your tasks."
            "chores" -> "Something changed in chores."
            "routines" -> "Something changed in routines."
            "meals" -> "Something changed in meals."
            "maintenance" -> "Something is due in maintenance."
            "health" -> "A reminder is waiting for you."
            else -> "You have a new alert."
        }
    }

    /** A stable number for the system notification, so showing the same alert again replaces it. */
    fun notificationId(a: Alert): Int = a.id.hashCode() and 0x7fffffff
}
