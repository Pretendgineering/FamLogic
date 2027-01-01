package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ChatPrivacyTest {
    private val now = setOf(ChatPrivacy.FEATURE)
    private fun chat(supervised: Boolean, oversight: Boolean = false) =
        ChatConversation("c", "direct", "Robin", listOf("a", "b"), null, 0, oversight, supervised = supervised)

    @Test fun aChildIsToldWhenParentsCanRead() {
        assertEquals("Your parents can read your chats.", ChatPrivacy.listNotice(true, now, supervised = true))
        assertNull(ChatPrivacy.listNotice(true, now, supervised = false))
        assertNull(ChatPrivacy.listNotice(false, now, supervised = true))
    }

    @Test fun anOlderServerLetsParentsReadEveryChilds() {
        assertEquals("Your parents can read your chats.", ChatPrivacy.listNotice(true, emptySet(), supervised = false))
    }

    @Test fun theOthersInTheChatAreToldToo() {
        assertEquals("Parents can read this chat.", ChatPrivacy.chatNotice(chat(true), "child"))
        assertEquals("Parents can read this chat.", ChatPrivacy.chatNotice(chat(true), "grandparent"))
        assertNull(ChatPrivacy.chatNotice(chat(false), "child"))
        assertNull(ChatPrivacy.chatNotice(chat(true), "parent"))
        assertNull(ChatPrivacy.chatNotice(chat(true, oversight = true), "parent"))
        assertNull(ChatPrivacy.chatNotice(null, "child"))
    }
}
