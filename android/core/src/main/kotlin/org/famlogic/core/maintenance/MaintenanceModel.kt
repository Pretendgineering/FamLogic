package org.famlogic.core.maintenance

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.CalendarApi
import org.famlogic.core.api.apis.MaintenanceApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AddMaintenanceReadingRequest
import org.famlogic.core.api.models.CreateMaintenanceAssetRequest
import org.famlogic.core.api.models.CreateMaintenanceRuleRequest
import org.famlogic.core.api.models.AddBinDayRequest
import org.famlogic.core.api.models.BinDay
import org.famlogic.core.api.models.RetireBinDayRequest
import org.famlogic.core.api.models.FuelLog
import org.famlogic.core.api.models.FuelInterval
import org.famlogic.core.api.models.HomeFeature
import org.famlogic.core.api.models.LogFillUpRequest
import org.famlogic.core.api.models.SaveVehicleCardRequest
import org.famlogic.core.api.models.VehicleCard
import org.famlogic.core.api.models.VehicleCardField
import org.famlogic.core.api.models.MaintenanceDocument
import org.famlogic.core.api.models.MaintenanceRenewal
import org.famlogic.core.api.models.AddMaintenanceDocumentRequest
import org.famlogic.core.api.models.RenewMaintenanceRenewalRequest
import org.famlogic.core.api.models.AddMaintenanceRenewalRequest
import org.famlogic.core.api.models.LogMaintenanceServiceRequest
import org.famlogic.core.api.models.SetHomeFeatureRequest
import org.famlogic.core.api.models.MaintenanceAsset
import org.famlogic.core.api.models.MaintenanceAssetDetail
import org.famlogic.core.api.models.MaintenanceCostInput
import org.famlogic.core.api.models.MaintenanceDue
import org.famlogic.core.api.models.MaintenanceMeter
import org.famlogic.core.api.models.MaintenanceMeterInput
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** The same words as web/src/maintenance/Maintenance.svelte. */
object MaintenanceWords {
    /** "Trash: every 2 weeks, next 2026-12-24". */
    fun binLine(b: BinDay) = "${b.name}: ${if (b.everyWeeks == 1) "every week" else "every ${b.everyWeeks} weeks"}, next ${b.start}"

    /** "12 Dec to 20 Dec: 8.2 L/100 km over 540 km (2 fills)", with US mpg where the rate is per distance, as the web. */
    fun fuelLine(iv: FuelInterval): String {
        val mpg = if (iv.unit == FuelInterval.Unit.km && iv.rate > 0) String.format(java.util.Locale.US, "%.1f mpg (US), ", 235.215 / iv.rate) else ""
        val per = if (iv.unit == FuelInterval.Unit.h) "h" else "100 km"
        return "${iv.from} to ${iv.to}: $mpg${String.format(java.util.Locale.US, "%.1f", iv.rate)} L/$per over ${String.format(java.util.Locale.US, "%.0f", iv.distance)} ${iv.unit.value} (${iv.fills} fill${if (iv.fills == 1) "" else "s"})"
    }

    fun lastFill(log: FuelLog): String? {
        val f = log.fills.lastOrNull() ?: return null
        val unit = when (f.unit) { org.famlogic.core.api.models.FillUp.Unit.l -> "L"; org.famlogic.core.api.models.FillUp.Unit.gal_us -> "US gal"; else -> "UK gal" }
        return "Last fill: ${f.date}, ${org.famlogic.core.recipes.RecipeWords.amount(f.quantity)} $unit" + if (f.full) "" else " (partial)"
    }

    fun kind(k: MaintenanceAsset.Kind) = when (k) {
        MaintenanceAsset.Kind.home -> "Home"
        MaintenanceAsset.Kind.vehicle -> "Vehicle"
        MaintenanceAsset.Kind.appliance -> "Appliance"
        MaintenanceAsset.Kind.other -> "Other"
    }

    fun unitLabel(u: MaintenanceMeterInput.Unit) = when (u) {
        MaintenanceMeterInput.Unit.km -> "Kilometres"
        MaintenanceMeterInput.Unit.mi -> "Miles"
        MaintenanceMeterInput.Unit.h -> "Hours"
    }

    fun assetLine(a: MaintenanceAsset) = kind(a.kind) + if (a.location.isNotEmpty()) " \u00b7 ${a.location}" else ""

    fun money(cents: Long, currency: String): String = String.format(java.util.Locale.US, "%.2f %s", cents / 100.0, currency)

    fun number(v: Double): String = if (v == Math.floor(v)) v.toLong().toString() else v.toString()

    private fun unitOf(meters: List<MaintenanceMeter>, id: String) = meters.firstOrNull { it.id == id }?.unit?.value ?: ""

