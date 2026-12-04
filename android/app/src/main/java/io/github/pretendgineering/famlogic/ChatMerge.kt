package io.github.pretendgineering.famlogic

/**
 * Keeps a chat's messages in id order, each once. The poll and a send both add messages, and
 * either can finish first: adding each in its place (not at the end) keeps the order, and with
 * it the "after" cursor taken from the last message.
 */
object ChatMerge {
    /** Adds [fresh] to [list] by [id]: a message already there is replaced by its fresher copy. Returns those that were new. */
    fun <T> merge(list: MutableList<T>, fresh: List<T>, id: (T) -> Long): List<T> {
        val added = ArrayList<T>()
        for (m in fresh) {
            val key = id(m)
            val at = list.binarySearch { id(it).compareTo(key) }
            if (at >= 0) {
                if (list[at] != m) list[at] = m
            } else {
                list.add(-at - 1, m)
                added += m
            }
        }
        return added
    }

    /** A send's own key, so the server saves a retried send once. */
    fun newKey(): String = java.util.UUID.randomUUID().toString()
}
