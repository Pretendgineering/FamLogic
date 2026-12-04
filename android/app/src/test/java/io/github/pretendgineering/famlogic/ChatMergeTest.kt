package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class ChatMergeTest {
    private data class M(val id: Long, val text: String = "")

    private fun ids(l: List<M>) = l.map { it.id }

    @Test fun pollAfterSendKeepsOrder() {
        // The send's answer (102) landed before the poll that was already on its way (101).
        val list = mutableListOf(M(100), M(102))
        val added = ChatMerge.merge(list, listOf(M(101), M(102))) { it.id }
        assertEquals(listOf(100L, 101L, 102L), ids(list))
        assertEquals(listOf(101L), ids(added))
    }

    @Test fun sameMessageTwiceIsShownOnce() {
        val list = mutableListOf(M(100))
        ChatMerge.merge(list, listOf(M(101))) { it.id }
        ChatMerge.merge(list, listOf(M(101))) { it.id }
        assertEquals(listOf(100L, 101L), ids(list))
    }

    @Test fun alikeMessagesWithDifferentIdsBothStay() {
        val list = mutableListOf(M(1, "ok"))
        ChatMerge.merge(list, listOf(M(2, "ok"))) { it.id }
        assertEquals(listOf("ok", "ok"), list.map { it.text })
    }

    @Test fun fresherCopyReplacesOlder() {
        val list = mutableListOf(M(1, "old"))
        val added = ChatMerge.merge(list, listOf(M(1, "new"))) { it.id }
        assertEquals(listOf(M(1, "new")), list)
        assertEquals(emptyList<M>(), added)
    }

    @Test fun keysDiffer() = assertNotEquals(ChatMerge.newKey(), ChatMerge.newKey())
}
