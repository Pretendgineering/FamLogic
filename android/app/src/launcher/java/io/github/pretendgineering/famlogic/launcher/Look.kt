package io.github.pretendgineering.famlogic.launcher

import androidx.compose.runtime.Composable
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import io.github.pretendgineering.famlogic.*

// The colors everything here is drawn in.

internal val DAY_BG = Color(0xFFF7F2E8)

internal val DAY_CARD = Color(0xFFFFFFFF)

internal val DAY_TEXT = Color(0xFF2A2638)

internal val NIGHT_BG = Color(0xFF15141F)

internal val NIGHT_CARD = Color(0xFF242233)

internal val NIGHT_TEXT = Color(0xFFECEAF4)

/** The board's colors right now. */
internal data class Look(val bg: Color, val card: Color, val ink: Color, val soft: Color, val accent: Color, val onAccent: Color = Color.White)

/** The message card's look (cream, whatever the time of day) and quiet time's (dark). */
internal val CREAM_LOOK = Look(Color(0xFFFFFBF2), Color(0xFFF1EBDD), Color(0xFF2A2638), Color(0xFF2A2638).copy(alpha = .65f), Color(0xFF5B4596))

internal val QUIET_LOOK = Look(Color(0xFF0E0D16), Color(0xFF1C1A29), Color(0xFFE6E1F5), Color(0xFF9A93B5), Color(0xFFB8A9E8), Color(0xFF1E1A2E))

/** A text box in [look]'s own colors: the app's theme may be light where the board is dark. */
@Composable
internal fun fieldColors(look: Look) = OutlinedTextFieldDefaults.colors(
    focusedTextColor = look.ink, unfocusedTextColor = look.ink, cursorColor = look.accent,
    focusedLabelColor = look.accent, unfocusedLabelColor = look.soft,
    focusedBorderColor = look.accent, unfocusedBorderColor = look.soft)
