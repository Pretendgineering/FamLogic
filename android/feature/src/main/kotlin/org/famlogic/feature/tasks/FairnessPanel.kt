package org.famlogic.feature.tasks

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.chores.FairnessLabels
import org.famlogic.core.chores.FairnessModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** How household work was shared this week. For adults who hand out chores only; people are listed in the order they joined, never ranked. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun FairnessPanel(model: FairnessModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Earlier week", { model.go(-1) }, kind = ButtonKind.Secondary)
            FamText(FairnessLabels.weekTitle(s.week), weight = FontWeight.Bold)
            FamButton("Later week", { model.go(1) }, kind = ButtonKind.Secondary, enabled = s.week < FairnessLabels.mondayOf(java.time.LocalDate.now()))
        }
        FamText("Count by")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((id, label) in FairnessLabels.measures) FamButton(label, { model.choose(id) }, kind = if (s.data?.measure?.value == id) ButtonKind.Primary else ButtonKind.Secondary)
        }
        val d = s.data
        if (s.loading && d == null) {
            FamSkeleton(lines = 3)
        } else if (d != null) {
            val top = maxOf(1, d.members.maxOfOrNull { it.value } ?: 0)
            for (m in d.members) {
                FamText((s.names[m.memberId] ?: "Someone") + " \u00B7 " + FairnessLabels.valueText(d.measure.value, m.value), weight = FontWeight.SemiBold)
                Box(Modifier.fillMaxWidth().height(8.dp).background(c.line, RoundedCornerShape(4.dp))) {
                    Box(Modifier.fillMaxWidth(m.value.toFloat() / top).height(8.dp).background(c.text, RoundedCornerShape(4.dp)))
                }
                FamText(FairnessLabels.shareLine(m), style = FamTextStyle.Hint, color = c.muted)
            }
            FamText("Days away are not held against anyone. This is only for grown-ups who hand out chores.", style = FamTextStyle.Hint, color = c.muted)
        }
    }
}
