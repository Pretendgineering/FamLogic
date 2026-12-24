<script lang="ts">
  // Map: who is sharing with me, my own sharing choices and who can see me, and saved places.
  // Position is worded as text first so a failed or absent map never hides useful status.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LocationPerson, type LocationSettings, type LocationViewer, type MapSearchResult, type MapServices, type Member, type Place } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Tabs from '../ui/Tabs.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Journeys from './Journeys.svelte';
  import MapPicture from './MapPicture.svelte';
  import type { Pt } from './tiles';
  import History from './History.svelte';
  import PrivacyZones from './PrivacyZones.svelte';
  import { batteryLine, parseCoord, placeLine, precisionWords, stateLine, whereLine } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  // One view at a time: where people and places are, private zones, history, then journeys.
  let tab = $state('people');
  const tabs = [
    { id: 'people', label: 'People and places' },
    { id: 'zones', label: 'Private zones' },
    { id: 'history', label: 'History' },
    { id: 'journeys', label: 'Journeys' },
  ];
  let members = $state<Member[]>([]);
  let places = $state<Place[]>([]);
  let people = $state<LocationPerson[]>([]);
  let viewers = $state<LocationViewer[]>([]);
  let set = $state<LocationSettings | null>(null);
  let error = $state('');
  let note = $state('');
  let loaded = $state(false);
  let busy = $state('');
  let services = $state<MapServices | null>(null);
  let findText = $state('');
  let found = $state<MapSearchResult[]>([]);
  let findNote = $state('');

  const name = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const points = $derived<Pt[]>([
    ...places.filter((pl) => pl.centre).map((pl) => ({ lat: pl.centre.lat, lng: pl.centre.lng, label: pl.name })),
    ...people.filter((p) => p.position).map((p) => ({ lat: p.position!.lat, lng: p.position!.lng, label: name(p.membershipId) })),
  ]);
  async function find() {
    findNote = '';
    found = [];
    try {
      found = (await api.mapSearch(group.groupId, findText)).results;
      if (found.length === 0) findNote = 'Nothing found.';
    } catch (e) {
      findNote = e instanceof ApiError ? e.message : 'Could not search.';
    }
  }
  function pick(r: MapSearchResult) {
    pName = pName || r.name.split(',')[0];
    pLat = String(r.lat);
    pLng = String(r.lng);
    found = [];
  }
  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));

  async function load() {
    try {
      const [m, pl, s] = await Promise.all([api.members(group.groupId), api.places(group.groupId), api.locationSettings(group.groupId)]);
      members = m.members;
      places = pl.places;
      set = s;
      people = await api.locationPeople(group.groupId).then((r) => r.people, () => []);
      viewers = await api.locationViewers(group.groupId).then((r) => r.viewers, () => []);
      services = await api.mapServices(group.groupId).catch(() => null);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the map.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function act(key: string, fn: () => Promise<unknown>, said = '') {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      note = said;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not do that.';
    } finally {
      busy = '';
      await load();
    }
  }

  // Sharing choices, edited here and saved together.
  let draft = $state<LocationSettings | null>(null);
  let untilLocal = $state('');
  function startEdit() {
    if (!set) return;
    draft = { ...set, viewers: [...set.viewers] };
    untilLocal = set.until ? set.until.slice(0, 16) : '';
  }
  $effect(() => {
    if (set && draft === null) startEdit();
  });
  function toggleViewer(id: string, on: boolean) {
    if (!draft) return;
    draft.viewers = on ? [...draft.viewers, id] : draft.viewers.filter((v) => v !== id);
  }
  async function saveSharing() {
    const d = draft;
    if (!d) return;
    if (d.mode === 'until') {
      const t = new Date(untilLocal);
      if (!untilLocal || Number.isNaN(t.getTime()) || t.getTime() <= Date.now()) {
        error = 'Choose a time in the future, or share until you turn it off.';
        return;
      }
      d.until = t.toISOString();
    }
    await act('save', async () => {
      set = await api.saveLocationSettings(group.groupId, d);
      draft = null;
    }, d.enabled ? 'Sharing choices saved.' : 'Sharing is off.');
  }
  const pause = (minutes: number) => act('pause', () => api.pauseLocation(group.groupId, minutes), minutes ? 'Sharing paused.' : 'Sharing resumed.');

  function sendNow() {
    if (!navigator.geolocation) {
      error = 'This browser cannot tell where you are.';
      return;
    }
    busy = 'send';
    navigator.geolocation.getCurrentPosition(
      (p) => void act('send', async () => {
        const r = await api.reportLocation(group.groupId, p.coords.latitude, p.coords.longitude, p.coords.accuracy);
        if (!r.kept) throw new ApiError('Sharing is off or paused, so nothing was kept.', 409);
      }, 'Your position was sent.'),
      () => {
        busy = '';
        error = 'Could not get your position. Check that this site may use your location.';
      },
      { maximumAge: 60000, timeout: 15000 },
    );
  }

  // Saved places.
  let adding = $state(false);
  let pName = $state('');
  let pLat = $state('');
  let pLng = $state('');
  let pRadius = $state('150');
  let pShared = $state(false);
  let pHome = $state(false);
  // The zone is this device's until changed, so a place saved here is in the zone it is saved from.
  let pZone = $state((() => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch { return ''; } })());
  const pReady = $derived(pName.trim() !== '' && parseCoord(pLat, 90) !== undefined && parseCoord(pLng, 180) !== undefined && Number.isInteger(Number(pRadius)) && Number(pRadius) >= 25 && Number(pRadius) <= 5000);
  function useHere() {
    navigator.geolocation?.getCurrentPosition(
      (p) => {
        pLat = p.coords.latitude.toFixed(5);
        pLng = p.coords.longitude.toFixed(5);
      },
      () => (error = 'Could not get your position.'),
      { timeout: 15000 },
    );
  }
  async function addPlace() {
    await act('place', () => api.savePlace(group.groupId, { name: pName.trim(), shape: 'circle', centre: { lat: parseCoord(pLat, 90)!, lng: parseCoord(pLng, 180)! }, radiusM: Number(pRadius), shared: pShared, ...(pZone.trim() ? { timeZone: pZone.trim() } : {}), ...(pHome && !pShared ? { home: true } : {}) }), 'Place saved.');
    adding = false;
    pName = pLat = pLng = '';
    pRadius = '150';
    pShared = false;
  }
