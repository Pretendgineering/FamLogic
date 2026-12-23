package org.famlogic.tv

import java.net.URI

/**
 * The address of the person's own FamLogic server, as typed with a remote.
 *
 * Only the place is kept (scheme, host and port), never a path, a password or a query, so the
 * screen page is always `<address>/#/screen` and the web view can be held to that one origin.
 * Plain http is allowed only when [allowCleartext] is true (debug builds, for a server on the
 * home network); a release build needs https.
 */
object ServerAddress {
    /** Returns the address to keep, or null when it cannot be used. */
    fun parse(raw: String, allowCleartext: Boolean): String? {
        var text = raw.trim()
        if (text.isEmpty() || text.length > 253 || text.any { it.isWhitespace() }) return null
        if (!text.contains("://")) text = "https://$text"
        val uri = try {
            URI(text)
        } catch (e: Exception) {
            return null
        }
        val scheme = uri.scheme?.lowercase() ?: return null
        if (scheme != "https" && !(scheme == "http" && allowCleartext)) return null
        if (uri.userInfo != null) return null
        val host = uri.host?.lowercase() ?: return null
        if (host.isEmpty()) return null
        val port = uri.port
        if (port != -1 && port !in 1..65535) return null
        return buildString {
            append(scheme).append("://").append(host)
            if (port != -1 && !(scheme == "https" && port == 443) && !(scheme == "http" && port == 80)) append(':').append(port)
        }
    }

    /** The page a screen runs at. */
    fun screenPage(address: String): String = "$address/#/screen"

    /** Whether a link stays on the server's own address. Anything else is never opened in the screen. */
    fun sameOrigin(address: String, link: String): Boolean {
        val base = try {
            URI(address)
        } catch (e: Exception) {
            return false
        }
        val other = try {
            URI(link)
        } catch (e: Exception) {
            return false
        }
        fun port(u: URI) = if (u.port != -1) u.port else if (u.scheme.equals("https", true)) 443 else 80
        return base.scheme.equals(other.scheme, true) && base.host.equals(other.host, true) && port(base) == port(other) && other.userInfo == null
    }
}
