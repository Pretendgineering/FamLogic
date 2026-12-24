package org.famlogic.feature.timers

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import java.time.Instant
import kotlinx.coroutines.delay
import org.famlogic.core.api.models.ShareTimerRequest
import org.famlogic.core.api.models.Timer
import org.famlogic.core.timers.NewTimer
import org.famlogic.core.timers.TimerClock
import org.famlogic.core.timers.TimersModel
import org.famlogic.core.timers.TimersState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Timers and stopwatches. The screen counts down to the instants the server holds. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TimersPanel(model: TimersModel, now: () -> Instant = { Instant.now() }, ticking: Boolean = true) {
    val s by model.state.collectAsState()
    var at by remember { mutableStateOf(now()) }
    if (ticking) LaunchedEffect(Unit) {
        while (true) {
            delay(250)
            at = Instant.now()
            model.tick(at)
        }
    }
    val c = Fam.colors
    s.making?.let { Making(it, model); return }
    s.sharing?.let { Sharing(it, s, model); return }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("New timer", model::startMaking)
            for (p in s.presets) FamButton(p.name + ", " + TimerClock.clock(p.durationSecs.toDouble()), { model.preset(p) }, kind = ButtonKind.Secondary)
        }
        if (s.list.isEmpty()) FamText("No timers yet. Make one for the pasta, the homework or a lap around the garden.", color = c.muted)
        for (t in s.list) TimerCard(t, s, model, at)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TimerCard(t: Timer, s: TimersState, model: TimersModel, now: Instant) {
    val c = Fam.colors
    val digits = if (t.kind == Timer.Kind.timer) TimerClock.clock(TimerClock.secsLeft(t, now)) else TimerClock.stopwatch(TimerClock.elapsed(t, now))
    FamText(t.name, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText(
        listOfNotNull(
            TimerClock.stateWords[t.state], "Shown to the group".takeIf { t.audience == Timer.Audience.group },
            (s.names[t.ownerId] ?: "Someone").let { "$it's" }.takeIf { t.ownerId != model.me }, t.sourceRef?.let { "For $it" },
        ).joinToString(" \u00B7 "),
        style = FamTextStyle.Hint, color = c.muted,
    )
    FamText(digits, style = FamTextStyle.Title, modifier = Modifier.semantics { contentDescription = t.name + ", " + if (t.kind == Timer.Kind.timer) "$digits left" else digits })
    if (t.kind == Timer.Kind.timer) {
        Box(Modifier.fillMaxWidth().height(8.dp).background(c.line, RoundedCornerShape(4.dp))) {
            Box(Modifier.fillMaxWidth(TimerClock.used(t, now)).height(8.dp).background(c.text, RoundedCornerShape(4.dp)))
        }
    }
    t.laps?.forEach { FamText("Lap ${it.n}: ${TimerClock.stopwatch(it.splitMs)}, at ${TimerClock.stopwatch(it.atMs)}", style = FamTextStyle.Hint, color = c.muted) }
    if (t.can.contains(Timer.Can.manage)) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (a in TimerClock.actionsFor(t)) FamButton(
                TimerClock.word(a), { model.doAction(t, a) }, kind = if (a == "start" || a == "resume") ButtonKind.Primary else ButtonKind.Secondary,
                modifier = Modifier.semantics { contentDescription = "${TimerClock.word(a)} ${t.name}" },
            )
            if (t.kind == Timer.Kind.stopwatch && t.state == Timer.State.running) FamButton("Lap", { model.lap(t) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Lap ${t.name}" })
            if (t.kind == Timer.Kind.stopwatch && t.state != Timer.State.idle && t.state != Timer.State.cancelled) FamButton("Save result", { model.saveResult(t) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Save result of ${t.name}" })
            if (t.can.contains(Timer.Can.share)) FamButton("Share", { model.startSharing(t) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Share ${t.name}" })
        }
    } else {
        FamText("You can watch this one but not change it.", style = FamTextStyle.Hint, color = c.muted)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Making(n: NewTimer, model: TimersModel) {
    FamCard(title = "New timer") {
        FamField("Name", n.name, { model.edit(n.copy(name = it)) })
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("A timer that counts down", { model.edit(n.copy(stopwatch = false)) }, kind = if (!n.stopwatch) ButtonKind.Primary else ButtonKind.Secondary)
            FamButton("A stopwatch that counts up", { model.edit(n.copy(stopwatch = true)) }, kind = if (n.stopwatch) ButtonKind.Primary else ButtonKind.Secondary)
        }
        if (!n.stopwatch) FamField("Minutes", n.minutes, { model.edit(n.copy(minutes = it)) })
        Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
            FamSwitch(n.shared, { model.edit(n.copy(shared = it)) }, label = "Show it to everyone in the group")
            FamText("Show it to everyone in the group")
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Make timer", model::make, enabled = n.valid)
            FamButton("Cancel", model::cancelMaking, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Sharing(sh: org.famlogic.core.timers.SharingTimer, s: TimersState, model: TimersModel) {
    FamCard(title = "Share ${sh.timer.name}") {
        FamText("Watching and changing are separate. A person who can only watch sees the name and the time, never what it is for.", color = Fam.colors.muted)
        FamText("With")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((id, name) in s.names) if (id != model.me) FamButton(name, { model.edit(sh.copy(who = id)) }, kind = if (sh.who == id) ButtonKind.Primary else ButtonKind.Secondary)
        }
        FamText("They can")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((level, label) in listOf(ShareTimerRequest.Level.view to "Watch it", ShareTimerRequest.Level.manage to "Watch and change it", ShareTimerRequest.Level.none to "Stop sharing"))
                FamButton(label, { model.edit(sh.copy(level = level)) }, kind = if (sh.level == level) ButtonKind.Primary else ButtonKind.Secondary)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", model::saveSharing)
            FamButton("Cancel", model::cancelSharing, kind = ButtonKind.Secondary)
        }
    }
}
