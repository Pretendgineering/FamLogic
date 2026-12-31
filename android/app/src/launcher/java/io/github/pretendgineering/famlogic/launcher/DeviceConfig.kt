package io.github.pretendgineering.famlogic.launcher

import android.content.Context
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DateRange
import androidx.compose.material.icons.filled.DynamicFeed
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Restaurant
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import org.json.JSONObject

// How this device is set up, kept on the device.

internal class TvConfig(context: Context) {
    private val sp = context.getSharedPreferences("tv", Context.MODE_PRIVATE)
    /** How many tiles the launcher shows (1 to 6). */
    var slots by mutableIntStateOf(sp.getInt("slots", 4).coerceIn(1, 6))
        private set
    /** The app on each tile, in order ("" for an empty tile); null until first set. */
    var apps by mutableStateOf(sp.getString("apps", null)?.split(","))
        private set
    /** The buttons down the right side. */
    var side by mutableStateOf(sp.getString("side", null)?.split(",")?.filter { it.isNotBlank() && it != "steward" } ?: DEFAULT_SIDE)
        private set
    /** How far in from the screen's edges to draw (0 to 10 percent). */
    var edges by mutableIntStateOf(sp.getInt("edges", 0).coerceIn(0, 10))
        private set

    /** The screen saver: minutes idle before it starts (0 = never), what it shows, and its theme. */
    var saverMinutes by mutableIntStateOf(sp.getInt("saverMinutes", 10))
        private set
    var saverKind by mutableStateOf(sp.getString("saverKind", "clock") ?: "clock")
        private set
    var saverTheme by mutableStateOf(sp.getString("saverTheme", "seasonal") ?: "seasonal")
        private set
    /** Family updates (the feed) popping up over the screen saver, and over the home screen. */
    var popSaver by mutableStateOf(sp.getBoolean("popSaver", true))
        private set
    var popHome by mutableStateOf(sp.getBoolean("popHome", false))
        private set

    fun setSaver(minutes: Int = saverMinutes, kind: String = saverKind, theme: String = saverTheme) {
        saverMinutes = minutes; saverKind = kind; saverTheme = theme
        sp.edit().putInt("saverMinutes", minutes).putString("saverKind", kind).putString("saverTheme", theme).apply()
    }
    fun setPops(saver: Boolean = popSaver, home: Boolean = popHome) {
        popSaver = saver; popHome = home
        sp.edit().putBoolean("popSaver", saver).putBoolean("popHome", home).apply()
    }

    /** Apps hidden from the app drawer here (shown again from Settings). */
    var ownHidden by mutableStateOf(sp.getString("hidden", "").orEmpty().split(",").filter { it.isNotBlank() }.toSet())
        private set
    /** Apps a grown-up hid for this display (web console, or with the parent PIN): kept here too, for when the server can't be reached. */
    var serverHidden by mutableStateOf(sp.getString("serverHidden", "").orEmpty().split(",").filter { it.isNotBlank() }.toSet())
        private set
    /** Hidden either way: from the drawer and the launcher row. */
    val hidden: Set<String> get() = ownHidden + serverHidden

    fun hide(pkg: String) { ownHidden = ownHidden + pkg; sp.edit().putString("hidden", ownHidden.joinToString(",")).apply() }
    fun unhide(pkg: String) { ownHidden = ownHidden - pkg; sp.edit().putString("hidden", ownHidden.joinToString(",")).apply() }

