<script lang="ts">
  // Private zones: places where my location is hidden, shown as words only, or coarser than
  // I normally share. Only I ever see this list. A preview says in plain words what people
  // would see from a point.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type PrivacyZone } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { parseCoord } from './words';

  let { api, group }: { api: Api; group: GroupMembership } = $props();

  const modeWords: Record<string, string> = { hidden: 'Hidden', status: 'Words only', city: 'City only', approximate: 'About 1 km' };

  let zones = $state<PrivacyZone[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let note = $state('');
  let busy = $state('');

  let name = $state('');
  let lat = $state('');
  let lng = $state('');
  let radius = $state('150');
  let mode = $state<PrivacyZone['mode']>('hidden');
  let status = $state('');
  let until = $state('');
  let previewText = $state('');

  async function load() {
    try {
      zones = (await api.privacyZones(group.groupId)).zones;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your private zones.';
    }
    loaded = true;
  }
  onMount(() => void load());

  async function act(key: string, fn: () => Promise<unknown>, done: string) {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      note = done;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  function add() {
    const la = parseCoord(lat, 90);
    const lo = parseCoord(lng, 180);
    if (la === undefined || lo === undefined) {
      error = 'Enter the centre as a latitude and a longitude.';
      return;
    }
    let end = '';
    if (until) {
      const t = new Date(until);
      if (Number.isNaN(t.getTime()) || t.getTime() <= Date.now()) {
        error = 'Choose an end time in the future, or leave it empty for always.';
        return;
      }
      end = t.toISOString();
    }
    const body = { name: name.trim(), lat: la, lng: lo, radiusM: Number(radius), mode, status: status.trim(), until: end };
    void act('add', async () => {
      await api.addPrivacyZone(group.groupId, body);
      name = '';
      lat = '';
      lng = '';
      status = '';
      until = '';
    }, 'Private zone added.');
  }

  async function preview() {
    const la = parseCoord(lat, 90);
    const lo = parseCoord(lng, 180);
    if (la === undefined || lo === undefined) {
      error = 'Enter the point as a latitude and a longitude.';
      return;
    }
    error = '';
    try {
      previewText = (await api.previewPrivacyZones(group.groupId, la, lo, 'exact')).text;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    }
  }
</script>

<Card title="Private zones">
  <section class="zones" aria-label="Private zones">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}
    <p class="quiet">Inside a private zone, people see less of you than you normally share. Only you can see this list. Where zones overlap, the most private one applies.</p>
    {#if loaded && zones.length === 0}
      <EmptyState what="No private zones yet." />
    {:else}
      <ul class="plain">
        {#each zones as z (z.id)}
          <li class="row">
            <span><strong>{z.name}</strong> <span class="quiet">{modeWords[z.mode]}{z.status ? `: ${z.status}` : ''}, {z.radiusM} m{z.until ? `, until ${new Date(z.until).toLocaleString()}` : ''}</span></span>
            <Button variant="secondary" busy={busy === `rm${z.id}`} onclick={() => void act(`rm${z.id}`, () => api.removePrivacyZone(group.groupId, z.id), 'Private zone removed.')}>Remove {z.name}</Button>
          </li>
        {/each}
      </ul>
    {/if}

    <h3>Add a private zone</h3>
    <label class="f">Name <input bind:value={name} maxlength="60" /></label>
    <label class="f">Latitude <input bind:value={lat} inputmode="decimal" /></label>
    <label class="f">Longitude <input bind:value={lng} inputmode="decimal" /></label>
    <label class="f">Radius in metres <input type="number" min="25" max="5000" bind:value={radius} /></label>
    <label class="f">Inside it, people see
      <select bind:value={mode}>
        <option value="hidden">Nothing at all</option>
        <option value="status">Only words I choose</option>
        <option value="city">My city only</option>
        <option value="approximate">A rough area, about 1 km</option>
      </select>
    </label>
    {#if mode === 'status'}<label class="f">The words <input bind:value={status} maxlength="60" /></label>{/if}
    <label class="f">Ends at (leave empty for always) <input type="datetime-local" bind:value={until} /></label>
    <div class="acts">
      <Button busy={busy === 'add'} onclick={add}>Add private zone</Button>
      <Button variant="secondary" onclick={() => void preview()}>What would people see here</Button>
    </div>
    {#if previewText}<p class="quiet" role="status">{previewText}</p>{/if}
  </section>
</Card>

<style>
  .zones { display: grid; gap: var(--s3); min-width: 0; }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s3); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input, .f select { min-height: var(--control-min); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
</style>
