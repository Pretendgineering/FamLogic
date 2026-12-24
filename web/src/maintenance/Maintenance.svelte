<script lang="ts">
  // Maintenance: everything the group looks after, with what is due and what was done.
  import { onMount, untrack } from 'svelte';
  import { allowed } from '../chores/stars';
  import { Api, ApiError, type MaintenanceDueItem, type GroupMembership, type HomeFeatureList, type MaintenanceDocument, type BinDay, type Calendar, type FuelLog, type VehicleCard, type VehicleCardField, type MaintenanceRenewal, type MaintenanceAsset, type MaintenanceAssetDetail, type PermissionEntry } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Tabs from '../ui/Tabs.svelte';
  import TwoPane from '../ui/TwoPane.svelte';
  import { dueText } from '../home/maintenanceDue';
  import Field from '../ui/Field.svelte';
  import Season from '../ui/Season.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { newChangeId } from '../lib/ids';
  import { qrSvg } from '../lib/qr';
  import { assetLink } from '../shell/features';

  let { api, group, refresh = 0, linkedAsset = null }: { api: Api; group: GroupMembership; refresh?: number; linkedAsset?: string | null } = $props();

  type Kind = 'home' | 'vehicle' | 'appliance' | 'other';
  const kindLabel: Record<Kind, string> = { home: 'Home', vehicle: 'Vehicle', appliance: 'Appliance', other: 'Other' };

  // The page's tabs: what is coming up, then what the family looks after by kind.
  let tab = $state('due');
  const tabs = [
    { id: 'due', label: 'Coming up' },
    { id: 'home', label: 'Home care' },
    { id: 'vehicle', label: 'Vehicles' },
    { id: 'other', label: 'Other things' },
  ];
  let due = $state<MaintenanceDueItem[]>([]);
  const kindOf = (k: Kind) => (k === 'home' ? 'home' : k === 'vehicle' ? 'vehicle' : 'other');
  let assets = $state<MaintenanceAsset[]>([]);
  const shownAssets = $derived(assets.filter((a) => kindOf(a.kind) === tab));
  let archived = $state<MaintenanceAsset[]>([]);
  let showArchived = $state(false);
  // Adding needs the group's Maintenance rule. Until it is known the buttons show; the server decides either way.
  let perms = $state<PermissionEntry[] | null>(null);
  onMount(() => {
    void api.permissions(group.groupId, group.membershipId).then((p) => (perms = p.entries)).catch(() => (perms = null));
  });
  const canAdd = $derived(perms === null || allowed(perms, 'maintenance', 'create_shared'));
  // Where an asset lives: one of the group's homes (a family can keep several places).
  let parent = $state('');
  const homes = $derived(assets.filter((a) => a.kind === 'home'));
  const homeName = (id: string) => homes.find((h) => h.id === id)?.name ?? '';
  let detail = $state<MaintenanceAssetDetail | null>(null);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let renewals = $state<MaintenanceRenewal[]>([]);
  let binDays = $state<BinDay[]>([]);
  let calendars = $state<Calendar[]>([]);
  let binCalendar = $state('');
  let binEvery = $state('1');
  let binReminder = $state('360');
  let fuel = $state<FuelLog | null>(null);
  let fillQty = $state('');
  let fillUnit = $state<'l' | 'gal_us' | 'gal_uk'>('l');
  let fillReading = $state('');
  let fillTotal = $state('');
  let fillFull = $state(true);
  let card = $state<VehicleCard | null>(null);
  let cardLines = $state<VehicleCardField[]>([]);
  let docs = $state<MaintenanceDocument[]>([]);
  let docQuery = $state('');
  let docKind = $state<MaintenanceDocument['category']>('manual');
  let docUrl = $state('');
  let docFile = $state<File | null>(null);
  let library = $state<MaintenanceDocument[] | null>(null);
  let libQuery = $state('');
  let seasonFrom = $state('');
  let seasonTo = $state('');
  let docTags = $state('');
  let docNotes = $state('');
  let docAlso = $state<string[]>([]);
  // A photo or scan opens inside the app; anything else opens in its own tab.
  let preview = $state<{ title: string; url: string } | null>(null);
  let renewing = $state<MaintenanceRenewal | null>(null);
  let renewKind = $state<MaintenanceRenewal['kind']>('insurance');
  let features = $state<HomeFeatureList['features']>([]);
  let dialog = $state<'asset' | 'service' | 'reading' | 'rule' | 'renewal' | 'renew' | 'document' | 'card' | 'fill' | 'binday' | 'qr' | 'change' | 'edit' | null>(null);
  type DueRule = MaintenanceAssetDetail['due'][number]['rule'];
  let changing = $state<DueRule | null>(null);
  const today = new Date().toLocaleDateString('en-CA');
  let qr = $state('');
  async function showQr() {
    if (!detail) return;
    qr = await qrSvg(assetLink(window.location.origin, group.groupId, detail.asset.id));
    dialog = 'qr';
  }

  let name = $state('');
  let kind = $state<Kind>('home');
  let location = $state('');
  let meterName = $state('');
  let meterUnit = $state<'km' | 'mi' | 'h'>('km');

  let title = $state('');
  let on = $state('');
  let notes = $state('');
  let meterId = $state('');
  let reading = $state('');
  let baseline = $state(false);
  let amount = $state('');
  let costKind = $state<'actual' | 'estimate'>('actual');
  let currency = $state('USD');
  let everyDays = $state('');
  let everyMeter = $state('');

  const meters = $derived(detail?.asset.meters ?? []);
  const unitOf = (id: string) => meters.find((m) => m.id === id)?.unit ?? '';

  async function load() {
    try {
      const all = (await api.maintenanceAssets(group.groupId)).assets;
      assets = all.filter((a) => !a.archived);
      archived = all.filter((a) => a.archived);
      due = (await api.maintenanceDue(group.groupId).catch(() => ({ items: [] }))).items;
      if (detail) {
        detail = await api.maintenanceAsset(group.groupId, detail.asset.id);
        renewals = (await api.maintenanceRenewals(group.groupId, detail.asset.id)).renewals;
        docs = (await api.maintenanceDocuments(group.groupId, detail.asset.id, docQuery)).documents;
        await loadCard(detail.asset);
        if (detail.asset.kind === 'home') binDays = (await api.binDays(group.groupId, detail.asset.id)).binDays;
      }
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load maintenance.';
    } finally {
      loading = false;
    }
  }
  // A scanned asset link opens that asset. It grants nothing: the lists and the asset come from the
  // server under this person's own permissions, so an asset they may not see simply isn't found.
  onMount(async () => {
    await load();
    if (linkedAsset && !detail) {
      const a = assets.find((x) => x.id === linkedAsset);
      if (a) await openAsset(a);
      else error = 'That item is not available to you.';
    }
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  // The card has its own permission: no access simply shows no card.
  async function loadCard(a: MaintenanceAsset) {
    card = null;
    fuel = null;
    if (a.kind !== 'vehicle') return;
    try {
      fuel = await api.fuelLog(group.groupId, a.id);
    } catch {
      fuel = null;
    }
    try {
      card = await api.vehicleCard(group.groupId, a.id);
    } catch {
      card = null;
    }
  }
  function editCard() {
    cardLines = (card?.fields ?? []).map((f) => ({ ...f }));
    dialog = 'card';
  }
  const logFill = () =>
    run(async () => {
      const meter = detail!.asset.meters[0];
      const reading = Number(String(fillReading).trim());
      const total = Math.round(Number(String(fillTotal).trim() || '0') * 100);
      await api.logFillUp(group.groupId, detail!.asset.id, {
        quantity: Number(String(fillQty).trim()), unit: fillUnit, full: fillFull, changeId: newChangeId(),
        ...(meter && reading > 0 ? { meter: meter.id, reading } : {}),
        ...(total > 0 ? { totalCents: total, currency: 'USD' } : {}),
      });
      fillQty = ''; fillReading = ''; fillTotal = ''; fillFull = true;
    }, 'Could not log this fill-up.');
  const perMpg = (rate: number, unit: string) => (unit === 'km' && rate > 0 ? `${(235.215 / rate).toFixed(1)} mpg (US), ` : '');
  async function openBinDay() {
    try {
      calendars = (await api.calendars(group.groupId)).calendars;
      binCalendar = calendars[0]?.id ?? '';
      title = '';
      on = '';
      dialog = 'binday';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the calendars.';
    }
  }
  const addBinDay = () =>
    run(async () => {
      await api.addBinDay(group.groupId, detail!.asset.id, {
        name: title.trim(), start: on, everyWeeks: Number(String(binEvery)), calendar: binCalendar,
        zone: Intl.DateTimeFormat().resolvedOptions().timeZone, reminderMinutes: Number(String(binReminder)), changeId: newChangeId(),
      });
    }, 'Could not add this collection day.');
  const stopBinDay = (b: BinDay) => run(() => api.retireBinDay(group.groupId, detail!.asset.id, b.id, b.revision, newChangeId()), 'Could not stop this collection day.');
  const removeFill = (id: string) => run(() => api.removeFillUp(group.groupId, detail!.asset.id, id), 'Could not remove this fill-up.');
  const saveCard = () =>
    run(async () => {
      await api.saveVehicleCard(group.groupId, detail!.asset.id, card?.revision ?? 0, cardLines.filter((f) => f.label.trim()), newChangeId());
    }, 'Could not save the card.');
  async function openAsset(a: MaintenanceAsset) {
    try {
      detail = await api.maintenanceAsset(group.groupId, a.id);
      meterId = detail.asset.meters[0]?.id ?? '';
      renewals = (await api.maintenanceRenewals(group.groupId, a.id)).renewals;
      docQuery = '';
      docs = (await api.maintenanceDocuments(group.groupId, a.id)).documents;
      await loadCard(a);
      features = detail.asset.kind === 'home' ? (await api.homeFeatures(group.groupId, a.id)).features : [];
      binDays = detail.asset.kind === 'home' ? (await api.binDays(group.groupId, a.id)).binDays : [];
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not open this.';
    }
  }

  function reset() {
    name = location = meterName = title = on = notes = reading = amount = everyDays = everyMeter = '';
    baseline = false;
    seasonFrom = seasonTo = '';
    kind = 'home';
    parent = '';
  }
  async function run(fn: () => Promise<unknown>, fallback: string) {
    busy = true;
    try {
      await fn();
      dialog = null;
      reset();
      await load();
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : fallback;
    } finally {
      busy = false;
    }
  }
  const addAsset = () =>
    run(async () => {
      const a = await api.createMaintenanceAsset(group.groupId, {
        kind, name: name.trim(), location: location.trim() || undefined, parent: kind !== 'home' && parent ? parent : undefined,
        meters: meterName.trim() ? [{ name: meterName.trim(), unit: meterUnit }] : undefined, changeId: newChangeId(),
      });
      await openAsset(a);
    }, 'Could not add this.');
  const logService = () =>
    run(() => {
      const id = detail!.asset.id;
      const cents = String(amount).trim() ? Math.round(parseFloat(String(amount)) * 100) : NaN;
      return api.logMaintenanceService(group.groupId, id, {
        title: title.trim(), date: on || undefined, notes: notes || undefined,
        meter: String(reading).trim() ? meterId : undefined, reading: String(reading).trim() ? parseFloat(String(reading)) : undefined,
        cost: Number.isFinite(cents) ? { cents, currency, kind: costKind } : undefined, changeId: newChangeId(),
      });
    }, 'Could not log this.');
  const addReading = () =>
    run(() => api.addMaintenanceReading(group.groupId, detail!.asset.id, { meter: meterId, value: parseFloat(String(reading)), baseline: baseline || undefined, date: on || undefined, changeId: newChangeId() }), 'Could not record this.');
  const addRule = () =>
    run(() =>
      api.createMaintenanceRule(group.groupId, detail!.asset.id, {
        title: title.trim(), everyDays: String(everyDays) ? parseInt(String(everyDays), 10) : undefined,
        meter: String(everyMeter) ? meterId : undefined, everyMeter: String(everyMeter) ? parseFloat(String(everyMeter)) : undefined,
        ...(seasonFrom && seasonTo ? { seasonFrom, seasonTo } : {}), changeId: newChangeId(),
      }), 'Could not plan this.');
  async function tick(id: string, ticked: boolean) {
    try {
      features = (await api.setHomeFeature(group.groupId, detail!.asset.id, id, ticked, newChangeId())).features;
      detail = await api.maintenanceAsset(group.groupId, detail!.asset.id);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change this.';
    }
  }
  const addRenewal = () =>
    run(() => api.addMaintenanceRenewal(group.groupId, detail!.asset.id, { kind: renewKind, title: title.trim(), expires: on, changeId: newChangeId() }), 'Could not add this.');
  const changeSchedule = () =>
    run(() => {
      const days = parseInt(String(everyDays), 10);
      const use = parseFloat(String(everyMeter));
      return api.changeMaintenanceRule(group.groupId, detail!.asset.id, changing!.id, {
        baseRevision: changing!.revision, effectiveFrom: on, changeId: newChangeId(),
        ...(days > 0 ? { everyDays: days } : {}), ...(use > 0 ? { everyMeter: use } : {}), seasonFrom, seasonTo,
      });
    }, 'Could not change this schedule.');
  const renew = () =>
    run(() => api.renewMaintenanceRenewal(group.groupId, detail!.asset.id, renewing!.id, renewing!.revision, on, newChangeId()), 'Could not renew this.');
  async function showLibrary() {
    try {
      library = (await api.maintenanceLibrary(group.groupId, libQuery.trim())).documents;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the documents.';
    }
  }
  const assetName = (id: string) => assets.find((x) => x.id === id)?.name ?? '';
  // Archiving takes an asset off the list and stops nothing from being kept: its
  // history, documents and schedules stay, and it can be brought back.
  const setArchived = (a: MaintenanceAsset, value: boolean) =>
    run(async () => {
      await api.editMaintenanceAsset(group.groupId, a.id, { baseRevision: a.revision, archived: value, changeId: newChangeId() });
      if (value) detail = null;
    }, 'Could not change this asset.');
  const saveAsset = () =>
    run(
      () => api.editMaintenanceAsset(group.groupId, detail!.asset.id, { baseRevision: detail!.asset.revision, name: name.trim(), location: location.trim(), parent, changeId: newChangeId() }),
      'Could not change this asset.',
    );
  const addDocument = () =>
    run(async () => {
      const blobId = docFile ? (await api.uploadBlob(group.groupId, 'document', docFile)).id : undefined;
      await api.addMaintenanceDocument(group.groupId, detail!.asset.id, {
        title: title.trim(), category: docKind, ...(blobId ? { blobId } : { url: docUrl.trim() }),
        tags: docTags.split(',').map((t) => t.trim()).filter(Boolean), notes: docNotes.trim() || undefined, alsoFor: docAlso.length ? docAlso : undefined, changeId: newChangeId(),
      });
      docFile = null;
      docUrl = '';
      docTags = docNotes = '';
      docAlso = [];
    }, 'Could not keep this document.');
  async function openDocument(d: MaintenanceDocument) {
    try {
      if (d.url) return void window.open(d.url, '_blank', 'noopener,noreferrer');
      const blob = await api.downloadBlob(group.groupId, d.blob);
      const url = URL.createObjectURL(blob);
      if (blob.type.startsWith('image/')) preview = { title: d.title, url };
      else window.open(url, '_blank', 'noopener');
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not open this document.';
    }
  }
  const removeDocument = (d: MaintenanceDocument) => run(() => api.removeMaintenanceDocument(group.groupId, detail!.asset.id, d.id), 'Could not remove this document.');
  async function searchDocuments() {
    try {
      docs = (await api.maintenanceDocuments(group.groupId, detail!.asset.id, docQuery.trim())).documents;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not search documents.';
    }
  }
  const monthNames = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const mdText = (v: string) => `${parseInt(v.slice(3, 5), 10)} ${monthNames[parseInt(v.slice(0, 2), 10) - 1] ?? ''}`;
  const money = (cents: number, cur: string) => `${(cents / 100).toFixed(2)} ${cur}`;
</script>

{#snippet addAssetButton()}<Button onclick={() => (dialog = 'asset')}>Add an asset</Button>{/snippet}

<Card title="Maintenance">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={3} />
  {:else if assets.length === 0 && !detail}
    <EmptyState what={canAdd ? 'Nothing here yet. Add the house, the car or an appliance to keep its service history and see what is due.' : 'Nothing here yet.'} add={canAdd ? addAssetButton : undefined} />
  {:else}
    <div class="tabgap"><Tabs {tabs} bind:selected={tab} onselect={() => (detail = null)} /></div>
    <TwoPane showDetail={!!detail} empty="Pick an asset on the left." list={assetList} detail={assetPane} />
  {/if}
</Card>

{#snippet assetList()}
  {#if tab === 'due'}
    {#if due.length === 0}
      <p class="hint">Nothing is due. Jobs show here when they are close.</p>
    {:else}
      <ul class="assets">
        {#each due as d (d.assetId + d.title)}
          <li><button type="button" class="asset" onclick={() => { const a = assets.find((x) => x.id === d.assetId); if (a) void openAsset(a); }}><strong>{d.title}</strong> <span class="hint">{d.assetName} · {dueText(d)}</span></button></li>
        {/each}
      </ul>
    {/if}
  {:else}
    <ul class="assets">
      {#each shownAssets as a (a.id)}
        <li><button type="button" class={["asset", { selected: detail?.asset.id === a.id }]} onclick={() => void openAsset(a)}><strong>{a.name}</strong> <span class="hint">{kindLabel[a.kind]}{a.parent && homeName(a.parent) ? ` · at ${homeName(a.parent)}` : ''}{a.location ? ` · ${a.location}` : ''}</span></button></li>
      {:else}
        <li class="hint">Nothing here yet.</li>
      {/each}
    </ul>
  {/if}
    {#if canAdd}<Button variant="secondary" onclick={() => (dialog = 'asset')}>Add an asset</Button>{/if}
    <Button variant="secondary" onclick={() => void showLibrary()}>All documents</Button>
    {#if archived.length > 0}
      <Button variant="secondary" onclick={() => (showArchived = !showArchived)}>{showArchived ? 'Hide archived' : `Archived (${archived.length})`}</Button>
      {#if showArchived}
        <ul class="assets">
          {#each archived as a (a.id)}
            <li>{a.name} <span class="hint">{kindLabel[a.kind]}</span> <Button variant="secondary" disabled={busy} onclick={() => void setArchived(a, false)}>Bring back</Button></li>
          {/each}
        </ul>
      {/if}
    {/if}
    {#if library}
      <h4 class="section-label">All documents</h4>
      <Field label="Search all documents" bind:value={libQuery} />
      <Button variant="secondary" onclick={() => void showLibrary()}>Search</Button>
      {#if library.length === 0}
        <p class="hint">No documents match.</p>
      {:else}
        <ul>
          {#each library as d (d.id)}
            <li>
              {d.title} ({d.category}) <span class="hint">· {d.assets.map(assetName).filter(Boolean).join(', ')}</span>
              {#if d.tags.length}<span class="hint">· {d.tags.join(', ')}</span>{/if}
              <Button variant="secondary" onclick={() => openDocument(d)}>{d.blob ? 'Preview' : 'Open'}</Button>
            </li>
          {/each}
        </ul>
      {/if}
      <Button variant="secondary" onclick={() => (library = null)}>Close</Button>
    {/if}
{/snippet}

{#snippet assetPane()}
  {#if detail}
    <h3>{detail.asset.name}</h3>
    <p class="hint">{kindLabel[detail.asset.kind]}{detail.asset.parent && homeName(detail.asset.parent) ? ` · at ${homeName(detail.asset.parent)}` : ''}{detail.asset.location ? ` · ${detail.asset.location}` : ''}</p>
    <Button variant="secondary" onclick={() => { name = detail!.asset.name; location = detail!.asset.location; parent = detail!.asset.parent; dialog = 'edit'; }}>Change</Button>
    <Button variant="secondary" onclick={() => void showQr()}>QR code</Button>
    <h4 class="section-label">Due</h4>
    {#if detail.due.length === 0}
      <p class="hint">Nothing planned yet.</p>
    {:else}
      <ul>
        {#each detail.due as d (d.rule.id)}
          <li class={d.overdue ? "overdue" : ""}>
            {d.rule.title}:
            {#if d.dueOn}{d.overdue ? 'was due' : 'due'} {d.dueOn}{/if}
            {#if d.remaining != null}{d.dueOn ? ', ' : ''}{d.remaining < 0 ? `${-d.remaining} ${unitOf(d.rule.meter)} over` : `${d.remaining} ${unitOf(d.rule.meter)} left`}{/if}
            {#if d.rule.effectiveFrom && d.rule.effectiveFrom > today}<span class="hint">(starts {d.rule.effectiveFrom})</span>{/if}
            {#if d.rule.effectiveUntil}<span class="hint">(until {d.rule.effectiveUntil})</span>{/if}
            {#if d.rule.seasonFrom && d.rule.seasonTo}<span class="hint">(only {mdText(d.rule.seasonFrom)} to {mdText(d.rule.seasonTo)})</span>{/if}
            {#if !d.rule.effectiveUntil}<Button variant="secondary" onclick={() => { changing = d.rule; seasonFrom = d.rule.seasonFrom ?? ''; seasonTo = d.rule.seasonTo ?? ''; everyDays = d.rule.everyDays ? String(d.rule.everyDays) : ''; everyMeter = d.rule.everyMeter ? String(d.rule.everyMeter) : ''; on = today; dialog = 'change'; }}>Change schedule</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if detail.asset.kind === 'home'}
      <h4 class="section-label">What the home has</h4>
      <p class="hint">Ticking something plans its upkeep once. Unticking stops new reminders and keeps the history.</p>
      <ul>
        {#each features as f (f.id)}
          <li><label class="check"><input type="checkbox" checked={f.ticked} onchange={(e) => void tick(f.id, e.currentTarget.checked)} /> {f.label}</label></li>
        {/each}
      </ul>
    {/if}
    {#if detail.asset.kind === 'home'}
      <h4 class="section-label">Collection days</h4>
      {#if binDays.length === 0}
        <p class="hint">Add trash, recycling or garden waste days to keep them on the calendar.</p>
      {:else}
        <ul>
          {#each binDays as b (b.id)}
            <li>{b.name}: {b.everyWeeks === 1 ? 'every week' : `every ${b.everyWeeks} weeks`}, next {b.start} <Button variant="secondary" onclick={() => stopBinDay(b)}>Stop</Button></li>
          {/each}
        </ul>
      {/if}
      <Button variant="secondary" onclick={openBinDay}>Add a collection day</Button>
    {/if}
    <h4 class="section-label">Expires</h4>
    {#if renewals.length === 0}
      <p class="hint">Nothing recorded. Add registration, insurance, a warranty or an inspection to be reminded before it runs out.</p>
    {:else}
      <ul>
        {#each renewals as r (r.id)}
          <li>{r.title}: {r.expires} <Button variant="secondary" onclick={() => { renewing = r; on = ''; dialog = 'renew'; }}>Renew</Button></li>
        {/each}
      </ul>
    {/if}
    <Button variant="secondary" onclick={() => (dialog = 'renewal')}>Add something that expires</Button>
    {#if detail.asset.kind === 'vehicle' && fuel}
      <h4 class="section-label">Fuel and mileage</h4>
      {#if fuel.intervals.length === 0}
        <p class="hint">{fuel.note}</p>
      {:else}
        <ul>
          {#each fuel.intervals as iv (iv.to)}
            <li>{iv.from} to {iv.to}: {perMpg(iv.rate, iv.unit)}{iv.rate.toFixed(1)} L/{iv.unit === 'h' ? 'h' : '100 km'} over {iv.distance.toFixed(0)} {iv.unit} ({iv.fills} fill{iv.fills === 1 ? '' : 's'})</li>
          {/each}
        </ul>
      {/if}
      {#if fuel.fills.length > 0}
        <p class="hint">Last fill: {fuel.fills[fuel.fills.length - 1].date}, {fuel.fills[fuel.fills.length - 1].quantity} {fuel.fills[fuel.fills.length - 1].unit === 'l' ? 'L' : fuel.fills[fuel.fills.length - 1].unit === 'gal_us' ? 'US gal' : 'UK gal'}{fuel.fills[fuel.fills.length - 1].full ? '' : ' (partial)'} <Button variant="secondary" onclick={() => removeFill(fuel!.fills[fuel!.fills.length - 1].id)}>Remove</Button></p>
      {/if}
      <Button variant="secondary" onclick={() => (dialog = 'fill')}>Log a fill-up</Button>
    {/if}
    {#if detail.asset.kind === 'vehicle' && card}
      <h4 class="section-label">Driver card and glovebox sheet</h4>
      {#if card.fields.length === 0}
        <p class="hint">Nothing on the card yet. Choose what a driver sees offline and what prints for the glovebox.</p>
      {:else}
        <ul>
          {#each card.fields as f (f.id)}
            <li>{f.label}: {f.value}{f.sensitive ? ' (private)' : ''} <span class="hint">{f.onCard ? 'on card' : ''}{f.onCard && f.onSheet ? ', ' : ''}{f.onSheet ? 'on sheet' : ''}</span></li>
          {/each}
        </ul>
      {/if}
      <Button variant="secondary" onclick={editCard}>Edit the card</Button>
      {#if card.fields.some((f) => f.onSheet)}
        <Button variant="secondary" onclick={() => window.print()}>Print the sheet</Button>
        <section class={['sheet', dialog === 'qr' && 'off']} aria-label="Glovebox sheet">
          <h3>{detail.asset.name}</h3>
          <dl>
            {#each card.fields.filter((f) => f.onSheet) as f (f.id)}
              <dt>{f.label}</dt>
              <dd>{f.value}</dd>
            {/each}
          </dl>
        </section>
      {/if}
    {/if}
    <h4 class="section-label">Documents</h4>
    <Field label="Search documents" bind:value={docQuery} />
    <Button variant="secondary" onclick={searchDocuments}>Search</Button>
    {#if docs.length === 0}
      <p class="hint">Keep manuals, warranties, receipts and links here.</p>
    {:else}
      <ul>
        {#each docs as d (d.id)}
          <li>
            {d.title} ({d.category}){#if d.assets.length > 1} <span class="hint">· kept for {d.assets.length} assets</span>{/if}
            {#if d.tags.length}<span class="hint">· {d.tags.join(', ')}</span>{/if}
            {#if d.notes}<br /><span class="hint">{d.notes}</span>{/if}
            <Button variant="secondary" onclick={() => openDocument(d)}>{d.blob ? 'Preview' : 'Open'}</Button> <Button variant="secondary" onclick={() => removeDocument(d)}>Remove</Button>
          </li>
        {/each}
      </ul>
    {/if}
    <Button variant="secondary" onclick={() => { title = ''; dialog = 'document'; }}>Add a document</Button>
    <h4 class="section-label">History</h4>
    {#if detail.history.length === 0}
      <p class="hint">No service logged yet.</p>
    {:else}
      <ul>
        {#each detail.history as e (e.id)}
          <li>{e.date} · {e.title}{e.state === 'planned' ? ' (planned)' : ''}{#if e.cost} · {e.cost.kind === 'estimate' ? 'estimate ' : ''}{money(e.cost.cents, e.cost.currency)}{/if}</li>
        {/each}
      </ul>
    {/if}
    {#if detail.spend.visible}
      <p class="hint">Spent: {Object.entries(detail.spend.byCurrency).map(([c, v]) => money(v, c)).join(', ') || 'nothing yet'}</p>
    {/if}
    <div class="row">
      <Button variant="secondary" onclick={() => (dialog = 'service')}>Log a service</Button>
      {#if meters.length}<Button variant="secondary" onclick={() => (dialog = 'reading')}>Record a reading</Button>{/if}
      <Button variant="secondary" onclick={() => (dialog = 'rule')}>Plan a job</Button>
      <span class="back"><Button variant="secondary" onclick={() => { detail = null; void load(); }}>All assets</Button></span>
    </div>
  {/if}
{/snippet}

{#if dialog === 'asset'}
  <Dialog open title="Add an asset" onclose={() => (dialog = null)}>
    <label class="f">Kind
      <select bind:value={kind}>{#each Object.entries(kindLabel) as [k, l] (k)}<option value={k}>{l}</option>{/each}</select>
    </label>
    <Field label="Name" bind:value={name} required />
    {#if kind !== 'home' && homes.length > 0}
      <label class="f">Which home
        <select bind:value={parent}>
          <option value="">Not tied to a home</option>
          {#each homes as h (h.id)}<option value={h.id}>{h.name}</option>{/each}
        </select>
      </label>
    {/if}
    <Field label="Where it is" bind:value={location} />
    <Field label="Meter, if it has one (odometer, engine hours)" bind:value={meterName} />
    {#if meterName.trim()}
      <label class="f">Counts in
        <select bind:value={meterUnit}><option value="km">Kilometres</option><option value="mi">Miles</option><option value="h">Hours</option></select>
      </label>
    {/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !name.trim()} onclick={addAsset}>Add</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'edit'}
  <Dialog open title="Change this asset" onclose={() => (dialog = null)}>
    <Field label="Name" bind:value={name} required />
    {#if detail && detail.asset.kind !== 'home' && homes.length > 0}
      <label class="f">Which home
        <select bind:value={parent}>
          <option value="">Not tied to a home</option>
          {#each homes as h (h.id)}<option value={h.id}>{h.name}</option>{/each}
        </select>
      </label>
    {/if}
    <Field label="Where it is" bind:value={location} />
    <p class="hint">Its history, schedules and documents stay with it.</p>
    {#snippet actions()}
      <Button variant="secondary" disabled={busy} onclick={() => void setArchived(detail!.asset, true)}>Archive</Button>
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !name.trim()} onclick={saveAsset}>Save</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'service'}
  <Dialog open title="Log a service" onclose={() => (dialog = null)}>
    <Field label="What was done" bind:value={title} required />
    <Field label="Date (blank for today)" bind:value={on} type="date" />
    {#if meters.length}
      <label class="f">Meter <select bind:value={meterId}>{#each meters as m (m.id)}<option value={m.id}>{m.name} ({m.unit})</option>{/each}</select></label>
      <Field label="Reading, if you have it" bind:value={reading} type="number" />
    {/if}
    {#if detail?.spend.visible}
      <Field label="Cost" bind:value={amount} type="number" />
      <label class="f">This is an <select bind:value={costKind}><option value="actual">expense that was paid</option><option value="estimate">estimate</option></select></label>
    {/if}
    <Field label="Notes" bind:value={notes} />
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !title.trim()} onclick={logService}>Save</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'reading'}
  <Dialog open title="Record a reading" onclose={() => (dialog = null)}>
    <label class="f">Meter <select bind:value={meterId}>{#each meters as m (m.id)}<option value={m.id}>{m.name} ({m.unit})</option>{/each}</select></label>
    <Field label="Reading" bind:value={reading} type="number" required />
    <label class="check"><input type="checkbox" bind:checked={baseline} /> The meter was replaced or corrected (adds no use)</label>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !String(reading).trim()} onclick={addReading}>Save</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'renewal'}
  <Dialog open title="Add something that expires" onclose={() => (dialog = null)}>
    <label class="f">Kind
      <select bind:value={renewKind}>{#each ['registration', 'insurance', 'inspection', 'license', 'permit', 'warranty', 'service_contract', 'other'] as k (k)}<option value={k}>{(k.charAt(0).toUpperCase() + k.slice(1)).replace('_', ' ')}</option>{/each}</select>
    </label>
    <Field label="Name" bind:value={title} required />
    <Field label="Expires" bind:value={on} type="date" required />
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !title.trim() || !on} onclick={addRenewal}>Add</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'binday'}
  <Dialog open title="Add a collection day" onclose={() => (dialog = null)}>
    <Field label="What is collected (Trash, Recycling, Garden waste)" bind:value={title} required />
    <Field label="Next collection date" bind:value={on} type="date" required />
    <label class="f">Repeats
      <select bind:value={binEvery}><option value="1">Every week</option><option value="2">Every 2 weeks</option><option value="3">Every 3 weeks</option><option value="4">Every 4 weeks</option></select>
    </label>
    <label class="f">Calendar
      <select bind:value={binCalendar}>{#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select>
    </label>
    <label class="f">Reminder
      <select bind:value={binReminder}><option value="0">None</option><option value="360">6 pm the evening before</option><option value="720">Noon the day before</option></select>
    </label>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !title.trim() || !on || !binCalendar} onclick={addBinDay}>Add</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'fill'}
  <Dialog open title="Log a fill-up" onclose={() => (dialog = null)}>
    <Field label="Quantity" bind:value={fillQty} type="number" required />
    <label class="f">Unit
      <select bind:value={fillUnit}><option value="l">Litres</option><option value="gal_us">US gallons</option><option value="gal_uk">UK gallons</option></select>
    </label>
    <Field label="Meter reading" bind:value={fillReading} type="number" />
    <Field label="Price paid" bind:value={fillTotal} type="number" />
    <label><input type="checkbox" bind:checked={fillFull} /> Filled the tank</label>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !(Number(String(fillQty)) > 0)} onclick={logFill}>Save</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'qr' && detail}
  <Dialog open title="QR code" onclose={() => (dialog = null)}>
    <section class="tag" aria-label="Asset label">
      <h3>{detail.asset.name}</h3>
      <div class="code" role="img" aria-label="QR code for {detail.asset.name}">{@html qr}</div>
      <p class="hint">Scan to open this in FamLogic. It asks you to sign in first, and shows only what you may see.</p>
    </section>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Close</Button>
      <Button onclick={() => window.print()}>Print the label</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'card'}
  <Dialog open title="Driver card and glovebox sheet" onclose={() => (dialog = null)}>
    <p class="hint">A line shows on the card or the sheet only where you tick it. Mark a line private for things like the VIN.</p>
    {#each cardLines as f, i (i)}
      <fieldset class="line">
        <Field label="Label" bind:value={f.label} />
        <Field label="Value" bind:value={f.value} />
        <label><input type="checkbox" bind:checked={f.sensitive} /> Private</label>
        <label><input type="checkbox" bind:checked={f.onCard} /> On the card</label>
        <label><input type="checkbox" bind:checked={f.onSheet} /> On the sheet</label>
        <Button variant="secondary" onclick={() => (cardLines = cardLines.filter((_, j) => j !== i))}>Remove line</Button>
      </fieldset>
    {/each}
    <Button variant="secondary" onclick={() => (cardLines = [...cardLines, { id: '', label: '', value: '', sensitive: false, onCard: false, onSheet: false }])}>Add a line</Button>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy} onclick={saveCard}>Save</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'document'}
  <Dialog open title="Add a document" onclose={() => (dialog = null)}>
    <label class="f">Kind
      <select bind:value={docKind}>{#each ['manual', 'warranty', 'receipt', 'photo', 'scan', 'link', 'other'] as k (k)}<option value={k}>{k.charAt(0).toUpperCase() + k.slice(1)}</option>{/each}</select>
    </label>
    <Field label="Name" bind:value={title} required />
    <label class="f">File
      <input type="file" onchange={(e) => (docFile = e.currentTarget.files?.[0] ?? null)} />
    </label>
    <Field label="Or a web address" bind:value={docUrl} type="url" />
    <Field label="Tags, separated by commas" bind:value={docTags} />
    <Field label="Note" bind:value={docNotes} />
    {#if assets.filter((x) => x.id !== detail?.asset.id).length > 0}
      <fieldset>
        <legend>Also keep it with</legend>
        {#each assets.filter((x) => x.id !== detail?.asset.id) as o (o.id)}
          <label class="check"><input type="checkbox" checked={docAlso.includes(o.id)} onchange={() => (docAlso = docAlso.includes(o.id) ? docAlso.filter((x) => x !== o.id) : [...docAlso, o.id])} /> {o.name}</label>
        {/each}
      </fieldset>
      <p class="hint">One file is kept once, however many assets it serves.</p>
    {/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !title.trim() || (!docFile && !docUrl.trim())} onclick={addDocument}>Keep</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'renew'}
  <Dialog open title={`Renew ${renewing?.title ?? ''}`} onclose={() => (dialog = null)}>
    <Field label="New expiry" bind:value={on} type="date" required />
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !on} onclick={renew}>Renew</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'change'}
  <Dialog open title={`Change ${changing?.title ?? 'schedule'}`} onclose={() => (dialog = null)}>
    <p class="hint">The new schedule starts on the date you choose and counts from it. Reminders already made, and everything done so far, stay as they are.</p>
    <Field label="Every how many days" bind:value={everyDays} type="number" />
    {#if changing?.meter}
      <Field label="Or every how much use" bind:value={everyMeter} type="number" />
    {/if}
    <Field label="Starts on" bind:value={on} type="date" required />
    <Season bind:from={seasonFrom} bind:to={seasonTo} />
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !on || !!seasonFrom !== !!seasonTo || !(parseInt(String(everyDays), 10) > 0 || parseFloat(String(everyMeter)) > 0)} onclick={changeSchedule}>Change</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'rule'}
  <Dialog open title="Plan a job" onclose={() => (dialog = null)}>
    <Field label="Job (oil change, filter, service)" bind:value={title} required />
    <Field label="Every how many days" bind:value={everyDays} type="number" />
    {#if meters.length}
      <label class="f">Meter <select bind:value={meterId}>{#each meters as m (m.id)}<option value={m.id}>{m.name} ({m.unit})</option>{/each}</select></label>
      <Field label="Or every how much use" bind:value={everyMeter} type="number" />
    {/if}
    <Season bind:from={seasonFrom} bind:to={seasonTo} />
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !title.trim() || (!everyDays && !everyMeter) || !!seasonFrom !== !!seasonTo} onclick={addRule}>Save</Button>
    {/snippet}
  </Dialog>
{/if}

{#if preview}
  <Dialog open title={preview.title} onclose={() => { URL.revokeObjectURL(preview!.url); preview = null; }}>
    <img class="preview" src={preview.url} alt={preview.title} />
    {#snippet actions()}
      <Button onclick={() => { URL.revokeObjectURL(preview!.url); preview = null; }}>Close</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .tabgap { margin-bottom: var(--s3); }
  .preview { max-width: 100%; max-height: 70vh; display: block; margin: 0 auto; border-radius: var(--r-tile); }
  .line { border: 1px solid var(--c-line); box-shadow: var(--shadow); background: var(--c-surface); border-radius: var(--r-field); padding: var(--s2); margin: 0 0 var(--s2); display: grid; gap: var(--s1); }
  .sheet { display: none; }
  dt { font-weight: 700; }
  dd { margin: 0 0 var(--s2); }
  @media print {
    :global(body *) { visibility: hidden; }
    .sheet.off { display: none; }
    .sheet, .sheet :global(*), .tag, .tag :global(*) { visibility: visible; }
    .tag { position: absolute; left: 0; top: 0; width: 6cm; color: #000; background: #fff; }
    .sheet { display: block; position: absolute; left: 0; top: 0; width: 100%; color: #000; background: #fff; }
  }
  .tag { display: grid; justify-items: center; gap: var(--s2); text-align: center; }
  .code { width: min(70vw, 14rem); }
  .code :global(svg) { width: 100%; height: auto; display: block; }
  h3 { margin: 0; font-size: var(--font-card); }
  h4 { margin: var(--s3) 0 var(--s1); }
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0 var(--s3); }
  ul { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  li.overdue { font-weight: 700; }
  .asset.selected { background: var(--c-accent-soft); }
  .asset {
    font: inherit;
    width: 100%;
    min-height: var(--control-min);
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s3);
    text-align: left;
    background: var(--c-surface);
    color: var(--c-text);
    border: 1px solid var(--c-line);
    box-shadow: var(--shadow);
    border-radius: var(--r-field);
    padding: var(--s2) var(--s3);
    cursor: pointer;
  }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: 1.25rem; height: 1.25rem; }
</style>
