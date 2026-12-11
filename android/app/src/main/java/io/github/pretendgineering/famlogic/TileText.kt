package io.github.pretendgineering.famlogic

import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.sp

/**
 * Text that fits its space whole: it shrinks (down to [minSize]) until it takes at most
 * [maxLines] lines with every word kept on one line, so a name is never cut short or split
 * mid-word. Only if even the smallest size can't manage that does it end in an ellipsis.
 */
private const val FLOOR = 7f

@Composable
fun FitText(text: String, modifier: Modifier = Modifier, style: TextStyle, maxLines: Int = 2, minSize: TextUnit = 9.sp) {
    BoxWithConstraints(modifier) {
        val measurer = rememberTextMeasurer()
        val density = LocalDensity.current
        val width = constraints.maxWidth
        val height = constraints.maxHeight
        val size = remember(text, style, width, height, maxLines, density.fontScale) {
            val top = style.fontSize.takeIf { it != TextUnit.Unspecified }?.value ?: 14f
            val words = text.split(Regex("\\s+")).filter { it.isNotEmpty() }
            fun fits(sp: Float): Boolean {
                val s = style.copy(fontSize = sp.sp, lineHeight = TextUnit.Unspecified)
                // Every word fits on a line of its own…
                if (words.any { measurer.measure(it, s, maxLines = 1, softWrap = false).size.width > width }) return false
                // …and the whole name in the lines allowed, within the height.
                val r = measurer.measure(text, s, maxLines = maxLines, constraints = Constraints(maxWidth = width))
                return !r.hasVisualOverflow && r.lineCount <= maxLines && (height == Constraints.Infinity || r.size.height <= height)
            }
            var sp = top
            while (sp > minSize.value && !fits(sp)) sp -= 0.5f
            // One long word ("Maintenance" in a narrow column) may go a little smaller still,
            // rather than be split.
            while (sp > FLOOR && !fits(sp)) sp -= 0.5f
            if (fits(sp)) sp else -sp
        }
        // Negative: nothing fits whole even at the floor, so one line ending in "…" (never a split word).
        val whole = size > 0
        BasicText(
            text, Modifier.fillMaxWidth(), style = style.copy(fontSize = kotlin.math.abs(size).sp, lineHeight = TextUnit.Unspecified),
            maxLines = if (whole) maxLines else 1, softWrap = whole, overflow = TextOverflow.Ellipsis,
        )
    }
}
