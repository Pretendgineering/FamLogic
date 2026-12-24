package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.tasks.SnoozeShortcuts
import org.famlogic.core.tasks.SnoozeState
import org.famlogic.core.tasks.SnoozeWords
import org.famlogic.core.tasks.TasksModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Put one task's reminder off, for me only. The shortcuts are my own list; a custom date and time is always there. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SnoozePanel(s: SnoozeState, model: TasksModel, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()) {
    FamCard(title = "Snooze ${s.task.title}") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamText(SnoozeWords.ABOUT, style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (!s.loaded) { FamSkeleton(lines = 2); return@FamCard }
        for (m in s.mine) {
            FamText(m.placeId?.let { id -> SnoozeWords.untilArrival(s.places.firstOrNull { it.first == id }?.second ?: SnoozeWords.NO_PLACE, m.wakeAt, zone) } ?: SnoozeWords.until(m.wakeAt, zone))
            FamButton("Cancel snooze", { model.cancelSnooze(m.id) }, kind = ButtonKind.Secondary)
        }
        if (s.editing) {
            FamText("Shown in my list", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (sc in SnoozeShortcuts.ALL) {
                org.famlogic.core.ui.FamCheckLine(sc.id in s.picked, { model.togglePicked(sc.id) }, sc.label, text = sc.label)
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save my list", model::saveShortcuts)
                FamButton("Cancel", { model.editShortcuts(false) }, kind = ButtonKind.Secondary)
            }
        } else {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (sc in s.list) FamButton(sc.label, { model.snoozeWith(sc.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
            }
            FamDateTimeField("Pick a date and time", s.custom, model::snoozeCustom)
            if (s.places.isNotEmpty()) {
                FamText("Until I get to", weight = FontWeight.SemiBold)
                org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    for ((id, name) in s.places) org.famlogic.core.ui.FamChoice(name, s.placeId == id, { model.snoozePlace(id) })
                }
                FamButton("Snooze until I get there", model::snoozeAtPlace, kind = ButtonKind.Secondary, enabled = s.placeId.isNotEmpty() && !s.busy)
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Snooze until then", model::snoozeCustomTime, enabled = s.custom.isNotBlank() && !s.busy)
                FamButton("Change my shortcuts", { model.editShortcuts(true) }, kind = ButtonKind.Secondary)
            }
        }
        FamButton("Close", model::closeSnooze, kind = ButtonKind.Secondary)
    }
}
