package org.famlogic.core.launcher

/** A folder of apps on the home screen or in the app list. */
data class Folder(val id: String, val name: String, val apps: List<String>)

/** The person's own arrangement: hiding, ordering, renaming, favourites and folders. Personal, and never a restriction. */
data class DrawerPrefs(
    val hidden: Set<String> = emptySet(),
    val labels: Map<String, String> = emptyMap(),
    val favourites: List<String> = emptyList(),
    val folders: List<Folder> = emptyList(),
    val recents: List<String> = emptyList(),
    /** Explicit order for apps the person arranged; anything else follows alphabetically. */
    val order: List<String> = emptyList(),
)

/**
 * Where a grown-up put each app on a managed device (home, the app list, or hidden). It is layered over the
 * person's own arrangement and never saved into it: take the policy away and the person's own choices are
 * as they were. Placement is how an app is shown, never whether it may be opened, and an essential app
 * (calls, FamLogic) is never hidden.
 */
object Placement {
    const val HOME = "home"
    const val HIDDEN = "hidden"

    /** Apps a grown-up put on Home, in the order the rules list them. */
    fun home(policy: Policy?): List<String> = policy?.apps.orEmpty().filter { it.place == HOME }.map { it.app }

    /** Apps a grown-up hid from the list, leaving out any that must stay reachable. */
    fun hidden(policy: Policy?, essential: (String) -> Boolean): Set<String> =
        policy?.apps.orEmpty().filter { it.place == HIDDEN && !essential(it.app) }.map { it.app }.toSet()

    /** The person's arrangement with the grown-up's placement on top: hidden apps out, Home apps first among favourites. */
    fun over(prefs: DrawerPrefs, policy: Policy?, essential: (String) -> Boolean): DrawerPrefs {
        val hide = hidden(policy, essential)
        val home = home(policy).filter { it !in hide }
        if (hide.isEmpty() && home.isEmpty()) return prefs
        return prefs.copy(hidden = prefs.hidden + hide, favourites = home + prefs.favourites.filter { it !in home && it !in hide })
    }
}

/** An app as the list shows it: the person's own name for it, and what the rules say about opening it. */
data class Entry(val app: AppInfo, val decision: Decision, val shown: Boolean = true) {
    val locked get() = !decision.allowed
    val reason: String get() = decision.reasons.firstOrNull()?.words.orEmpty()
}

object Drawer {
    const val RECENT_LIMIT = 8

    fun label(app: AppInfo, prefs: DrawerPrefs) = prefs.labels[app.id]?.takeIf { it.isNotBlank() } ?: app.label

    private fun sorted(apps: List<AppInfo>, prefs: DrawerPrefs): List<AppInfo> {
        val rank = prefs.order.withIndex().associate { it.value to it.index }
        return apps.sortedWith(compareBy<AppInfo>({ rank[it.id] ?: Int.MAX_VALUE }, { label(it, prefs).lowercase() }))
    }

    /**
     * The full app list. Apps the person hid are left out of the list and out of search. Apps the guardian closed
     * stay visible but locked, with the reason, unless the device can only hide shortcuts (level hide), in which
     * case they are simply not shown. Search matches the start of a word first, then anywhere in the name.
     */
    fun entries(apps: List<AppInfo>, prefs: DrawerPrefs, decide: (String) -> Decision, level: String, query: String = ""): List<Entry> {
        val q = query.trim().lowercase()
        val rows = sorted(apps.filter { it.id !in prefs.hidden }, prefs).map { a ->
            val shown = AppInfo(a.id, label(a, prefs))
            Entry(shown, decide(a.id))
        }.filter { !(level == "hide" && it.locked && !it.decision.essential) }
        if (q.isEmpty()) return rows
        fun rank(e: Entry): Int {
            val name = e.app.label.lowercase()
            return when {
                name.startsWith(q) -> 0
                name.split(' ', '-', '_').any { it.startsWith(q) } -> 1
                name.contains(q) -> 2
                else -> 3
            }
        }
        return rows.filter { rank(it) < 3 }.sortedBy { rank(it) }
    }