    fun dueLine(d: MaintenanceDue, meters: List<MaintenanceMeter>, today: String = java.time.LocalDate.now().toString()): String {
        val parts = mutableListOf<String>()
        d.dueOn?.let { parts += (if (d.overdue) "was due " else "due ") + it }
        d.remaining?.let {
            val u = unitOf(meters, d.rule.meter)
            parts += if (it < 0) "${number(-it)} $u over" else "${number(it)} $u left"
        }
        // A schedule change from a date shows when it starts, and an old rule when it ends.
        var line = d.rule.title + ": " + parts.joinToString(", ")
        if (d.rule.effectiveFrom.isNotEmpty() && d.rule.effectiveFrom > today) line += " (starts ${d.rule.effectiveFrom})"
        if (d.rule.effectiveUntil.isNotEmpty()) line += " (until ${d.rule.effectiveUntil})"
        if (!d.rule.seasonFrom.isNullOrEmpty() && !d.rule.seasonTo.isNullOrEmpty()) line += " (${org.famlogic.core.ui.SeasonWords.range(d.rule.seasonFrom!!, d.rule.seasonTo!!)})"
        return line
    }

    fun historyLine(e: org.famlogic.core.api.models.MaintenanceEntry): String {
        var s = "${e.date} \u00b7 ${e.title}"
        if (e.state == org.famlogic.core.api.models.MaintenanceEntry.State.planned) s += " (planned)"
        e.cost?.let { s += " \u00b7 " + (if (it.kind == org.famlogic.core.api.models.MaintenanceCost.Kind.estimate) "estimate " else "") + money(it.cents, it.currency) }
        return s
    }

    fun spend(d: MaintenanceAssetDetail): String? =
        if (!d.spend.visible) null else "Spent: " + (d.spend.byCurrency.entries.joinToString(", ") { money(it.value, it.key) }.ifEmpty { "nothing yet" })
}

interface MaintenanceBackend {
    /** What is due or overdue across the assets this person can see, for the Maintenance due tile. */
    suspend fun due(groupId: String): List<org.famlogic.core.api.models.MaintenanceDueItem> = emptyList()
    suspend fun assets(groupId: String): List<MaintenanceAsset>
    suspend fun detail(groupId: String, assetId: String): MaintenanceAssetDetail
    suspend fun addAsset(groupId: String, kind: CreateMaintenanceAssetRequest.Kind, name: String, location: String, meter: MaintenanceMeterInput?): MaintenanceAsset
    suspend fun logService(groupId: String, assetId: String, request: LogMaintenanceServiceRequest)
    suspend fun addReading(groupId: String, assetId: String, request: AddMaintenanceReadingRequest)
    suspend fun addRule(groupId: String, assetId: String, request: CreateMaintenanceRuleRequest)
    /** Change a rule's schedule from a date: the old rule counts until the day before, a new one takes over on it. */
    suspend fun changeRule(groupId: String, assetId: String, ruleId: String, request: org.famlogic.core.api.models.ChangeMaintenanceRuleRequest): Unit = error("no server")
    /** Change an asset's name, where it is, or which home it belongs to ("" for none). Its history, schedules and documents stay with it. */
    suspend fun editAsset(groupId: String, asset: MaintenanceAsset, name: String, location: String, parent: String): MaintenanceAsset = error("no server")
    /** Every manual, warranty, receipt and link across all assets, searched by title, tag, category or notes. */
    suspend fun library(groupId: String, query: String): List<MaintenanceDocument> = emptyList()
    suspend fun renewals(groupId: String, assetId: String): List<MaintenanceRenewal> = emptyList()
    suspend fun addRenewal(groupId: String, assetId: String, request: AddMaintenanceRenewalRequest): Unit = error("no server")
    suspend fun renew(groupId: String, assetId: String, renewalId: String, request: RenewMaintenanceRenewalRequest): Unit = error("no server")
    suspend fun documents(groupId: String, assetId: String, query: String): List<MaintenanceDocument> = emptyList()
    suspend fun addDocument(groupId: String, assetId: String, request: AddMaintenanceDocumentRequest): Unit = error("no server")
    /** The driver card of a vehicle, or null when this person has no access to cards (a separate permission). */
    /** Trash, recycling and garden waste days of a home, each a repeating all-day entry on a calendar. */
    suspend fun binDays(groupId: String, assetId: String): List<BinDay> = emptyList()
    suspend fun addBinDay(groupId: String, assetId: String, request: AddBinDayRequest): Unit = error("no server")
    suspend fun retireBinDay(groupId: String, assetId: String, binDay: BinDay): Unit = error("no server")
    suspend fun calendarChoices(groupId: String): List<CalendarChoice> = emptyList()
    /** The fuel log of a vehicle, or null when this person has no access to fuel records (a separate permission). */
    suspend fun fuel(groupId: String, assetId: String): FuelLog? = null
    suspend fun logFill(groupId: String, assetId: String, request: LogFillUpRequest): Unit = error("no server")
    suspend fun card(groupId: String, assetId: String): VehicleCard? = null
    suspend fun saveCard(groupId: String, assetId: String, baseRevision: Int, fields: List<VehicleCardField>): VehicleCard = error("no server")
    suspend fun homeFeatures(groupId: String, assetId: String): List<HomeFeature> = emptyList()
    /** Assets taken off the list; their history, documents and schedules are kept and they can be brought back. */
    suspend fun archived(groupId: String): List<MaintenanceAsset> = emptyList()
    suspend fun setArchived(groupId: String, asset: MaintenanceAsset, archived: Boolean): Unit = error("no server")
    suspend fun setHomeFeature(groupId: String, assetId: String, featureId: String, ticked: Boolean, changeId: String): List<HomeFeature> = error("no server")
}