    /**
     * Applies the places a grown-up set on the server: [hiddenNow] are kept off this display;
     * an app newly put on the home row is added to the launcher (once: taking it off here sticks
     * until a grown-up sets it again).
     */
    /** What the server says this display is (tv, display or kids) and, for a kids' tablet, whose. */
    var serverMode by mutableStateOf(sp.getString("serverMode", "").orEmpty())
        private set
    var serverKids by mutableStateOf(sp.getString("serverKids", "").orEmpty().split(",").filter { it.isNotBlank() })
        private set
    fun applyMode(mode: String, kids: List<String>) {
        serverMode = mode
        serverKids = kids
        sp.edit().putString("serverMode", mode).putString("serverKids", kids.joinToString(",")).apply()
    }
    fun applyServer(hiddenNow: Set<String>, homeNow: Set<String>) {
        serverHidden = hiddenNow
        val before = sp.getString("serverHome", null)?.split(",")?.filter { it.isNotBlank() }?.toSet()
        if (before != null) (homeNow - before).filter { it !in hiddenNow && it !in (apps ?: emptyList()) }.forEach { addApp(it) }
        sp.edit().putString("serverHidden", hiddenNow.joinToString(",")).putString("serverHome", homeNow.joinToString(",")).apply()
    }
    /** The home row's order as a parent arranged it on the web: applied once each time it changes. */
    fun applyOrder(order: List<String>) {
        val key = order.joinToString(",")
        if (sp.getString("serverOrder", null) == key) return
        sp.edit().putString("serverOrder", key).apply()
        if (order.isEmpty()) return
        if (slots < order.size) changeSlots(order.size)
        save(order.take(6))
    }
    fun changeEdges(n: Int) { edges = n.coerceIn(0, 10); sp.edit().putInt("edges", edges).apply() }
    /** The board's colors: "sun" (they follow the day, the usual) or one of the app's themes. */
    var colors by mutableStateOf(sp.getString("colors", "sun").orEmpty())
        private set
    fun changeColors(id: String) { colors = id; sp.edit().putString("colors", id).apply() }
    private fun save(list: List<String>) { apps = list; sp.edit().putString("apps", list.joinToString(",")).apply() }
    private fun shown() = (apps ?: emptyList()).take(slots).toMutableList().also { while (it.size < slots) it += "" }

    /** Puts an app on the first empty tile, or a new tile; false if all 6 are taken. */
    fun addApp(pkg: String): Boolean {
        val list = shown()
        val free = list.indexOfFirst { it.isEmpty() }
        when {
            free >= 0 -> list[free] = pkg
            slots < 6 -> { changeSlots(slots + 1); list += pkg }
            else -> return false
        }
        save(list)
        return true
    }
    fun removeApp(pkg: String) = save((apps ?: emptyList()).filter { it != pkg })
    /** Moves the tile at [i] one place left (-1) or right (+1). */
    fun move(i: Int, by: Int) {
        val list = shown()
        val j = i + by
        if (i !in list.indices || j !in list.indices) return
        list[i] = list[j].also { list[j] = list[i] }
        save(list)
    }

    fun changeSlots(n: Int) { slots = n.coerceIn(1, 6); sp.edit().putInt("slots", slots).apply() }
    fun setApp(i: Int, pkg: String) {
        val list = (apps ?: emptyList()).toMutableList()
        while (list.size <= i) list += ""
        list[i] = pkg
        save(list)
    }
    fun toggleSide(id: String) {
        side = if (id in side) side - id else SIDE_BUTTONS.map { it.first }.filter { it in side || it == id }
        sp.edit().putString("side", side.joinToString(",")).apply()
    }
}

private val DEFAULT_SIDE = listOf("map", "feed", "calendar")

/** Every Quick Access Module (the buttons down the right side): id, name, icon. Names follow the
 *  family's choice of module names (Map, Calendar…) or plain ones (Map, Calendar…). */
internal val SIDE_BUTTONS: List<Triple<String, String, ImageVector>>
    get() = listOf(
        Triple("map", Access.name("map"), Icons.Filled.LocationOn),
        Triple("feed", "Feed", Icons.Filled.DynamicFeed),
        Triple("calendar", Access.name("calendar"), Icons.Filled.DateRange),
        Triple("meals", Access.name("meals"), Icons.Filled.Restaurant),
        Triple("meetings", Access.name("meetings"), Icons.Filled.Groups),
    )

/** What each Quick Access Module opens, for Settings. */
internal val SIDE_BLURBS = mapOf(
    "map" to "Where everyone is, on a map; choose someone to zoom to them.",
    "feed" to "Today so far: arrivals, check-ins, chores done.",
    "calendar" to "What's coming up: the list, 3 days, the week or the month.",
    "meals" to "This week's meals.",
    "meetings" to "Family meetings to click through together.",
)

/** Whether a side button can work here: its module is on (and Assistant is set up for the TV). */
internal fun available(id: String, modules: Set<String>, board: JSONObject?) = board?.optJSONObject("access")?.optString(id) != "off" && when (id) {
    "map" -> "thereabouts" in modules
    "calendar" -> "calendar" in modules
    "meals" -> "meals" in modules
    "meetings" -> "meetings" in modules
    "steward" -> board?.optBoolean("steward") == true
    else -> true
}
