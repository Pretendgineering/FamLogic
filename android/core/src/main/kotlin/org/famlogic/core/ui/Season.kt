package org.famlogic.core.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.layout.Column

/** A yearly range such as 1 October to 30 November, as month-day text ("10-01"). Both ends or neither; it may run over the new year. */
object SeasonWords {
    val months = listOf("January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December")
    private val short = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
    private val longest = listOf(31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31)

    fun month(v: String) = v.take(2).toIntOrNull()?.takeIf { it in 1..12 } ?: 0
    fun day(v: String) = v.drop(3).take(2).toIntOrNull() ?: 0

    /** "10-01" as "1 Oct", the same words as the web's job lines. */
    fun text(v: String): String = if (month(v) == 0) "" else "${day(v)} ${short[month(v) - 1]}"
    fun range(from: String, to: String) = "only ${text(from)} to ${text(to)}"

    /** The value for a month (0 clears it) and a day, kept inside that month. */
    fun value(month: Int, day: Int): String =
        if (month !in 1..12) "" else "%02d-%02d".format(month, (if (day <= 0) 1 else day).coerceAtMost(longest[month - 1]))

    /** Both ends or neither. */
    fun complete(from: String, to: String) = from.isEmpty() == to.isEmpty()

    const val HINT = "Out of season the job stays quiet. A job that falls due out of season is due on the first day of the next season."
}

/** Pick the start and end of a season, or "All year" for neither. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun FamSeasonField(from: String, to: String, onChange: (from: String, to: String) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Only in this part of the year (optional)", weight = FontWeight.SemiBold)
        for ((label, value, set) in listOf<Triple<String, String, (String) -> Unit>>(
            Triple("From", from, { v -> onChange(v, to) }),
            Triple("Until", to, { v -> onChange(from, v) }),
        )) {
            FamText("$label month")
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamChoice("All year", SeasonWords.month(value) == 0, { set("") })
                for ((i, name) in SeasonWords.months.withIndex()) FamChoice("$label $name", SeasonWords.month(value) == i + 1, { set(SeasonWords.value(i + 1, SeasonWords.day(value))) })
            }
            if (SeasonWords.month(value) != 0) {
                FamField("$label day", SeasonWords.day(value).toString(), { t -> set(SeasonWords.value(SeasonWords.month(value), t.filter(Char::isDigit).take(2).toIntOrNull() ?: 1)) }, keyboardType = androidx.compose.ui.text.input.KeyboardType.Number)
            }
        }
        FamText(SeasonWords.HINT, style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}