object NoMaintenanceBackend : MaintenanceBackend {
    override suspend fun assets(groupId: String): List<MaintenanceAsset> = emptyList()
    override suspend fun detail(groupId: String, assetId: String): MaintenanceAssetDetail = error("no server")
    override suspend fun addAsset(groupId: String, kind: CreateMaintenanceAssetRequest.Kind, name: String, location: String, meter: MaintenanceMeterInput?): MaintenanceAsset = error("no server")
    override suspend fun logService(groupId: String, assetId: String, request: LogMaintenanceServiceRequest) = error("no server")
    override suspend fun addReading(groupId: String, assetId: String, request: AddMaintenanceReadingRequest) = error("no server")
    override suspend fun addRule(groupId: String, assetId: String, request: CreateMaintenanceRuleRequest) = error("no server")
}

class ApiMaintenanceBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : MaintenanceBackend {
    private val api = MaintenanceApi(baseUrl, client)
    override suspend fun due(groupId: String) = guarded { api.listMaintenanceDue(groupId).items }
    override suspend fun renewals(groupId: String, assetId: String) = guarded { api.listMaintenanceRenewals(groupId, assetId).renewals }
    override suspend fun addRenewal(groupId: String, assetId: String, request: AddMaintenanceRenewalRequest) { guarded { api.addMaintenanceRenewal(groupId, assetId, request) } }
    override suspend fun renew(groupId: String, assetId: String, renewalId: String, request: RenewMaintenanceRenewalRequest) { guarded { api.renewMaintenanceRenewal(groupId, assetId, renewalId, request) } }
    override suspend fun editAsset(groupId: String, asset: MaintenanceAsset, name: String, location: String, parent: String) = guarded {
        api.editMaintenanceAsset(groupId, asset.id, org.famlogic.core.api.models.EditMaintenanceAssetRequest(baseRevision = asset.revision, changeId = newChangeId(), name = name, location = location, parent = parent))
    }
    override suspend fun archived(groupId: String) = guarded { api.listMaintenanceAssets(groupId).assets.filter { it.archived } }
    override suspend fun setArchived(groupId: String, asset: MaintenanceAsset, archived: Boolean) {
        guarded { api.editMaintenanceAsset(groupId, asset.id, org.famlogic.core.api.models.EditMaintenanceAssetRequest(baseRevision = asset.revision, changeId = newChangeId(), archived = archived)) }
    }
    override suspend fun library(groupId: String, query: String) = guarded { api.listAllMaintenanceDocuments(groupId, query.ifBlank { null }).documents }
    override suspend fun documents(groupId: String, assetId: String, query: String) = guarded { api.listMaintenanceDocuments(groupId, assetId, query.ifBlank { null }).documents }
    override suspend fun addDocument(groupId: String, assetId: String, request: AddMaintenanceDocumentRequest) { guarded { api.addMaintenanceDocument(groupId, assetId, request) } }
    private val calendars = CalendarApi(baseUrl, client)
    override suspend fun binDays(groupId: String, assetId: String) = guarded { api.listBinDays(groupId, assetId).binDays }
    override suspend fun addBinDay(groupId: String, assetId: String, request: AddBinDayRequest) { guarded { api.addBinDay(groupId, assetId, request) } }
    override suspend fun retireBinDay(groupId: String, assetId: String, binDay: BinDay) { guarded { api.retireBinDay(groupId, assetId, binDay.id, RetireBinDayRequest(binDay.revision, newChangeId())) } }
    override suspend fun calendarChoices(groupId: String) = guarded { calendars.listCalendars(groupId).calendars.filter { !it.readOnly }.map { CalendarChoice(it.id, it.name) } }
    override suspend fun fuel(groupId: String, assetId: String): FuelLog? = try {
        guarded { api.getFuelLog(groupId, assetId) }
    } catch (e: ShellProblem) {
        if (e.offline || e.signedOut) throw e else null
    }
    override suspend fun logFill(groupId: String, assetId: String, request: LogFillUpRequest) { guarded { api.logFillUp(groupId, assetId, request) } }
    override suspend fun card(groupId: String, assetId: String): VehicleCard? = try {
        guarded { api.getVehicleCard(groupId, assetId) }
    } catch (e: ShellProblem) {
        if (e.offline || e.signedOut) throw e else null
    }
    override suspend fun saveCard(groupId: String, assetId: String, baseRevision: Int, fields: List<VehicleCardField>) =
        guarded { api.saveVehicleCard(groupId, assetId, SaveVehicleCardRequest(baseRevision, fields, newChangeId())) }
    override suspend fun homeFeatures(groupId: String, assetId: String) = guarded { api.listHomeFeatures(groupId, assetId).features }
    override suspend fun setHomeFeature(groupId: String, assetId: String, featureId: String, ticked: Boolean, changeId: String) =
        guarded { api.setHomeFeature(groupId, assetId, featureId, SetHomeFeatureRequest(ticked, changeId)).features }
    override suspend fun assets(groupId: String) = guarded { api.listMaintenanceAssets(groupId).assets.filter { !it.archived } }
    override suspend fun detail(groupId: String, assetId: String) = guarded { api.getMaintenanceAsset(groupId, assetId) }
    override suspend fun addAsset(groupId: String, kind: CreateMaintenanceAssetRequest.Kind, name: String, location: String, meter: MaintenanceMeterInput?) = guarded {
        api.createMaintenanceAsset(groupId, CreateMaintenanceAssetRequest(kind, name, newChangeId(), location.ifEmpty { null }, null, null, meter?.let { listOf(it) }))
    }
    override suspend fun logService(groupId: String, assetId: String, request: LogMaintenanceServiceRequest) { guarded { api.logMaintenanceService(groupId, assetId, request) } }
    override suspend fun addReading(groupId: String, assetId: String, request: AddMaintenanceReadingRequest) { guarded { api.addMaintenanceReading(groupId, assetId, request) } }
    override suspend fun addRule(groupId: String, assetId: String, request: CreateMaintenanceRuleRequest) { guarded { api.createMaintenanceRule(groupId, assetId, request) } }
    override suspend fun changeRule(groupId: String, assetId: String, ruleId: String, request: org.famlogic.core.api.models.ChangeMaintenanceRuleRequest) { guarded { api.changeMaintenanceRule(groupId, assetId, ruleId, request) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

/** What is being filled in: one form at a time, as the web's dialogs. */
sealed interface MaintenanceForm {
    data class Asset(val kind: CreateMaintenanceAssetRequest.Kind = CreateMaintenanceAssetRequest.Kind.home, val name: String = "", val location: String = "", val meterName: String = "", val unit: MaintenanceMeterInput.Unit = MaintenanceMeterInput.Unit.km) : MaintenanceForm
    data class Service(val title: String = "", val date: String = "", val meterId: String = "", val reading: String = "", val cost: String = "", val estimate: Boolean = false, val notes: String = "") : MaintenanceForm
    data class Edit(val name: String, val location: String, val parent: String) : MaintenanceForm
    data class Reading(val meterId: String = "", val value: String = "", val baseline: Boolean = false) : MaintenanceForm
    data class Rule(val title: String = "", val everyDays: String = "", val meterId: String = "", val everyMeter: String = "", val seasonFrom: String = "", val seasonTo: String = "") : MaintenanceForm
    data class Renewal(val kind: AddMaintenanceRenewalRequest.Kind = AddMaintenanceRenewalRequest.Kind.registration, val title: String = "", val expires: String = "") : MaintenanceForm
    data class Renew(val renewal: MaintenanceRenewal, val expires: String = "") : MaintenanceForm
    /** A rule's schedule changed from [effectiveFrom] on; blank boxes keep nothing, the rule needs days or use. */
    data class Change(val rule: org.famlogic.core.api.models.MaintenanceRule, val everyDays: String, val everyMeter: String, val effectiveFrom: String, val seasonFrom: String = "", val seasonTo: String = "") : MaintenanceForm
    data class Bin(val name: String = "", val start: String = "", val everyWeeks: Int = 1, val calendar: String = "", val reminderMinutes: Int = 360) : MaintenanceForm
    data class Fill(val quantity: String = "", val unit: LogFillUpRequest.Unit = LogFillUpRequest.Unit.l, val reading: String = "", val total: String = "", val full: Boolean = true) : MaintenanceForm
    data class Card(val revision: Int, val lines: List<VehicleCardField>) : MaintenanceForm
    data class Document(val category: AddMaintenanceDocumentRequest.Category = AddMaintenanceDocumentRequest.Category.manual, val title: String = "", val url: String = "") : MaintenanceForm
}

data class MaintenanceState(
    val loading: Boolean = true,
    val assets: List<MaintenanceAsset> = emptyList(),
    /** Assets taken off the list, shown on request with a way to bring each back. */
    val archived: List<MaintenanceAsset> = emptyList(),
    val showArchived: Boolean = false,
    val detail: MaintenanceAssetDetail? = null,
    /** What a home may have, with what this one has ticked. Empty for other kinds of asset. */
    val features: List<HomeFeature> = emptyList(),
    /** Things that expire (registration, insurance, an inspection) and the documents kept for this asset. */
    val renewals: List<MaintenanceRenewal> = emptyList(),
    val documents: List<MaintenanceDocument> = emptyList(),
    val docQuery: String = "",
    /** The document library across all assets while it is open. */
    val library: List<MaintenanceDocument>? = null,
    val libQuery: String = "",
    /** A vehicle's driver card and glovebox sheet; null when there is none to show. [cardHeld] means it is the copy kept on this device because the server could not be reached. */
    val card: VehicleCard? = null,
    val binDays: List<BinDay> = emptyList(),
    val calendarChoices: List<CalendarChoice> = emptyList(),
    /** A vehicle's fuel and mileage; null when there is none to show. */
    val fuel: FuelLog? = null,
    val cardHeld: Boolean = false,
    val form: MaintenanceForm? = null,
    val busy: Boolean = false,
    val error: String = "",
)

/** Maintenance: everything the group looks after, with what is due and what was done. */
class MaintenanceModel(
    private val backend: () -> MaintenanceBackend?,
    private val scope: CoroutineScope,
    private val currency: () -> String = { "USD" },
    private val onSignedOut: () -> Unit = {},
    private val held: HeldCards = InMemoryHeldCards(),
) {
    private val _state = MutableStateFlow(MaintenanceState())
    val state: StateFlow<MaintenanceState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = MaintenanceState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = MaintenanceState() }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.assets(g)
            val gone = runCatching { b.archived(g) }.getOrDefault(emptyList())
            val openId = _state.value.detail?.asset?.id
            val open = openId?.let { b.detail(g, it) }
            val rn = openId?.let { b.renewals(g, it) } ?: emptyList()
            val dc = openId?.let { b.documents(g, it, _state.value.docQuery.trim()) } ?: emptyList()
            val (cd, isHeld) = open?.let { loadCard(b, g, it.asset) } ?: (null to false)
            val fl = open?.let { loadFuel(b, g, it.asset) }
            val bd = if (open?.asset?.kind == MaintenanceAsset.Kind.home) runCatching { b.binDays(g, openId!!) }.getOrDefault(emptyList()) else emptyList()
            _state.update { it.copy(loading = false, assets = list, archived = gone, detail = open, fuel = fl, binDays = bd, renewals = rn, documents = dc, card = cd, cardHeld = isHeld, error = "") }
        } catch (e: ShellProblem) {
            _state.update { it.copy(loading = false) }
            problem(e, "Could not load maintenance.")
        }
    }

