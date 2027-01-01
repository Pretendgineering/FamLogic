package io.github.pretendgineering.famlogic

/** Who else can read a chat, in the words people see. The server decides; this only says so. */
object ChatPrivacy {
    /** The server keeps a child's chats from parents unless it's switched on for that child. */
    const val FEATURE = "chat-supervision"

    /**
     * The line at the top of a child's chats, or null. [supervised]: parents can read this child's.
     * A server without [FEATURE] lets parents read every child's.
     */
    fun listNotice(isChild: Boolean, features: Set<String>, supervised: Boolean): String? =
        if (isChild && (supervised || FEATURE !in features)) "Your parents can read your chats." else null

    /** The line at the top of one chat, for the people in it who aren't parents, or null. */
    fun chatNotice(chat: ChatConversation?, role: String): String? =
        if (chat != null && chat.supervised && !chat.oversight && role != "parent") "Parents can read this chat." else null
}
