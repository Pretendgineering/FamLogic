package io.github.pretendgineering.famlogic

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/**
 * What this person may use, and how this device is used. Parents choose per child
 * (web console → Access & Control), starting from the "younger" or
 * "older" preset; adults can use everything. Kept as Compose state so the whole
 * app follows changes at once, and in Prefs so it holds offline.
 */
object Access {
    /** Sections and features switched on for a child; null = an adult (or not heard yet): everything. */
    var allowed by mutableStateOf<Set<String>?>(null)
    /** What an admin has taken from a grown-up, by the same names ("level:meals:view" for a lower level). */
    var denied by mutableStateOf<Set<String>>(emptySet())
    var preset by mutableStateOf("")
    /** Home screen tiles, in order; empty = the default for this person. */
    var home by mutableStateOf<List<String>>(emptyList())
    /** False until this person has a Home of their own; then even an empty one is kept. */
    var homeSet by mutableStateOf(false)
    /** Home layouts saved by name, from the account. */
    var homePresets by mutableStateOf<List<HomePreset>>(emptyList())
    var pinSet by mutableStateOf(false)
    var isChild by mutableStateOf(false)
    /** "phone", "interactive" (a tablet people use) or "display" (a family dashboard on the wall). */
    var deviceMode by mutableStateOf("phone")
    /** parent, child, grandparent or dependent. */
    var role by mutableStateOf("parent")
    /** Bigger buttons and text; picture icons (a tiny map, an envelope with a pencil). */
    var big by mutableStateOf(false)
    var pictures by mutableStateOf(false)
    /** A parent opened settings on this device from afar, until then (ms). */
    var unlockedUntil by mutableStateOf(0L)
    var canSignIn by mutableStateOf(true)

    fun can(id: String): Boolean = if (isChild) allowed?.contains(id) ?: true else id !in denied

    /** What [levels] (module to level) and [switches] take away: what's off, and "level:<module>:<level>" below full. */
    fun deniedIn(levels: Map<String, String>, switches: Map<String, Boolean>): Set<String> =
        levels.filterValues { it == "off" }.keys + switches.filterValues { !it }.keys +
            levels.filterValues { it.isNotEmpty() && it != "full" }.map { (m, l) -> "level:$m:$l" }

    /** A module's level for a child: off, view, add or full ("full" for everyone else, unless an admin set less). */
    fun level(module: String): String {
        if (!isChild) return denied.firstOrNull { it.startsWith("level:$module:") }?.substringAfterLast(':') ?: "full"
        val a = allowed ?: return "full"
        return a.firstOrNull { it.startsWith("level:$module:") }?.substringAfterLast(':') ?: if (module in a) "full" else "full"
    }

    val unlocked get() = unlockedUntil > System.currentTimeMillis()
    /** Younger children have no settings button (a parent opens them: hold the family name, or from afar). */
    val hideSettings get() = isChild && preset == "younger" && !unlocked
    /** Older children get their own small Settings (Customize, Account, About). */
    val limitedSettings get() = isChild && !unlocked

    val isDisplay get() = deviceMode == "display"
    /** Settings open with the parent PIN on children's devices and family displays. */
    val settingsLocked get() = (isChild || isDisplay) && !unlocked
    /** A child who can't read yet: bigger pictures, fewer words. */
    val younger get() = isChild && preset == "younger"

    fun load(context: Context) {
        val p = Prefs(context)
        isChild = p.role == "child"
        role = p.role
        big = p.bigUi
        pictures = p.pictureIcons
        canSignIn = p.canUsePassword
        allowed = if (isChild) p.kidAllowed else null
        denied = if (isChild) emptySet() else p.denied
        preset = p.kidPreset
        home = p.homeTiles
        homeSet = p.homeSet || home.isNotEmpty()
        pinSet = p.pinSet
        deviceMode = p.deviceMode
    }

    /** From the server's reply to /api/members. */
    fun update(context: Context, res: MembersResponse) {
        val p = Prefs(context)
        p.kidAllowed = res.kidAllowed
        p.denied = res.denied
        p.kidPreset = res.kidPreset
        p.homeTiles = res.home.orEmpty()
        p.homeSet = res.home != null
        homePresets = res.homePresets
        p.pinSet = res.pinSet
        p.bigUi = res.big
        p.pictureIcons = res.pictures
        load(context)
        AccountPrefs.apply(context, res.appPrefs)
    }

    fun setDeviceMode(context: Context, mode: String) {
        Prefs(context).deviceMode = mode
        deviceMode = mode
    }

    /**
     * The default home screen for this person, on a 3-column grid (narrower grids shrink
     * tiles to fit): the map on top, then what each kind of person reaches for most.
     * Tiles for modules that are off are skipped, so every family gets a tidy start.
     */
    fun defaultHome(): List<String> = when {
        isDisplay -> listOf("map:3x2", "routines:2x2", "meals:1x2", "calendar:2x2", "chores:1x2", "todos:3x1")
        younger -> listOf("map:3x2", "routines:3x2", "chat:2x1", "sos:1x1", "chores:3x1")
        // Four across, each tile at its starting size (TILE_START_SIZE).
        else -> listOf("map:2x2", "chat:2x2", "sos:2x1", "checkin:2x1", "calendar:2x2", "tasks.mine:2x2", "chores:2x2", "todos:2x2", "meals:2x2")
    }

    /** A module's name: plain and clear (Map, Chat, Calendar...). */
    fun name(id: String): String = NAMES[id] ?: NAMES[TileSetup.kind(id)] ?: id

    private val NAMES = mapOf(
        "map" to "Map", "thereabouts" to "Map",
        "chat" to "Chat", "calendar" to "Calendar",
        "todos" to "Checklists", "chores" to "Chores", "tasks" to "Tasks",
        "meals" to "Meals", "display" to "Family Display",
        "agents" to "Steward", "sos" to "SOS", "checkin" to "Check In",
        "steward" to "Steward", "routines" to "Routines", "nudges" to "Nudges",
        "ride" to "Pickup", "convo.new" to "Chat Shortcut",
        "outings" to "Health", "garage" to "Vehicles", "ledger" to "Budget",
        "pets" to "Pets", "profiles" to "Profiles", "homestead" to "Home Care", "meetings" to "Meetings",
        "maintenance" to "Maintenance", "fuel" to "Fuel & Mileage", "progress" to "Progress Tracker", "weatheralerts" to "Weather Alerts", "screentime" to "Screen Time", "tools" to "Tools", "tasks.mine" to "Tasks",
        "tasks.todos" to "Checklists", "tasks.chores" to "Chores", "tasks.routines" to "Routines",
        "today" to "Today", "feed" to "Feed", "whoshome" to "Who's Home", "countdown" to "Countdown",
        "clock" to "Clock", "note" to "Bulletin Board", "quickadd" to "Add to a Checklist", "quiet" to "Quiet Time", "startroutine" to "Start a Routine", "frame" to "Picture Frame",
        "weather" to "Weather",
        "contacts" to "Contacts",
    )
}
