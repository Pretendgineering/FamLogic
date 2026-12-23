package org.famlogic.feature.maintenance

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performTextInput
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.AddMaintenanceReadingRequest
import org.famlogic.core.api.models.CreateMaintenanceAssetRequest
import org.famlogic.core.api.models.CreateMaintenanceRuleRequest
import org.famlogic.core.api.models.LogMaintenanceServiceRequest
import org.famlogic.core.api.models.MaintenanceAsset
import org.famlogic.core.api.models.MaintenanceAssetDetail
import org.famlogic.core.api.models.MaintenanceCost
import org.famlogic.core.api.models.MaintenanceDue
import org.famlogic.core.api.models.MaintenanceEntry
import org.famlogic.core.api.models.MaintenanceMeter
import org.famlogic.core.api.models.MaintenanceMeterInput
import org.famlogic.core.api.models.MaintenanceRule
import org.famlogic.core.api.models.MaintenanceSpend
import org.famlogic.core.maintenance.MaintenanceBackend
import org.famlogic.core.maintenance.MaintenanceForm
import org.famlogic.core.maintenance.MaintenanceModel
import org.famlogic.core.maintenance.MaintenanceWords
import org.famlogic.core.maintenance.NoMaintenanceBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val car = MaintenanceAsset("a1", 1, MaintenanceAsset.Kind.vehicle, "Cedar family car", "Driveway", "", emptyList(), listOf(MaintenanceMeter("mt1", "Odometer", MaintenanceMeter.Unit.km)), false)
private val boiler = MaintenanceAsset("a2", 1, MaintenanceAsset.Kind.appliance, "Boiler", "Cellar", "", emptyList(), emptyList(), false)

