<script lang="ts">
  // Medicines: what a person takes and when they took it. Everything is what they typed, including the
  // time between doses: the app never suggests a dose or a gap. A repeat dose closer than the gap
  // they set shows a warning and can still be logged.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthDose, type HealthMedicine } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { agoWords, fromLocalInput, gapFields, gapMinutes, gapWords, localInput, minutesWords, nearDose, when } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let meds = $state<HealthMedicine[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let notice = $state('');
  let busy = $state('');

  let open = $state(false);
  let editing = $state<HealthMedicine | null>(null);
  let name = $state('');
  let dose = $state('');
  let gap = $state('');
  let gapUnit = $state<'minutes' | 'hours'>('hours');
  let refillOn = $state('');
  let stoppedOn = $state('');
  let note = $state('');

  let logging = $state<HealthMedicine | null>(null);
  let history = $state<HealthDose[]>([]);
  let doseAt = $state('');
  let outcome = $state<'taken' | 'skipped'>('taken');
  let doseNote = $state('');
  let confirming = $state(false);

  let viewing = $state<HealthMedicine | null>(null);
  let viewed = $state<HealthDose[]>([]);

  async function load() {
    try {
      meds = (await api.healthMedicines(group.groupId)).medicines;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your medicines.';
    } finally {
      loaded = true;
    }
  }
  let people = $state<{ membershipId: string; displayName: string }[]>([]);
  const giver = (id: string) => people.find((m) => m.membershipId === id)?.displayName ?? 'a carer';
  onMount(() => {
    void load();
    api.members(group.groupId).then((r) => (people = r.members)).catch(() => {});
  });
  $effect(() => {
    void refresh;
    void load();
  });

  function start(m: HealthMedicine | null) {
    editing = m;
    open = true;
    error = '';
    name = m?.name ?? '';
    dose = m?.dose ?? '';
    const g = gapFields(m?.minGapMinutes ?? 0);
    gap = g.amount;
    gapUnit = g.unit;
    refillOn = m?.refillOn ?? '';
    stoppedOn = m?.stoppedOn ?? '';
    note = m?.note ?? '';
  }
  async function save() {
    const minutes = gapMinutes(gap, gapUnit);
    if (minutes === -1) {
      error = 'The time between doses is a whole number of minutes, or hours such as 4 or 1.5, up to a week.';
      return;
    }
    busy = 'save';
    const body = { name: name.trim(), dose: dose.trim(), note: note.trim(), minGapMinutes: minutes, refillOn, stoppedOn };
    try {
      if (editing) await api.editHealthMedicine(group.groupId, editing.id, { ...body, baseRevision: editing.revision, changeId: newChangeId() });
      else await api.addHealthMedicine(group.groupId, { ...body, changeId: newChangeId() });
      open = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that medicine.';
    } finally {
      busy = '';
    }
  }
  async function remove(m: HealthMedicine) {
    busy = 'd' + m.id;
    try {
      await api.deleteHealthMedicine(group.groupId, m.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete that medicine.';
    } finally {
      busy = '';
    }
  }

  async function startDose(m: HealthMedicine) {
    logging = m;
    error = '';
    confirming = false;
    outcome = 'taken';
    doseNote = '';
    doseAt = localInput(new Date().toISOString());
    history = [];
    try {
      history = (await api.healthDoses(group.groupId, m.id)).doses;
    } catch {
      history = [];
    }
  }
  const near = $derived(logging && outcome === 'taken' && fromLocalInput(doseAt) ? nearDose(history, fromLocalInput(doseAt), logging.minGapMinutes) : null);

  async function logDose() {
    const m = logging;
    const at = fromLocalInput(doseAt);
    if (!m) return;
    if (!at) {
      error = 'Enter when it was, for example 8:30 this morning.';
      return;
    }
    if (near && !confirming) {
      confirming = true;
      return;
    }
    busy = 'dose';
    try {
      const r = await api.addHealthDose(group.groupId, m.id, { at, outcome, note: doseNote.trim() || undefined, changeId: newChangeId() });
      notice = r.warning ?? '';
      logging = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not record that dose.';
    } finally {
      busy = '';
    }
  }

  async function showHistory(m: HealthMedicine) {
    viewing = m;
    viewed = [];
    try {
      viewed = (await api.healthDoses(group.groupId, m.id)).doses;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the history.';
    }
  }
  async function takeBack(d: HealthDose) {
    busy = 'x' + d.id;
    try {
      await api.deleteHealthDose(group.groupId, d.id);
      if (viewing) viewed = (await api.healthDoses(group.groupId, viewing.id)).doses;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not take that dose back.';
    } finally {
      busy = '';
    }
  }
</script>

<section class="meds" aria-label="Medicines">
  {#if error && !open && !logging}<Banner kind="error">{error}</Banner>{/if}
  {#if notice}<Banner kind="warn">{notice} The dose is on record.</Banner>{/if}
  <p class="quiet">Only you can see your medicines. FamLogic never suggests a dose or a time between doses; it only keeps what you type.</p>
  <div class="acts"><Button onclick={() => start(null)}>Add a medicine</Button></div>
  {#if loaded && meds.length === 0}
    <EmptyState what="No medicines yet." />
  {:else}
    <ul class="plain">
      {#each meds as m (m.id)}
        <li class="card">
          <div class="head"><strong>{m.name}</strong>{#if m.dose}<span class="quiet">{m.dose}</span>{/if}</div>
          <p class="quiet">{gapWords(m.minGapMinutes)}</p>
          {#if m.refillOn}<p class="quiet">Refill on {m.refillOn}</p>{/if}
          {#if m.stoppedOn}<p class="quiet">Stopped on {m.stoppedOn}</p>{/if}
          {#if m.note}<p class="note">{m.note}</p>{/if}
          <div class="acts">
            <Button onclick={() => void startDose(m)}>Log a dose of {m.name}</Button>
            <Button variant="secondary" onclick={() => void showHistory(m)}>History of {m.name}</Button>
            <Button variant="secondary" onclick={() => start(m)}>Change {m.name}</Button>
            <Button variant="secondary" disabled={busy === 'd' + m.id} onclick={() => void remove(m)}>Delete {m.name}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if open}
  <Dialog open={true} title={editing ? `Change ${editing.name}` : 'Add a medicine'} onclose={() => (open = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f">Name <input bind:value={name} maxlength="80" /></label>
    <label class="f">Dose, as you take it <input bind:value={dose} maxlength="80" /></label>
    <fieldset class="who">
      <legend>Time between doses, if you want a warning</legend>
      <div class="pair">
        <label class="f">How long <input bind:value={gap} inputmode="decimal" /></label>
        <label class="f">In
          <select bind:value={gapUnit}>
            <option value="hours">Hours</option>
            <option value="minutes">Minutes</option>
          </select>
        </label>
      </div>
      <p class="quiet">You choose this. Leave it empty for no warning. It only warns; it never stops you logging a dose.</p>
    </fieldset>
    <label class="f">Refill on, if you know <input type="date" bind:value={refillOn} /></label>
    <label class="f">Stopped on, if you stopped <input type="date" bind:value={stoppedOn} /></label>
    <label class="f">A note, if you like <input bind:value={note} maxlength="500" /></label>
    {#snippet actions()}
      <Button disabled={!name.trim() || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if logging}
  <Dialog open={true} title="Log a dose of {logging.name}" onclose={() => (logging = null)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f">What happened
      <select bind:value={outcome} onchange={() => (confirming = false)}>
        <option value="taken">Taken</option>
        <option value="skipped">Skipped</option>
      </select>
    </label>
    <label class="f">When <input type="datetime-local" bind:value={doseAt} oninput={() => (confirming = false)} /></label>
    <label class="f">A note, if you like <input bind:value={doseNote} maxlength="500" /></label>
    {#if near}
      <Banner kind="warn">
        Another dose is on record {minutesWords(near.mins)} away{agoWords(near.at, Date.now()) ? `, taken ${agoWords(near.at, Date.now())} ago` : ''}. That is closer than the {gapWords(logging.minGapMinutes).replace('At least ', '').replace(' between doses', '')} you set.
      </Banner>
    {/if}
    {#snippet actions()}
      <Button disabled={busy === 'dose'} onclick={() => void logDose()}>{near && confirming ? 'Log it anyway' : near ? 'Log it' : 'Save'}</Button>
      <Button variant="secondary" onclick={() => (logging = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if viewing}
  <Dialog open={true} title="History of {viewing.name}" onclose={() => (viewing = null)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if viewed.length === 0}
      <EmptyState what="No doses yet." />
    {:else}
      <ul class="plain">
        {#each viewed as d (d.id)}
          <li class="card">
            <div class="head"><strong>{d.outcome === 'taken' ? 'Taken' : 'Skipped'}</strong><span class="quiet">{when(d.at)}{d.by ? `, recorded by ${giver(d.by)}` : ''}</span></div>
            {#if d.note}<p class="note">{d.note}</p>{/if}
            <div class="acts"><Button variant="secondary" disabled={busy === 'x' + d.id} onclick={() => void takeBack(d)}>Take back this dose</Button></div>
          </li>
        {/each}
      </ul>
    {/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (viewing = null)}>Close</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .meds { display: grid; gap: var(--s3); min-width: 0; margin-top: var(--s3); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .note { margin: 0; }
  .who { border: 2px solid var(--c-line); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2); display: grid; gap: var(--s2); min-width: 0; }
  .pair { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s2); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
