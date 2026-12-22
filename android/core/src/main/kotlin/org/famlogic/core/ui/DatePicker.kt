package org.famlogic.core.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.temporal.WeekFields
import java.util.Locale
import org.famlogic.core.calendar.CalDates
import org.famlogic.core.calendar.WallTime

/**
 * A date, or a date and time, that can be typed (the way it is stored: "2026-12-24 18:00") or chosen from a month
 * grid with hour and minute steppers. Both ways edit the same text, so a screen reader or a keyboard works too.
 * [value] is "yyyy-MM-dd" when [dateOnly], else "yyyy-MM-dd HH:mm"; an empty or unreadable value starts the picker today.
 */
@Composable
fun FamDateTimeField(
    label: String,
    value: String,
    onChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    dateOnly: Boolean = false,
    error: String = "",
    today: () -> LocalDate = { LocalDate.now() },
    firstDay: DayOfWeek = WeekFields.of(Locale.getDefault()).firstDayOfWeek,
) {
    var open by rememberSaveable { mutableStateOf(false) }
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamField(label, value, onChange, error = error, placeholder = if (dateOnly) "2026-12-24" else "2026-12-24 18:00")
        FamButton(
            if (open) "Close chooser" else if (dateOnly) "Choose date" else "Choose date and time",
            { open = !open },
            kind = ButtonKind.Secondary,
            modifier = Modifier.semantics { contentDescription = (if (open) "Close the chooser for " else "Choose a date for ") + label },
        )
        if (open) {
            DatePanel(label, WallTime.parse(value, dateOnly), dateOnly, onChange, today, firstDay)
        }
    }
}

@Composable
private fun DatePanel(label: String, current: LocalDateTime?, dateOnly: Boolean, onChange: (String) -> Unit, today: () -> LocalDate, firstDay: DayOfWeek) {
    val c = Fam.colors
    val now = today()
    val chosen = current ?: now.atTime(LocalTime.of(9, 0))
    var month by rememberSaveable(label) { mutableStateOf((current?.toLocalDate() ?: now).withDayOfMonth(1).toString()) }
    val shown = LocalDate.parse(month)
    val shape = RoundedCornerShape(Fam.radius("card"))
    fun emit(t: LocalDateTime) = onChange(WallTime.format(t, dateOnly))

    Column(
        Modifier.fillMaxWidth().background(c.surface, shape).border(1.dp, c.line, shape).padding(Fam.space(3)),
        verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            FamButton("Earlier", { month = shown.minusMonths(1).toString() }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Earlier month" })
            FamText(CalDates.monthLabel(shown), weight = FontWeight.Bold, modifier = Modifier.semantics { heading() })
            FamButton("Later", { month = shown.plusMonths(1).toString() }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Later month" })
        }
        Row(Modifier.fillMaxWidth()) {
            for (d in CalDates.weekDays(shown, firstDay)) {
                FamText(CalDates.shortDay(d).take(2), style = FamTextStyle.Hint, color = c.muted, textAlign = TextAlign.Center, modifier = Modifier.weight(1f))
            }
        }
        for (week in CalDates.monthGrid(shown, firstDay).chunked(7)) {
            Row(Modifier.fillMaxWidth()) {
                for (cell in week) {
                    val picked = cell.day == chosen.toLocalDate() && current != null
                    Box(
                        Modifier
                            .weight(1f)
                            .defaultMinSize(minHeight = Fam.sizes.controlMin)
                            .padding(1.dp)
                            .background(if (picked) c.accent else androidx.compose.ui.graphics.Color.Transparent, RoundedCornerShape(Fam.radius("button")))
                            .then(if (cell.day == now && !picked) Modifier.border(2.dp, c.accent, RoundedCornerShape(Fam.radius("button"))) else Modifier)
                            .semantics { selected = picked; contentDescription = CalDates.dayLabel(cell.day) + if (cell.day == now) ", today" else "" }
                            .clickable(role = Role.Button, interactionSource = remember { MutableInteractionSource() }, indication = null) {
                                emit(cell.day.atTime(chosen.toLocalTime()))
                            },
                        contentAlignment = Alignment.Center,
                    ) {
                        FamText(
                            cell.day.dayOfMonth.toString(),
                            color = if (picked) c.onAccent else if (cell.inMonth) c.text else c.muted,
                            weight = if (picked) FontWeight.Bold else FontWeight.Normal,
                        )
                    }
                }
            }
        }
        if (!dateOnly) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(Fam.space(4)), verticalAlignment = Alignment.CenterVertically) {
                Stepper("hour", "%02d".format(chosen.hour), { emit(chosen.minusHours(1)) }, { emit(chosen.plusHours(1)) })
                Stepper("minute", "%02d".format(chosen.minute), { emit(chosen.minusMinutes(5)) }, { emit(chosen.plusMinutes(5)) })
            }
        }
    }
}

@Composable
private fun Stepper(what: String, value: String, less: () -> Unit, more: () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("-", less, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Earlier $what" })
        FamText(value, weight = FontWeight.Bold, modifier = Modifier.semantics { contentDescription = "$what $value" })
        FamButton("+", more, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Later $what" })
    }
}
