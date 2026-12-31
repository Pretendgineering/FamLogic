package io.github.pretendgineering.famlogic

/**
 * What a FamLogic Launcher device is for: a kids' tablet, a family display or a TV, or one
 * person's own tablet or phone. The FamLogic app doesn't use these. The Launcher asks on first
 * start and keeps the answer until someone changes it, which forgets everything on the device
 * and starts setup again.
 *
 * [display]: it joins the family as a shared device rather than as a person. [turns]: the screen
 * follows how the device is held; a TV is always wide. [device]: what it tells the server it is,
 * for the console's list of devices.
 */
enum class LauncherMode(val id: String, val title: String, val blurb: String, val display: Boolean, val device: String, val turns: Boolean = true) {
    Kids("kids", "Kids' tablet", "A child's tablet: their day on the home screen, and only the apps a parent allows.", display = true, device = "tablet"),
    Display("display", "Family display", "A shared screen on the counter, in the hall or on the wall.", display = true, device = "display"),
    Tv("tv", "Android TV", "The family's board on the TV, run with the remote.", display = true, device = "tv", turns = false),
    Tablet("tablet", "My tablet", "One person's own tablet, with their home tiles and all their apps.", display = false, device = "tablet"),
    Phone("phone", "My phone", "FamLogic at the centre of one person's phone.", display = false, device = "phone");

    companion object {
        fun of(id: String?): LauncherMode? = entries.firstOrNull { it.id == id }

        /**
         * The mode to suggest, from what Android says about the device: a TV (leanback, or a TV
         * UI mode), or a phone. Null for a tablet (a touchscreen at least 600 dp across), which
         * could be a child's, the family's or one person's: only the person setting it up knows.
         */
        fun suggest(isTv: Boolean, hasTouch: Boolean, smallestWidthDp: Int): LauncherMode? = when {
            isTv -> Tv
            hasTouch && smallestWidthDp >= 600 -> null
            else -> Phone
        }

        /** The order to offer them in: the suggested one first, then as listed above. */
        fun offered(first: LauncherMode?): List<LauncherMode> = listOfNotNull(first) + entries.filter { it != first }

        /** Whether the screen follows how the device is held; before a mode is chosen, by what the device is. */
        fun turns(mode: LauncherMode?, isTv: Boolean): Boolean = mode?.turns ?: !isTv
    }
}
