package org.famlogic.tv

import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.view.Gravity
import android.view.ViewGroup
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView

/**
 * How the TV app's own two screens (the server address and "cannot reach the server") look, from the master
 * style guide (docs/Style-Guide.md, sections 2 to 4 and 10): the Default theme's dark colours, serif headings,
 * round buttons, soft fields, a raised card, text one and a half to two times the phone sizes, and a clear
 * accent outline on whatever the remote has selected. The paired screen itself is the web page, which draws
 * its own look. The colours are the Default dark values in `contracts/design/tokens.yaml`.
 */
internal object TvLook {
    private const val BG = 0xFF302D3C.toInt()
    private const val SURFACE = 0xFF3A364A.toInt()
    private const val SURFACE_2 = 0xFF49455D.toInt()
    private const val TEXT = 0xFFECEBF3.toInt()
    private const val MUTED = 0xFFB9B6CA.toInt()
    private const val LINE = 0xFF5A5573.toInt()
    private const val ACCENT = 0xFFB8A3E3.toInt()
    private const val ON_ACCENT = 0xFF231B3A.toInt()
    private const val DANGER = 0xFFE8869A.toInt()

    const val BACKGROUND = BG

    private fun Context.px(dp: Int) = (dp * resources.displayMetrics.density).toInt()

    private fun shape(context: Context, fill: Int, radiusDp: Int, strokeDp: Int, stroke: Int) = GradientDrawable().apply {
        setColor(fill)
        cornerRadius = context.px(radiusDp).toFloat()
        if (strokeDp > 0) setStroke(context.px(strokeDp), stroke)
    }

    /** The page title: serif, bold, at the title size scaled for a room. */
    fun title(context: Context, text: String) = TextView(context).apply {
        this.text = text
        textSize = 44f
        typeface = Typeface.create(Typeface.SERIF, Typeface.BOLD)
        setTextColor(TEXT)
        gravity = Gravity.CENTER
    }

    /** A plain line of words in the system sans; `muted` for hints, `problem` for what went wrong. */
    fun line(context: Context, text: String, muted: Boolean = false, problem: Boolean = false) = TextView(context).apply {
        this.text = text
        textSize = if (problem) 24f else 26f
        setTextColor(if (problem) DANGER else if (muted) MUTED else TEXT)
        gravity = Gravity.CENTER
    }

    /** The raised card the content sits on, centred on the page. */
    fun card(context: Context, vararg children: android.view.View) = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER_HORIZONTAL
        val p = context.px(40)
        setPadding(p, p, p, p)
        background = shape(context, SURFACE, 18, 1, LINE)
        elevation = context.px(4).toFloat()
        children.forEach { addView(it) }
    }

    /** A soft field: filled, no outline until the remote is on it, then the accent outline. */
    fun field(context: Context, view: EditText) = view.apply {
        textSize = 30f
        setTextColor(TEXT)
        setHintTextColor(MUTED)
        val p = context.px(16)
        setPadding(p, p, p, p)
        background = StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_focused), shape(context, SURFACE_2, 12, 3, ACCENT))
            addState(intArrayOf(), shape(context, SURFACE_2, 12, 0, 0))
        }
    }

    /** A round button. The main one is filled with the accent; the other is tonal. Both outline when selected. */
    fun button(context: Context, label: String, main: Boolean, onClick: () -> Unit) = Button(context).apply {
        text = label
        textSize = 26f
        isAllCaps = false
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
        setTextColor(if (main) ON_ACCENT else TEXT)
        minHeight = context.px(64)
        minimumHeight = context.px(64)
        val fill = if (main) ACCENT else SURFACE_2
        background = StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_focused), shape(context, fill, 40, 4, TEXT))
            addState(intArrayOf(), shape(context, fill, 40, 0, 0))
        }
        setOnClickListener { onClick() }
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = context.px(16) }
    }

    @Suppress("unused")
    val transparent = Color.TRANSPARENT
}
