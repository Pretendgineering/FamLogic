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
                "bg" to 0xFFF0ECF8L,
                "surface" to 0xFFFAF8FDL,
                "surface-2" to 0xFFE2DEE9L,
                "text" to 0xFF131314L,
                "muted" to 0xFF605E63L,
                "line" to 0xFFB4B1BAL,
                "accent" to 0xFF5B4A9EL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFDDD9ECL,
                "secondary" to 0xFF9C3F78L,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF262336L,
                "surface" to 0xFF353244L,
                "surface-2" to 0xFF444252L,
                "text" to 0xFFEEEDEFL,
                "muted" to 0xFFB1B0B7L,
                "line" to 0xFF5C5A68L,
                "accent" to 0xFFB3A0F0L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF453F5FL,
                "secondary" to 0xFFF0A0C8L,
                "danger" to 0xFFE27F86L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "forest" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFEEF2E6L,
                "surface" to 0xFFF9FAF6L,
                "surface-2" to 0xFFE0E3D8L,
                "text" to 0xFF131312L,
                "muted" to 0xFF5F615CL,
                "line" to 0xFFB2B5ACL,
                "accent" to 0xFF2F7A45L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFD5E3D6L,
                "secondary" to 0xFF9A6A12L,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF122016L,
                "surface" to 0xFF233026L,
                "surface-2" to 0xFF333F37L,
                "text" to 0xFFECEDECL,
                "muted" to 0xFFA3A9A5L,
                "line" to 0xFF4D5850L,
                "accent" to 0xFF6DC383L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF26442EL,
                "secondary" to 0xFFE0B25AL,
                "danger" to 0xFFDF737BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "ocean" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFE9F1F8L,
                "surface" to 0xFFF7FAFDL,
                "surface-2" to 0xFFDBE3E9L,
                "text" to 0xFF131314L,
                "muted" to 0xFF5D6063L,
                "line" to 0xFFAFB5BAL,
                "accent" to 0xFF1F5F96L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFD0DEEAL,
                "secondary" to 0xFF1C7F73L,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF15222EL,
                "surface" to 0xFF25313DL,
                "surface-2" to 0xFF36414BL,
                "text" to 0xFFECEDEEL,
                "muted" to 0xFFA7ACB0L,
                "line" to 0xFF505962L,
                "accent" to 0xFF78B4E6L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF2B4256L,
                "secondary" to 0xFF7FD6C0L,
                "danger" to 0xFFE07981L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "paper" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF6EFE2L,
                "surface" to 0xFFFCF9F5L,
                "surface-2" to 0xFFE7E1D4L,
                "text" to 0xFF141312L,
                "muted" to 0xFF62605AL,
                "line" to 0xFFB8B3AAL,
                "accent" to 0xFFA33A2EL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFECD7D1L,
                "secondary" to 0xFF7D6A2CL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF2A1F19L,
                "surface" to 0xFF392F29L,
                "surface-2" to 0xFF483E39L,
                "text" to 0xFFEEEDEDL,
                "muted" to 0xFFAEAAA8L,
                "line" to 0xFF5F5752L,
                "accent" to 0xFFE39A86L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF533A31L,
                "secondary" to 0xFFD2BB86L,
                "danger" to 0xFFE17B82L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "noir" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF2F2F2L,
                "surface" to 0xFFFAFAFAL,
                "surface-2" to 0xFFE3E3E3L,
                "text" to 0xFF131313L,
                "muted" to 0xFF5D5D5DL,
                "line" to 0xFFB5B5B5L,
                "accent" to 0xFF333333L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFD6D6D6L,
                "secondary" to 0xFF5A5A5AL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF0E0E0EL,
                "surface" to 0xFF1F1F1FL,
                "surface-2" to 0xFF303030L,
                "text" to 0xFFECECECL,
                "muted" to 0xFFA9A9A9L,
                "line" to 0xFF4A4A4AL,
                "accent" to 0xFFE6E6E6L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF3E3E3EL,
                "secondary" to 0xFFB0B0B0L,
                "danger" to 0xFFDA5D66L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "orange" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF6EFE6L,
                "surface" to 0xFFFCF9F6L,
                "surface-2" to 0xFFE7E1D8L,
                "text" to 0xFF141312L,
                "muted" to 0xFF62605CL,
                "line" to 0xFFB8B3ACL,
                "accent" to 0xFFB34700L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFEFD9CAL,
                "secondary" to 0xFF7A4A1AL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF1F1912L,
                "surface" to 0xFF2F2923L,
                "surface-2" to 0xFF3E3933L,
                "text" to 0xFFEDEDECL,
                "muted" to 0xFFA6A4A1L,
                "line" to 0xFF57524DL,
                "accent" to 0xFFFF9A1FL,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF503515L,
                "secondary" to 0xFFFFC069L,
                "danger" to 0xFFDE6F77L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "chill" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF6EEEEL,
                "surface" to 0xFFFCF9F9L,
                "surface-2" to 0xFFE7E0E0L,
                "text" to 0xFF141313L,
                "muted" to 0xFF5F5C5CL,
                "line" to 0xFFB8B2B2L,
                "accent" to 0xFFB0121CL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFEECFD1L,
                "secondary" to 0xFF5C5C5CL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF1C0F10L,
                "surface" to 0xFF2C2021L,
                "surface-2" to 0xFF3C3131L,
                "text" to 0xFFEDECECL,
                "muted" to 0xFFA49F9FL,
                "line" to 0xFF554B4CL,
                "accent" to 0xFFF15058L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF4B1A1DL,
                "secondary" to 0xFFB8B8B8L,
                "danger" to 0xFFDB636CL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "nightshift" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF7EDDCL,
                "surface" to 0xFFFCF9F3L,
                "surface-2" to 0xFFE8DFCFL,
                "text" to 0xFF141312L,
                "muted" to 0xFF635F58L,
                "line" to 0xFFB9B2A5L,
                "accent" to 0xFFA25900L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFECDCC7L,
                "secondary" to 0xFFA8482AL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF271B10L,
                "surface" to 0xFF362B21L,
                "surface-2" to 0xFF453B31L,
                "text" to 0xFFEEEDECL,
                "muted" to 0xFFB2AEAAL,
                "line" to 0xFF5D544CL,
                "accent" to 0xFFFFB84DL,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF573E1DL,
                "secondary" to 0xFFE8905FL,
                "danger" to 0xFFDF737BL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "gamer" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF4EAF6L,
                "surface" to 0xFFFBF8FCL,
                "surface-2" to 0xFFE5DCE7L,
                "text" to 0xFF141314L,
                "muted" to 0xFF605C60L,
                "line" to 0xFFB7B0B8L,
                "accent" to 0xFFA3107FL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFEBCEE6L,
                "secondary" to 0xFF00677FL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF1A0B1EL,
                "surface" to 0xFF2A1C2EL,
                "surface-2" to 0xFF3A2D3EL,
                "text" to 0xFFEDEBEDL,
                "muted" to 0xFFA39DA5L,
                "line" to 0xFF534856L,
                "accent" to 0xFFFF4FD8L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF4C1A47L,
                "secondary" to 0xFF35E8FFL,
                "danger" to 0xFFDB616AL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "couch" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFF8EFE6L,
                "surface" to 0xFFFDF9F6L,
                "surface-2" to 0xFFE9E1D8L,
                "text" to 0xFF141312L,
                "muted" to 0xFF63605CL,
                "line" to 0xFFBAB3ACL,
                "accent" to 0xFFA8506AL,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFEEDBDDL,
                "secondary" to 0xFF5F6E22L,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF2D2123L,
                "surface" to 0xFF3C3132L,
                "surface-2" to 0xFF4A4042L,
                "text" to 0xFFEEEDEDL,
                "muted" to 0xFFB5B1B2L,
                "line" to 0xFF62585AL,
                "accent" to 0xFFE8A9BAL,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF563F44L,
                "secondary" to 0xFFC2CD82L,
                "danger" to 0xFFE27F86L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "contrast" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFFFFFFFL,
                "surface" to 0xFFFFFFFFL,
                "surface-2" to 0xFFE0E0E0L,
                "text" to 0xFF141414L,
                "muted" to 0xFF444444L,
                "line" to 0xFF4D4D4DL,
                "accent" to 0xFF0B3D91L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFD3DCEBL,
                "secondary" to 0xFF5A0A7AL,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF000000L,
                "surface" to 0xFF000000L,
                "surface-2" to 0xFF1F1F1FL,
                "text" to 0xFFEBEBEBL,
                "muted" to 0xFFBCBCBCL,
                "line" to 0xFFB2B2B2L,
                "accent" to 0xFFFFD400L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF382F00L,
                "secondary" to 0xFF7FE0FFL,
                "danger" to 0xFFE0757DL,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
                "on-sos" to 0xFF000000L
            )
        ),
        "hannah" to mapOf(
            "light" to mapOf(
                "bg" to 0xFFE8F3F2L,
                "surface" to 0xFFF7FBFAL,
                "surface-2" to 0xFFDAE4E3L,
                "text" to 0xFF131313L,
                "muted" to 0xFF5D6161L,
                "line" to 0xFFAEB6B5L,
                "accent" to 0xFF176E72L,
                "on-accent" to 0xFFFFFFFFL,
                "accent-soft" to 0xFFCFE2E2L,
                "secondary" to 0xFF8A6A12L,
                "danger" to 0xFFA4262CL,
                "on-danger" to 0xFFFFFFFFL,
                "sos" to 0xFF8F1260L,
                "on-sos" to 0xFFFFFFFFL
            ),
            "dark" to mapOf(
                "bg" to 0xFF10262AL,
                "surface" to 0xFF213539L,
                "surface-2" to 0xFF314448L,
                "text" to 0xFFECEEEEL,
                "muted" to 0xFFA9B1B2L,
                "line" to 0xFF4C5C5FL,
                "accent" to 0xFF62C4C8L,
                "on-accent" to 0xFF000000L,
                "accent-soft" to 0xFF22494DL,
                "secondary" to 0xFFD8B358L,
                "danger" to 0xFFE17B82L,
                "on-danger" to 0xFF000000L,
                "sos" to 0xFFFF7AC6L,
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
