// Generated from contracts/design/tokens.yaml. Do not edit.
package org.famlogic.core.design

object Tokens {
    /** Colours as 0xAARRGGBB, by theme name then token name. */
    val themes: Map<String, Map<String, Long>> = mapOf(
        "light" to mapOf(
            "bg" to 0xFFF6F4EFL,
            "surface" to 0xFFFFFFFFL,
            "surface-2" to 0xFFEFECE4L,
            "text" to 0xFF1F2430L,
            "muted" to 0xFF555E6CL,
            "line" to 0xFFCFC9BAL,
            "accent" to 0xFF2D6A4FL,
            "on-accent" to 0xFFFFFFFFL,
            "accent-soft" to 0xFFDCEBE3L,
            "secondary" to 0xFF8A5A00L,
            "danger" to 0xFFA4262CL,
            "on-danger" to 0xFFFFFFFFL,
            "sos" to 0xFF7A0F4DL,
            "on-sos" to 0xFFFFFFFFL
        ),
        "dark" to mapOf(
            "bg" to 0xFF14171DL,
            "surface" to 0xFF1E232CL,
            "surface-2" to 0xFF272D38L,
            "text" to 0xFFEEF0F4L,
            "muted" to 0xFFAAB2C0L,
            "line" to 0xFF3B4350L,
            "accent" to 0xFF7FCAA6L,
            "on-accent" to 0xFF0B1F16L,
            "accent-soft" to 0xFF223A2FL,
            "secondary" to 0xFFE8B04AL,
            "danger" to 0xFFFF8A8FL,
            "on-danger" to 0xFF2B0709L,
            "sos" to 0xFFFF9AD0L,
            "on-sos" to 0xFF2D0A1EL
        ),
        "harbor" to mapOf(
            "bg" to 0xFFEEF3F8L,
            "surface" to 0xFFFFFFFFL,
            "surface-2" to 0xFFE1E9F2L,
            "text" to 0xFF14263AL,
            "muted" to 0xFF4A5C70L,
            "line" to 0xFFBCCADBL,
            "accent" to 0xFF1F5F99L,
            "on-accent" to 0xFFFFFFFFL,
            "accent-soft" to 0xFFD5E5F5L,
            "secondary" to 0xFF7A4B00L,
            "danger" to 0xFFA4262CL,
            "on-danger" to 0xFFFFFFFFL,
            "sos" to 0xFF7A0F4DL,
            "on-sos" to 0xFFFFFFFFL
        )
    )

    /** Sizes in dp or sp, by mode name then token name. */
    val modes: Map<String, Map<String, Int>> = mapOf(
        "standard" to mapOf("control-min" to 48, "font-title" to 28, "font-card" to 20, "font-body" to 16, "font-hint" to 14),
        "easy" to mapOf("control-min" to 56, "font-title" to 34, "font-card" to 26, "font-body" to 20, "font-hint" to 18)
    )

    const val MEDIUM_BREAKPOINT = 600
    const val WIDE_BREAKPOINT = 960
    const val FEEDBACK_MS = 120
    const val PANEL_MS = 200
}
