package org.famlogic.feature.tasks

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineHelp
import org.famlogic.core.api.models.RoutineHelpRequest
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.routines.RoutineLabels
import org.famlogic.core.routines.RoutinesModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Routines: what is running for me now, the bank of routines, and for grown-ups the requests for more time or help. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RoutinesPanel(model: RoutinesModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val book = s.book
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.loading) {
            FamSkeleton(lines = 3)
            return@Column
        }
        FamText("Going on now", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (book.runs.isEmpty()) FamText("Nothing is running. Start a routine below, or wait for its time.", color = c.muted)
        for (r in book.runs) RunCard(r, model, s)
        if (book.help.isNotEmpty()) {
            FamText("Waiting for a grown-up", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (h in book.help) HelpRow(h, model, s.busy)
        }
        FamText("Routines", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (book.bank.isEmpty()) FamText(if (book.canManage) "No routines yet. Make one for mornings, after school or bedtime." else "No routines yet. A grown-up can make some.", color = c.muted)
        for (r in book.bank) BankRow(r, model, s.busy, book.canManage, s.names)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RunCard(r: RoutineRun, model: RoutinesModel, s: org.famlogic.core.routines.RoutinesState) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("card"))
    val done = RoutineLabels.done(r)
    val total = r.steps.size
    Column(
        Modifier.fillMaxWidth().background(c.surface, shape).border(1.dp, c.line, shape).padding(Fam.space(3)),
        verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        FamText((r.emoji?.let { "$it " } ?: "") + r.title, weight = FontWeight.SemiBold)
        FamText(
            listOf(model.who(r.memberId), "$done of $total done", RoutineLabels.runNote(r), if (r.source == RoutineRun.Source.once) "Just this once" else "")
                .filter { it.isNotEmpty() }.joinToString(" \u00B7 "),
            style = FamTextStyle.Hint, color = c.muted,
        )
        Box(Modifier.fillMaxWidth().height(8.dp).background(c.line, RoundedCornerShape(4.dp))) {
            Box(Modifier.fillMaxWidth(if (total == 0) 0f else done.toFloat() / total).height(8.dp).background(c.text, RoundedCornerShape(4.dp)))
        }
        val now = RoutineLabels.current(r)
        for (st in r.steps) {
            val isDone = st.doneAt != null
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamCheckbox(
                    isDone, { model.tick(r, st.position, !isDone) },
                    label = (if (isDone) "Undo: " else "Done: ") + st.text, enabled = s.busy != r.id + st.position && r.closedAt == null,
                )
                Column(Modifier.weight(1f)) {
                    FamText((st.picture?.let { "$it " } ?: "") + st.text, weight = if (now?.position == st.position) FontWeight.Bold else FontWeight.Normal, color = if (isDone) c.muted else c.text)
                    val notes = listOf(
                        RoutineLabels.stepTime(st), if (st.missedBefore && !isDone) "Not finished last time" else "", if (st.carried) "From last time" else "",
                    ).filter { it.isNotEmpty() }
                    if (notes.isNotEmpty()) FamText(notes.joinToString(" \u00B7 "), style = FamTextStyle.Hint, color = c.muted)
                }
            }
        }
        if (now != null && r.memberId == model.me && r.closedAt == null) {
            val asked = model.asked(r, now.position)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                val more = RoutineHelp.Kind.more_time in asked
                val help = RoutineHelp.Kind.help in asked
                FamButton(if (more) "More time asked for" else "Ask for more time", { model.ask(r, now.position, RoutineHelpRequest.Kind.more_time) }, kind = ButtonKind.Secondary, enabled = !more)
                FamButton(if (help) "Help asked for" else "Ask for help", { model.ask(r, now.position, RoutineHelpRequest.Kind.help) }, kind = ButtonKind.Secondary, enabled = !help)
            }
        }
        if (r.closedAt == null) FamButton("End this routine", { model.end(r) }, kind = ButtonKind.Secondary, busy = s.busy == "e" + r.id, modifier = Modifier.semantics { contentDescription = "End ${r.title}" })
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun HelpRow(h: RoutineHelp, model: RoutinesModel, busy: String) {
    FamText(RoutineLabels.helpLine(h, model.who(h.memberId), model.stepText(h.runId, h.position)))
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (h.kind == RoutineHelp.Kind.more_time) FamButton("Give 2 more minutes", { model.answer(h, 120) }, busy = busy == h.id)
        FamButton(if (h.kind == RoutineHelp.Kind.help) "I am helping" else "Not now", { model.answer(h, 0) }, kind = ButtonKind.Secondary, busy = busy == h.id)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun BankRow(r: Routine, model: RoutinesModel, busy: String, canManage: Boolean, names: Map<String, String>) {
    FamText((r.emoji?.let { "$it " } ?: "") + r.title, weight = FontWeight.SemiBold)
    FamText(RoutineLabels.whenLine(r, names) + " \u00B7 " + r.steps.size + (if (r.steps.size == 1) " step" else " steps"), style = FamTextStyle.Hint, color = Fam.colors.muted)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (r.kind == Routine.Kind.routine) FamButton("Start", { model.start(r) }, busy = busy == "s" + r.id, modifier = Modifier.semantics { contentDescription = "Start ${r.title}" })
        if (canManage) FamButton("Bank", { model.bank(r) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Bank ${r.title}" })
    }
}
