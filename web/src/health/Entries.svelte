<script lang="ts">
  // Health: a person's own measurements, water and sleep. Only the person who kept an entry
  // can read it; no role, grant or Group Admin status changes that, and the server decides.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthEntry } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { fromLocalInput, headline, localInput, metricLabel, metrics, waterUnits, when } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let entries = $state<HealthEntry[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  let show = $state<'all' | 'measure' | 'water' | 'sleep'>('all');

  let open = $state(false);
  let editing = $state<HealthEntry | null>(null);
  let kind = $state<'measure' | 'water' | 'sleep'>('measure');
  let metric = $state('weight');
  let custom = $state('');
  let value = $state('');
  let unit = $state('kg');
  let at = $state('');
  let began = $state('');
  let quality = $state('');
  let nap = $state(false);
  let note = $state('');
  let estimated = $state(false);

  const shown = $derived(show === 'all' ? entries : entries.filter((e) => e.kind === show));

  async function load() {
    try {
      entries = (await api.healthEntries(group.groupId, { limit: 500 })).entries;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your entries.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void load();
  });

  function start(e: HealthEntry | null) {
    editing = e;
    open = true;
    error = '';
    kind = e?.kind ?? 'measure';
    const known = metrics.some((m) => m.id === e?.metric);
    metric = e ? (known ? (e.metric as string) : 'custom') : 'weight';
    custom = e && !known ? (e.metric ?? '') : '';
    value = e?.value ?? '';
    unit = e ? e.unit : 'kg';
    at = localInput(e?.at ?? new Date().toISOString());
    began = e?.startedAt ? localInput(e.startedAt) : '';
    quality = e?.quality ? String(e.quality) : '';
    nap = e?.nap ?? false;
    note = e?.note ?? '';
    estimated = e?.source === 'estimated';
  }
  function pickMetric(id: string) {
    metric = id;
    const m = metrics.find((x) => x.id === id);
    if (m && !editing) unit = m.units[0];
  }
  function pickKind(k: 'measure' | 'water' | 'sleep') {
    kind = k;
    if (editing) return;
    unit = k === 'water' ? waterUnits[0] : k === 'measure' ? (metrics.find((m) => m.id === metric)?.units[0] ?? '') : '';
  }
  const unitChoices = $derived(kind === 'water' ? waterUnits : (metrics.find((m) => m.id === metric)?.units ?? []));

  async function save() {
    const when_ = fromLocalInput(at);
    if (!when_) {
      error = 'Enter when it was, for example 8:30 this morning.';
      return;
    }
    const body: Record<string, unknown> = { at: when_, note: note.trim(), source: estimated ? 'estimated' : 'manual' };
    if (kind === 'measure') {
      body.metric = metric === 'custom' ? custom.trim() : metric;
      body.value = value.trim();
      body.unit = unit.trim();
    } else if (kind === 'water') {
      body.value = value.trim();
      body.unit = unit.trim();
    } else {
      const b = fromLocalInput(began);
      if (!b) {
        error = 'Enter when the sleep began.';
        return;
      }
      body.startedAt = b;
      body.quality = quality ? Number(quality) : undefined;
      body.nap = nap;
    }
    busy = 'save';
    try {
      if (editing) await api.editHealthEntry(group.groupId, editing.id, { ...body, baseRevision: editing.revision, changeId: newChangeId() } as never);
      else await api.addHealthEntry(group.groupId, { ...body, kind, changeId: newChangeId() } as never);
      open = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that entry.';
    } finally {
      busy = '';
    }
  }
  async function remove(e: HealthEntry) {
    busy = 'd' + e.id;
    try {
      await api.deleteHealthEntry(group.groupId, e.id);
      await load();
    } catch (x) {
      error = x instanceof ApiError ? x.message : 'Could not delete that entry.';
    } finally {
      busy = '';
    }
  }
</script>

<section class="health" aria-label="Health">
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  <p class="quiet">Only you can see these entries. Not a Group Admin, not a parent, not anyone else in the group.</p>
  <div class="acts">
    <Button onclick={() => start(null)}>Add an entry</Button>
    <label class="f inline">Show
      <select bind:value={show}>
        <option value="all">Everything</option>
        <option value="measure">Measurements</option>
        <option value="water">Water</option>
        <option value="sleep">Sleep</option>
      </select>
    </label>
  </div>
  {#if loaded && shown.length === 0}
    <EmptyState what="No entries yet." />
  {:else}
    <ul class="plain">
      {#each shown as e (e.id)}
        <li class="card">
          <div class="head"><strong>{headline(e)}</strong><span class="quiet">{when(e.at)}</span></div>
          {#if e.source === 'estimated'}<p class="quiet">Estimated</p>{/if}
          {#if e.note}<p class="note">{e.note}</p>{/if}
          <div class="acts">
            <Button variant="secondary" onclick={() => start(e)}>Change {metricLabel(e.metric) || e.kind}</Button>
            <Button variant="secondary" disabled={busy === 'd' + e.id} onclick={() => void remove(e)}>Delete {metricLabel(e.metric) || e.kind}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if open}
  <Dialog open={true} title={editing ? 'Change this entry' : 'Add an entry'} onclose={() => (open = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if !editing}
      <label class="f">What it is
        <select value={kind} onchange={(e) => pickKind(e.currentTarget.value as 'measure' | 'water' | 'sleep')}>
          <option value="measure">A measurement</option>
          <option value="water">Water</option>
          <option value="sleep">Sleep</option>
        </select>
      </label>
    {/if}
    {#if kind === 'measure'}
      <label class="f">What was measured
        <select value={metric} onchange={(e) => pickMetric(e.currentTarget.value)}>
          {#each metrics as m (m.id)}<option value={m.id}>{m.label}</option>{/each}
          <option value="custom">Something else</option>
        </select>
      </label>
      {#if metric === 'custom'}<label class="f">Name <input bind:value={custom} maxlength="40" /></label>{/if}
    {/if}
    {#if kind !== 'sleep'}
      <label class="f">{kind === 'water' ? 'How much' : metric === 'blood_pressure' ? 'Reading, such as 120/80' : 'Reading'}
        <input bind:value inputmode={metric === 'blood_pressure' ? 'text' : 'decimal'} />
      </label>
      <label class="f">Unit
        <input bind:value={unit} list="health-units" maxlength="20" />
        <datalist id="health-units">{#each unitChoices as u (u)}<option value={u}></option>{/each}</datalist>
      </label>
      <p class="quiet">Kept exactly as you type it. Nothing is converted or rounded.</p>
    {:else}
      <label class="f">Began <input type="datetime-local" bind:value={began} /></label>
      <label class="f">Quality, if you like
        <select bind:value={quality}>
          <option value="">Not said</option>
          {#each [1, 2, 3, 4, 5] as q (q)}<option value={String(q)}>{q} of 5</option>{/each}
        </select>
      </label>
      <label class="check"><input type="checkbox" bind:checked={nap} /> This was a nap</label>
    {/if}
    <label class="f">{kind === 'sleep' ? 'Ended' : 'When'} <input type="datetime-local" bind:value={at} /></label>
    <label class="f">A note, if you like <input bind:value={note} maxlength="500" /></label>
    <label class="check"><input type="checkbox" bind:checked={estimated} /> This is an estimate</label>
    {#snippet actions()}
      <Button disabled={busy === 'save' || (kind !== 'sleep' && !value.trim())} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .health { display: grid; gap: var(--s3); min-width: 0; margin-top: var(--s3); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: end; min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .note { margin: 0; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .f.inline { margin-bottom: 0; }
  .check { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--control-min); margin-bottom: var(--s3); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
