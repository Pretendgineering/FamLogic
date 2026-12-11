package io.github.pretendgineering.famlogic

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * FamLogic Launcher on this phone joined as this person, or stopped being their phone: the
 * service checks again, stopping (the Launcher shares and alerts now) or starting again.
 * Only apps signed with the same key can send this.
 */
class TakeoverReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != LauncherPerson.ACTION_CHANGED || LauncherPerson.isLauncherBuild) return
        LauncherPerson.forgetTakeover()
        LocationService.start(context, fromBackground = true)
    }
}
