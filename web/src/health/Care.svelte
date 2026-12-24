<script lang="ts">
  // Who can read a person's health records. A person keeps their records to themselves. A carer is a named
  // person who may read chosen sections, read-only, until the access is ended or its end day passes. The server
  // decides who may name and end carers; this screen says plainly who can read what.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthCareGrant, type HealthCareRecords, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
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

  let reading = $state<{ who: string; data: HealthCareRecords } | null>(null);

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
      reading = { who: named(g.subject), data: await api.healthCareRecords(group.groupId, g.subject) };
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not read these records.';
    } finally {
      busy = '';
    }
  }
  const endWords = (g: HealthCareGrant) => (g.endsOn ? ` until ${g.endsOn}` : '');
</script>

<section class="care" aria-label="Who can read health records">
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  <h3>Who can read my records</h3>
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
    <h3>Carers I look after for others</h3>
    <ul class="plain">
      {#each others as g (g.id)}
        <li class="card">
          <div class="head"><strong>{named(g.subject)}</strong><span class="quiet">{named(g.carer)} reads {sectionWords(g.sections)}{endWords(g)}</span></div>
          {#if g.canEnd}<div class="acts"><Button variant="secondary" disabled={busy === 'e' + g.id} onclick={() => void end(g)}>End access for {named(g.carer)}</Button></div>{/if}
        </li>
      {/each}
    </ul>
  {/if}

  <h3>People I care for</h3>
  {#if loaded && iCare.length === 0}
    <EmptyState what="No one has named you as a carer. When someone does, you can read the sections they chose here." />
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
    <p class="quiet">A carer can only read, never change. You choose what they read, and you can end it at any time. A Group Admin can end it only for someone who cannot end it themselves.</p>
    <label class="f">Whose records
      <select bind:value={forWho}>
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
    <label class="f">Until, if it should end by itself <input type="date" bind:value={endsOn} /></label>
    {#snippet actions()}
      <Button disabled={!carer || picked.length === 0 || busy === 'name'} onclick={() => void name()}>Let them read</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if reading}
  <Dialog open={true} title={`${reading.who}'s records`} onclose={() => (reading = null)}>
    <p class="quiet">Read only. You see {sectionWords(reading.data.sections)}. Each time you read these is written to the audit log.</p>
    {#if reading.data.entries.length}
      <h4>Measurements, water and sleep</h4>
      <ul class="plain">{#each reading.data.entries as e (e.id)}<li class="card"><strong>{headline(e)}</strong><span class="quiet">{when(e.at)}</span></li>{/each}</ul>
    {/if}
    {#if reading.data.medicines.length}
      <h4>Medicines</h4>
      <ul class="plain">{#each reading.data.medicines as m (m.id)}<li class="card"><strong>{m.name}</strong>{#if m.dose}<span class="quiet">{m.dose}</span>{/if}{#if m.note}<span>{m.note}</span>{/if}</li>{/each}</ul>
    {/if}
    {#if reading.data.conditions.length}
      <h4>Allergies and conditions</h4>
      <ul class="plain">{#each reading.data.conditions as c (c.id)}<li class="card"><strong>{c.name}</strong><span class="quiet">{c.kind === 'allergy' ? 'Allergy' : 'Condition'}</span>{#if c.detail}<span>{c.detail}</span>{/if}</li>{/each}</ul>
    {/if}
    {#if !reading.data.entries.length && !reading.data.medicines.length && !reading.data.conditions.length}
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
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; border: 0; padding: 0; }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .link { background: none; border: 0; color: inherit; text-decoration: underline; text-align: left; padding: 0; font: inherit; min-height: var(--control-min); }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
