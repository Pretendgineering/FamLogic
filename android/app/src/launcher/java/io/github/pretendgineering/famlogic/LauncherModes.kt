package io.github.pretendgineering.famlogic

/**
 * What a FamLogic Launcher device is for. The Launcher asks on first start and keeps the answer
 * until someone changes it, which forgets everything on the device and starts setup again.
 * All of them join the family as a shared device, never as a person: that's the FamLogic app.
 *
 * [noun]: what to call the device in a sentence. [device]: what it tells the server it is, for the console's list of devices. [turns]: the
 * screen follows how the device is held; a TV is always wide.
 */
enum class LauncherMode(val id: String, val title: String, val noun: String, val blurb: String, val device: String, val turns: Boolean = true) {
    Kids("kids", "Kids' tablet", "tablet", "A child's tablet: their day on the home screen, and only the apps a parent allows.", device = "tablet"),
    Display("display", "Family display", "display", "A shared screen on the counter, in the hall or on the wall.", device = "display"),
    Tv("tv", "Android TV", "TV", "The family's board on the TV, run with the remote.", device = "tv", turns = false);

    companion object {
        fun of(id: String?): LauncherMode? = entries.firstOrNull { it.id == id }

        /** The mode to suggest: only a TV gives itself away. Anything else could be a child's or the family's. */
        fun suggest(isTv: Boolean): LauncherMode? = if (isTv) Tv else null

        /** The order to offer them in: the suggested one first, then as listed above. */
        fun offered(first: LauncherMode?): List<LauncherMode> = listOfNotNull(first) + entries.filter { it != first }

        /** Whether the screen follows how the device is held; before a mode is chosen, by what the device is. */
        fun turns(mode: LauncherMode?, isTv: Boolean): Boolean = mode?.turns ?: !isTv
    }
}