    fun openAsset(a: MaintenanceAsset) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val d = b.detail(g, a.id)
                val f = if (d.asset.kind == MaintenanceAsset.Kind.home) b.homeFeatures(g, a.id) else emptyList()
                val rn = b.renewals(g, a.id)
                val dc = b.documents(g, a.id, "")
                val (cd, isHeld) = loadCard(b, g, d.asset)
                val fl = loadFuel(b, g, d.asset)
                val bd = if (d.asset.kind == MaintenanceAsset.Kind.home) runCatching { b.binDays(g, a.id) }.getOrDefault(emptyList()) else emptyList()
                _state.update { it.copy(detail = d, features = f, fuel = fl, binDays = bd, renewals = rn, documents = dc, docQuery = "", card = cd, cardHeld = isHeld, error = "") }
            } catch (e: ShellProblem) { problem(e, "Could not open this.") }
        }
    }

    /** Fuel has its own permission: no access, or no connection, simply shows no fuel section. */
    private suspend fun loadFuel(b: MaintenanceBackend, g: String, a: MaintenanceAsset): FuelLog? =
        if (a.kind != MaintenanceAsset.Kind.vehicle) null else try { b.fuel(g, a.id) } catch (e: ShellProblem) { null }

    /** The card has its own permission: no access simply shows no card. Offline, the on-card lines last seen on this device are shown. */
    private suspend fun loadCard(b: MaintenanceBackend, g: String, a: MaintenanceAsset): Pair<VehicleCard?, Boolean> {
        if (a.kind != MaintenanceAsset.Kind.vehicle) return null to false
        return try {
            val c = b.card(g, a.id)
            if (c != null) held.put(a.id, c.fields.filter { it.onCard && !it.sensitive }.map { HeldLine(it.label, it.value) })
            c to false
        } catch (e: ShellProblem) {
            val lines = held.get(a.id)
            if (lines == null) null to false else VehicleCard(0, a.id, lines.map { VehicleCardField("", it.label, it.value, false, true, false) }) to true
        }
    }

    fun allAssets() {
        _state.update { it.copy(detail = null, card = null, fuel = null, binDays = emptyList(), cardHeld = false, features = emptyList(), renewals = emptyList(), documents = emptyList(), docQuery = "") }
        scope.launch { load() }
    }

    /** Ticking something plans its upkeep once; unticking stops new reminders and keeps the history. */
    fun tick(featureId: String, ticked: Boolean) {
        val g = groupId ?: return
        val id = _state.value.detail?.asset?.id ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val f = b.setHomeFeature(g, id, featureId, ticked, newChangeId())
                val d = b.detail(g, id)
                _state.update { it.copy(features = f, detail = d) }
            } catch (e: ShellProblem) { problem(e, "Could not change this.") }
        }
    }

    fun toggleArchived() = _state.update { it.copy(showArchived = !it.showArchived) }

    /** Archiving takes an asset off the list and stops nothing from being kept. */
    fun setArchived(asset: MaintenanceAsset, archived: Boolean) {
        val g = groupId ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.setArchived(g, asset, archived)
                if (archived) _state.update { it.copy(form = null, detail = null, card = null, fuel = null, binDays = emptyList(), cardHeld = false, features = emptyList(), renewals = emptyList(), documents = emptyList(), docQuery = "") }
                load()
            } catch (e: ShellProblem) { problem(e, "Could not change this asset.") }
        }
    }

    fun startAsset() = _state.update { it.copy(form = MaintenanceForm.Asset()) }
    fun startEdit() = _state.update { s -> s.detail?.asset?.let { a -> s.copy(form = MaintenanceForm.Edit(a.name, a.location, a.parent)) } ?: s }

    fun typeLibQuery(q: String) = _state.update { it.copy(libQuery = q) }
    fun closeLibrary() = _state.update { it.copy(library = null, libQuery = "") }

    /** Opens the library of all documents, or searches it again. */
    fun showLibrary() {
        val g = groupId ?: return
        val q = _state.value.libQuery.trim()
        scope.launch {
            val b = backend() ?: return@launch
            try { _state.update { it.copy(library = b.library(g, q), error = "") } } catch (e: ShellProblem) { problem(e, "Could not load the documents.") }
        }
    }
    fun startService() = _state.update { it.copy(form = MaintenanceForm.Service(meterId = it.detail?.asset?.meters?.firstOrNull()?.id ?: "")) }
    fun startReading() = _state.update { it.copy(form = MaintenanceForm.Reading(meterId = it.detail?.asset?.meters?.firstOrNull()?.id ?: "")) }
    fun startRule() = _state.update { it.copy(form = MaintenanceForm.Rule(meterId = it.detail?.asset?.meters?.firstOrNull()?.id ?: "")) }
    fun startRenewal() = _state.update { it.copy(form = MaintenanceForm.Renewal()) }
    fun startChange(r: org.famlogic.core.api.models.MaintenanceRule, today: String = java.time.LocalDate.now().toString()) = _state.update {
        it.copy(form = MaintenanceForm.Change(r, if (r.everyDays > 0) r.everyDays.toString() else "", if (r.everyMeter > 0) MaintenanceWords.number(r.everyMeter) else "", today, r.seasonFrom.orEmpty(), r.seasonTo.orEmpty()))
    }
    fun startRenew(r: MaintenanceRenewal) = _state.update { it.copy(form = MaintenanceForm.Renew(r)) }
    fun startCard() { val c = _state.value.card ?: return; if (_state.value.cardHeld) return; _state.update { it.copy(form = MaintenanceForm.Card(c.revision, c.fields)) } }
    fun cardLines(f: (List<VehicleCardField>) -> List<VehicleCardField>) = _state.update { s -> val form = s.form; if (form is MaintenanceForm.Card) s.copy(form = form.copy(lines = f(form.lines))) else s }
    fun startBinDay() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val cals = b.calendarChoices(g)
                _state.update { it.copy(calendarChoices = cals, form = MaintenanceForm.Bin(calendar = cals.firstOrNull()?.id.orEmpty()), error = "") }
            } catch (e: ShellProblem) { problem(e, "Could not load the calendars.") }
        }
    }

    /** Stops a collection day: the entry comes off the calendar and the record is kept. */
    fun stopBinDay(binDay: BinDay) {
        val g = groupId ?: return
        val id = _state.value.detail?.asset?.id ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try { b.retireBinDay(g, id, binDay); load() } catch (e: ShellProblem) { problem(e, "Could not stop this collection day.") }
        }
    }

    fun startFill() = _state.update { it.copy(form = MaintenanceForm.Fill()) }
    fun startDocument() = _state.update { it.copy(form = MaintenanceForm.Document()) }
    fun typeDocQuery(q: String) = _state.update { it.copy(docQuery = q) }

    /** Searches this asset's documents by what the server matches (title, tags, notes). */
    fun searchDocuments() {
        val g = groupId ?: return
        val id = _state.value.detail?.asset?.id ?: return
        val q = _state.value.docQuery.trim()
        scope.launch {
            val b = backend() ?: return@launch
            try { _state.update { it.copy(documents = b.documents(g, id, q), error = "") } } catch (e: ShellProblem) { problem(e, "Could not search documents.") }
        }
    }

    fun cancel() = _state.update { it.copy(form = null) }
    fun edit(form: MaintenanceForm) = _state.update { it.copy(form = form) }

    /** Whether the open form has what the server needs (the same rules as the web's Save and Add buttons). */
    fun canSave(f: MaintenanceForm?): Boolean = when (f) {
        is MaintenanceForm.Asset -> f.name.isNotBlank()
        is MaintenanceForm.Edit -> f.name.isNotBlank()
        is MaintenanceForm.Service -> f.title.isNotBlank()
        is MaintenanceForm.Reading -> f.value.trim().toDoubleOrNull() != null
        is MaintenanceForm.Renewal -> f.title.isNotBlank() && f.expires.isNotBlank()
        is MaintenanceForm.Renew -> f.expires.isNotBlank()
        is MaintenanceForm.Change -> f.effectiveFrom.isNotBlank() && org.famlogic.core.ui.SeasonWords.complete(f.seasonFrom, f.seasonTo) && ((f.everyDays.trim().toIntOrNull() ?: 0) > 0 || (f.everyMeter.trim().toDoubleOrNull() ?: 0.0) > 0.0)
        is MaintenanceForm.Card -> true
        is MaintenanceForm.Bin -> f.name.isNotBlank() && f.start.isNotBlank() && f.calendar.isNotEmpty()
        is MaintenanceForm.Fill -> (f.quantity.trim().toDoubleOrNull() ?: 0.0) > 0.0
        is MaintenanceForm.Document -> f.title.isNotBlank() && f.url.isNotBlank()
        is MaintenanceForm.Rule -> f.title.isNotBlank() && org.famlogic.core.ui.SeasonWords.complete(f.seasonFrom, f.seasonTo) && (f.everyDays.trim().toIntOrNull() != null || f.everyMeter.trim().toDoubleOrNull() != null)
        null -> false
    }

    fun save() {
        val g = groupId ?: return
        val f = _state.value.form ?: return
        if (!canSave(f)) return
        val assetId = _state.value.detail?.asset?.id
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                when (f) {
                    is MaintenanceForm.Asset -> {
                        val meter = f.meterName.trim().takeIf { it.isNotEmpty() }?.let { MaintenanceMeterInput(it, f.unit) }
                        val a = b.addAsset(g, f.kind, f.name.trim(), f.location.trim(), meter)
                        _state.update { it.copy(detail = b.detail(g, a.id)) }
                    }
                    is MaintenanceForm.Edit -> b.editAsset(g, _state.value.detail?.asset ?: return@launch, f.name.trim(), f.location.trim(), f.parent)
                    is MaintenanceForm.Service -> {
                        val cents = f.cost.trim().toDoubleOrNull()?.let { Math.round(it * 100) }
                        val reading = f.reading.trim().toDoubleOrNull()
                        b.logService(g, assetId ?: return@launch, LogMaintenanceServiceRequest(
                            title = f.title.trim(), changeId = newChangeId(), date = f.date.takeIf { it.isNotBlank() }, notes = f.notes.takeIf { it.isNotBlank() },
                            meter = if (reading != null) f.meterId else null, reading = reading,
                            cost = cents?.let { MaintenanceCostInput(it, currency(), if (f.estimate) MaintenanceCostInput.Kind.estimate else MaintenanceCostInput.Kind.actual) },
                        ))
                    }
                    is MaintenanceForm.Reading -> b.addReading(g, assetId ?: return@launch, AddMaintenanceReadingRequest(f.meterId, f.value.trim().toDouble(), newChangeId(), if (f.baseline) true else null))
                    is MaintenanceForm.Renewal -> b.addRenewal(g, assetId ?: return@launch, AddMaintenanceRenewalRequest(f.kind, f.title.trim(), f.expires.trim(), newChangeId()))
                    is MaintenanceForm.Renew -> b.renew(g, assetId ?: return@launch, f.renewal.id, RenewMaintenanceRenewalRequest(f.renewal.revision, f.expires.trim(), newChangeId()))
                    is MaintenanceForm.Change -> b.changeRule(g, assetId ?: return@launch, f.rule.id, org.famlogic.core.api.models.ChangeMaintenanceRuleRequest(
                        baseRevision = f.rule.revision, effectiveFrom = f.effectiveFrom.trim(), changeId = newChangeId(),
                        everyDays = f.everyDays.trim().toIntOrNull()?.takeIf { it > 0 }, everyMeter = f.everyMeter.trim().toDoubleOrNull()?.takeIf { it > 0.0 },
                        seasonFrom = f.seasonFrom, seasonTo = f.seasonTo,
                    ))
                    is MaintenanceForm.Bin -> b.addBinDay(g, assetId ?: return@launch, AddBinDayRequest(f.name.trim(), f.start.trim(), f.calendar, java.util.TimeZone.getDefault().id, newChangeId(), f.everyWeeks, f.reminderMinutes))
                    is MaintenanceForm.Fill -> {
                        val meter = _state.value.detail?.asset?.meters?.firstOrNull()
                        val reading = f.reading.trim().toDoubleOrNull()
                        val total = Math.round((f.total.trim().toDoubleOrNull() ?: 0.0) * 100)
                        b.logFill(g, assetId ?: return@launch, LogFillUpRequest(
                            quantity = f.quantity.trim().toDouble(), unit = f.unit, full = f.full, changeId = newChangeId(),
                            meter = if (meter != null && reading != null && reading > 0) meter.id else null, reading = if (meter != null && reading != null && reading > 0) reading else null,
                            totalCents = if (total > 0) total else null, currency = if (total > 0) currency() else null,
                        ))
                    }
                    is MaintenanceForm.Card -> b.saveCard(g, assetId ?: return@launch, f.revision, f.lines.filter { it.label.isNotBlank() })
                    is MaintenanceForm.Document -> b.addDocument(g, assetId ?: return@launch, AddMaintenanceDocumentRequest(f.title.trim(), newChangeId(), f.category, url = f.url.trim()))
                    is MaintenanceForm.Rule -> b.addRule(g, assetId ?: return@launch, CreateMaintenanceRuleRequest(
                        title = f.title.trim(), changeId = newChangeId(), everyDays = f.everyDays.trim().toIntOrNull(),
                        meter = if (f.everyMeter.trim().toDoubleOrNull() != null) f.meterId else null, everyMeter = f.everyMeter.trim().toDoubleOrNull(),
                        seasonFrom = f.seasonFrom.takeIf { it.isNotEmpty() && f.seasonTo.isNotEmpty() }, seasonTo = f.seasonTo.takeIf { it.isNotEmpty() && f.seasonFrom.isNotEmpty() },
                    ))
                }
            } catch (e: ShellProblem) {
                failed = true
                problem(e, "Could not save this.")
            }
            _state.update { it.copy(busy = false, form = if (failed) it.form else null) }
            val keep = _state.value.error.takeIf { failed }
            load()
            if (keep != null) _state.update { it.copy(error = keep) }
        }
    }
}

