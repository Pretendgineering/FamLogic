package org.famlogic.core.ui

import org.famlogic.core.design.Tokens

/** Standard or Easy Viewing. It changes how things look and never what a person may do. */
enum class UiMode(val id: String) {
    Standard("standard"),
    Easy("easy");

    companion object {
        fun from(id: String?): UiMode = entries.firstOrNull { it.id == id } ?: Standard
    }
}

/** Light, dark, or follow the device. */
enum class SchemePref(val id: String, val label: String) {
    System("system", "Match device"),
    Light("light", "Light"),
    Dark("dark", "Dark");

    companion object {
        fun from(id: String?): SchemePref = entries.firstOrNull { it.id == id } ?: System
    }
}

/**
 * The look a person chose on this device: View, Theme and Colors. The same three choices as the web client.
 * An id nobody knows falls back to the default, never to a guess.
 */
data class UiPrefs(
    val mode: UiMode = UiMode.Standard,
    val theme: String = DEFAULT_THEME,
    val scheme: SchemePref = SchemePref.System,
) {
    companion object {
        const val DEFAULT_THEME = "dracula"

        fun from(mode: String?, theme: String?, scheme: String?) = UiPrefs(
            UiMode.from(mode),
            theme?.takeIf { it in Tokens.themes } ?: DEFAULT_THEME,
            SchemePref.from(scheme),
        )
    }
}

/** Where the look is kept. The app supplies one backed by shared preferences. */
interface PrefsStore {
    fun load(): UiPrefs
    fun save(prefs: UiPrefs)
}

class InMemoryPrefsStore(private var prefs: UiPrefs = UiPrefs()) : PrefsStore {
    override fun load() = prefs
    override fun save(prefs: UiPrefs) { this.prefs = prefs }
}
