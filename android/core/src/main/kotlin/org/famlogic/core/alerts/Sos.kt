package org.famlogic.core.alerts

import kotlinx.coroutines.CancellationException
import org.famlogic.core.api.models.Contact
import org.famlogic.core.api.models.SafetyPosition
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.api.models.SafetySosRespondRequest
import org.famlogic.core.profiles.ContactsBackend
import org.famlogic.core.safety.SafetyBackend
import org.famlogic.core.safety.SafetyWords
import org.famlogic.core.session.ShellProblem

/** The words on the incoming SOS page. Never a place: a position is only used to open directions after the phone is unlocked. */
object SosWords {
    const val UNKNOWN_HEADLINE = "Someone needs help."
    const val SEEN = "I've seen it"
    const val ON_MY_WAY = "On my way"
    const val DIRECTIONS = "Directions"
    fun call(name: String) = "Call $name"
    const val ENDED = "This SOS has ended."
    const val PRACTICE = "Practice. Nobody needs help."
    const val NOT_FOUND = "This SOS is not available any more."
    const val EMERGENCY = "If someone is in danger, call emergency services yourself. FamLogic does not contact them."
    const val LOCK_SCREEN_TITLE = "SOS"
    const val LOCK_SCREEN_BODY = "Someone you watch over needs help."

    /** How many minutes the On my way buttons offer. The server accepts 1 to 120. */
    val etaChoices = listOf(5, 10, 20, 30)

    fun headline(name: String?) = if (name.isNullOrBlank()) UNKNOWN_HEADLINE else "$name needs help."
}

/** What the incoming SOS page shows right now. */
data class SosView(
    val loaded: Boolean = false,
    val headline: String = SosWords.UNKNOWN_HEADLINE,
    val note: String = "",
    val practice: Boolean = false,
    /** True while it should ring: active and not yet answered by me. */
    val ringing: Boolean = false,
    val ended: Boolean = false,
    val missing: Boolean = false,
    /** My own answer in the same words the Safety screen uses; empty before I answer. */
    val answer: String = "",
    val position: SafetyPosition? = null,
    val message: String = "",
    /** The last look or answer did not reach the server. Nothing about the SOS is known to have changed. */
    val failed: Boolean = false,
    /** A phone number on a contact card linked to the person, one this reader may already see. Empty when there is none. */
    val callNumber: String = "",
    val callName: String = "",
) {
    val canCall: Boolean get() = callNumber.isNotEmpty() && !ended && !practice
    val canDirections: Boolean get() = position != null && !ended && !practice
}

/**
 * Loads one SOS sent to me and answers it. A contact only ever sees their own row, so the answer line is mine.
 * Opening the page is not answering: it only stops the ringing when I choose I've seen it or On my way.
 */
class SosPage(
    private val backend: () -> SafetyBackend?,
    private val groupId: String,
    private val sosId: String,
    private val contacts: () -> ContactsBackend? = { null },
) {
    var view = SosView(); private set
    private var number: Pair<String, String>? = null
    private var triedNumber = false

    /** The first phone number on a contact card linked to this member that the reader can already see. */
    private suspend fun findNumber(subjectId: String) {
        if (triedNumber) return
        val c = contacts() ?: return
        triedNumber = true
        number = try {
            callFor(c.list(groupId), subjectId)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            triedNumber = false
            null
        }
    }

    suspend fun load(): SosView {
        val b = backend() ?: return fail("Not signed in.")
        return try {
            val x = b.sos(groupId).firstOrNull { it.id == sosId }
            if (x != null) findNumber(x.subjectId)
            view = if (x == null) SosView(loaded = true, missing = true, ended = true, message = SosWords.NOT_FOUND) else from(x, "")
            view
        } catch (e: CancellationException) {
            throw e
        } catch (e: ShellProblem) {
            fail(e.message ?: "Could not load the SOS.")
        } catch (e: Exception) {
            fail("Could not load the SOS.")
        }
    }

    suspend fun seen(): SosView = answer(SafetySosRespondRequest.Response.seen, 0)

    suspend fun onMyWay(minutes: Int): SosView = answer(SafetySosRespondRequest.Response.on_my_way, minutes.coerceIn(1, 120))

    private suspend fun answer(r: SafetySosRespondRequest.Response, eta: Int): SosView {
        val b = backend() ?: return fail("Not signed in.")
        return try {
            view = from(b.respondSos(groupId, sosId, r, eta), "Answered.")
            view
        } catch (e: CancellationException) {
            throw e
        } catch (e: ShellProblem) {
            fail(e.message ?: "Could not answer.")
        } catch (e: Exception) {
            fail("Could not answer.")
        }
    }

    private fun fail(m: String): SosView { view = view.copy(loaded = true, message = m, failed = true); return view }

    private fun from(x: SafetySos, message: String): SosView {
        val mine = x.recipients.firstOrNull()
        val answered = mine != null && mine.response.isNotEmpty()
        val ended = x.state == SafetySos.State.resolved
        return SosView(
            loaded = true,
            headline = SosWords.headline(x.subject),
            note = x.note,
            practice = x.practice,
            ringing = !ended && !answered && !x.practice,
            ended = ended,
            answer = if (answered) SafetyWords.sosRecipientLine(mine!!) else "",
            position = x.position,
            message = if (ended) SosWords.ENDED else message,
            callNumber = number?.first.orEmpty(),
            callName = number?.second.orEmpty(),
        )
    }
}

/** Pairs the number with the name on the card. A contact linked to the member, with a phone detail, is what it needs. */
internal fun callFor(cards: List<Contact>, membershipId: String): Pair<String, String>? {
    for (c in cards) {
        if (c.member != membershipId) continue
        val phone = c.details.firstOrNull { it.kind == org.famlogic.core.api.models.ContactDetail.Kind.phone && it.value.isNotBlank() } ?: continue
        return phone.value.trim() to c.name
    }
    return null
}
