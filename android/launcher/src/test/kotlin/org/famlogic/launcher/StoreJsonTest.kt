package org.famlogic.launcher

import java.time.Instant
import org.famlogic.core.launcher.Access
import org.famlogic.core.launcher.AppRule
import org.famlogic.core.launcher.Condition
import org.famlogic.core.launcher.Conditions
import org.famlogic.core.launcher.DrawerPrefs
import org.famlogic.core.launcher.Facts
import org.famlogic.core.launcher.Folder
import org.famlogic.core.launcher.Grant
import org.famlogic.core.launcher.Policy
import org.famlogic.core.launcher.Resp
import org.famlogic.core.launcher.Snapshot
import org.junit.Assert.assertEquals
import org.junit.Test

/** What is kept on the device must come back exactly, or a restriction would change after a restart. */
class StoreJsonTest {
    @Test fun theLastRulesComeBackExactly() {
        val snap = Snapshot(
            "g1", "d1", "Casey tablet", true, "Europe/Dublin", "launch",
            Policy(apps = listOf(AppRule("games", access = Access.APPROVAL, dailyMinutes = 30, conditions = Conditions("all", listOf(Condition("wake", state = "up")))))),
            3, Facts(null, true, "up", listOf(Resp("routine", "morning", "Morning routine", true)), true),
            listOf(Grant("temporary", "games", 0, "2026-12-26T12:00:00Z")), mapOf("games" to 5), 5, Instant.parse("2026-12-26T10:00:00Z"),
        )
        val a = launcherMoshi.adapter(Snapshot::class.java)
        assertEquals(snap, a.fromJson(a.toJson(snap)))
    }

    @Test fun thePersonsOwnArrangementComesBackExactly() {
        val p = DrawerPrefs(setOf("camera"), mapOf("games" to "Fun"), listOf("chat"), listOf(Folder("f1", "Play", listOf("games"))), listOf("chat"), listOf("games"))
        val a = launcherMoshi.adapter(DrawerPrefs::class.java)
        assertEquals(p, a.fromJson(a.toJson(p)))
    }
}
