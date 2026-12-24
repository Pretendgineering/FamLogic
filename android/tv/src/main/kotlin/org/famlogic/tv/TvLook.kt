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
 * style guide (docs/Style-Guide.md, sections 2 to 4 and 10): the chosen theme's colours (the Default dark until a paired screen has shown another), serif headings,
 * round buttons, soft fields, a raised card, text one and a half to two times the phone sizes, and a clear
 * accent outline on whatever the remote has selected. The paired screen itself is the web page, which draws
 * its own look. The colours are the Default dark values in `contracts/design/tokens.yaml`.
 */
internal object TvLook {
    /** The colours of one theme and scheme, from `contracts/design/tokens.yaml` through the generated tokens. */
    class Palette(val bg: Int, val surface: Int, val surface2: Int, val text: Int, val muted: Int, val line: Int, val accent: Int, val onAccent: Int, val danger: Int)

    const val DEFAULT_THEME = "dracula"
    const val DEFAULT_SCHEME = "dark"

    /** The palette for a theme id and a scheme (light or dark). An id nobody knows falls back to the default, never to a guess. */
    fun paletteOf(theme: String?, scheme: String?): Palette {
        val t = org.famlogic.core.design.Tokens.themes[theme] ?: org.famlogic.core.design.Tokens.themes.getValue(DEFAULT_THEME)
        val c = t[scheme] ?: t.getValue(DEFAULT_SCHEME)
        fun v(name: String) = c.getValue(name).toInt()
        return Palette(v("bg"), v("surface"), v("surface-2"), v("text"), v("muted"), v("line"), v("accent"), v("on-accent"), v("danger"))
    }

    /** The script that asks the paired page which theme and scheme it is wearing. */
    const val ASK_PAGE = "(function(){var d=document.documentElement.dataset;return (d.theme||'')+'|'+(d.scheme||'')})()"

    /**
     * What the page answered, as `theme` and `scheme`, or null when it is not a known theme with light or dark.
     * The answer comes back as a quoted JSON string, and only ids from the design tokens are ever kept.
     */
    fun parseLook(answer: String?): Pair<String, String>? {
        val raw = answer?.trim()?.removeSurrounding("\"") ?: return null
        val parts = raw.split('|')
        if (parts.size != 2) return null
        val (theme, scheme) = parts
        if (theme !in org.famlogic.core.design.Tokens.themes || (scheme != "light" && scheme != "dark")) return null
        return theme to scheme
    }

    private var p = paletteOf(DEFAULT_THEME, DEFAULT_SCHEME)

    /** Choose the look for the screens drawn from here on: what the paired screen last wore, or the Default dark. */
    fun use(theme: String?, scheme: String?) {
        p = paletteOf(theme, scheme)
    }

    val background get() = p.bg
    private val BG get() = p.bg
    private val SURFACE get() = p.surface
    private val SURFACE_2 get() = p.surface2
    private val TEXT get() = p.text
    private val MUTED get() = p.muted
    private val LINE get() = p.line
    private val ACCENT get() = p.accent
    private val ON_ACCENT get() = p.onAccent
    private val DANGER get() = p.danger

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
