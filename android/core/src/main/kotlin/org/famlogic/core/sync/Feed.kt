package org.famlogic.core.sync

/** One change: a kind and a record id, never contents. */
data class FeedChange(val seq: Long, val kind: String, val recordId: String, val at: String)

data class ChangePage(val changes: List<FeedChange>, val next: Long)

/** Where a device got to in each group's feed. */
interface CursorStore {
    fun get(group: String): Long
    fun set(group: String, cursor: Long)
}

class MemoryCursors : CursorStore {
    private val m = mutableMapOf<String, Long>()
    override fun get(group: String) = m[group] ?: 0L
    override fun set(group: String, cursor: Long) { m[group] = cursor }
}

/**
 * Follows a group's change feed: remembers where it got to on this device, asks from there, and keeps asking
 * until a page comes back empty. Same loop as the web's Feed.
 */
class ChangeFeed(
    private val read: suspend (group: String, after: Long) -> ChangePage,
    private val cursors: CursorStore,
    private val onChanges: (group: String, changes: List<FeedChange>) -> Unit,
) {
    suspend fun catchUp(group: String): Int {
        var seen = 0
        repeat(50) {
            val after = cursors.get(group)
            val page = read(group, after)
            if (page.changes.isNotEmpty()) { onChanges(group, page.changes); seen += page.changes.size }
            if (page.next <= after) return seen
            cursors.set(group, page.next)
            if (page.changes.isEmpty()) return seen
        }
        return seen
    }
}
