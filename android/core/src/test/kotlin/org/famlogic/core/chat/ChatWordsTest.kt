package org.famlogic.core.chat

import java.time.Instant
import org.famlogic.core.api.models.ChatConversation
import org.famlogic.core.api.models.ChatMessage
import org.famlogic.core.api.models.ChatPerson
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** The same rules as web/src/chat/words.test.ts. */
class ChatWordsTest {
    private fun conv(kind: String = "direct", title: String = "", supervised: Boolean = false, by: List<String> = emptyList(), via: Boolean = false) =
        ChatConversation("c1", kind, title, listOf(ChatPerson("m1", "Ash Cedar"), ChatPerson("m2", "Birch Cedar")), true, via, supervised, by, "2026-12-23T10:00:00Z", "2026-12-23T10:00:00Z")

    private fun msg(mine: Boolean = true, at: String = "2026-12-23T10:00:00Z", kind: String = "message", deleted: Boolean? = null) =
        ChatMessage("x", "m1", "Ash Cedar", kind, "Hi", at, mine, deleted = deleted)

    @Test fun `a conversation is named for the other person, its title, or Everyone`() {
        assertEquals("Birch Cedar", ChatWords.name(conv(), "m1"))
        assertEquals("Lake trip", ChatWords.name(conv(title = "Lake trip"), "m1"))
        assertEquals("Everyone", ChatWords.name(conv(kind = "channel"), "m1"))
        assertEquals("Just you", ChatWords.name(conv().copy(participants = listOf(ChatPerson("m1", "Ash Cedar"))), "m1"))
    }

    @Test fun `supervision is always said out loud`() {
        assertEquals("", ChatWords.supervisedLine(conv()))
        assertEquals("Chat Supervision is on here. Ash Cedar and Cleo Lake can read messages sent while it is on.", ChatWords.supervisedLine(conv(supervised = true, by = listOf("Ash Cedar", "Cleo Lake"))))
        assertEquals("You can read this only through Chat Supervision. You cannot write in it.", ChatWords.supervisedLine(conv(via = true)))
    }

    @Test fun `edit and delete are offered only inside their windows and only for my own messages`() {
        val now = Instant.parse("2026-12-23T10:20:00Z")
        assertTrue(ChatWords.canEditNow(msg(), now))
        assertFalse(ChatWords.canEditNow(msg(), Instant.parse("2026-12-23T10:31:00Z")))
        assertTrue(ChatWords.canDeleteForEveryoneNow(msg(), Instant.parse("2026-12-24T09:59:00Z")))
        assertFalse(ChatWords.canDeleteForEveryoneNow(msg(), Instant.parse("2026-12-24T10:01:00Z")))
        assertFalse(ChatWords.canEditNow(msg(mine = false), now))
        assertFalse(ChatWords.canEditNow(msg(kind = "system"), now))
        assertFalse(ChatWords.canEditNow(msg(deleted = true), now))
    }

    @Test fun `times and unread counts read plainly`() {
        assertEquals("2026-12-23 10:00 UTC", ChatWords.sentAt("2026-12-23T10:00:00Z"))
        assertEquals("", ChatWords.unread(0))
        assertEquals(" (3 unread)", ChatWords.unread(3))
        assertEquals("Waiting for review", ChatWords.reportState("open"))
    }
}
