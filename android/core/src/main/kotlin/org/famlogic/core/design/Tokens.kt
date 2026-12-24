// Generated from contracts/design/tokens.yaml. Do not edit.
package org.famlogic.core.design

object Tokens {
    /** Theme ids in display order, with the adult and the child name. */
    val themeNames: List<Triple<String, String, String>> = listOf(
        Triple("dracula", "Default", "Purple"),
        Triple("forest", "Hobbit Door", "Green"),
        Triple("ocean", "Boring Blue", "Blue"),
        Triple("paper", "Lofi Cabin", "Cream"),
        Triple("noir", "Logic Noir", "Black and white"),
        Triple("orange", "Suspicious Orange", "Orange"),
        Triple("chill", "And Chill", "Red"),
        Triple("nightshift", "Night Shift", "Warm"),
        Triple("gamer", "Gamer Mode", "Bright"),
        Triple("couch", "Grandma's Couch", "Pink"),
        Triple("contrast", "High contrast", "High contrast"),
        Triple("hannah", "Hannah's Theme", "Sea glass")
    )

    /** Colours as 0xAARRGGBB, by theme id, then scheme, then token name. */
    val themes: Map<String, Map<String, Map<String, Long>>> = mapOf(
        "dracula" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFE8E5F0L,
                "surface" to 0xFFF8F7FBL,
                "surface-2" to 0xFFDAD5E8L,
                "text" to 0xFF282A36L,
                "muted" to 0xFF615E77L,
                "line" to 0xFFC6BFDAL,
                "accent" to 0xFF6F5AA8L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFE4DCF5L,
                "secondary" to 0xFFA34F82L,
                "danger" to 0xFFB53A55L,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC0394FL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF302D3CL,
                "surface" to 0xFF3A364AL,
                "surface-2" to 0xFF49455DL,
                "text" to 0xFFECEBF3L,
                "muted" to 0xFFB3B0C6L,
                "line" to 0xFF5A5573L,
                "accent" to 0xFFB8A3E3L,
                "on-accent" to 0xFF231B3AL,
                "accent-soft" to 0xFF46405EL,
                "secondary" to 0xFFE3A3C8L,
                "danger" to 0xFFE8869AL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE0607AL,
                "on-sos" to 0xFF000000L
            )
        ),
        "forest" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFD9E3D9L,
                "surface" to 0xFFF4F7F5L,
                "surface-2" to 0xFFC1D4C1L,
                "text" to 0xFF14261AL,
                "muted" to 0xFF4E6055L,
                "line" to 0xFFA7BEA7L,
                "accent" to 0xFF1A4A2AL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFC4DCC8L,
                "secondary" to 0xFF8A6A1FL,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC0392BL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF16271AL,
                "surface" to 0xFF1D3223L,
                "surface-2" to 0xFF28432FL,
                "text" to 0xFFE3EFE4L,
                "muted" to 0xFF98B39CL,
                "line" to 0xFF36583EL,
                "accent" to 0xFF57A666L,
                "on-accent" to 0xFF08200FL,
                "accent-soft" to 0xFF1C4226L,
                "secondary" to 0xFFD4A64AL,
                "danger" to 0xFFE57A7AL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE06060L,
                "on-sos" to 0xFF000000L
            )
        ),
        "ocean" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFDAE5EDL,
                "surface" to 0xFFF4F7F9L,
                "surface-2" to 0xFFC5D7E4L,
                "text" to 0xFF1A2633L,
                "muted" to 0xFF566779L,
                "line" to 0xFFADC4D5L,
                "accent" to 0xFF1F5F8BL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFD3E5F3L,
                "secondary" to 0xFF2D7A6AL,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC0394FL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF202C37L,
                "surface" to 0xFF2A3846L,
                "surface-2" to 0xFF364857L,
                "text" to 0xFFE3EDF5L,
                "muted" to 0xFF9DB0C2L,
                "line" to 0xFF445B6EL,
                "accent" to 0xFF7FB8E0L,
                "on-accent" to 0xFF0B2A40L,
                "accent-soft" to 0xFF23425BL,
                "secondary" to 0xFF8FD3C0L,
                "danger" to 0xFFE7828CL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE0606EL,
                "on-sos" to 0xFF000000L
            )
        ),
        "paper" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFECDCD1L,
                "surface" to 0xFFF9F0E6L,
                "surface-2" to 0xFFE1CCBCL,
                "text" to 0xFF2E2418L,
                "muted" to 0xFF6B5D4EL,
                "line" to 0xFFCDAF9CL,
                "accent" to 0xFF8E2A2AL,
                "on-accent" to 0xFFFFFAF0L,
                "accent-soft" to 0xFFF0D9CFL,
                "secondary" to 0xFF7A6230L,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFB3261EL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF30251FL,
                "surface" to 0xFF3D3029L,
                "surface-2" to 0xFF4E3C33L,
                "text" to 0xFFEFE6D6L,
                "muted" to 0xFFB3A690L,
                "line" to 0xFF664E41L,
                "accent" to 0xFFD98C7AL,
                "on-accent" to 0xFF3A1610L,
                "accent-soft" to 0xFF4D3128L,
                "secondary" to 0xFFC9B27CL,
                "danger" to 0xFFE67E72L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE0604FL,
                "on-sos" to 0xFF000000L
            )
        ),
        "noir" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF5F5F5L,
                "surface" to 0xFFFFFFFFL,
                "surface-2" to 0xFFE8E8E8L,
                "text" to 0xFF141414L,
                "muted" to 0xFF5E5E5EL,
                "line" to 0xFFD4D4D4L,
                "accent" to 0xFF1F1F1FL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFE0E0E0L,
                "secondary" to 0xFF4D4D4DL,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC62828L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF121212L,
                "surface" to 0xFF1A1A1AL,
                "surface-2" to 0xFF262626L,
                "text" to 0xFFEDEDEDL,
                "muted" to 0xFFA3A3A3L,
                "line" to 0xFF333333L,
                "accent" to 0xFFE0E0E0L,
                "on-accent" to 0xFF121212L,
                "accent-soft" to 0xFF3A3A3AL,
                "secondary" to 0xFFBDBDBDL,
                "danger" to 0xFFEF6B6BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE5484DL,
                "on-sos" to 0xFF000000L
            )
        ),
        "orange" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF0E6DCL,
                "surface" to 0xFFFCF8F2L,
                "surface-2" to 0xFFE2D5C6L,
                "text" to 0xFF141414L,
                "muted" to 0xFF5A5A5AL,
                "line" to 0xFFD3C0ABL,
                "accent" to 0xFF9F5200L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFFFE2BFL,
                "secondary" to 0xFF1B1B1BL,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC62828L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF271D10L,
                "surface" to 0xFF342818L,
                "surface-2" to 0xFF473620L,
                "text" to 0xFFF2F2F2L,
                "muted" to 0xFFA6A6A6L,
                "line" to 0xFF604728L,
                "accent" to 0xFFFF9000L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF4A2C00L,
                "secondary" to 0xFFFFB347L,
                "danger" to 0xFFFF6B6BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF4D4DL,
                "on-sos" to 0xFF000000L
            )
        ),
        "chill" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFEEDDDAL,
                "surface" to 0xFFFBF3F3L,
                "surface-2" to 0xFFE1C9C6L,
                "text" to 0xFF141414L,
                "muted" to 0xFF5C5C5CL,
                "line" to 0xFFD0AEABL,
                "accent" to 0xFFB20710L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFFAD4D6L,
                "secondary" to 0xFF3A3A3AL,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFD84315L,
                "on-sos" to 0xFF000000L
            ),
            "dark" to mapOf(
                "bg" to 0xFF271314L,
                "surface" to 0xFF321A1BL,
                "surface-2" to 0xFF462527L,
                "text" to 0xFFF5F5F1L,
                "muted" to 0xFFB3B3B3L,
                "line" to 0xFF5A2A2CL,
                "accent" to 0xFFF64853L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF4A0F12L,
                "secondary" to 0xFFB3B3B3L,
                "danger" to 0xFFFF6B6BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF5A36L,
                "on-sos" to 0xFF000000L
            )
        ),
        "nightshift" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFEFE0C9L,
                "surface" to 0xFFFBF0E0L,
                "surface-2" to 0xFFE5CFAEL,
                "text" to 0xFF2E2014L,
                "muted" to 0xFF6E5A44L,
                "line" to 0xFFD1B488L,
                "accent" to 0xFF925200L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFF5DDB8L,
                "secondary" to 0xFF9A4A22L,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC0392BL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF2F2215L,
                "surface" to 0xFF3A2B1AL,
                "surface-2" to 0xFF4D3922L,
                "text" to 0xFFF2DFC4L,
                "muted" to 0xFFB79F82L,
                "line" to 0xFF684D2CL,
                "accent" to 0xFFFFB347L,
                "on-accent" to 0xFF2A1800L,
                "accent-soft" to 0xFF4D3418L,
                "secondary" to 0xFFE08A5AL,
                "danger" to 0xFFF08A7AL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFF0604FL,
                "on-sos" to 0xFF000000L
            )
        ),
        "gamer" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFEEDCF1L,
                "surface" to 0xFFFBF2FAL,
                "surface-2" to 0xFFDFC6E8L,
                "text" to 0xFF12121EL,
                "muted" to 0xFF55557AL,
                "line" to 0xFFCCA8D8L,
                "accent" to 0xFFB5009AL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFF8D2F0L,
                "secondary" to 0xFF007C8CL,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFD3003FL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF200D24L,
                "surface" to 0xFF2C1532L,
                "surface-2" to 0xFF3E1E46L,
                "text" to 0xFFEAEAFFL,
                "muted" to 0xFF9A9AC0L,
                "line" to 0xFF592A64L,
                "accent" to 0xFFFF2BD6L,
                "on-accent" to 0xFF1A0016L,
                "accent-soft" to 0xFF4A0F42L,
                "secondary" to 0xFF00E5FFL,
                "danger" to 0xFFFF5C7AL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF3355L,
                "on-sos" to 0xFF000000L
            )
        ),
        "couch" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFEEE0DAL,
                "surface" to 0xFFFBF1EAL,
                "surface-2" to 0xFFE4CFC6L,
                "text" to 0xFF3A2E2AL,
                "muted" to 0xFF6B5F56L,
                "line" to 0xFFD2B6ACL,
                "accent" to 0xFF974F62L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFF2D6DCL,
                "secondary" to 0xFF687436L,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC0392BL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF342829L,
                "surface" to 0xFF403232L,
                "surface-2" to 0xFF51403FL,
                "text" to 0xFFF0E2DAL,
                "muted" to 0xFFBEACA3L,
                "line" to 0xFF6B5353L,
                "accent" to 0xFFE0A3B2L,
                "on-accent" to 0xFF3A1520L,
                "accent-soft" to 0xFF5A3A42L,
                "secondary" to 0xFFB8C27AL,
                "danger" to 0xFFEF8A8AL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE5605AL,
                "on-sos" to 0xFF000000L
            )
        ),
        "contrast" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFFFFFFFL,
                "surface" to 0xFFFFFFFFL,
                "surface-2" to 0xFFF0F0F0L,
                "text" to 0xFF000000L,
                "muted" to 0xFF2B2B2BL,
                "line" to 0xFF000000L,
                "accent" to 0xFF4B0096L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFEDE0FFL,
                "secondary" to 0xFF005A73L,
                "danger" to 0xFFB00000L,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFB60000L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF000000L,
                "surface" to 0xFF0A0A0AL,
                "surface-2" to 0xFF1C1C1CL,
                "text" to 0xFFFFFFFFL,
                "muted" to 0xFFE0E0E0L,
                "line" to 0xFFFFFFFFL,
                "accent" to 0xFFFFD400L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF3D3500L,
                "secondary" to 0xFF7FE0FFL,
                "danger" to 0xFFFF6B6BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF5E5EL,
                "on-sos" to 0xFF000000L
            )
        ),
        "hannah" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFDDECEEL,
                "surface" to 0xFFF4F9FAL,
                "surface-2" to 0xFFC7DFE2L,
                "text" to 0xFF12292DL,
                "muted" to 0xFF4D676BL,
                "line" to 0xFFAACCD0L,
                "accent" to 0xFF25727BL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFC6E7EAL,
                "secondary" to 0xFF8C6D23L,
                "danger" to 0xFFB3261EL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFFC0392BL,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF182B2EL,
                "surface" to 0xFF1F373BL,
                "surface-2" to 0xFF2B484DL,
                "text" to 0xFFE6F3F4L,
                "muted" to 0xFF9DBCC0L,
                "line" to 0xFF395F64L,
                "accent" to 0xFF6CC5C9L,
                "on-accent" to 0xFF062226L,
                "accent-soft" to 0xFF1A454AL,
                "secondary" to 0xFFD9B45AL,
                "danger" to 0xFFEF7B7BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFE5534BL,
                "on-sos" to 0xFF000000L
            )
        )
    )

    /** Event colours as 0xAARRGGBB, by colour name, then scheme (light or dark). */
    val eventColors: Map<String, Map<String, Long>> = mapOf(
        "red" to mapOf("light" to 0xFFC62828L, "dark" to 0xFFF08080L),
        "orange" to mapOf("light" to 0xFFB34700L, "dark" to 0xFFF4A261L),
        "yellow" to mapOf("light" to 0xFF806400L, "dark" to 0xFFE8C547L),
        "green" to mapOf("light" to 0xFF2E7D32L, "dark" to 0xFF74D17FL),
        "teal" to mapOf("light" to 0xFF00796BL, "dark" to 0xFF4FD1C0L),
        "blue" to mapOf("light" to 0xFF1565C0L, "dark" to 0xFF6CB0F5L),
        "indigo" to mapOf("light" to 0xFF3F51B5L, "dark" to 0xFFA3ABF7L),
        "purple" to mapOf("light" to 0xFF7B1FA2L, "dark" to 0xFFD092F2L),
        "pink" to mapOf("light" to 0xFFC2185BL, "dark" to 0xFFF58AB4L),
        "brown" to mapOf("light" to 0xFF6D4C41L, "dark" to 0xFFCFA994L),
        "gray" to mapOf("light" to 0xFF5F6368L, "dark" to 0xFFB8BCC2L)
    )

    /** Sizes in dp or sp, by mode name then token name. */
    val modes: Map<String, Map<String, Int>> = mapOf(
        "standard" to mapOf("control-min" to 48, "font-title" to 28, "font-card" to 20, "font-body" to 16, "font-hint" to 14),
        "easy" to mapOf("control-min" to 56, "font-title" to 34, "font-card" to 26, "font-body" to 20, "font-hint" to 18)
    )

    /** Spacing steps in dp, keyed 1 to 5. */
    val space: Map<Int, Int> = mapOf(1 to 4, 2 to 8, 3 to 12, 4 to 16, 5 to 24)

    /** Corner radii in dp. */
    val radius: Map<String, Int> = mapOf("badge" to 8, "field" to 12, "card" to 18, "tile" to 22, "button" to 999)

    const val MEDIUM_BREAKPOINT = 600
    const val WIDE_BREAKPOINT = 960
    const val FEEDBACK_MS = 120
    const val PANEL_MS = 200
}
