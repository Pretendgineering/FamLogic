package org.famlogic.feature.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import org.famlogic.core.design.Tokens
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.ui.SchemePref
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.core.ui.isDark

/** View, Theme and Colors: the same three choices as the web client, with the same names and order. */
@Composable
fun AppearanceCard(prefs: UiPrefs, systemDark: Boolean, onChange: (UiPrefs) -> Unit) {
    FamCard(title = "Appearance") {
        FamText("Changes how things look on this device. It never changes what anyone is allowed to do.", color = Fam.colors.muted, style = FamTextStyle.Hint)
        Section("View") {
            FamChoice("Standard", prefs.mode == UiMode.Standard, { onChange(prefs.copy(mode = UiMode.Standard)) })
            FamChoice("Easy Viewing", prefs.mode == UiMode.Easy, { onChange(prefs.copy(mode = UiMode.Easy)) }, hint = "Larger text and bigger buttons")
        }
        Section("Colors") {
            for (s in SchemePref.entries) FamChoice(s.label, prefs.scheme == s, { onChange(prefs.copy(scheme = s)) })
        }
        Section("Theme") {
            val scheme = if (prefs.scheme.isDark(systemDark)) "dark" else "light"
            for ((id, name, _) in Tokens.themeNames) {
                val colours = Tokens.themes.getValue(id).getValue(scheme)
                FamChoice(name, prefs.theme == id, { onChange(prefs.copy(theme = id)) }, leading = { Swatch(colours) })
            }
        }
    }
}

@Composable
private fun Section(title: String, content: @Composable () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText(title, style = FamTextStyle.Body, color = Fam.colors.muted)
        content()
    }
}

/** A theme's own background and accent, so the choice can be seen before it is made. */
@Composable
private fun Swatch(colours: Map<String, Long>) {
    Box(
        Modifier.size(32.dp).background(Color(colours.getValue("bg")), CircleShape).border(2.dp, Color(colours.getValue("line")), CircleShape),
        contentAlignment = androidx.compose.ui.Alignment.Center,
    ) { Box(Modifier.size(14.dp).background(Color(colours.getValue("accent")), CircleShape)) }
}
