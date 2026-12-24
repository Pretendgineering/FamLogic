package org.famlogic.feature.notices

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.MySetting
import org.famlogic.core.notices.NoticeWords
import org.famlogic.core.notices.NoticesModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** What a person hears from one group: how much, when not to be disturbed, what a notification shows, and profile reminders. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun NoticesCard(model: NoticesModel, groupName: String) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Notifications in $groupName", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.loading) { FamSkeleton(4); return@Column }
        if (s.settings["notice.mode"] == null) return@Column
        val busy = s.busy
        FamText(NoticeWords.own(groupName), style = FamTextStyle.Hint, color = c.muted)
        FamText(NoticeWords.URGENT)
        LocalDeviceAlerts.current?.let { DeviceAlertsBlock(it) }
        LocalDeviceLocation.current?.let { DeviceLocationBlock(it) }

        FamText("How much to hear", weight = FontWeight.SemiBold)
        for ((id, label, hint) in NoticeWords.modes) {
            FamChoice(label, model.text("notice.mode") == id, { if (!busy && !model.locked("notice.mode")) model.put("notice.mode", id) })
            FamText(hint, style = FamTextStyle.Hint, color = c.muted)
        }
        if (model.locked("notice.mode")) FamText(NoticeWords.lock(groupName), style = FamTextStyle.Hint, color = c.muted)

        FamText("Mute for a while", weight = FontWeight.SemiBold)
        val until = NoticeWords.muteEnd(model.value("notice.mute_until"))
        if (until != null) {
            FamText("Muted until $until.")
            FamButton("Unmute", { model.reset("notice.mute_until") }, kind = ButtonKind.Secondary, enabled = !busy)
        } else {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for ((label, ms) in NoticeWords.mutes) FamButton("Mute for $label", { model.muteFor(ms) }, kind = ButtonKind.Secondary, enabled = !busy && !model.locked("notice.mute_until"))
            }
        }
        if (model.locked("notice.mute_until")) FamText(NoticeWords.lock(groupName), style = FamTextStyle.Hint, color = c.muted)

        FamText("Quiet hours", weight = FontWeight.SemiBold)
        FamSwitch(model.on("notice.quiet.enabled"), { model.quiet(it) }, "Hold alerts during quiet hours. They still add to the count.", enabled = !busy && !model.locked("notice.quiet.enabled"))
        s.homeChoices?.let { homes ->
            FamText(NoticeWords.WHICH_ZONE, weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (h in homes) FamButton("${h.name} (${h.zone})", { model.chooseZone(h.zone) }, kind = ButtonKind.Secondary, enabled = !busy)
                if (model.device().isNotEmpty()) FamButton("This device (${model.device()})", { model.chooseZone(model.device()) }, kind = ButtonKind.Secondary, enabled = !busy)
            }
        }
        if (model.on("notice.quiet.enabled")) {
            FamField("Quiet hours from (hours and minutes)", s.quietStart, { model.editQuiet(it, s.quietEnd) })
            FamField("Quiet hours until (hours and minutes)", s.quietEnd, { model.editQuiet(s.quietStart, it) })
            FamButton("Save quiet hours", model::saveQuietTimes, kind = ButtonKind.Secondary, enabled = !busy && model.quietReady())
            val zone = model.text("notice.timezone")
            val device = model.device()
            FamText("Quiet hours run on $zone time" + (if (device.isNotEmpty() && zone != device) "; this device is on $device" else "") + ".", style = FamTextStyle.Hint, color = c.muted)
            FamField("Time zone", s.zone, model::editZone)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save time zone", model::saveZone, kind = ButtonKind.Secondary, enabled = !busy && !model.locked("notice.timezone") && s.zone.isNotBlank() && s.zone != zone)
                if (device.isNotEmpty() && zone != device) FamButton("Use this device's time zone ($device)", model::useDeviceZone, kind = ButtonKind.Secondary, enabled = !busy && !model.locked("notice.timezone"))
            }
        }
        if (model.locked("notice.quiet.enabled")) FamText(NoticeWords.lock(groupName), style = FamTextStyle.Hint, color = c.muted)

        FamText("What a notification shows", weight = FontWeight.SemiBold)
        for ((id, label, hint) in NoticeWords.previews) {
            FamChoice(label, model.text("notice.preview") == id, { if (!busy && !model.locked("notice.preview")) model.put("notice.preview", id) })
            FamText(hint, style = FamTextStyle.Hint, color = c.muted)
        }
        if (model.locked("notice.preview")) FamText(NoticeWords.lock(groupName), style = FamTextStyle.Hint, color = c.muted)

        val reminders = listOf("profiles.size_reminders", "profiles.vaccine_reminders").mapNotNull { s.settings[it] }
        if (reminders.isNotEmpty()) {
            FamText("Reminders", weight = FontWeight.SemiBold)
            for (r: MySetting in reminders) {
                FamSwitch(r.value == true, { model.put(r.key, it) }, r.label, enabled = !busy && !r.locked)
                if (r.locked) FamText(NoticeWords.LOCK_REMINDER, style = FamTextStyle.Hint, color = c.muted)
            }
        }
    }
}
