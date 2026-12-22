package org.famlogic.feature.wake

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlin.math.cos
import kotlin.math.sin
import org.famlogic.core.api.models.WakeSchedule
import org.famlogic.core.timelines.TimelineWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.wake.DayRow
import org.famlogic.core.wake.WakeClock
import org.famlogic.core.wake.WakeDraft
import org.famlogic.core.wake.WakeModel
import org.famlogic.core.wake.WakeNow

private fun parseColour(hex: String): Color = runCatching { Color(android.graphics.Color.parseColor(hex)) }.getOrDefault(Color.Gray)

/** The moon, sunrise and sun: a different shape for each state, so colour is never the only cue. */
@Composable
fun WakeSymbol(state: WakeNow.State, tint: Color, modifier: Modifier = Modifier, symbolSize: androidx.compose.ui.unit.Dp = 72.dp) {
    Canvas(modifier.size(symbolSize)) {
        val r = size.minDimension
        when (state) {
            WakeNow.State.stay -> {
                // A crescent: a disc with a second disc cut out of it, so it is a true shape in any colour scheme.
                val disc = Path().apply { addOval(androidx.compose.ui.geometry.Rect(Offset(r * 0.18f, r * 0.14f), androidx.compose.ui.geometry.Size(r * 0.64f, r * 0.64f))) }
                val cut = Path().apply { addOval(androidx.compose.ui.geometry.Rect(Offset(r * 0.34f, r * 0.06f), androidx.compose.ui.geometry.Size(r * 0.58f, r * 0.58f))) }
                drawPath(Path.combine(androidx.compose.ui.graphics.PathOperation.Difference, disc, cut), tint)
            }
            WakeNow.State.nearly -> {
                // A half sun sitting on the horizon, with rays above it.
                val horizon = r * 0.8f
                rays(tint, Offset(r * 0.5f, horizon), r * 0.3f, r * 0.46f, 5, half = true)
                drawArc(tint, 180f, 180f, true, Offset(r * 0.28f, horizon - r * 0.22f), androidx.compose.ui.geometry.Size(r * 0.44f, r * 0.44f))
                drawLine(tint, Offset(r * 0.06f, horizon + r * 0.06f), Offset(r * 0.94f, horizon + r * 0.06f), strokeWidth = r * 0.06f)
            }
            WakeNow.State.up -> {
                drawCircle(tint, r * 0.2f, Offset(r * 0.5f, r * 0.5f))
                rays(tint, Offset(r * 0.5f, r * 0.5f), r * 0.28f, r * 0.42f, 8, half = false)
            }
        }
    }
}

private fun DrawScope.rays(tint: Color, c: Offset, from: Float, to: Float, n: Int, half: Boolean) {
    for (i in 0 until n) {
        val a = if (half) Math.PI + Math.PI * (i + 1) / (n + 1) else 2 * Math.PI * i / n
        drawLine(tint, Offset(c.x + (from * cos(a)).toFloat(), c.y + (from * sin(a)).toFloat()), Offset(c.x + (to * cos(a)).toFloat(), c.y + (to * sin(a)).toFloat()), strokeWidth = size.minDimension * 0.05f)
    }
}

/** A child's own clock: big words, a shape and an icon for each state, running from the last saved schedule when offline. */
@Composable
fun WakeClockFace(s: WakeSchedule, at: Instant) {
    val c = Fam.colors
    val n = WakeClock.now(s, at)
    val tint = parseColour(s.color)
    Column(
        Modifier.fillMaxWidth().background(c.surface2, RoundedCornerShape(Fam.radius("card"))).padding(Fam.space(5))
            .semantics { contentDescription = "${s.label}: ${n?.words ?: "No time set for today"}" },
        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        FamText("${s.icon}  ${s.label}", weight = FontWeight.Bold)
        if (n == null) {
            FamText("No wake times are set for today.", color = c.muted)
        } else {
            WakeSymbol(n.state, tint)
            FamText(n.words, style = FamTextStyle.Card)
            FamText(TimelineWords.hhmm(n.minute), style = FamTextStyle.Card)
            FamText(WakeClock.nextLine(n), style = FamTextStyle.Hint, color = c.muted)
        }
    }
}

