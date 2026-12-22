package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Task
import org.famlogic.core.tasks.ConvertState
import org.famlogic.core.tasks.TasksModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

private val names = mapOf(Task.Kind.single to "Task", Task.Kind.checklist to "Checklist", Task.Kind.chore to "Chore", Task.Kind.routine to "Routine")

/** Change what kind of task this is, after seeing exactly what would change. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ConvertCard(c: ConvertState, model: TasksModel) {
    FamCard(title = "Convert ${c.task.title}") {
        FamText("It is a ${names.getValue(c.task.kind).lowercase()} now. Who it is for, who can see it, its history and its links stay the same.", color = Fam.colors.muted)
        if (c.error.isNotEmpty()) FamBanner(BannerKind.Error, c.error)
        FamText("Convert to", weight = FontWeight.SemiBold)
        for (k in c.kinds) FamChoice(names.getValue(k), c.to == k, { model.convertTo(k) })
        if (c.needsRepeat) FamField("How often (a repeat rule, for example FREQ=WEEKLY)", c.rule, model::convertRule)
        if (c.needsItems) FamField("Items, one per line", c.lines, model::convertLines, singleLine = false)
        c.plan?.let { plan ->
            FamText("What would change", weight = FontWeight.Bold)
            for (line in plan.changes) FamText("\u2022 $line")
            if (plan.loses.isNotEmpty()) {
                FamText("What would be removed", weight = FontWeight.Bold)
                for (line in plan.loses) FamText("\u2022 $line")
                Row(verticalAlignment = Alignment.CenterVertically) {
                    FamCheckbox(c.confirmed, model::convertConfirm, label = "I understand this will be removed")
                    FamText("I understand this will be removed. An earlier version can bring it back.", modifier = Modifier.weight(1f), style = FamTextStyle.Body)
                }
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2)), modifier = Modifier.padding(top = Fam.space(2))) {
            if (c.plan != null) FamButton("Convert", model::applyConvert, enabled = c.ready, busy = c.busy)
            else FamButton("Show what would change", model::showPlan, busy = c.busy)
            FamButton("Cancel", model::cancelConvert, kind = ButtonKind.Secondary)
        }
    }
}
