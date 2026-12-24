package org.famlogic.feature.gallery

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.SafetyPosition
import org.famlogic.core.cameras.CamerasModel
import org.famlogic.core.chat.ChatModel
import org.famlogic.core.kudos.KudosModel
import org.famlogic.core.map.HistoryModel
import org.famlogic.core.safety.SafeJourneyModel
import org.famlogic.core.safety.SafetyModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.cameras.CamerasCard
import org.famlogic.feature.cameras.FakeCameras
import org.famlogic.feature.cameras.cam
import org.famlogic.feature.chat.ChatCard
import org.famlogic.feature.chat.FakeChat
import org.famlogic.feature.kudos.FakeKudos
import org.famlogic.feature.kudos.KudosCard
import org.famlogic.feature.map.FakeHistory
import org.famlogic.feature.map.HistoryCard
import org.famlogic.feature.safety.FakeJourney
import org.famlogic.feature.safety.FakeSafety
import org.famlogic.feature.safety.SafeJourneyBlock
import org.famlogic.feature.safety.SafetyCard
import org.famlogic.feature.safety.journey
import org.famlogic.feature.safety.sosOf
import org.famlogic.feature.safety.watcher
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The screens built on 23 December, in each way a person may see them: phone, Easy Viewing, dark, and tablet. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35])
class SafetyGalleryTest {
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots/polish")
    private val scope = CoroutineScope(Dispatchers.Unconfined)
    private val names = mapOf("m-1" to "Ash Cedar", "m-2" to "Birch Cedar", "m-3" to "Cleo Lake", "m1" to "Ash Cedar", "m2" to "Birch Cedar")

    private data class Variant(val id: String, val qualifiers: String, val prefs: UiPrefs, val dark: Boolean, val fontScale: Float = 1f)
    private val variants = listOf(
        Variant("phone", "w390dp-h2400dp-xxhdpi", UiPrefs(), false),
        Variant("easy-phone", "w390dp-h2800dp-xxhdpi", UiPrefs(mode = UiMode.Easy), false),
        Variant("dark-phone", "w390dp-h2400dp-xxhdpi", UiPrefs(), true),
        Variant("tablet", "w800dp-h1600dp-xhdpi", UiPrefs(), false),
        Variant("large-text", "w390dp-h4200dp-xxhdpi", UiPrefs(), false, fontScale = 2f),
    )

    private fun gallery(screen: String, content: @Composable () -> Unit) {
        out.mkdirs()
        for (v in variants) {
            RuntimeEnvironment.setQualifiers(v.qualifiers)
            captureRoboImage(File(out, "$screen-${v.id}.png").path) {
                val d = androidx.compose.ui.platform.LocalDensity.current
                androidx.compose.runtime.CompositionLocalProvider(androidx.compose.ui.platform.LocalDensity provides androidx.compose.ui.unit.Density(d.density, v.fontScale)) {
                    FamTheme(v.prefs, systemDark = v.dark) { Column(Modifier.padding(16.dp)) { content() } }
                }
            }
        }
    }

    @Test fun chat() {
        val m = ChatModel({ FakeChat() }, scope, clock = { Instant.parse("2026-12-23T10:10:00Z") }).also { it.open("g1", "m1", false, false) }
        gallery("chat") { ChatCard(m) }
    }

    @Test fun kudos() {
        val m = KudosModel({ FakeKudos() }, scope).also { it.open("g1") }
        m.to("m-2"); m.note("Walked the dog"); m.stars(3)
        gallery("kudos") { KudosCard(m, "m-1", names, true) }
    }

    @Test fun safetyWithAnActiveSos() {
        val b = FakeSafety().also { it.sosList = listOf(sosOf("s1", "Ash Cedar", "m-1")) }
        val m = SafetyModel({ b }, scope, minute = { kotlinx.coroutines.awaitCancellation() }).also { it.open("g1", "m-1") }
        gallery("safety") { SafetyCard(m) }
    }

    @Test fun safeJourneySharing() {
        val pos = SafetyPosition(lat = org.famlogic.feature.map.LAT, lng = org.famlogic.feature.map.LNG, accuracyM = 12.0, at = "2026-12-23T08:10:00Z", live = true)
        val b = FakeJourney(listOf(journey("j1", true, watchers = listOf(watcher("m2", "Birch Cedar", "acknowledged")), watching = "watched").copy(shareLocation = true, position = pos)))
        val m = SafeJourneyModel({ b }, scope, zone = { java.time.ZoneId.of("UTC") }, minute = { kotlinx.coroutines.awaitCancellation() }).also { it.open("g1") }
        gallery("safe-journey") { SafeJourneyBlock(m, listOf(org.famlogic.core.api.models.Member("m2", "Birch Cedar", false, false, "adult", false))) }
    }

    @Test fun cameras() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true), cam("c2", "Garage", true, org.famlogic.core.api.models.Camera.Status.offline)))
        val m = CamerasModel({ b }, scope, now = { java.time.LocalTime.of(9, 5) }).also { it.open("g1", true) }
        gallery("cameras") { CamerasCard(m, true) }
    }

    @Test fun history() {
        val m = HistoryModel({ FakeHistory() }, scope, today = { java.time.LocalDate.of(2026, 12, 23) }).also { it.open("g1", "m1"); it.replay() }
        gallery("history") { HistoryCard(m, "m1", names) }
    }
}
