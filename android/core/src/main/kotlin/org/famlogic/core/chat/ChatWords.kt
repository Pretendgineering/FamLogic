package org.famlogic.core.chat

import java.time.Instant
import org.famlogic.core.api.models.ChatConversation
import org.famlogic.core.api.models.ChatMessage

/** Words and small rules shared with the web screen (web/src/chat/words.ts). */
object ChatWords {
    /** The honest statement about how messages are kept. Shown on the Chat screen. */
    const val SEALED =
        "Messages are sealed on the server, so the stored copy is unreadable without its key, but they are not end-to-end encrypted. A Server Admin who has been given elevated access can read private conversations, and every such read is recorded in the audit log."

    const val ADD_PEOPLE = "They see only messages sent from now on, none from before, and a notice tells everyone who joined. Adding someone to a one-to-one chat starts a separate group conversation and leaves the original private."
    const val REMOVE_PEOPLE = "You started this conversation, so you can remove someone. A notice tells everyone. They see nothing sent after that. Chat Supervision of a child is not changed by it."

    const val DELETED = "This message was deleted."
    const val DELETE_FOR_EVERYONE =
        "Everyone in the conversation will see that a message was deleted. The deleted text is kept for 30 days in case it is reported, then removed for good. Nobody can read it in that time, because review of reported messages is still being built."
    const val DELETE_FOR_ME = "This hides the message from your own view only. Everyone else still sees it."
    const val REPORT_EXPLAINER =
        "Adults in this group who are allowed to review reports will see your reason and this one message, and nothing else from the conversation. The message is kept while the report is open, even if it is deleted. The person who wrote it is not told who reported it."
    const val SUPERVISION_ABOUT =
        "For a child you are a guardian of. Turning it on lets you read only messages sent from then on, never earlier ones, and everyone in their conversations is told. Turning it off is announced too."
    const val CONTACTS_ABOUT = "A child can only message approved contacts, and nobody can start a conversation with them until you approve."
    const val REPORTS_ABOUT =
        "Only people allowed to review reports see this. Opening a report shows the reported message and nothing else from its conversation, and each time it is opened is recorded for the next reviewer to see."

    /** The reactions on offer, each with the words a screen reader says. Written as escapes: emoji are people's own, not interface text. */
    val REACTIONS: List<Pair<String, String>> = listOf(
        "\uD83D\uDC4D" to "Thumbs up",
        "\u2764\uFE0F" to "Heart",
        "\uD83D\uDE02" to "Laugh",
        "\uD83C\uDF89" to "Celebrate",
    )

    /** The spec's default windows (06L). The server enforces them; these only decide which buttons to offer. */
    const val EDIT_WINDOW_MS = 30L * 60 * 1000
    const val DELETE_WINDOW_MS = 24L * 60 * 60 * 1000

    /** What a conversation is called in the list. A direct one is the other person's name. */
    fun name(c: ChatConversation, myId: String): String {
        if (c.kind == "channel") return c.title.ifEmpty { "Everyone" }
        if (c.title.isNotEmpty()) return c.title
        val others = c.participants.filter { it.membershipId != myId }.map { it.name }
        return if (others.isNotEmpty()) others.joinToString(", ") else "Just you"
    }

    /** Supervision is shown to everyone in a conversation, so nothing is covert. */
    fun supervisedLine(c: ChatConversation): String = when {
        c.viaSupervision -> "You can read this only through Chat Supervision. You cannot write in it."
        !c.supervised -> ""
        else -> "Chat Supervision is on here. ${c.supervisedBy.joinToString(" and ")} can read messages sent while it is on."
    }

    /** The time a message was sent, for a line of text. */
    const val SCHEDULE_EXPLAINER = "The message is kept sealed on the server and sent at that time. Just before it goes, the server checks again that you may send it there; if the people who would receive it have changed, it waits for you to look at it first."
    fun scheduledState(state: String) = when (state) { "held" -> "Waiting for you to look at it"; "failed" -> "Could not be sent"; else -> "Waiting for its time" }
    fun sentAt(iso: String): String = iso.take(16).replace('T', ' ') + " UTC"

    fun unread(n: Int) = if (n > 0) " ($n unread)" else ""

    fun reportState(state: String) = when (state) { "open" -> "Waiting for review"; "removed" -> "Message removed for everyone"; else -> "Dismissed" }

    private fun age(m: ChatMessage, now: Instant) = now.toEpochMilli() - runCatching { Instant.parse(m.sentAt).toEpochMilli() }.getOrDefault(0L)
    fun canEditNow(m: ChatMessage, now: Instant) = m.mine && m.kind == "message" && m.deleted != true && age(m, now) <= EDIT_WINDOW_MS
    fun canDeleteForEveryoneNow(m: ChatMessage, now: Instant) = m.mine && m.kind == "message" && m.deleted != true && age(m, now) <= DELETE_WINDOW_MS
}