class FakeMaintenance(var costsVisible: Boolean = true, var offline: Boolean = false) : MaintenanceBackend by NoMaintenanceBackend {
    val log = mutableListOf<String>()
    val features = mutableListOf(
        org.famlogic.core.api.models.HomeFeature("gutters", "Gutters", false, emptyList()),
        org.famlogic.core.api.models.HomeFeature("smoke", "Smoke alarms", true, emptyList()),
    )
    val renewals = mutableListOf(org.famlogic.core.api.models.MaintenanceRenewal("rn1", 1, "a1", org.famlogic.core.api.models.MaintenanceRenewal.Kind.insurance, "Car insurance", "2027-03-01", 30, "", "", emptyList()))
    val documents = mutableListOf(org.famlogic.core.api.models.MaintenanceDocument("d1", 1, listOf("a1"), "Owner manual", org.famlogic.core.api.models.MaintenanceDocument.Category.manual, emptyList(), "https://example.test/manual", "", "", false))
    val bins = mutableListOf(org.famlogic.core.api.models.BinDay("bd1", 2, "a3", "Recycling", "2026-12-24", 2, "c1", "ev1", 360))
    override suspend fun binDays(groupId: String, assetId: String) = if (assetId == "a3") bins.toList() else emptyList()
    override suspend fun calendarChoices(groupId: String) = listOf(org.famlogic.core.maintenance.CalendarChoice("c1", "Family"), org.famlogic.core.maintenance.CalendarChoice("c2", "Mira's own"))
    override suspend fun addBinDay(groupId: String, assetId: String, request: org.famlogic.core.api.models.AddBinDayRequest) { log += "bin ${request.name} ${request.start} every=${request.everyWeeks} cal=${request.calendar} reminder=${request.reminderMinutes}" }
    override suspend fun retireBinDay(groupId: String, assetId: String, binDay: org.famlogic.core.api.models.BinDay) { log += "stop ${binDay.id} rev=${binDay.revision}"; bins.removeAll { it.id == binDay.id } }
    var fuelAllowed = true
    var fuelLog = org.famlogic.core.api.models.FuelLog(
        listOf(org.famlogic.core.api.models.FillUp("f1", 1, "a1", "2026-12-20", "mt1", 41500.0, 42.0, org.famlogic.core.api.models.FillUp.Unit.l, 6500, "USD", true, "")),
        listOf(org.famlogic.core.api.models.FuelInterval("2026-12-01", "2026-12-20", 540.0, org.famlogic.core.api.models.FuelInterval.Unit.km, 44.3, 2, 8.2)),
        "",
    )
    override suspend fun fuel(groupId: String, assetId: String) = if (fuelAllowed && assetId == "a1") fuelLog else null
    override suspend fun logFill(groupId: String, assetId: String, request: org.famlogic.core.api.models.LogFillUpRequest) { log += "fill ${request.quantity} ${request.unit.value} reading=${request.reading} meter=${request.meter} cents=${request.totalCents} full=${request.full}" }
    var cardOffline = false
    var cardAllowed = true
    var cardRevision = 3
    var cardFields = mutableListOf(
        org.famlogic.core.api.models.VehicleCardField("f1", "Insurer", "Cedar Mutual", false, true, true),
        org.famlogic.core.api.models.VehicleCardField("f2", "VIN", "1HGCM82633A004352", true, true, true),
        org.famlogic.core.api.models.VehicleCardField("f3", "Tyre pressure", "2.4 bar", false, false, true),
    )
    override suspend fun card(groupId: String, assetId: String): org.famlogic.core.api.models.VehicleCard? {
        if (cardOffline) throw ShellProblem("Cannot reach the server.", offline = true)
        return if (cardAllowed) org.famlogic.core.api.models.VehicleCard(cardRevision, assetId, cardFields.toList()) else null
    }
    override suspend fun saveCard(groupId: String, assetId: String, baseRevision: Int, fields: List<org.famlogic.core.api.models.VehicleCardField>): org.famlogic.core.api.models.VehicleCard {
        log += "card rev=$baseRevision ${fields.map { it.label }}"
        cardFields = fields.toMutableList(); cardRevision++
        return org.famlogic.core.api.models.VehicleCard(cardRevision, assetId, fields)
    }
    override suspend fun renewals(groupId: String, assetId: String) = renewals.toList()
    override suspend fun addRenewal(groupId: String, assetId: String, request: org.famlogic.core.api.models.AddMaintenanceRenewalRequest) { log += "renewal ${request.kind.value} ${request.title} ${request.expires}" }
    override suspend fun changeRule(groupId: String, assetId: String, ruleId: String, request: org.famlogic.core.api.models.ChangeMaintenanceRuleRequest) { log += "change $ruleId rev=${request.baseRevision} days=${request.everyDays} use=${request.everyMeter} from ${request.effectiveFrom}${request.seasonFrom?.let { " season=$it..${request.seasonTo}" } ?: ""}" }
    override suspend fun renew(groupId: String, assetId: String, renewalId: String, request: org.famlogic.core.api.models.RenewMaintenanceRenewalRequest) { log += "renew $renewalId rev=${request.baseRevision} ${request.expires}" }
    override suspend fun documents(groupId: String, assetId: String, query: String) = documents.filter { query.isBlank() || it.title.contains(query, true) }.also { if (query.isNotBlank()) log += "documents q=$query" }
    override suspend fun addDocument(groupId: String, assetId: String, request: org.famlogic.core.api.models.AddMaintenanceDocumentRequest) { log += "document ${request.category?.value} ${request.title} ${request.url}" }
    override suspend fun homeFeatures(groupId: String, assetId: String) = features.toList()
    override suspend fun setHomeFeature(groupId: String, assetId: String, featureId: String, ticked: Boolean, changeId: String): List<org.famlogic.core.api.models.HomeFeature> {
        log += "tick $featureId $ticked"
        features.replaceAll { if (it.id == featureId) it.copy(ticked = ticked) else it }
        return features.toList()
    }
    var assets = mutableListOf(car, boiler)
    val gone = mutableListOf<MaintenanceAsset>()
    override suspend fun archived(groupId: String): List<MaintenanceAsset> = gone.toList()
    override suspend fun setArchived(groupId: String, asset: MaintenanceAsset, archived: Boolean) {
        log += "archive ${asset.id} $archived"
        if (archived) { assets.removeAll { it.id == asset.id }; gone += asset.copy(archived = true) } else { gone.removeAll { it.id == asset.id }; assets += asset.copy(archived = false) }
    }
    override suspend fun assets(groupId: String): List<MaintenanceAsset> {
        if (offline) throw ShellProblem("Cannot reach the server.", offline = true)
        return assets.toList()
    }
    override suspend fun detail(groupId: String, assetId: String): MaintenanceAssetDetail {
        val a = assets.first { it.id == assetId }
        val rule = MaintenanceRule(id = "r1", revision = 1, asset = a.id, title = "Oil change", everyDays = 0, meter = "mt1", everyMeter = 10000.0, leadDays = 0, leadMeter = 0.0, enabled = true, assignees = emptyList(), effectiveFrom = "", effectiveUntil = "", replaces = "")
        val due = if (a.id == "a1") listOf(
            MaintenanceDue(rule, overdue = false, soon = true, dueOn = null, remaining = 800.0),
            MaintenanceDue(MaintenanceRule(id = "r2", revision = 1, asset = a.id, title = "MOT", everyDays = 365, meter = "", everyMeter = 0.0, leadDays = 0, leadMeter = 0.0, enabled = true, assignees = emptyList(), effectiveFrom = "", effectiveUntil = "", replaces = ""), overdue = true, soon = false, dueOn = "2026-12-01"),
        ) else emptyList()
        val history = if (a.id == "a1") listOf(MaintenanceEntry("e1", a.id, "r1", MaintenanceEntry.State.done, "New tyres", "2026-11-02", "", "mt1", 41200.0, MaintenanceCost("c1", 24000, "USD", MaintenanceCost.Kind.actual, ""))) else emptyList()
        return MaintenanceAssetDetail(a, emptyList(), history, due, MaintenanceSpend(costsVisible, if (costsVisible && a.id == "a1") mapOf("USD" to 24000L) else emptyMap()))
    }
    override suspend fun addAsset(groupId: String, kind: CreateMaintenanceAssetRequest.Kind, name: String, location: String, meter: MaintenanceMeterInput?): MaintenanceAsset {
        log += "asset ${kind.value} $name $location ${meter?.name}"
        return MaintenanceAsset("a9", 1, MaintenanceAsset.Kind.valueOf(kind.value), name, location, "", emptyList(), emptyList(), false).also { assets += it }
    }
    override suspend fun editAsset(groupId: String, asset: MaintenanceAsset, name: String, location: String, parent: String): MaintenanceAsset {
        log += "edit ${asset.id} rev=${asset.revision} $name | $location | parent=$parent"
        return asset.copy(name = name, location = location, parent = parent, revision = asset.revision + 1).also { saved -> assets = assets.map { if (it.id == saved.id) saved else it }.toMutableList() }
    }
    override suspend fun library(groupId: String, query: String): List<org.famlogic.core.api.models.MaintenanceDocument> { log += "library '$query'"; return documents.filter { query.isBlank() || it.title.contains(query, ignoreCase = true) } }
    override suspend fun logService(groupId: String, assetId: String, request: LogMaintenanceServiceRequest) { log += "service ${request.title} cost=${request.cost?.cents}${request.cost?.kind?.value} reading=${request.reading}" }
    override suspend fun addReading(groupId: String, assetId: String, request: AddMaintenanceReadingRequest) { log += "reading ${request.value} baseline=${request.baseline}" }
    override suspend fun addRule(groupId: String, assetId: String, request: CreateMaintenanceRuleRequest) { log += "rule ${request.title} days=${request.everyDays} meter=${request.everyMeter}${request.seasonFrom?.let { " season=$it..${request.seasonTo}" } ?: ""}" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class MaintenanceTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: MaintenanceBackend) = MaintenanceModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }

    @Test fun wordsMatchTheWeb() {
        val d = FakeMaintenance()
        val detail = kotlinx.coroutines.runBlocking { d.detail("g1", "a1") }
        assertEquals("Oil change: 800 km left", MaintenanceWords.dueLine(detail.due[0], detail.asset.meters))
        assertEquals("MOT: was due 2026-12-01", MaintenanceWords.dueLine(detail.due[1], detail.asset.meters))
        assertEquals("2026-11-02 \u00b7 New tyres \u00b7 240.00 USD", MaintenanceWords.historyLine(detail.history[0]))
        assertEquals("Spent: 240.00 USD", MaintenanceWords.spend(detail))
        assertEquals("Vehicle \u00b7 Driveway", MaintenanceWords.assetLine(car))
    }

    @Test fun addAnAssetIsOfferedOnlyWhenTheMaintenanceRuleAllowsIt() {
        val m = model(FakeMaintenance())
        rule.setContent { androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.shell.LocalMay provides { area, action -> !(area == "maintenance" && action == "create_shared") }) { FamTheme(UiPrefs()) { MaintenanceCard(m) } } }
        rule.waitForIdle()
        rule.onNodeWithText("Cedar family car").assertExists()
        rule.onAllNodesWithText("Add an asset").assertCountEquals(0)
    }

    @Test fun anAssetOpensShowingWhatIsDueAndDone() {
        val m = model(FakeMaintenance())
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Oil change: 800 km left").assertExists()
        rule.onNodeWithText("MOT: was due 2026-12-01").assertExists()
        rule.onNodeWithText("2026-11-02 \u00b7 New tyres \u00b7 240.00 USD").assertExists()
        rule.onNodeWithText("Record a reading").assertExists()
        rule.onNodeWithText("All assets").performClick()
        rule.onNodeWithText("Boiler").assertExists()
    }

    @Test fun anAssetIsRenamedAndMovedBetweenHomes() {
        val b = FakeMaintenance()
        b.assets += MaintenanceAsset("h1", 1, MaintenanceAsset.Kind.home, "Lake house", "", "", emptyList(), emptyList(), false)
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithContentDescription("Change Cedar family car").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Which home").assertExists()
        rule.onNodeWithText("Lake house").performClick()
        rule.onNodeWithContentDescription("Name").performTextReplacement("Family car")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("edit a1 rev=1 Family car | Driveway | parent=h1", b.log.last())
        rule.onNodeWithText("Its history, schedules and documents stay with it.").assertDoesNotExist()
    }

    @Test fun theDocumentLibrarySearchesAcrossAllAssets() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.waitForIdle()
        rule.onNodeWithText("All documents").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Owner manual (manual) \u00b7 Cedar family car").assertExists()
        rule.onNodeWithContentDescription("Search all documents").performTextInput("zzz")
        rule.onNodeWithContentDescription("Search all documents now").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("No documents match.").assertExists()
        assertEquals("library 'zzz'", b.log.last())
        rule.onNodeWithText("Close documents").performClick()
        rule.onNodeWithText("No documents match.").assertDoesNotExist()
    }

    @Test fun aScheduleChangesFromADateAndShowsWhenItStarts() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithContentDescription("Change schedule of MOT").performClick()
        rule.onNodeWithContentDescription("Every how many days").performTextReplacement("180")
        rule.onNodeWithContentDescription("Starts on").performTextReplacement("2027-01-15")
        m.save()
        assertTrue(b.log.contains("change r2 rev=1 days=180 use=null from 2027-01-15 season=..")) // both ends empty: the rule stays all year
        val later = detailRule(effectiveFrom = "2027-01-15")
        assertEquals("MOT: due 2027-01-15 (starts 2027-01-15)", MaintenanceWords.dueLine(MaintenanceDue(later, overdue = false, soon = false, dueOn = "2027-01-15"), emptyList(), today = "2026-12-22"))
        val old = detailRule(effectiveUntil = "2027-01-14")
        assertEquals("MOT: due 2027-01-14 (until 2027-01-14)", MaintenanceWords.dueLine(MaintenanceDue(old, overdue = false, soon = false, dueOn = "2027-01-14"), emptyList(), today = "2026-12-22"))
    }

    private fun detailRule(effectiveFrom: String = "", effectiveUntil: String = "") =
        MaintenanceRule(id = "r3", revision = 1, asset = "a1", title = "MOT", everyDays = 180, meter = "", everyMeter = 0.0, leadDays = 0, leadMeter = 0.0, enabled = true, assignees = emptyList(), effectiveFrom = effectiveFrom, effectiveUntil = effectiveUntil, replaces = "")

    @Test fun tickingWhatTheHomeHasPlansItsUpkeep() {
        val b = FakeMaintenance()
        b.assets.add(MaintenanceAsset("a3", 1, MaintenanceAsset.Kind.home, "The house", "", "", emptyList(), emptyList(), false))
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("The house").performClick()
        rule.onNodeWithText("What the home has").assertExists()
        rule.onNodeWithContentDescription("Gutters").performClick()
        assertEquals(listOf("tick gutters true"), b.log)
        assertTrue(m.state.value.features.first { it.id == "gutters" }.ticked)
    }

    @Test fun expiringThingsAndDocumentsShowAndCanBeAdded() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Car insurance: 2027-03-01").assertExists()
        rule.onNodeWithText("Owner manual (manual)").assertExists()
        rule.onNodeWithContentDescription("Renew Car insurance").performClick()
        rule.onNodeWithContentDescription("New expiry").performTextReplacement("2028-03-01")
        rule.onNodeWithText("Renew", useUnmergedTree = true).assertExists()
        m.save()
        assertTrue(b.log.contains("renew rn1 rev=1 2028-03-01"))
        m.startRenewal()
        m.edit(MaintenanceForm.Renewal(title = "MOT", expires = "2027-05-01"))
        m.save()
        assertTrue(b.log.contains("renewal registration MOT 2027-05-01"))
        m.startDocument()
        assertFalse(m.canSave(m.state.value.form))
        m.edit(MaintenanceForm.Document(title = "Warranty", url = "https://example.test/w"))
        m.save()
        assertTrue(b.log.contains("document manual Warranty https://example.test/w"))
        m.typeDocQuery("manual")
        m.searchDocuments()
        assertEquals(listOf("Owner manual"), m.state.value.documents.map { it.title })
    }

    @Test fun theDriverCardShowsEditsAndKeepsOnCardLinesForOffline() {
        val b = FakeMaintenance()
        val held = org.famlogic.core.maintenance.InMemoryHeldCards()
        val m = MaintenanceModel({ b }, CoroutineScope(Dispatchers.Unconfined), held = held).also { it.open("g1") }
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Insurer: Cedar Mutual").assertExists()
        rule.onNodeWithText("VIN: 1HGCM82633A004352 (private)").assertExists()
        // Only lines on the card and not private are kept on the device.
        assertEquals(listOf(org.famlogic.core.maintenance.HeldLine("Insurer", "Cedar Mutual")), held.get("a1"))
        m.startCard()
        m.cardLines { it + org.famlogic.core.api.models.VehicleCardField("", "Spare key", "Hall drawer", false, true, true) }
        m.save()
        assertEquals(listOf("card rev=3 [Insurer, VIN, Tyre pressure, Spare key]"), b.log.filter { it.startsWith("card") })
        assertEquals(4, m.state.value.card?.revision)
    }

    @Test fun offlineTheHeldCardIsShownAndCannotBeEdited() {
        val b = FakeMaintenance()
        val held = org.famlogic.core.maintenance.InMemoryHeldCards()
        held.put("a1", listOf(org.famlogic.core.maintenance.HeldLine("Insurer", "Cedar Mutual")))
        b.cardOffline = true
        val m = MaintenanceModel({ b }, CoroutineScope(Dispatchers.Unconfined), held = held).also { it.open("g1") }
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Held on this device. Shown as last saved.").assertExists()
        rule.onNodeWithText("Insurer: Cedar Mutual").assertExists()
        rule.onNodeWithText("Edit the card").assertDoesNotExist()
    }

    @Test fun fuelAndMileageShowsEconomyAndLogsAFill() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("2026-12-01 to 2026-12-20: 28.7 mpg (US), 8.2 L/100 km over 540 km (2 fills)").assertExists()
        rule.onNodeWithText("Last fill: 2026-12-20, 42 L").assertExists()
        m.startFill()
        assertFalse(m.canSave(m.state.value.form))
        m.edit(MaintenanceForm.Fill(quantity = "38.5", reading = "41900", total = "61.20", full = false))
        assertTrue(m.canSave(m.state.value.form))
        m.save()
        assertTrue(b.log.contains("fill 38.5 l reading=41900.0 meter=mt1 cents=6120 full=false"))
    }

    @Test fun collectionDaysAreListedAddedAndStopped() {
        val b = FakeMaintenance()
        b.assets.add(MaintenanceAsset("a3", 1, MaintenanceAsset.Kind.home, "The house", "", "", emptyList(), emptyList(), false))
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("The house").performClick()
        rule.onNodeWithText("Recycling: every 2 weeks, next 2026-12-24").assertExists()
        m.startBinDay()
        assertEquals("c1", (m.state.value.form as MaintenanceForm.Bin).calendar)
        assertFalse(m.canSave(m.state.value.form))
        m.edit(MaintenanceForm.Bin(name = "Trash", start = "2026-12-23", everyWeeks = 1, calendar = "c1", reminderMinutes = 720))
        m.save()
        assertTrue(b.log.contains("bin Trash 2026-12-23 every=1 cal=c1 reminder=720"))
        m.stopBinDay(b.bins.first())
        assertTrue(b.log.contains("stop bd1 rev=2"))
        rule.onNodeWithText("Recycling: every 2 weeks, next 2026-12-24").assertDoesNotExist()
    }

    @Test fun noFuelPermissionShowsNoFuelSection() {
        val m = model(FakeMaintenance().also { it.fuelAllowed = false })
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Fuel and mileage").assertDoesNotExist()
    }

    @Test fun noCardPermissionShowsNoCard() {
        val b = FakeMaintenance().also { it.cardAllowed = false }
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Driver card and glovebox sheet").assertDoesNotExist()
    }

    @Test fun aVehicleHasNoHomeList() {
        val m = model(FakeMaintenance())
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("What the home has").assertDoesNotExist()
    }

    @Test fun anAssetWithoutAMeterOffersNoReading() {
        val m = model(FakeMaintenance())
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Boiler").performClick()
        rule.onNodeWithText("Nothing planned yet.").assertExists()
        rule.onNodeWithText("No service logged yet.").assertExists()
        assertTrue(rule.onAllNodesWithTextCount("Record a reading") == 0)
    }

    @Test fun addingAnAsset() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Add an asset").performClick()
        assertFalse(m.canSave(m.state.value.form))
        rule.onNodeWithContentDescription("Name").performTextInput("Garden shed")
        rule.onNodeWithText("Add").performClick()
        assertEquals(listOf("asset home Garden shed  null"), b.log)
        rule.onNodeWithText("Garden shed").assertExists()
    }

    @Test fun loggingAServiceWithACost() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Log a service").performClick()
        rule.onNodeWithContentDescription("What was done").performTextInput("Brake pads")
        rule.onNodeWithContentDescription("Cost").performTextInput("12.50")
        rule.onNodeWithText("estimate").performClick()
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("service Brake pads cost=1250estimate reading=null"), b.log)
    }

    @Test fun costsAreNotOfferedToSomeoneWhoCannotSeeThem() {
        val m = model(FakeMaintenance(costsVisible = false))
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Log a service").performClick()
        assertTrue(rule.onAllNodesWithTextCount("Cost") == 0)
    }

    @Test fun aRuleNeedsDaysOrUse() {
        val m = model(FakeMaintenance())
        m.edit(MaintenanceForm.Rule(title = "Filter"))
        assertFalse(m.canSave(m.state.value.form))
        m.edit(MaintenanceForm.Rule(title = "Filter", everyDays = "90"))
        assertTrue(m.canSave(m.state.value.form))
        m.edit(MaintenanceForm.Rule(title = "Filter", meterId = "mt1", everyMeter = "5000"))
        assertTrue(m.canSave(m.state.value.form))
    }

    @Test fun planningAJobAndRecordingAReading() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Plan a job").performClick()
        rule.onNodeWithContentDescription("Job (oil change, filter, service)").performTextInput("Air filter")
        rule.onNodeWithContentDescription("Every how many days").performTextInput("180")
        rule.onNodeWithText("Save").performClick()
        rule.onNodeWithText("Record a reading").performClick()
        rule.onNodeWithContentDescription("Reading").performTextInput("41800")
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("rule Air filter days=180 meter=null", "reading 41800.0 baseline=null"), b.log)
    }

    @Test fun anAssetCanBeArchivedAndBroughtBack() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Boiler", substring = true).performClick()
        rule.onNodeWithContentDescription("Change Boiler").performClick()
        rule.onNodeWithContentDescription("Archive Boiler").performClick()
        rule.waitForIdle()
        assertEquals(listOf("archive a2 true"), b.log)
        rule.onNodeWithText("Archived (1)").performClick()
        rule.onNodeWithContentDescription("Bring back Boiler").performClick()
        rule.waitForIdle()
        assertEquals("archive a2 false", b.log.last())
        rule.onNodeWithText("Archived (1)").assertDoesNotExist()
    }

    @Test fun aJobCanBelongToPartOfTheYearAndSaysSo() {
        val b = FakeMaintenance()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cedar family car").performClick()
        rule.onNodeWithText("Plan a job").performClick()
        rule.onNodeWithContentDescription("Job (oil change, filter, service)").performTextInput("Winter tyres")
        rule.onNodeWithContentDescription("Every how many days").performTextInput("365")
        rule.onNodeWithText("From October", substring = true).performClick()
        rule.onNodeWithText("Until November", substring = true).performClick()
        rule.onNodeWithContentDescription("Until day").performTextReplacement("30")
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("rule Winter tyres days=365 meter=null season=10-01..11-30"), b.log)
        val seasonal = detailRule().copy(seasonFrom = "10-01", seasonTo = "11-30")
        assertEquals("MOT: due 2027-10-01 (only 1 Oct to 30 Nov)", MaintenanceWords.dueLine(MaintenanceDue(seasonal, overdue = false, soon = false, dueOn = "2027-10-01"), emptyList(), today = "2026-12-22"))
    }

    @Test fun oneEndOfASeasonAloneCannotBeSaved() {
        val m = model(FakeMaintenance())
        assertEquals(false, m.canSave(MaintenanceForm.Rule(title = "x", everyDays = "30", seasonFrom = "10-01")))
        assertEquals(true, m.canSave(MaintenanceForm.Rule(title = "x", everyDays = "30", seasonFrom = "10-01", seasonTo = "11-30")))
        assertEquals(true, m.canSave(MaintenanceForm.Rule(title = "x", everyDays = "30")))
        assertEquals("1 Oct", org.famlogic.core.ui.SeasonWords.text("10-01"))
        assertEquals("10-29", org.famlogic.core.ui.SeasonWords.value(10, 29))
        assertEquals("02-29", org.famlogic.core.ui.SeasonWords.value(2, 31))
    }

    @Test fun aFailedLoadSaysSoAndOffersNoFalseEmptyState() {
        val m = model(FakeMaintenance(offline = true))
        rule.setContent { FamTheme(UiPrefs()) { MaintenanceCard(m) } }
        rule.onNodeWithText("Cannot reach the server.").assertExists()
    }

    private fun androidx.compose.ui.test.junit4.ComposeContentTestRule.onAllNodesWithTextCount(t: String) =
        onAllNodesWithText(t, substring = true).fetchSemanticsNodes().size
}
