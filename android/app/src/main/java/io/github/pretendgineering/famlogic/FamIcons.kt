package io.github.pretendgineering.famlogic

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.path
import androidx.compose.ui.unit.dp

/** Every SOS label: a plain bold sans, so it reads as an alarm, not part of the page's serif voice. */
val SosType = androidx.compose.ui.text.TextStyle(fontFamily = androidx.compose.ui.text.font.FontFamily.SansSerif, fontWeight = androidx.compose.ui.text.font.FontWeight.ExtraBold)

/**
 * FamLogic's own icons, where Material has nothing that fits. Same 24-unit grid and
 * weight as the console's icons, so the app and console look alike.
 */
object FamIcons {
    /**
     * SOS: a round beacon with an exclamation mark, sending out signal waves. Soft
     * and round to match the rest of the app, but still unmistakably "alert".
     */
    val Sos: ImageVector by lazy {
        ImageVector.Builder("Sos", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black), pathFillType = PathFillType.EvenOdd) {
                // The beacon.
                moveTo(12f, 6.2f)
                arcToRelative(5.8f, 5.8f, 0f, true, true, 0f, 11.6f)
                arcToRelative(5.8f, 5.8f, 0f, true, true, 0f, -11.6f)
                close()
                // The exclamation mark, cut out of it.
                moveTo(11.05f, 9.1f)
                arcToRelative(0.95f, 0.95f, 0f, false, true, 1.9f, 0f)
                lineTo(12.75f, 12.6f)
                arcToRelative(0.75f, 0.75f, 0f, false, true, -1.5f, 0f)
                close()
                moveTo(12f, 13.9f)
                arcToRelative(1.05f, 1.05f, 0f, true, true, 0f, 2.1f)
                arcToRelative(1.05f, 1.05f, 0f, true, true, 0f, -2.1f)
                close()
            }
            // Signal waves either side.
            path(stroke = SolidColor(Color.Black), strokeLineWidth = 1.8f, strokeLineCap = StrokeCap.Round) {
                moveTo(18.9f, 8.2f); arcTo(8f, 8f, 0f, false, true, 18.9f, 15.8f)
                moveTo(5.1f, 15.8f); arcTo(8f, 8f, 0f, false, true, 5.1f, 8.2f)
                moveTo(21.4f, 6.4f); arcTo(11f, 11f, 0f, false, true, 21.4f, 17.6f)
                moveTo(2.6f, 17.6f); arcTo(11f, 11f, 0f, false, true, 2.6f, 6.4f)
            }
        }.build()
    }

    /** Assistant: a small butler in silhouette (a head, a bow tie, a tailcoat), like a sign on a door. */
    val Spark: ImageVector by lazy {
        ImageVector.Builder("Butler", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black)) {
                // head
                moveTo(12f, 2.4f); arcTo(2.9f, 2.9f, 0f, true, true, 12f, 8.2f); arcTo(2.9f, 2.9f, 0f, true, true, 12f, 2.4f); close()
                // bow tie
                moveTo(12f, 10f); lineTo(9f, 8.5f); lineTo(9f, 11.5f); close()
                moveTo(12f, 10f); lineTo(15f, 8.5f); lineTo(15f, 11.5f); close()
                // tailcoat, tails apart
                moveTo(7.2f, 12.7f); quadTo(12f, 11.5f, 16.8f, 12.7f); lineTo(17.6f, 21.5f); lineTo(13.2f, 21.5f)
                lineTo(12f, 16.2f); lineTo(10.8f, 21.5f); lineTo(6.4f, 21.5f); close()
            }
        }.build()
    }


    private fun line(block: androidx.compose.ui.graphics.vector.PathBuilder.() -> Unit, name: String) =
        ImageVector.Builder(name, 24.dp, 24.dp, 24f, 24f).apply {
            path(stroke = SolidColor(Color.Black), strokeLineWidth = 1.8f, strokeLineCap = StrokeCap.Round, strokeLineJoin = StrokeJoin.Round, pathBuilder = block)
        }.build()

    /** To-dos: one tick. */
    val ToDo: ImageVector by lazy { line({ moveTo(5f, 12.5f); lineTo(9.5f, 17f); lineTo(19.5f, 7f) }, "To-dos") }

    /** Checklists: a short list of tick boxes, the first one ticked. */
    val Checklist: ImageVector by lazy {
        line({
            for (y in listOf(3.5f, 10f, 16.5f)) {
                moveTo(4.5f, y); lineTo(7.5f, y); arcTo(1f, 1f, 0f, false, true, 8.5f, y + 1f); lineTo(8.5f, y + 3f)
                arcTo(1f, 1f, 0f, false, true, 7.5f, y + 4f); lineTo(4.5f, y + 4f); arcTo(1f, 1f, 0f, false, true, 3.5f, y + 3f)
                lineTo(3.5f, y + 1f); arcTo(1f, 1f, 0f, false, true, 4.5f, y); close()
            }
            moveTo(4.7f, 5.6f); lineTo(5.7f, 6.6f); lineTo(7.3f, 4.6f)
            moveTo(11.5f, 5.5f); lineTo(20.5f, 5.5f)
            moveTo(11.5f, 12f); lineTo(20.5f, 12f)
            moveTo(11.5f, 18.5f); lineTo(20.5f, 18.5f)
        }, "Checklists")
    }

    /** Chores: one arrow chasing its own tail (it comes round again). */
    val Chore: ImageVector by lazy {
        line({
            moveTo(15.5f, 5.94f); arcTo(7f, 7f, 0f, true, true, 5.94f, 8.5f)
            moveTo(5.94f, 11.7f); lineTo(5.94f, 8.5f); lineTo(3.17f, 10.1f)
        }, "Chores")
    }

    /** Routines: two arrows chasing each other (one step, then the next, every time). */
    val Routine: ImageVector by lazy {
        line({
            moveTo(5.42f, 9.61f); arcTo(7f, 7f, 0f, false, true, 18.58f, 9.61f)
            moveTo(16.13f, 7.55f); lineTo(18.58f, 9.61f); lineTo(19.13f, 6.45f)
            moveTo(18.58f, 14.39f); arcTo(7f, 7f, 0f, false, true, 5.42f, 14.39f)
            moveTo(7.87f, 16.45f); lineTo(5.42f, 14.39f); lineTo(4.87f, 17.55f)
        }, "Routines")
    }
}