/** One line of a driver card kept on this device so it can still be read with no signal. */
data class HeldLine(val label: String, val value: String)

/** What this device keeps of the driver cards. Only lines chosen for the card and not marked private are kept (Proposed). */
interface HeldCards {
    fun get(assetId: String): List<HeldLine>?
    fun put(assetId: String, lines: List<HeldLine>)
}

class InMemoryHeldCards : HeldCards {
    private val map = mutableMapOf<String, List<HeldLine>>()
    override fun get(assetId: String) = map[assetId]
    override fun put(assetId: String, lines: List<HeldLine>) { map[assetId] = lines }
}

/** Keeps the held lines in the device settings as one small piece of text. */
class SettingsHeldCards(private val read: () -> String?, private val write: (String?) -> Unit) : HeldCards {
    private val adapter = com.squareup.moshi.Moshi.Builder().addLast(com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory()).build()
        .adapter<Map<String, List<HeldLine>>>(com.squareup.moshi.Types.newParameterizedType(Map::class.java, String::class.java, com.squareup.moshi.Types.newParameterizedType(List::class.java, HeldLine::class.java)))
    private fun all(): Map<String, List<HeldLine>> = runCatching { read()?.let(adapter::fromJson) }.getOrNull() ?: emptyMap()
    override fun get(assetId: String) = all()[assetId]
    override fun put(assetId: String, lines: List<HeldLine>) { write(adapter.toJson(all() + (assetId to lines))) }
}

/** A calendar a collection day can go on. */
data class CalendarChoice(val id: String, val name: String)
