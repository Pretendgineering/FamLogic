package io.github.pretendgineering.famlogic

/**
 * FamLogic Launcher's modes: what the device is for. The phone app doesn't use these; the
 * Launcher build picks one on first start (suggested from the device) and keeps it until
 * someone changes it, which forgets everything on the device and starts setup again.
 */
enum class LauncherMode(val id: String, val title: String, val blurb: String, val ready: Boolean, val display: Boolean) {
    Tv("tv", "TV", "The family's board on the TV, run with the remote.", ready = true, display = true),
    Display("display", "Display", "A shared screen on the counter, in the hall or on the wall.", ready = true, display = true),
    Kids("kids", "Kids' tablet", "A child's tablet: their day on the home screen, and only the apps a parent allows.", ready = false, display = true),
    Tablet("tablet", "My tablet", "One person's own tablet, with their home tiles and all their apps.", ready = false, display = false),
    Phone("phone", "My phone", "FamLogic at the centre of one person's phone.", ready = false, display = false);

    companion object {
        fun of(id: String?): LauncherMode? = entries.firstOrNull { it.id == id }

        /**
         * The mode to suggest, from what Android says about the device: a TV (leanback, or
         * a TV UI mode) suggests TV; a touchscreen at least 600 dp across is a tablet, which
         * asks whose it is (so My tablet is only the first choice); anything else a phone.
         */
        fun suggest(isTv: Boolean, hasTouch: Boolean, smallestWidthDp: Int): LauncherMode = when {
            isTv -> Tv
            hasTouch && smallestWidthDp >= 600 -> Tablet
            else -> Phone
        }

        /** A tablet asks "whose tablet is this?" rather than just suggesting one. */
        fun isTablet(isTv: Boolean, hasTouch: Boolean, smallestWidthDp: Int) = !isTv && hasTouch && smallestWidthDp >= 600

        /** The order to offer them in, the suggested one first. */
        fun offered(suggested: LauncherMode): List<LauncherMode> = when (suggested) {
            Tv -> listOf(Tv, Display, Kids, Tablet, Phone)
            Tablet -> listOf(Tablet, Display, Kids, Phone, Tv)
            else -> listOf(Phone, Tablet, Display, Kids, Tv)
        }
    }
}
