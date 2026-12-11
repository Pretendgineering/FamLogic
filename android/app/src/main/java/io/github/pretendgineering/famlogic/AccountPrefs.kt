package io.github.pretendgineering.famlogic

import android.content.Context
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.json.JSONObject

/**
 * App choices kept with the person's account, not just on this phone: the colour theme and
 * light or dark, the bottom bar, where Steward's button sits, and Home's columns. A reinstall or
 * a new phone picks them straight back up. A choice made here is sent at once (or as soon as the
 * phone is back online); what the account holds is applied whenever the app hears from the server.
 */
object AccountPrefs {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** One choice: its name on the server, this phone's prefs key, and how to read and write it here. */
    private class Key(val name: String, val local: String, val read: (Prefs) -> String, val write: (Prefs, String) -> Unit)

    private val keys = listOf(
        Key("theme", "app_theme", { it.appTheme }) { p, v -> p.appTheme = v; ThemeState.palette = Palette.byId(v) },
        Key("darkMode", "dark_mode", { it.darkMode }) { p, v -> if (v in setOf("system", "light", "dark")) { p.darkMode = v; ThemeState.mode = v } },
        Key("hobbitMeals", "hobbit_meals", { it.hobbitMeals.toString() }) { p, v -> p.hobbitMeals = v == "true"; MealNames.hobbit = v == "true" },
        Key("navTabs", "nav_tabs", { it.navTabs }) { p, v -> p.navTabs = v },
        Key("navOnHome", "nav_on_home", { it.navOnHome.toString() }) { p, v -> p.navOnHome = v != "false" },
        Key("stewardSide", "steward_side", { it.assistantSide }) { p, v -> if (v == "left" || v == "right") p.assistantSide = v },
        Key("stewardInChat", "steward_in_chat", { it.stewardInChat.toString() }) { p, v -> p.stewardInChat = v != "false" },
        Key("voiceSpeed", "voice_speed", { if (it.voiceSpeed == 0f) "" else it.voiceSpeed.toString() }) { p, v ->
            p.voiceSpeed = v.toFloatOrNull()?.takeIf { it in 0.6f..1.4f } ?: 0f
        },
        Key("homeMode", "home_mode", { it.homeMode }) { p, v -> if (v == "pages" || v == "scroll" || v == "") { p.homeMode = v; HomeLayout.pages = v != "scroll" } },
        Key("homeColumns", "home_columns", { if (it.homeColumns == 0) "" else it.homeColumns.toString() }) { p, v ->
            v.toIntOrNull()?.takeIf { it in 2..5 }?.let { p.homeColumns = it; HomeLayout.columns = it }
        },
    )

    /** True while the account's choices are being written here (so they aren't sent straight back). */
    private var applying = false

    /** A choice changed on this phone (called from [Prefs]' setters). */
    fun changed(context: Context, prefsKey: String) {
        if (applying) return
        val key = keys.find { it.local == prefsKey } ?: return
        val p = Prefs(context)
        p.accountPrefsPending = p.accountPrefsPending + key.name
        send(context)
    }

    /** Sends the choices made here that the account doesn't have yet. */
    fun send(context: Context) {
        val app = context.applicationContext
        scope.launch {
            val p = Prefs(app)
            val pending = p.accountPrefsPending
            if (pending.isEmpty() || !p.joined || p.token.isEmpty()) return@launch
            val body = JSONObject()
            keys.filter { it.name in pending }.forEach { body.put(it.name, it.read(p)) }
            runCatching { Api(p.serverUrl, p.token).call("PATCH", "/api/me", JSONObject().put("appPrefs", body)) }
                .onSuccess { p.accountPrefsPending = p.accountPrefsPending - pending } // offline: tried again next time
        }
    }

    /**
     * What the account holds, from the server: applied here, except for a choice made on this
     * phone that hasn't reached the server yet. A choice this phone made before accounts kept
     * them (the account has none) is sent up, so the first phone's look is the one restored.
     */
    fun apply(context: Context, account: Map<String, String>?) {
        val p = Prefs(context)
        val pending = p.accountPrefsPending
        var upload = emptySet<String>()
        applying = true
        try {
            keys.forEach { k ->
                if (k.name in pending) return@forEach
                val v = account?.get(k.name)
                when {
                    v != null -> if (v != k.read(p)) k.write(p, v)
                    p.has(k.local) -> upload = upload + k.name
                }
            }
        } finally {
            applying = false
        }
        if (upload.isNotEmpty()) p.accountPrefsPending = pending + upload
        if (p.accountPrefsPending.isNotEmpty()) send(context)
    }
}