    /** The apps in a folder, in folder order, skipping any no longer installed. */
    fun folder(f: Folder, apps: List<AppInfo>, prefs: DrawerPrefs, decide: (String) -> Decision): List<Entry> {
        val byId = apps.associateBy { it.id }
        return f.apps.mapNotNull { byId[it] }.map { Entry(AppInfo(it.id, label(it, prefs)), decide(it.id)) }
    }

    fun favourites(apps: List<AppInfo>, prefs: DrawerPrefs, decide: (String) -> Decision) =
        folder(Folder("fav", "Favourites", prefs.favourites), apps, prefs, decide)

    fun recents(apps: List<AppInfo>, prefs: DrawerPrefs, decide: (String) -> Decision) =
        folder(Folder("recent", "Recent", prefs.recents), apps, prefs, decide)

    /** Opening an app moves it to the front of the recent list. */
    fun opened(prefs: DrawerPrefs, app: String) = prefs.copy(recents = (listOf(app) + prefs.recents.filter { it != app }).take(RECENT_LIMIT))

    fun toggleFavourite(prefs: DrawerPrefs, app: String) =
        prefs.copy(favourites = if (app in prefs.favourites) prefs.favourites - app else prefs.favourites + app)

    fun hide(prefs: DrawerPrefs, app: String) = prefs.copy(hidden = prefs.hidden + app, favourites = prefs.favourites - app)
    fun unhide(prefs: DrawerPrefs, app: String) = prefs.copy(hidden = prefs.hidden - app)

    fun rename(prefs: DrawerPrefs, app: String, name: String) =
        prefs.copy(labels = if (name.isBlank()) prefs.labels - app else prefs.labels + (app to name.trim().take(30)))

    /** Moves an app within the explicit order, to a place before [before] (or the end). */
    fun move(prefs: DrawerPrefs, all: List<String>, app: String, before: String?): DrawerPrefs {
        val base = (prefs.order.filter { it in all } + all.filter { it !in prefs.order }).filter { it != app }.toMutableList()
        val at = before?.let { base.indexOf(it) }?.takeIf { it >= 0 } ?: base.size
        base.add(at, app)
        return prefs.copy(order = base)
    }

    fun addToFolder(prefs: DrawerPrefs, folderId: String, app: String) = prefs.copy(
        folders = prefs.folders.map { f -> if (f.id == folderId && app !in f.apps) f.copy(apps = f.apps + app) else f },
    )

    fun removeFromFolder(prefs: DrawerPrefs, folderId: String, app: String) = prefs.copy(
        folders = prefs.folders.map { f -> if (f.id == folderId) f.copy(apps = f.apps - app) else f },
    )

    fun newFolder(prefs: DrawerPrefs, id: String, name: String) = prefs.copy(folders = prefs.folders + Folder(id, name.trim().take(30).ifEmpty { "Folder" }, emptyList()))
}

/**
 * A Folder tile on Home keeps its apps as one setting, the app ids joined by commas, in the order the person chose.
 * Opening goes through the same gate as every other door, so a closed app stays closed inside a folder.
 */
object FolderTile {
    const val NAME_KEY = "name"
    const val APPS_KEY = "apps"
    const val DEFAULT_NAME = "Folder"

    fun ids(setting: String?): List<String> = setting.orEmpty().split(',').map { it.trim() }.filter { it.isNotEmpty() }.distinct()

    fun join(ids: List<String>): String = ids.joinToString(",")

    /** Adds the app at the end, or takes it out if it is there. */
    fun toggle(setting: String?, app: String): String {
        val now = ids(setting)
        return join(if (app in now) now - app else now + app)
    }

    fun name(setting: String?): String = setting?.trim().orEmpty().ifEmpty { DEFAULT_NAME }

    /** The folder's apps in the chosen order, leaving out any that are no longer installed or that this device hides. */
    fun entries(setting: String?, apps: List<AppInfo>, prefs: DrawerPrefs, decide: (String) -> Decision, level: String): List<Entry> =
        Drawer.folder(Folder("tile", "", ids(setting)), apps.filter { it.id !in prefs.hidden }, prefs, decide)
            .filter { !(level == "hide" && it.locked && !it.decision.essential) }
}
