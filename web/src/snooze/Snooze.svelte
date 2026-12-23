<script lang="ts">
  // Put one task's reminder off, for me only. The shortcuts are my own list; a custom date and time is always there.
  import { Api, ApiError, type MySetting, type Place, type ReminderSnooze } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { chosen, SHORTCUTS, toValue } from './shortcuts';

  let { api, groupId, recordRef, title, ondone, onclose }: { api: Api; groupId: string; recordRef: string; title: string; ondone: () => void; onclose: () => void } = $props();

  const KEY = 'snooze.shortcuts';
  let value = $state<string | null>(null);
  let mine = $state<ReminderSnooze[]>([]);
  let custom = $state('');
  let places = $state<Place[]>([]);
  let placeId = $state('');
  let editing = $state(false);
  let picked = $state<string[]>([]);
  let error = $state('');
  let busy = $state(false);
  const list = $derived(chosen(value));
  const placeName = (id?: string) => places.find((p) => p.id === id)?.name ?? 'that place';
  // Until the person arrives, and never longer than a day: a reminder is not lost while location is off.
  const atPlace = () => until(new Date(Date.now() + 24 * 3600_000), placeId);
  const show = (iso: string) => new Date(iso).toLocaleString([], { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });

  async function load() {
    try {
      const [s, sn, pl] = await Promise.all([api.mySettings(groupId), api.reminderSnoozes(groupId), api.places(groupId).catch(() => ({ places: [] as Place[] }))]);
      places = pl.places;
      const m = s.settings.find((x: MySetting) => x.key === KEY);
      value = typeof m?.value === 'string' ? m.value : null;
      mine = sn.snoozes.filter((x) => x.recordRef === recordRef);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not open this.';
    }
  }
  $effect(() => void load());

  async function until(at: Date, place?: string) {
    error = '';
    busy = true;
    try {
      await api.snoozeReminder(groupId, recordRef, at.toISOString(), place);
      ondone();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not snooze that.';
    } finally {
      busy = false;
    }
  }
  async function cancel(id: string) {
    error = '';
    try {
      await api.cancelSnooze(groupId, id);
      mine = mine.filter((x) => x.id !== id);
      ondone();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not cancel that.';
    }
  }
  const flip = (id: string) => (picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id]);
  function startEdit() {
    picked = list.map((s) => s.id);
    editing = true;
  }
  async function saveList() {
    error = '';
    try {
      // Keep my order for the ones still ticked, then add newly ticked ones after.
      const next = [...picked.filter((id) => list.some((s) => s.id === id)), ...picked.filter((id) => !list.some((s) => s.id === id))];
      const v = toValue(chosen(next.join(',')));
      await api.setMySetting(groupId, KEY, v);
      value = v;
      editing = false;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save your shortcuts.';
    }
  }
</script>

<Dialog open={true} title="Snooze {title}" {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <p class="hint">Only your own reminder moves. The due date and everyone else's reminders stay as they are.</p>
  {#each mine as s (s.id)}
    <div class="row">
      <span>{s.placeId ? `Comes back when you get to ${placeName(s.placeId)}, or ${show(s.wakeAt)} if you have not. It needs your location to be shared.` : `Snoozed until ${show(s.wakeAt)}`}</span>
      <Button variant="secondary" onclick={() => void cancel(s.id)}>Cancel snooze</Button>
    </div>
  {/each}
  {#if editing}
    <fieldset>
      <legend>Shown in my list</legend>
      {#each SHORTCUTS as s (s.id)}
        <label class="check"><input type="checkbox" checked={picked.includes(s.id)} onchange={() => flip(s.id)} /> {s.label}</label>
      {/each}
    </fieldset>
    <div class="row">
      <Button onclick={() => void saveList()}>Save my list</Button>
      <Button variant="secondary" onclick={() => (editing = false)}>Cancel</Button>
    </div>
  {:else}
    <div class="shortcuts">
      {#each list as s (s.id)}
        <Button variant="secondary" disabled={busy} onclick={() => void until(s.at(new Date()))}>{s.label}</Button>
      {/each}
    </div>
    <label class="field">Pick a date and time
      <input type="datetime-local" bind:value={custom} />
    </label>
    {#if places.length > 0}
      <label class="field">Until I get to
        <select bind:value={placeId}>
          <option value="">Choose a place</option>
          {#each places as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </select>
      </label>
      <div class="row"><Button variant="secondary" disabled={!placeId || busy} onclick={() => void atPlace()}>Snooze until I get there</Button></div>
    {/if}
    <div class="row">
      <Button disabled={!custom || busy} onclick={() => void until(new Date(custom))}>Snooze until then</Button>
      <Button variant="secondary" onclick={startEdit}>Change my shortcuts</Button>
    </div>
  {/if}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .hint { color: var(--c-muted); margin: 0 0 var(--s3); }
  .row, .shortcuts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-bottom: var(--s3); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  input[type='checkbox'] { width: var(--control-min); height: var(--control-min); flex: none; }
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); }
  legend { padding: 0; margin-bottom: var(--s1); }
  .field { display: grid; gap: var(--s1); margin-bottom: var(--s3); }
</style>