</script>

<Tabs {tabs} bind:selected={tab} />

{#if tab === 'people'}
<section class="map" aria-label="Map">
    {#if error}<div class="wide"><Banner kind="error">{error}</Banner></div>{/if}
    {#if note}<div class="wide"><Banner kind="info">{note}</Banner></div>{/if}

    <div class="side">
    <Card title="Sharing with me">
    <div class="stack">
    {#if loaded && people.length === 0}
      <EmptyState what="Nobody is sharing with you yet." />
    {:else}
      <ul class="plain">
        {#each people as p (p.membershipId)}
          <li><strong>{name(p.membershipId)}</strong> <span class="quiet">{stateLine(p)}{whereLine(p, places) ? `. ${whereLine(p, places)}` : ''}{batteryLine(p) ? `. ${batteryLine(p)}` : ''}</span></li>
        {/each}
      </ul>
    {/if}
    </div>
    </Card>
    </div>

    <div class="main">
    {#if services?.tiles && points.length > 0}
      <Card title="Where everyone is">
        <MapPicture {points} template={services.tileUrl} attribution={services.attribution} />
      </Card>
    {/if}
    <Card title="My sharing">
    <div class="stack">
    {#if draft}
      <p class="quiet" role="status">{set?.sharing ? `You are sharing${viewers.length ? ` with ${viewers.length} ${viewers.length === 1 ? 'person' : 'people'}` : ''}, ${precisionWords[draft.precision]}.` : set?.pausedUntil && new Date(set.pausedUntil) > new Date() ? 'Your sharing is paused.' : 'You are not sharing your position.'}</p>
      <label class="check"><input type="checkbox" bind:checked={draft.enabled} /> Share my position with this group</label>
      {#if draft.enabled}
        <fieldset>
          <legend>Who can see it</legend>
          <label class="f">Audience
            <select bind:value={draft.audience}>
              <option value="selected">Only the people I choose</option>
              <option value="everyone">Everyone in this group</option>
            </select>
          </label>
          {#if draft.audience === 'selected'}
            {#each others as m (m.membershipId)}
              <label class="check sub"><input type="checkbox" checked={draft.viewers.includes(m.membershipId)} onchange={(e) => toggleViewer(m.membershipId, e.currentTarget.checked)} /> {m.displayName}</label>
            {/each}
          {/if}
        </fieldset>
        <label class="check"><input type="checkbox" checked={draft.battery ?? false} onchange={(e) => (draft!.battery = e.currentTarget.checked)} /> Also share my battery level and whether it is charging, with the same people</label>
        <label class="f">How closely
          <select bind:value={draft.precision}>
            <option value="exact">Exactly</option>
            <option value="approximate">To about 1 km</option>
            <option value="city">To about 11 km (city only)</option>
          </select>
        </label>
        <label class="f">For how long
          <select bind:value={draft.mode}>
            <option value="indefinite">Until I turn it off</option>
            <option value="until">Until a time I choose</option>
          </select>
        </label>
        {#if draft.mode === 'until'}<label class="f">Until <input type="datetime-local" bind:value={untilLocal} /></label>{/if}
      {/if}
      <div class="acts">
        <Button busy={busy === 'save'} onclick={() => void saveSharing()}>Save sharing choices</Button>
        {#if set?.enabled}
          {#if set.pausedUntil && new Date(set.pausedUntil) > new Date()}
            <Button variant="secondary" onclick={() => void pause(0)}>Resume sharing</Button>
          {:else}
            <Button variant="secondary" onclick={() => void pause(60)}>Pause for an hour</Button>
            <Button variant="secondary" onclick={() => void pause(240)}>Pause for 4 hours</Button>
          {/if}
          <Button variant="secondary" busy={busy === 'send'} onclick={sendNow}>Send my position now</Button>
        {/if}
      </div>
      {#if set?.sharing}
        <h3>Who can see me now</h3>
        {#if viewers.length === 0}<p class="quiet">Nobody.</p>{:else}
          <ul class="plain">{#each viewers as v (v.membershipId)}<li>{name(v.membershipId)} <span class="quiet">{precisionWords[v.precision]}</span></li>{/each}</ul>
        {/if}
      {/if}
    {/if}
    </div>
    </Card>

    <Card title="Places">
    <div class="stack">
    {#if loaded && places.length === 0}
      <EmptyState what="No saved places yet." />
    {:else}
      <ul class="plain">
        {#each places as pl (pl.id)}
          <li class="row">
            <span><strong>{pl.name}</strong> <span class="quiet">{placeLine(pl)}</span></span>
            {#if pl.canEdit}<Button variant="secondary" onclick={() => void act('rm' + pl.id, () => api.removePlace(group.groupId, pl.id), 'Place removed.')}>Remove {pl.name}</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    <div class="acts"><Button variant="secondary" onclick={() => (adding = true)}>Add a place</Button></div>
    </div>
    </Card>
    </div>
  </section>
{:else if tab === 'zones'}
  <PrivacyZones {api} {group} />
{:else if tab === 'history'}
  <History {api} {group} {members} />
{:else}
  <Journeys {api} {group} {members} {places} {refresh} />
{/if}

{#if adding}
  <Dialog open={true} title="Add a place" onclose={() => (adding = false)}>
    <label class="f">Name <input bind:value={pName} maxlength="60" /></label>
    <label class="f">Latitude <input inputmode="decimal" bind:value={pLat} /></label>
    <label class="f">Longitude <input inputmode="decimal" bind:value={pLng} /></label>
    <Button variant="secondary" onclick={useHere}>Use where I am now</Button>
    {#if services?.search}
      <label class="f">Search for an address <input bind:value={findText} maxlength="200" /></label>
      <Button variant="secondary" disabled={findText.trim().length < 3} onclick={() => void find()}>Find address</Button>
      {#if findNote}<p class="quiet" role="status">{findNote}</p>{/if}
      <ul class="plain">
        {#each found as r (r.name + r.lat)}<li><Button variant="secondary" onclick={() => pick(r)}>{r.name}</Button></li>{/each}
      </ul>
      <p class="quiet">Only the words you type are sent to the address search service.</p>
    {/if}
    <label class="f">Radius in metres, 25 to 5000 <input inputmode="numeric" bind:value={pRadius} /></label>
    <label class="f">Time zone (optional) <input bind:value={pZone} maxlength="64" placeholder="Europe/London" /></label>
    <label class="check"><input type="checkbox" bind:checked={pShared} /> Share this place with the group</label>
    {#if !pShared}<label class="check"><input type="checkbox" bind:checked={pHome} /> This is my home. Quiet hours use its time zone.</label>{/if}
    {#snippet actions()}
      <Button disabled={!pReady || busy === 'place'} onclick={() => void addPlace()}>Save place</Button>
      <Button variant="secondary" onclick={() => (adding = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .map { display: grid; gap: var(--s3); min-width: 0; align-items: start; }
  .side, .main { min-width: 0; }
  .wide { grid-column: 1 / -1; }
  @media (min-width: 900px) {
    .map { grid-template-columns: minmax(16rem, 22rem) minmax(0, 1fr); }
  }
  .stack { display: grid; gap: var(--s3); min-width: 0; }
  h3 { margin: var(--s2) 0 0; font-size: var(--font-body); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input, .f select { min-height: var(--control-min); min-width: 0; }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); }
  .sub { margin-left: var(--s4); }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s1); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
</style>
