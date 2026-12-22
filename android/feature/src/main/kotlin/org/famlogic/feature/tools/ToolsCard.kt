package org.famlogic.feature.tools

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.tools.ToolWords
import org.famlogic.core.tools.ToolsModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Tools: a Group Admin switches each on for the group; anyone can hide their own shortcut. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ToolsCard(
    model: ToolsModel,
    timers: org.famlogic.core.timers.TimersModel? = null,
    timelines: org.famlogic.core.timelines.TimelinesModel? = null,
    wake: org.famlogic.core.wake.WakeModel? = null,
    meetings: org.famlogic.core.meetings.MeetingsModel? = null,
    me: String = "",
) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    var opened by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf("") }
    FamCard(title = "Tools") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamText(ToolWords.count(s.list), style = FamTextStyle.Hint, color = c.muted)
        for (t in s.list) {
            FamText(t.label, weight = FontWeight.SemiBold)
            FamText(t.description, style = FamTextStyle.Hint, color = c.muted)
            FamText(ToolWords.whatItDoes(t, s.admin), style = FamTextStyle.Hint, color = c.muted)
            ToolWords.shortcutNote(t).takeIf { it.isNotEmpty() }?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
            val panel = t.enabled && ((t.id == "timers" && timers != null) || (t.id == "timelines" && timelines != null) || (t.id == "wake" && wake != null) || (t.id == "meeting" && meetings != null))
            if (panel) {
                FamButton(if (opened == t.id) "Close ${t.label}" else "Open ${t.label}", { opened = if (opened == t.id) "" else t.id }, kind = ButtonKind.Secondary)
                if (opened == t.id) when (t.id) {
                    "timers" -> org.famlogic.feature.timers.TimersPanel(timers!!)
                    "timelines" -> org.famlogic.feature.timelines.TimelinesPanel(timelines!!, me)
                    "meeting" -> org.famlogic.feature.meetings.MeetingsPanel(meetings!!, me, meetings.state.value.names.entries.map { it.key to it.value })
                    else -> org.famlogic.feature.wake.WakePanel(wake!!, me)
                }
            }
            if (t.available) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                if (s.admin) FamButton(if (t.enabled) "Switch off ${t.label}" else "Switch on ${t.label}", { model.setEnabled(t, !t.enabled) }, kind = if (t.enabled) ButtonKind.Secondary else ButtonKind.Primary, enabled = s.busy.isEmpty())
                FamButton(if (t.hidden) "Show my ${t.label} shortcut" else "Hide my ${t.label} shortcut", { model.setHidden(t, !t.hidden) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
            }
        }
    }
}
