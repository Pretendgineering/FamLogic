<script lang="ts">
  // My location history: how long it is kept, replaying a day, and deleting it. Someone else's day opens
  // only if they gave me the history grant and still share with me; otherwise it is simply not there.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LocationSettings, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import { dayLine, historyKeepChoices, historyLine, visitLine } from './words';

  let { api, group, members }: { api: Api; group: GroupMembership; members: Member[] } = $props();

  let set = $state<LocationSettings | null>(null);
  let keep = $state('30');
  let person = $state('');
  let day = $state(new Date().toISOString().slice(0, 10));
  let lines = $state<string[] | null>(null);
  let stays = $state<string[]>([]);
  let month = $state(new Date().toISOString().slice(0, 7));
  let days = $state<{ day: string; points: number; distanceM: number; stays: number; placeMinutes: number }[] | null>(null);
  let deleteFrom = $state('');
  let exportFrom = $state(new Date(Date.now() - 6 * 86400000).toISOString().slice(0, 10));
  let exportTo = $state(new Date().toISOString().slice(0, 10));
  let busy = $state('');
  let note = $state('');
  let error = $state('');

  async function load() {
    try {
      set = await api.locationSettings(group.groupId);
      keep = String(set.historyDays ?? 30);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not load.';
    }
  }
  onMount(() => {
    person = group.membershipId;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>, done: string) {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      note = done;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  const saveKeep = () => act('keep', async () => { if (set) set = await api.saveLocationSettings(group.groupId, { ...set, historyDays: Number(keep) }); }, 'Saved. Older points are removed each night.');

  async function replay() {
    error = '';
    note = '';
    lines = null;
    stays = [];
    try {
      const r = await api.locationHistory(group.groupId, person, day);
      lines = r.points.map(historyLine);
      // Arrivals and departures follow the same grant and are simply absent where they are not shared.
      try {
        stays = (await api.locationVisits(group.groupId, person, day)).visits.map(visitLine);
      } catch {
        stays = [];
      }
    } catch (e) {
      lines = null;
      error = e instanceof ApiError && e.status === 404 ? 'No history is shared with you for that person on that day.' : e instanceof ApiError ? e.message : 'That did not load.';
    }
  }
  async function showMonth() {
    error = '';
    note = '';
    days = null;
    try {
      days = (await api.locationHistoryDays(group.groupId, person, month)).days;
    } catch (e) {
      error = e instanceof ApiError && e.status === 404 ? 'No history is shared with you for that person.' : e instanceof ApiError ? e.message : 'That did not load.';
    }
  }
  function openDay(d: string) {
    day = d;
    void replay();
  }
  const download = (format: 'gpx' | 'kml' | 'csv') =>
    act(`x${format}`, async () => {
      const blob = await api.exportLocationHistory(group.groupId, exportFrom, exportTo, format);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `famlogic-history-${exportFrom}-to-${exportTo}.${format}`;
      a.click();
      URL.revokeObjectURL(url);
    }, 'The file was made. It holds only your own history.');
</script>

<Card title="Location history">
  <div class="stack">
    <p class="quiet">Your own detailed history, kept only if you turn history on in your sharing choices. Nobody can replay it unless you gave them the history grant.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}
    <label class="f">Keep my detailed history for
      <select bind:value={keep}>{#each historyKeepChoices as c (c.days)}<option value={String(c.days)}>{c.label}</option>{/each}</select>
    </label>
    <div class="acts"><Button busy={busy === 'keep'} onclick={() => void saveKeep()}>Save how long to keep it</Button></div>

    <label class="f">Whose day
      <select bind:value={person}>
        <option value={group.membershipId}>Mine</option>
        {#each members.filter((m) => m.membershipId !== group.membershipId) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <label class="f">Month (UTC) <input type="month" bind:value={month} /></label>
    <div class="acts"><Button variant="secondary" onclick={() => void showMonth()}>Show the days with history</Button></div>
    {#if days !== null}
      {#if days.length === 0}<p class="quiet">No history in that month.</p>
      {:else}
        <ul class="plain days">{#each days as d (d.day)}<li><button type="button" class="day" onclick={() => openDay(d.day)}>{dayLine(d)}</button></li>{/each}</ul>
      {/if}
    {/if}
    <label class="f">Day (UTC) <input type="date" bind:value={day} /></label>
    <div class="acts"><Button variant="secondary" onclick={() => void replay()}>Show that day</Button></div>
    {#if lines !== null}
      {#if lines.length === 0}<p class="quiet">No points on that day.</p>
      {:else}<ul class="plain">{#each lines as l, i (i)}<li>{l}</li>{/each}</ul>{/if}
      {#if stays.length > 0}
        <p class="quiet">Arrivals and departures at saved places, kept 90 days.</p>
        <ul class="plain">{#each stays as l, i (i)}<li>{l}</li>{/each}</ul>
      {/if}
    {/if}

    <p class="quiet">Download my own history, up to 93 days at a time. It is exact, so keep the file private. Someone else's history cannot be downloaded, even with the history grant.</p>
    <label class="f">From (UTC) <input type="date" bind:value={exportFrom} /></label>
    <label class="f">To (UTC) <input type="date" bind:value={exportTo} /></label>
    <div class="acts">
      <Button variant="secondary" busy={busy === 'xcsv'} onclick={() => void download('csv')}>Download CSV</Button>
      <Button variant="secondary" busy={busy === 'xgpx'} onclick={() => void download('gpx')}>Download GPX</Button>
      <Button variant="secondary" busy={busy === 'xkml'} onclick={() => void download('kml')}>Download KML</Button>
    </div>

    <label class="f">Delete my history from this day on, or leave empty for all of it <input type="date" bind:value={deleteFrom} /></label>
    <div class="acts"><Button variant="danger" busy={busy === 'del'} onclick={() => void act('del', () => api.deleteLocationHistory(group.groupId, deleteFrom), deleteFrom ? 'Deleted from that day on.' : 'All of my history is deleted.')}>Delete my history</Button></div>
  </div>
</Card>

<style>
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input, .f select { min-height: var(--control-min); min-width: 0; }
  .day { font: inherit; text-align: left; min-height: var(--control-min); width: 100%; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: var(--s2); cursor: pointer; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; align-items: end; }
</style>
