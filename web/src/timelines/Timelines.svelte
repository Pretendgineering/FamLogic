<script lang="ts">
  // Timelines: the day laid out in blocks. A change to a running block waits
  // until that block ends unless the editor chooses to apply it now.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Timeline, type TimelineBlock, type TimelineNow } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { barParts, daysWords, hhmm, minutes, spanWords, weekdayNames } from './words';

  let { api, group, members, refresh = 0 }: { api: Api; group: GroupMembership; members: Member[]; refresh?: number } = $props();

  type Row = { label: string; start: string; end: string };
  let list = $state<Timeline[]>([]);
  let nowView = $state<TimelineNow | null>(null);
  let error = $state('');
  let busy = $state('');
  let editing = $state<Timeline | null>(null);
  let making = $state(false);
  let name = $state('');
  let shared = $state(false);
  let applyNow = $state(false);
  let rows = $state<Row[]>([]);
  let assigning = $state<Timeline | null>(null);
  let follows = $state<Record<string, number[]>>({});
  let screens = $state<{ id: string; name: string }[]>([]);
  let who = $state('');
  let days = $state<number[]>([]);
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const names = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const people = $derived(members.filter((m) => !m.suspended));

  async function load() {
    try {
      const [t, n] = await Promise.all([api.timelines(group.groupId), api.timelineNow(group.groupId).catch(() => null)]);
      list = t.timelines;
      nowView = n;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load timelines.';
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>) {
    busy = key;
    try {
      await fn();
      error = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  function startNew() {
    editing = null;
    name = '';
    shared = false;
    applyNow = false;
    rows = [{ label: '', start: '07:00', end: '08:00' }];
    making = true;
  }
  function startEdit(t: Timeline) {
    editing = t;
    name = t.name;
    shared = t.audience === 'group';
    applyNow = false;
    rows = t.blocks.map((b) => ({ label: b.label, start: hhmm(b.start), end: hhmm(b.end) }));
    making = true;
  }
  const parsed = $derived(rows.map((r) => ({ label: r.label.trim(), start: minutes(r.start), end: minutes(r.end) })));
  const valid = $derived(name.trim() !== '' && parsed.every((b) => b.label !== '' && b.start >= 0 && b.end >= 0 && b.start !== b.end));

  async function save() {
    const blocks: TimelineBlock[] = parsed.map((b) => ({ start: b.start, end: b.end, label: b.label }));
    const t = editing;
    making = false;
    await act('save', () => api.saveTimeline(group.groupId, t?.id ?? null, { name: name.trim(), zone: t?.zone ?? zone, shared, applyNow, blocks }));
  }

  async function startAssign(t: Timeline) {
    assigning = t;
    who = people[0]?.membershipId ?? '';
    days = [];
    screens = [];
    if (t.audience === 'group') {
      try {
        screens = (await api.sharedScreens(group.groupId)).displays.map((d) => ({ id: 'display:' + d.id, name: d.name }));
      } catch {
        screens = [];
      }
    }
    try {
      follows = (await api.timelineAssignments(group.groupId, t.id)).assignments;
      days = follows[who] ?? [];
    } catch {
      follows = {};
    }
  }
  function pickWho() {
    days = follows[who] ?? [];
  }
  function toggle(d: number) {
    days = days.includes(d) ? days.filter((x) => x !== d) : [...days, d];
  }
  async function saveAssign() {
    const t = assigning;
    assigning = null;
    if (t) await act('assign', () => api.assignTimeline(group.groupId, t.id, who, days));
  }
</script>

<section class="timelines" aria-label="Timelines">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if nowView?.timelineId}
    <p class="now">
      {#if nowView.current}Now: <strong>{nowView.current.label}</strong>{:else}Nothing is planned right now.{/if}
      {#if nowView.next} Next: {nowView.next.label} at {hhmm(nowView.next.start)}.{/if}
    </p>
  {/if}
  <div class="top"><Button onclick={startNew}>New timeline</Button></div>
  {#if list.length === 0}
    <EmptyState what="No timelines yet. Lay out a day in blocks, then give it to the people or screens that follow it." />
  {:else}
    <ul class="list">
      {#each list as t (t.id)}
        <li class="card">
          <div class="head">
            <div class="grow">
              <div class="title">{t.name}</div>
              <div class="meta">
                <span>{t.audience === 'group' ? 'Shown to the group' : 'Private'}</span>
                {#if t.ownerId !== group.membershipId}<span>{names.get(t.ownerId) ?? 'Someone'}'s</span>{/if}
                <span>{t.zone}</span>
              </div>
            </div>
          </div>
          <div class="bar" role="img" aria-label="{t.name}: {t.blocks.map((b) => `${b.label} ${spanWords(b.start, b.end)}`).join(', ') || 'no blocks'}">
            {#each t.blocks as b, i (i)}
              {#each barParts(b.start, b.end) as part, j (j)}
                <span class="blk c{i % 5}" style:left="{part.left}%" style:width="{part.width}%"></span>
              {/each}
            {/each}
          </div>
          <ul class="blocks">
            {#each t.blocks as b, i (i)}<li>{b.label}: {spanWords(b.start, b.end)}</li>{/each}
          </ul>
          {#if t.nextFrom}<p class="quiet">A change is waiting and begins when the running block ends.</p>{/if}
          {#if t.canEdit}
            <div class="acts">
              <Button variant="secondary" onclick={() => startEdit(t)}>Edit {t.name}</Button>
              <Button variant="secondary" onclick={() => void startAssign(t)}>Who follows {t.name}</Button>
              <Button variant="secondary" busy={busy === 'r' + t.id} onclick={() => act('r' + t.id, () => api.retireTimeline(group.groupId, t.id))}>Retire {t.name}</Button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if making}
  <Dialog open={true} title={editing ? `Edit ${editing.name}` : 'New timeline'} onclose={() => (making = false)}>
    <label class="f">Name
      <input bind:value={name} maxlength="80" />
    </label>
    <label class="check"><input type="checkbox" bind:checked={shared} /> Show it to everyone in the group</label>
    {#each rows as r, i (i)}
      <fieldset class="row">
        <legend>Block {i + 1}</legend>
        <label class="f">Words
          <input bind:value={r.label} maxlength="80" />
        </label>
        <label class="f">From
          <input type="time" bind:value={r.start} />
        </label>
        <label class="f">To (earlier than From runs overnight)
          <input type="time" bind:value={r.end} />
        </label>
        <Button variant="secondary" onclick={() => (rows = rows.filter((_, k) => k !== i))}>Remove block {i + 1}</Button>
      </fieldset>
    {/each}
    <Button variant="secondary" onclick={() => (rows = [...rows, { label: '', start: '09:00', end: '10:00' }])}>Add a block</Button>
    {#if editing}
      <label class="check"><input type="checkbox" bind:checked={applyNow} /> Change the block that is running now too</label>
    {/if}
    {#snippet actions()}
      <Button disabled={!valid} onclick={() => void save()}>Save timeline</Button>
      <Button variant="secondary" onclick={() => (making = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if assigning}
  <Dialog open={true} title="Who follows {assigning.name}" onclose={() => (assigning = null)}>
    <label class="f">Person{screens.length > 0 ? ' or shared screen' : ''}
      <select bind:value={who} onchange={pickWho}>{#each people as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}{#each screens as sc (sc.id)}<option value={sc.id}>{sc.name} (shared screen)</option>{/each}</select>
    </label>
    <p class="quiet">Now following on: {daysWords(follows[who] ?? [])}.</p>
    <div class="dayset">
      {#each weekdayNames as d, i (i)}
        <label class="check"><input type="checkbox" checked={days.includes(i)} onchange={() => toggle(i)} /> {d}</label>
      {/each}
    </div>
    {#snippet actions()}
      <Button disabled={!who} onclick={() => void saveAssign()}>Save</Button>
      <Button variant="secondary" onclick={() => (assigning = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .timelines { display: grid; gap: var(--s3); min-width: 0; }
  .now { margin: 0; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .list > li { min-width: 0; }
  .card { min-width: 0; display: grid; gap: var(--s2); background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .grow { flex: 1 1 10rem; min-width: 0; overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .bar { position: relative; height: 1.25rem; border-radius: 0.25rem; background: var(--c-line); overflow: hidden; }
  .blk { position: absolute; top: 0; bottom: 0; background: var(--c-text); opacity: 0.8; border-right: 2px solid var(--c-surface); }
  .c1 { opacity: 0.6; }
  .c2 { opacity: 0.45; }
  .c3 { opacity: 0.7; }
  .c4 { opacity: 0.55; }
  .blocks { margin: 0; padding-left: var(--s4); color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; min-width: 0; }
  .acts :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  .row { border: 1px solid var(--c-line); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2); min-width: 0; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
