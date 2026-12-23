<script lang="ts">
  // When to leave (06Q, IDEA-080): minutes to get there typed by hand or taken from a
  // saved trip, time to get ready and time to spare. There is no automatic travel time and no
  // location is used. The reminder goes to whoever is driving, or to the organiser.
  import { onMount } from 'svelte';
  import { ApiError, type Api, type SavedJourney } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { leaveText, readForm, type Setting } from './leaveby';

  let { api, groupId, eventId, canEdit }: { api: Api; groupId: string; eventId: string; canEdit: boolean } = $props();

  let current = $state<Setting>({});
  let travel = $state('');
  let prep = $state('');
  let buffer = $state('');
  let trip = $state('');
  let trips = $state<SavedJourney[]>([]);
  let busy = $state(false);
  let error = $state('');
  let saved = $state('');

  function fill(s: Setting) {
    current = s;
    travel = s.travelMinutes ? String(s.travelMinutes) : '';
    prep = s.prepMinutes !== undefined && s.travelMinutes ? String(s.prepMinutes) : '';
    buffer = s.bufferMinutes !== undefined && s.travelMinutes ? String(s.bufferMinutes) : '';
    trip = '';
  }

  onMount(async () => {
    try {
      fill(await api.eventLeaveBy(groupId, eventId));
    } catch {
      return; // the event cannot be read here; the rest of the form says so
    }
    if (canEdit) void api.savedJourneys(groupId).then((r) => (trips = r.journeys.filter((j) => j.minutes > 0))).catch(() => {});
  });

  async function save() {
    const text = (v: unknown) => (v === null || v === undefined ? '' : String(v)); // number inputs bind numbers
    const f = readForm(text(travel), text(prep), text(buffer), trip);
    if (!f.ok) {
      error = f.error;
      return;
    }
    busy = true;
    error = saved = '';
    try {
      fill(await api.setEventLeaveBy(groupId, eventId, f.body));
      saved = 'Saved.';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save when to leave.';
    } finally {
      busy = false;
    }
  }
  async function clear() {
    busy = true;
    error = saved = '';
    try {
      await api.clearEventLeaveBy(groupId, eventId);
      fill({});
      saved = 'Removed.';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not remove when to leave.';
    } finally {
      busy = false;
    }
  }
</script>

{#if canEdit || current.travelMinutes}
  <fieldset class="leave">
    <legend>When to leave</legend>
    {#if current.travelMinutes}<p class="quiet">{leaveText(current)}</p>{/if}
    {#if canEdit}
      <label>Minutes to get there<input type="number" min="1" max="720" bind:value={travel} disabled={!!trip} /></label>
      {#if trips.length > 0}
        <label>Or use a saved trip
          <select bind:value={trip}>
            <option value="">Type the minutes</option>
            {#each trips as j (j.id)}<option value={j.id}>{j.name} ({j.minutes} min)</option>{/each}
          </select>
        </label>
      {/if}
      <label>Minutes to get ready (10 if empty)<input type="number" min="0" max="240" bind:value={prep} /></label>
      <label>Minutes to spare (5 if empty)<input type="number" min="0" max="120" bind:value={buffer} /></label>
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      {#if saved}<Banner kind="info">{saved}</Banner>{/if}
      <div class="row">
        <Button variant="secondary" {busy} onclick={save}>Save when to leave</Button>
        {#if current.travelMinutes}<Button variant="secondary" {busy} onclick={clear}>Remove</Button>{/if}
      </div>
    {/if}
  </fieldset>
{/if}

<style>
  .leave { border: 1px solid var(--c-line); border-radius: var(--r-field); display: grid; gap: var(--s3); padding: var(--s3); }
  label { display: grid; gap: var(--s1); }
  input, select { min-height: var(--control-min); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s3); background: var(--c-surface); color: var(--c-text); font: inherit; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .quiet { margin: 0; color: var(--c-muted); }
</style>