/** The Wake Up Clock, inside the Tools card. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun WakePanel(model: WakeModel, me: String, now: () -> Instant = { Instant.now() }, ticking: Boolean = true) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    var at by remember { mutableStateOf(now()) }
    if (ticking) LaunchedEffect(Unit) {
        while (true) {
            kotlinx.coroutines.delay(15_000)
            at = Instant.now()
        }
    }
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (s.stale) FamText("The clock is running from the last times saved on this device.", style = FamTextStyle.Hint, color = c.muted)
    val d = s.draft
    val t = s.tonight
    val names = s.people.associate { it.membershipId to it.name }
    when {
        s.loading -> FamSkeleton(lines = 3)
        d != null -> WakeForm(model, d, s.people)
        t != null -> {
            FamText("Tonight and tomorrow: ${t.schedule.label}", style = FamTextStyle.Card)
            FamDateTimeField("Day (today or later)", t.date, { v -> model.editTonight { t0 -> t0.copy(date = v) } }, dateOnly = true)
            TimeRows(t.row) { nr -> model.editTonight { t0 -> t0.copy(row = nr) } }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save for this day", { model.saveTonight() }, enabled = t.row.toDay() != null && t.date.isNotBlank())
                FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
            }
        }
        else -> {
            val canMake = s.schedules.any { it.canEdit } || s.people.isNotEmpty()
            if (s.schedules.isEmpty()) FamText("No clocks yet. An adult sets each child's three times: stay in bed, nearly time and time to get up.", color = c.muted)
            for (x in s.schedules) {
                WakeClockFace(x, at)
                if (x.canEdit) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamText((names[x.subjectId] ?: "A child") + "'s clock", style = FamTextStyle.Hint, color = c.muted)
                    FamButton("Edit ${x.label}", { model.startEdit(x) }, kind = ButtonKind.Secondary)
                    FamButton("Change one day for ${x.label}", { model.startTonight(x, LocalDate.now(ZoneId.of(WakeClock.zoneOf(x))).toString()) }, kind = ButtonKind.Secondary)
                    FamButton("Retire ${x.label}", { model.retire(x) }, kind = ButtonKind.Secondary, busy = s.busy == "r" + x.id)
                }
            }
            if (canMake && s.people.isNotEmpty()) FamButton("New clock", { model.startNew() })
        }
    }
}

@Composable
private fun TimeRows(r: DayRow, onChange: (DayRow) -> Unit) {
    FamField("Nearly time (24 hour, like 06:30)", r.nearly, { onChange(r.copy(nearly = it)) })
    FamField("Time to get up", r.wake, { onChange(r.copy(wake = it)) })
    FamField("Bedtime", r.bedtime, { onChange(r.copy(bedtime = it)) })
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun WakeForm(model: WakeModel, d: WakeDraft, people: List<org.famlogic.core.wake.WakePerson>) {
    FamText(if (d.existing != null) "Edit ${d.existing!!.label}" else "New clock", style = FamTextStyle.Card)
    FamText("Whose clock", weight = FontWeight.SemiBold)
    for (p in people) FamChoice(p.name, selected = d.subject == p.membershipId, onSelect = { model.edit { it.copy(subject = p.membershipId) } })
    FamField("Name on the clock", d.label, { v -> model.edit { d0 -> d0.copy(label = v.take(40)) } })
    FamField("Icon (one emoji or symbol)", d.icon, { v -> model.edit { d0 -> d0.copy(icon = v.take(16)) } })
    FamText("Colour", weight = FontWeight.SemiBold)
    for ((hex, name) in WakeClock.colours) FamChoice(name, selected = d.color == hex, onSelect = { model.edit { it.copy(color = hex) } })
    FamField("Home time zone", d.homeZone, { v -> model.edit { d0 -> d0.copy(homeZone = v.trim()) } })
    FamField("Travel time zone (blank to stay on home time)", d.travelZone, { v -> model.edit { d0 -> d0.copy(travelZone = v.trim()) } })
    for ((i, name) in TimelineWords.weekdayNames.withIndex()) {
        val r = d.days[i]
        FamChoice(name, selected = r.on, onSelect = { model.edit { d0 -> d0.copy(days = d0.days.mapIndexed { k, x -> if (k == i) x.copy(on = !x.on) else x }) } })
        if (r.on) TimeRows(r) { nr -> model.edit { d0 -> d0.copy(days = d0.days.mapIndexed { k, x -> if (k == i) nr else x }) } }
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Save clock", { model.save() }, enabled = d.valid)
        FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
    }
}
