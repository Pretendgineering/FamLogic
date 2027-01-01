package io.github.pretendgineering.famlogic

/** Puts the app-wide state the shell reads back to a signed-in adult on a phone, so a test
 *  isn't steered by what an earlier test left behind. */
internal fun resetShellState() {
    Prefs(androidx.test.core.app.ApplicationProvider.getApplicationContext()).navTabs = "" // the usual bottom bar
    Access.allowed = null; Access.isChild = false; Access.deviceMode = "phone"; Access.role = "parent"
    Access.big = false; Access.pictures = false; Access.unlockedUntil = 0L; Access.canSignIn = true
    HomeEditor.arranging = false
    AdminMode.on = false; AdminMode.asking = false; AdminMode.seconds = 0
    FeedNav.available = false; FeedNav.showing = false
    Upright.turn = 0
    Modules.hidden = emptySet()
}
