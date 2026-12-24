<script lang="ts">
  // Who can read a person's health records. A person keeps their records to themselves. A carer is a named
  // person who may read chosen sections, read-only, until the access is ended or its end day passes. The server
  // decides who may name and end carers; this screen says plainly who can read what.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthCareGrant, type HealthCareRecords, type HealthMedicine, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { newChangeId } from '../lib/ids';
  import { allSections, headline, sectionLabels, sectionWords, when, whoReads } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let grants = $state<HealthCareGrant[]>([]);
  let members = $state<Member[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  const named = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';

  let open = $state(false);
  let forWho = $state('');
  let carer = $state('');
  let picked = $state<string[]>([...allSections]);
  let endsOn = $state('');
  let logDoses = $state(false);
  let readEps = $state(false);
  let addEps = $state(false);

  let reading = $state<{ who: string; subject: string; data: HealthCareRecords } | null>(null);

  async function load() {
    try {
      grants = (await api.healthCare(group.groupId)).grants;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load who can read health records.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => {
    void load();
    api.members(group.groupId).then((r) => (members = r.members)).catch(() => {});
  });
  $effect(() => {
    void refresh;
    void load();
  });

  const mineGrants = $derived(grants.filter((g) => g.mine));
  const others = $derived(grants.filter((g) => !g.mine && g.carer !== group.membershipId));
  const iCare = $derived(grants.filter((g) => g.carer === group.membershipId));
  const people = $derived(members.filter((m) => !m.suspended));

  function start() {
    open = true;
    error = '';
    forWho = group.membershipId;
    carer = '';
    picked = [...allSections];
    endsOn = '';
    logDoses = false;
    readEps = false;
    addEps = false;
  }
  // A younger child's carers start with both switches on, because they are named by a Group Admin and the child
  // cannot end it. For anyone else it stays their own choice, off until they turn it on.
  function chose() {
    const young = forWho !== group.membershipId;
    readEps = young;
    addEps = young;
  }
  function toggle(id: string) {
    picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id];
  }
  async function name() {
    busy = 'name';
    try {
      await api.nameHealthCarer(group.groupId, {
        carer,
        subject: forWho === group.membershipId ? undefined : forWho,
        sections: picked as never,
        endsOn: endsOn || undefined,
        logDoses: logDoses && picked.includes('medicines') ? true : undefined,
        readEpisodes: readEps ? true : undefined,
        addEpisodes: readEps && addEps ? true : undefined,
      });
      open = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not name a carer.';
    } finally {
      busy = '';
    }
  }
  async function end(g: HealthCareGrant) {
    busy = 'e' + g.id;
    try {
      await api.endHealthCare(group.groupId, g.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not end this access.';
    } finally {
      busy = '';
    }
  }
  async function read(g: HealthCareGrant) {
    busy = 'r' + g.id;
    try {
      reading = { who: named(g.subject), subject: g.subject, data: await api.healthCareRecords(group.groupId, g.subject) };
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not read these records.';
    } finally {
      busy = '';
    }
  }
  const endWords = (g: HealthCareGrant) => (g.endsOn ? ` until ${g.endsOn}` : '') + (g.logDoses ? ', and can record doses' : '') + (g.readEpisodes ? (g.addEpisodes ? ', and can read and add visit notes and illness episodes' : ', and can read visit notes and illness episodes') : '');

  // A carer allowed to record doses logs one for the person's medicine. The dose is always kept; a warning only
  // says another dose is closer than the time the person typed. The app never suggests a dose or a time.
  let addingNote = $state<'visit' | 'episode' | null>(null);
  let noteTitle = $state('');
  let noteDay = $state('');
  let noteText = $state('');
  async function addNote() {
    const kind = addingNote;
    if (!kind || !reading) return;
    busy = 'note';
    try {
      if (kind === 'visit') {
        await api.addHealthCareAppointment(group.groupId, reading.subject, { title: noteTitle.trim(), day: noteDay || undefined, notes: noteText.trim() || undefined, changeId: newChangeId() });
      } else {
        await api.addHealthCareIllness(group.groupId, reading.subject, {
          title: noteTitle.trim(),
          started: noteDay,
          log: noteText.trim() ? [{ day: noteDay, text: noteText.trim() }] : undefined,
          changeId: newChangeId(),
        });
      }
      addingNote = null;
      const who = reading.who;
      const subject = reading.subject;
      reading = { who, subject, data: await api.healthCareRecords(group.groupId, subject) };
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this.';
    } finally {
      busy = '';
    }
  }
  async function takeBack(kind: 'visit' | 'episode', id: string) {
    if (!reading) return;
    busy = 'back';
    try {
      if (kind === 'visit') await api.deleteHealthCareAppointment(group.groupId, id);
      else await api.deleteHealthCareIllness(group.groupId, id);
      const who = reading.who;
      const subject = reading.subject;
      reading = { who, subject, data: await api.healthCareRecords(group.groupId, subject) };
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not take this back.';
    } finally {
      busy = '';
    }
  }
  let giving = $state<{ subject: string; medicine: HealthMedicine } | null>(null);
  let outcome = $state<'taken' | 'skipped'>('taken');
  let doseNote = $state('');
  let warning = $state('');
  async function giveDose() {
    const g = giving;
    if (!g || !reading) return;
    busy = 'dose';
    try {
      const r = await api.addHealthCareDose(group.groupId, g.subject, g.medicine.id, { outcome, note: doseNote.trim() || undefined, changeId: newChangeId() });
      warning = r.warning ?? '';
      giving = null;
      doseNote = '';
      const who = reading.who;
      reading = { who, subject: g.subject, data: await api.healthCareRecords(group.groupId, g.subject) };
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not record this dose.';
    } finally {
      busy = '';
    }
  }
</script>

<section class="care" aria-label="Who can read health records">
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  <h3 class="section-label">Who can read my records</h3>
  {#each whoReads(mineGrants, named) as line (line)}<p class="line">{line}</p>{/each}
  {#if loaded && mineGrants.length}
    <ul class="plain">
      {#each mineGrants as g (g.id)}
        <li class="card">
          <div class="head"><strong>{named(g.carer)}</strong><span class="quiet">reads {sectionWords(g.sections)}{endWords(g)}</span></div>
          {#if g.canEnd}
            <div class="acts"><Button variant="secondary" disabled={busy === 'e' + g.id} onclick={() => void end(g)}>End access for {named(g.carer)}</Button></div>
          {:else}
            <p class="quiet">A Group Admin named this person and can end it. You cannot end it yourself.</p>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  <div class="acts"><Button onclick={start}>Name a carer</Button></div>

  {#if others.length}
    <h3 class="section-label">Carers I look after for others</h3>
    <ul class="plain">
      {#each others as g (g.id)}
        <li class="card">
          <div class="head"><strong>{named(g.subject)}</strong><span class="quiet">{named(g.carer)} reads {sectionWords(g.sections)}{endWords(g)}</span></div>
          {#if g.canEnd}<div class="acts"><Button variant="secondary" disabled={busy === 'e' + g.id} onclick={() => void end(g)}>End access for {named(g.carer)}</Button></div>{/if}
        </li>
      {/each}
    </ul>
  {/if}

  <h3 class="section-label">People I care for</h3>
  {#if loaded && iCare.length === 0}
    <EmptyState what="No one has named you as a carer." />
  {:else}
    <ul class="plain">
      {#each iCare as g (g.id)}
        <li class="card">
          <div class="head"><strong>{named(g.subject)}</strong><span class="quiet">you read {sectionWords(g.sections)}{endWords(g)}</span></div>
          <div class="acts">
            <Button variant="secondary" disabled={busy === 'r' + g.id} onclick={() => void read(g)}>Read {named(g.subject)}'s records</Button>
            <Button variant="secondary" disabled={busy === 'e' + g.id} onclick={() => void end(g)}>Stop caring for {named(g.subject)}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if open}
  <Dialog open={true} title="Name a carer" onclose={() => (open = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <p class="quiet">A carer reads what you choose and never changes what was written. You can also let them record doses or add visit notes and illness episodes. You can end it at any time. A Group Admin can end it only for someone who cannot end it themselves.</p>
    <label class="f">Whose records
      <select bind:value={forWho} onchange={chose}>
        <option value={group.membershipId}>Mine</option>
        {#each people.filter((m) => m.membershipId !== group.membershipId) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <label class="f">Carer
      <select bind:value={carer}>
        <option value="">Choose a person</option>
        {#each people.filter((m) => m.membershipId !== forWho) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <fieldset class="f">
      <legend>What they can read</legend>
      {#each allSections as s (s)}
        <label class="check"><input type="checkbox" checked={picked.includes(s)} onchange={() => toggle(s)} /> {sectionLabels[s]}</label>
      {/each}
      <button type="button" class="link" onclick={() => (picked = [...allSections])}>Choose everything</button>
    </fieldset>
    {#if picked.includes('medicines')}
      <label class="check"><input type="checkbox" bind:checked={logDoses} /> Let them record that a dose was given</label>
    {/if}
    <fieldset class="f">
      <legend>Visit notes and illness episodes</legend>
      <label class="check"><input type="checkbox" bind:checked={readEps} onchange={() => { if (!readEps) addEps = false; }} /> Let them read visit notes and illness episodes</label>
      <label class="check"><input type="checkbox" bind:checked={addEps} disabled={!readEps} /> Let them add visit notes and illness episodes too</label>
      <p class="quiet">These are kept apart from the sections above. They are not put on the calendar.</p>
    </fieldset>
    <label class="f">Until, if it should end by itself <input type="date" bind:value={endsOn} /></label>
    {#snippet actions()}
      <Button disabled={!carer || picked.length === 0 || busy === 'name'} onclick={() => void name()}>Let them read</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if addingNote && reading}
  <Dialog open={true} title={addingNote === 'visit' ? 'Add a visit note' : 'Add an illness episode'} onclose={() => (addingNote = null)}>
    <p class="quiet">It joins {reading.who}'s own list and says you added it. {reading.who} can take it back.</p>
    <label class="f">{addingNote === 'visit' ? 'What the visit is' : 'What it was'} <input bind:value={noteTitle} maxlength="100" /></label>
    <label class="f">{addingNote === 'visit' ? 'The day, if known' : 'The day it began'} <input type="date" bind:value={noteDay} /></label>
    <label class="f">{addingNote === 'visit' ? 'Notes' : 'A first note, if any'} <input bind:value={noteText} maxlength={addingNote === 'visit' ? 2000 : 500} /></label>
    {#snippet actions()}
      <Button disabled={!noteTitle.trim() || (addingNote === 'episode' && !noteDay) || busy === 'note'} onclick={() => void addNote()}>Save</Button>
      <Button variant="secondary" onclick={() => (addingNote = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if giving}
  <Dialog open={true} title={`Record a dose of ${giving.medicine.name}`} onclose={() => (giving = null)}>
    <label class="f">What happened
      <select bind:value={outcome}>
        <option value="taken">It was given</option>
        <option value="skipped">It was skipped</option>
      </select>
    </label>
    <label class="f">Note, if any <input bind:value={doseNote} maxlength="500" /></label>
    {#snippet actions()}
      <Button disabled={busy === 'dose'} onclick={() => void giveDose()}>Record it</Button>
      <Button variant="secondary" onclick={() => (giving = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if reading}
  <Dialog open={true} title={`${reading.who}'s records`} onclose={() => (reading = null)}>
    <p class="quiet">Read only. You see {sectionWords(reading.data.sections)}. Each time you read these is written to the audit log.</p>
    {#if reading.data.entries.length}
      <h4 class="section-label">Measurements, water and sleep</h4>
      <ul class="plain">{#each reading.data.entries as e (e.id)}<li class="card"><strong>{headline(e)}</strong><span class="quiet">{when(e.at)}</span></li>{/each}</ul>
    {/if}
    {#if reading.data.medicines.length}
      <h4 class="section-label">Medicines</h4>
      {#if warning}<Banner kind="warn">{warning} The dose is kept.</Banner>{/if}
      <ul class="plain">
        {#each reading.data.medicines as m (m.id)}
          <li class="card">
            <strong>{m.name}</strong>{#if m.dose}<span class="quiet">{m.dose}</span>{/if}{#if m.note}<span>{m.note}</span>{/if}
            {#each (reading.data.doses ?? []).filter((d) => d.medicineId === m.id).slice(0, 3) as d (d.id)}
              <span class="quiet">{d.outcome === 'taken' ? 'Taken' : 'Skipped'} {when(d.at)}{d.by ? `, recorded by ${named(d.by)}` : ''}</span>
            {/each}
            {#if reading.data.canLog}<div class="acts"><Button variant="secondary" onclick={() => { giving = { subject: reading?.subject ?? '', medicine: m }; outcome = 'taken'; warning = ''; }}>Record a dose of {m.name}</Button></div>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if reading.data.conditions.length}
      <h4 class="section-label">Allergies and conditions</h4>
      <ul class="plain">{#each reading.data.conditions as c (c.id)}<li class="card"><strong>{c.name}</strong><span class="quiet">{c.kind === 'allergy' ? 'Allergy' : 'Condition'}</span>{#if c.detail}<span>{c.detail}</span>{/if}</li>{/each}</ul>
    {/if}
    {#if reading.data.readEpisodes}
      <h4 class="section-label">Visit notes</h4>
      {#if reading.data.canAddEpisodes}<div class="acts"><Button variant="secondary" onclick={() => { addingNote = 'visit'; noteTitle = ''; noteDay = ''; noteText = ''; }}>Add a visit note</Button><Button variant="secondary" onclick={() => { addingNote = 'episode'; noteTitle = ''; noteDay = ''; noteText = ''; }}>Add an illness episode</Button></div>{/if}
      <ul class="plain">
        {#each reading.data.appointments ?? [] as a (a.id)}
          <li class="card">
            <strong>{a.title}</strong>{#if a.day}<span class="quiet">{a.day}</span>{/if}
            {#each a.questions as q (q)}<span>{q}</span>{/each}{#if a.notes}<span>{a.notes}</span>{/if}
            {#if a.by}<span class="quiet">Added by {named(a.by)}</span>{/if}
            {#if a.by === group.membershipId}<div class="acts"><Button variant="secondary" onclick={() => void takeBack('visit', a.id)}>Take back</Button></div>{/if}
          </li>
        {:else}<li class="quiet">No visit notes yet.</li>{/each}
      </ul>
      <h4 class="section-label">Illness episodes</h4>
      <ul class="plain">
        {#each reading.data.illnesses ?? [] as i (i.id)}
          <li class="card">
            <strong>{i.title}</strong><span class="quiet">From {i.started}{i.ended ? ` to ${i.ended}` : ''}</span>
            {#each i.log as l (l.day + l.text)}<span>{l.day}: {l.text}</span>{/each}
            {#if i.by}<span class="quiet">Added by {named(i.by)}</span>{/if}
            {#if i.by === group.membershipId}<div class="acts"><Button variant="secondary" onclick={() => void takeBack('episode', i.id)}>Take back</Button></div>{/if}
          </li>
        {:else}<li class="quiet">No illness episodes yet.</li>{/each}
      </ul>
    {/if}
    {#if !reading.data.entries.length && !reading.data.medicines.length && !reading.data.conditions.length && !reading.data.readEpisodes}
      <p class="quiet">Nothing has been added to these sections yet.</p>
    {/if}
    {#snippet actions()}<Button variant="secondary" onclick={() => (reading = null)}>Close</Button>{/snippet}
  </Dialog>
{/if}

<style>
  .care { display: grid; gap: var(--s3); min-width: 0; margin-top: var(--s3); }
  h3, h4 { margin: 0; }
  .line { margin: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); box-shadow: var(--shadow); background: var(--c-surface); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; border: 0; padding: 0; }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .link { background: none; border: 0; color: inherit; text-decoration: underline; text-align: left; padding: 0; font: inherit; min-height: var(--control-min); }
  input:not([type='checkbox']), select { font: inherit; width: 100%; box-sizing: border-box; }
</style>
