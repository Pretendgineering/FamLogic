package org.famlogic.core.session

import org.famlogic.core.ui.PrefsStore
import org.famlogic.core.ui.UiPrefs

/** What this device remembers about how FamLogic is set up here. None of it is a credential. */
interface DeviceSettings : PrefsStore {
    var serverUrl: String?
    var activeGroupId: String?
    /** The calendar view last chosen on this device (month, week, day or agenda). */
    var calendarView: String?
        get() = null
        set(_) {}
    /** Whether the calendar shows heads-ups about clashes (on unless switched off), and the routines overlay on the day view (off unless switched on). */
    var calendarHints: Boolean
        get() = true
        set(_) {}
    var calendarRoutines: Boolean
        get() = false
        set(_) {}
    /** Driver card lines kept for reading with no signal (text; see SettingsHeldCards). */
    var heldCards: String?
        get() = null
        set(_) {}
}

class InMemoryDeviceSettings(
    override var serverUrl: String? = null,
    override var activeGroupId: String? = null,
    override var calendarView: String? = null,
    override var heldCards: String? = null,
    override var calendarHints: Boolean = true,
    override var calendarRoutines: Boolean = false,
    private var prefs: UiPrefs = UiPrefs(),
) : DeviceSettings {
    override fun load() = prefs
    override fun save(prefs: UiPrefs) { this.prefs = prefs }
}
