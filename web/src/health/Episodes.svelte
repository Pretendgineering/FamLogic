<script lang="ts">
  // Illness episodes: what it was, when it began and ended, and short dated notes, all in the
  // person's own words. Private to them. They choose which episodes go on a printed summary,
  // for a doctor or a school; nothing is sent anywhere.
  import { onMount, tick } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthIllness, type HealthIllnessLine, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let items = $state<HealthIllness[]>([]);
  let loaded = $state(false);
  let members = $state<Member[]>([]);
  const named = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'a carer';
  let error = $state('');
  let busy = $state('');
  let open = $state(false);
  let editing = $state<HealthIllness | null>(null);
  let title = $state('');
  let started = $state('');
  let ended = $state('');
  let log = $state<HealthIllnessLine[]>([]);
  let picked = $state<Record<string, boolean>>({});
  let sheet = $state<HealthIllness[] | null>(null);

  async function load() {
    try {
      items = (await api.healthIllnesses(group.groupId)).illnesses;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your illness episodes.';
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

  const today = () => new Date().toISOString().slice(0, 10);
  function start(i: HealthIllness | null) {
    editing = i;
    open = true;
    error = '';
    title = i?.title ?? '';
    started = i?.started ?? today();
    ended = i?.ended ?? '';
    log = i ? i.log.map((l) => ({ ...l })) : [];
  }
  async function save() {
    busy = 'save';
    const lines = log.map((l) => ({ day: l.day, text: l.text.trim() })).filter((l) => l.text);
    try {
      if (editing) await api.editHealthIllness(group.groupId, editing.id, { title: title.trim(), started, ended, log: lines, baseRevision: editing.revision, changeId: newChangeId() });
      else await api.addHealthIllness(group.groupId, { title: title.trim(), started, ended, log: lines, changeId: newChangeId() });
      open = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = '';
    }
  }
  async function remove(i: HealthIllness) {
    busy = 'd' + i.id;
    try {
      await api.deleteHealthIllness(group.groupId, i.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete that.';
    } finally {
      busy = '';
    }
  }
  const chosen = $derived(items.filter((i) => picked[i.id]));
  async function print() {
    sheet = chosen;
    await tick();
    window.print();
  }
</script>

<section class="eps" aria-label="Illness episodes">
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  <Banner kind="warn">These notes are private to you, and to any carer you have let read them. You choose which episodes go on a printed summary.</Banner>
  <div class="acts">
    <Button onclick={() => start(null)}>Add an episode</Button>
    {#if chosen.length > 0}<Button variant="secondary" onclick={() => void print()}>Print {chosen.length === 1 ? 'the chosen episode' : `the ${chosen.length} chosen episodes`}</Button>{/if}
  </div>
  {#if loaded && items.length === 0}
    <EmptyState what="No illness episodes yet." />
  {:else}
    <ul class="plain">
      {#each items as i (i.id)}
        <li class="row-card">
          <label class="check"><input type="checkbox" bind:checked={picked[i.id]} /> <span><strong>{i.title}</strong> <span class="quiet">{i.started}{i.ended ? ` to ${i.ended}` : ', still going'}</span></span></label>
          {#if i.log.length}
            <dl>{#each i.log as l, k (k)}<dt>{l.day}</dt><dd>{l.text}</dd>{/each}</dl>
          {/if}
          {#if i.by}<p class="quiet">Added by {named(i.by)}</p>{/if}
          <div class="acts">
            {#if !i.by}<Button variant="secondary" onclick={() => start(i)}>Change {i.title}</Button>{/if}
            <Button variant="secondary" disabled={busy === 'd' + i.id} onclick={() => void remove(i)}>Delete {i.title}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if sheet}
  <div class="sheet" aria-hidden="true">
    <h1>Illness summary</h1>
    {#each sheet as i (i.id)}
      <section>
        <h2>{i.title}</h2>
        <p>{i.started}{i.ended ? ` to ${i.ended}` : ', still going'}</p>
        <dl>{#each i.log as l, k (k)}<dt>{l.day}</dt><dd>{l.text}</dd>{/each}</dl>
      </section>
    {/each}
  </div>
{/if}

{#if open}
  <Dialog open={true} title={editing ? `Change ${editing.title}` : 'Add an illness episode'} onclose={() => (open = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f">What it was <input bind:value={title} maxlength="100" /></label>
    <label class="f">The day it began <input type="date" bind:value={started} /></label>
    <label class="f">The day it ended, if it has <input type="date" bind:value={ended} /></label>
    <div class="f">
      <span>Notes by day</span>
      {#each log as _l, k (k)}
        <div class="lrow">
          <input type="date" bind:value={log[k].day} aria-label={`Day of note ${k + 1}`} />
          <input bind:value={log[k].text} maxlength="500" aria-label={`Note ${k + 1}`} />
          <Button variant="link" onclick={() => (log = log.filter((_, n) => n !== k))}>Remove note {k + 1}</Button>
        </div>
      {/each}
      <div><Button variant="secondary" onclick={() => (log = [...log, { day: today(), text: '' }])}>+ Add a note</Button></div>
    </div>
    {#snippet actions()}
      <Button disabled={!title.trim() || !started || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .eps { display: grid; gap: var(--s3); min-width: 0; margin-top: var(--s3); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
  dl { margin: var(--s2) 0 0; display: grid; grid-template-columns: max-content 1fr; gap: var(--s1) var(--s3); }
  dt { color: var(--c-muted); }
  dd { margin: 0; overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s2); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .lrow { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; }
  .lrow input[type='date'] { flex: none; }
  .lrow input:not([type='date']) { flex: 1; min-width: 8rem; }
  input:not([type='checkbox']) { box-sizing: border-box; font: inherit; }
  .sheet { display: none; }
  @media print {
    :global(body *) { visibility: hidden; }
    .sheet, .sheet :global(*) { visibility: visible; }
    .sheet { display: block; position: absolute; left: 0; top: 0; width: 100%; color: #000; background: #fff; padding: 1cm; }
    .sheet h1 { font-size: 20pt; margin: 0 0 0.4cm; }
    .sheet h2 { font-size: 14pt; margin: 0.5cm 0 0.1cm; }
    .sheet section { break-inside: avoid; }
    .sheet dl { display: grid; grid-template-columns: max-content 1fr; gap: 0.05cm 0.4cm; }
    .sheet dd { margin: 0; }
  }
</style>
