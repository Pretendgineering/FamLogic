package org.famlogic.core.session

import java.net.URLDecoder

/**
 * Invitation links look like https://server/#/join/<token> (the same as the web). A person can paste the whole link,
 * which also says which server it is for, or just the code.
 */
object InvitationLink {
    data class Parsed(val token: String, val server: String?)

    private const val MARK = "#/join/"

    fun parse(text: String): Parsed? {
        val t = text.trim()
        if (t.isEmpty()) return null
        val at = t.indexOf(MARK)
        if (at >= 0) {
            val token = runCatching { URLDecoder.decode(t.substring(at + MARK.length).substringBefore('?').substringBefore(' '), "UTF-8") }.getOrNull()?.trim().orEmpty()
            if (token.isEmpty()) return null
            val server = t.substring(0, at).trim().trimEnd('/').takeIf { it.isNotEmpty() }
            return Parsed(token, server)
        }
        // A bare code has no spaces, slashes or colons.
        return if (t.none { it.isWhitespace() || it == '/' || it == ':' }) Parsed(t, null) else null
    }
}
