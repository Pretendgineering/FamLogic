package org.famlogic.core.chores

import org.famlogic.core.api.models.ChoreCompletion
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.ChoreTrade

/** Plain words for chores: who it is for, what is waiting, what a trade needs. The same as the web (web/src/chores/labels.ts). */
object ChoreLabels {
    const val ESSENTIAL = "Essential: no kind of day stops it (animal care, medication)"
    const val DAYS_HINT = "It is judged by the day of the person it falls to. When nobody's day fits, that day is skipped and noted, not marked missed."

    fun whoFor(o: ChoreOccurrence, me: String, names: Map<String, String>): String {
        val a = o.assignee
        if (a != null) {
            val n = if (a == me) "You" else names[a] ?: "Someone"
            val sub = o.substituteFor
            return if (sub != null) "$n (for ${names[sub] ?: "someone"})" else n
        }
        return if (o.mode == ChoreOccurrence.Mode.`open`) "Nobody yet. Claim it" else "Anyone"
    }

    fun canClaim(o: ChoreOccurrence) = o.status == ChoreOccurrence.Status.`open` && o.mode == ChoreOccurrence.Mode.`open` && o.assignee == null
    fun canRelease(o: ChoreOccurrence, me: String) = o.status == ChoreOccurrence.Status.`open` && o.mode == ChoreOccurrence.Mode.`open` && o.assignee == me

    /** Only a chore with one named person can be offered, and only by the person holding it. */
    fun canOffer(o: ChoreOccurrence, me: String): Boolean = o.status == ChoreOccurrence.Status.`open` && o.assignee == me &&
        o.mode in listOf(ChoreOccurrence.Mode.fixed, ChoreOccurrence.Mode.rotating, ChoreOccurrence.Mode.random, ChoreOccurrence.Mode.`open`)

    /** What is waiting on a grown-up for a finished chore, if anything. */
    fun waitingNote(o: ChoreOccurrence): String {
        val c = o.completion ?: return ""
        return buildList {
            if (c.starsState == ChoreCompletion.StarsState.pending) add("${c.stars ?: 0} stars wait for a grown-up to check it")
            if (c.bonusState == ChoreCompletion.BonusState.pending) add("a bonus of ${c.bonusStars ?: 0} waits for a grown-up")
            if (c.starsState == ChoreCompletion.StarsState.declined || c.bonusState == ChoreCompletion.BonusState.declined) add("a grown-up did not credit the stars")
        }.joinToString("; ")
    }

    fun earned(o: ChoreOccurrence): String {
        val c = o.completion ?: return ""
        val n = (if (c.starsState == ChoreCompletion.StarsState.paid) c.stars ?: 0 else 0) +
            (if (c.bonusState == ChoreCompletion.BonusState.paid) c.bonusStars ?: 0 else 0)
        return if (n > 0) "$n ${if (n == 1) "star" else "stars"} earned" else ""
    }

    fun tradeLine(t: ChoreTrade, me: String, names: Map<String, String>): String {
        fun n(id: String) = if (id == me) "You" else names[id] ?: "Someone"
        val amount = t.amount ?: 0
        val stars = if (amount > 0) " for $amount ${if (amount == 1) "star" else "stars"}" else ""
        val verb = if (t.offerer == me) "offer" else "offers"
        return "${n(t.offerer)} $verb ${t.title}$stars to ${if (t.recipient == me) "you" else n(t.recipient)}"
    }

    fun tradeStatus(t: ChoreTrade): String = when (t.status) {
        ChoreTrade.Status.offered -> "Waiting for an answer"
        ChoreTrade.Status.accepted -> "Agreed, waiting for a grown-up. It stays with the first person until then"
        ChoreTrade.Status.effective -> "Done"
        ChoreTrade.Status.declined -> "Turned down"
        ChoreTrade.Status.withdrawn -> "Taken back"
        ChoreTrade.Status.expired -> "Ran out of time"
        ChoreTrade.Status.rejected -> "A grown-up said no. It stays as it was"
        ChoreTrade.Status.void -> "The chore changed first, so nothing moved"
        else -> "Given back by a grown-up"
    }
}
