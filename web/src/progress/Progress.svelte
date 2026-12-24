<script lang="ts">
  // The Progress Tracker: a number over time. A count adds up toward a target; a level is
  // compared with one. A streak is only ever shown as good news.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Tracker } from '../api/client';
  import { parseQuantity } from '../recipes/words';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { breakdownRows, chartPoints, milestoneWords, percent, series, standing, streakWords, whoSees } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let list = $state<Tracker[]>([]);
  let error = $state('');
  let busy = $state('');
  let loaded = $state(false);

  let making = $state(false);
  let editing = $state<Tracker | null>(null);
  let name = $state('');
  let unit = $state('');
  let kind = $state<'count' | 'level'>('count');
  let direction = $state<'up' | 'down'>('up');
  let target = $state('');
  let deadline = $state('');
  let shared = $state(false);
  // Shared goals: who it is for, who may add, whether each person's total shows, and milestones.
  let members = $state<Member[]>([]);
  let who = $state<'me' | 'chosen' | 'group'>('me');
  let picked = $state<Record<string, 'view' | 'add'>>({});
  let contribute = $state<'editors' | 'members'>('editors');
  let breakdown = $state(false);
  // A count can follow one of the group's routines: each finished run adds one for the day.
  let routines = $state<{ id: string; title: string }[]>([]);
  let chores = $state<{ id: string; title: string }[]>([]);
  // What a count follows: '' for nothing, 'routine:<id>' or 'chore:<id>'.
  let follows = $state('');
  let marks = $state<{ label: string; at: string }[]>([]);
  const named = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  let adding = $state<Tracker | null>(null);
  let value = $state('');
  let note = $state('');

  async function load() {
    try {
      list = (await api.trackers(group.groupId)).trackers;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the trackers.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => {
    void load();
    api.members(group.groupId).then((r) => (members = r.members)).catch(() => {});
    api.choreOccurrences(group.groupId, 'open').then((r) => (chores = [...new Map(r.occurrences.map((o) => [o.choreId, { id: o.choreId, title: o.title }])).values()])).catch(() => {});
    api.routines(group.groupId).then((r) => (routines = r.routines.filter((x) => x.kind === 'routine' && !x.retired).map((x) => ({ id: x.id, title: x.title })))).catch(() => {});
  });
  $effect(() => {
    void refresh;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>): Promise<boolean> {
    busy = key;
    try {
      await fn();
      error = '';
      await load();
      return true;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
      return false;
    } finally {
      busy = '';
    }
  }

  function start(t: Tracker | null) {
    editing = t;
    making = true;
    name = t?.name ?? '';
    unit = t?.unit ?? '';
    kind = t?.kind ?? 'count';
    direction = t?.direction ?? 'up';
    target = t?.target === undefined ? '' : String(t.target);
    deadline = t?.deadline ?? '';
    shared = t ? t.audience === 'group' : false;
    who = t ? (t.audience === 'group' ? 'group' : (t.sharedWith ?? []).length ? 'chosen' : 'me') : 'me';
    picked = Object.fromEntries((t?.sharedWith ?? []).map((s) => [s.member, s.canAdd ? 'add' : 'view'])) as Record<string, 'view' | 'add'>;
    contribute = t?.contribute ?? 'editors';
    breakdown = t?.breakdown ?? false;
    follows = t?.routine ? `routine:${t.routine}` : t?.chore ? `chore:${t.chore}` : '';
    marks = (t?.milestones ?? []).map((m) => ({ label: m.label, at: String(m.at) }));
  }
  function pick(id: string, to: '' | 'view' | 'add') {
    const next = { ...picked };
    if (to === '') delete next[id];
    else next[id] = to;
    picked = next;
  }
  async function save() {
    const n = parseQuantity(target);
    if (n === -1) {
      error = 'The target is a number, such as 100 or 7.5.';
      return;
    }
    const milestones: { label: string; at: number }[] = [];
    for (const m of marks.filter((x) => x.label.trim() || x.at.trim())) {
      const v = parseQuantity(m.at);
      if (!m.label.trim() || v === undefined || v === -1) {
        error = 'Each milestone needs a name and a number.';
        return;
      }
      milestones.push({ label: m.label.trim(), at: v });
    }
    const isGroup = editing ? editing.audience === 'group' : who === 'group';
    const sharedWith = isGroup ? undefined : who === 'chosen' ? Object.entries(picked).map(([member, how]) => ({ member, canAdd: how === 'add' })) : [];
    const body = { name: name.trim(), unit: unit.trim() || undefined, kind, direction: kind === 'count' ? 'up' : direction, target: n, deadline: deadline || undefined, shared: isGroup,
      sharedWith, contribute: isGroup ? contribute : undefined, breakdown: kind === 'count' ? breakdown : false, milestones, routine: kind === 'count' && follows.startsWith('routine:') ? follows.slice(8) : '', chore: kind === 'count' && follows.startsWith('chore:') ? follows.slice(6) : '' } as const;
    const e = editing;
    if (await act('save', () => api.saveTracker(group.groupId, e?.id ?? null, body as never))) making = false;
  }
  async function addEntry() {
    const t = adding;
    const v = parseQuantity(value);
    if (!t || v === undefined || v === -1) {
      error = 'Enter a number, such as 30 or 7.5.';
      return;
    }
    if (await act('entry', () => api.addTrackerEntry(group.groupId, t.id, { value: v, note: note.trim() || undefined }))) {
      adding = null;
      value = note = '';
    }
  }
</script>

<section class="progress" aria-label="Progress Tracker">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <div class="acts"><Button variant="secondary" onclick={() => start(null)}>New tracker</Button></div>
  {#if loaded && list.length === 0}
    <EmptyState what="No trackers yet." />
  {:else}
    <ul class="plain">
      {#each list as t (t.id)}
        <li class="card">
          <div class="head"><strong>{t.name}</strong><span class="quiet">{whoSees(t, named, group.membershipId)}</span></div>
          <p class="quiet">{standing(t)}{t.reached ? ', goal reached' : ''}</p>
          {#if t.fraction !== undefined}
            <div class="bar" role="progressbar" aria-label="{t.name} progress" aria-valuemin="0" aria-valuemax="100" aria-valuenow={percent(t)}><span style:width="{percent(t)}%"></span></div>
          {/if}
          {#if series(t).length > 1}
            <svg class="chart" viewBox="0 0 100 24" preserveAspectRatio="none" role="img" aria-label="{t.name} over time"><polyline points={chartPoints(series(t), 100, 22)} fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke" /></svg>
          {/if}
          {#if t.milestones?.length}
            <ul class="marks" aria-label="Milestones of {t.name}">
              {#each t.milestones as m (m.label + m.at)}<li class={m.reached ? "done" : ""}>{milestoneWords(m, t.unit)}</li>{/each}
            </ul>
          {/if}
          {#if t.contributions?.length}
            <ul class="marks" aria-label="Added by">
              {#each breakdownRows(t, named) as r (r.who)}<li>{r.who}: {r.total}{t.unit ? ` ${t.unit}` : ''}</li>{/each}
            </ul>
          {/if}
          {#if streakWords(t.streak)}<p class="quiet">{streakWords(t.streak)}</p>{/if}
          <div class="acts">
            {#if t.canAdd}<Button onclick={() => { adding = t; value = note = ''; }}>Add to {t.name}</Button>{/if}
            {#if t.canEdit}
              <Button variant="secondary" onclick={() => start(t)}>Change {t.name}</Button>
              <Button variant="secondary" disabled={busy === 'a' + t.id} onclick={() => void act('a' + t.id, () => api.archiveTracker(group.groupId, t.id))}>Archive {t.name}</Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if making}
  <Dialog open={true} title={editing ? `Change ${editing.name}` : 'New tracker'} onclose={() => (making = false)}>
    <label class="f">Name <input bind:value={name} /></label>
    <label class="f">Unit, such as minutes or books <input bind:value={unit} /></label>
    <label class="f">What it is
      <select bind:value={kind}>
        <option value="count">A count that adds up</option>
        <option value="level">A level, such as a score</option>
      </select>
    </label>
    {#if kind === 'level'}
      <label class="f">Which way is better
        <select bind:value={direction}>
          <option value="up">Higher</option>
          <option value="down">Lower</option>
        </select>
      </label>
    {/if}
    <label class="f">Target, if there is one <input bind:value={target} inputmode="decimal" /></label>
    <label class="f">By when, if there is a date <input type="date" bind:value={deadline} /></label>
    {#if !editing}
      <label class="f">Who can see it
        <select bind:value={who}>
          <option value="me">Only me</option>
          <option value="chosen">The people I choose</option>
          <option value="group">The whole group</option>
        </select>
      </label>
    {/if}
    {#if (editing ? editing.audience !== 'group' : who === 'chosen') && (editing || who === 'chosen')}
      <fieldset class="who">
        <legend>The people it is shared with</legend>
        {#each members.filter((m) => m.membershipId !== group.membershipId && !m.suspended) as m (m.membershipId)}
          <label class="f inline">{m.displayName}
            <select value={picked[m.membershipId] ?? ''} onchange={(e) => pick(m.membershipId, e.currentTarget.value as '' | 'view' | 'add')}>
              <option value="">Not shared</option>
              <option value="view">Can see it</option>
              <option value="add">Can see it and add to it</option>
            </select>
          </label>
        {/each}
        <p class="quiet">Only you and the people you choose can see it. A Group Admin who is not chosen cannot.</p>
      </fieldset>
    {/if}
    {#if editing ? editing.audience === 'group' : who === 'group'}
      <label class="f">Who can add to it
        <select bind:value={contribute}>
          <option value="editors">Only people who can change it</option>
          <option value="members">Every member who can see it</option>
        </select>
      </label>
    {/if}
    {#if kind === 'count' && (routines.length || chores.length || follows)}
      <label class="f">Adds itself when you finish
        <select bind:value={follows}>
          <option value="">Nothing, I add to it myself</option>
          {#each routines as r (r.id)}<option value={`routine:${r.id}`}>Routine: {r.title}</option>{/each}
          {#each chores as c (c.id)}<option value={`chore:${c.id}`}>Chore: {c.title}</option>{/each}
          {#if follows.startsWith('chore:') && !chores.some((c) => `chore:${c.id}` === follows)}<option value={follows}>The chore it follows now</option>{/if}
          {#if follows.startsWith('routine:') && !routines.some((r) => `routine:${r.id}` === follows)}<option value={follows}>The routine it follows now</option>{/if}
        </select>
      </label>
      <p class="quiet">Each time you finish every step of a routine or complete a chore, one is added for that day. Undoing a chore takes its one away. Days you are away are skipped, not missed.</p>
    {/if}
    {#if kind === 'count'}
      <label class="check"><input type="checkbox" bind:checked={breakdown} /> Show what each person has added</label>
      <p class="quiet">Off by default. When it is on, each person's total is shown in name order, never as a ranking. When it is off, other people's additions do not say who made them.</p>
    {/if}
    <fieldset class="who">
      <legend>Milestones along the way</legend>
      {#each marks as m, i (i)}
        <div class="mark">
          <label class="f">Name <input bind:value={m.label} maxlength="60" /></label>
          <label class="f">At <input bind:value={m.at} inputmode="decimal" /></label>
          <Button variant="secondary" onclick={() => (marks = marks.filter((_, j) => j !== i))}>Remove milestone</Button>
        </div>
      {/each}
      {#if marks.length < 10}<Button variant="secondary" onclick={() => (marks = [...marks, { label: '', at: '' }])}>Add a milestone</Button>{/if}
    </fieldset>
    {#snippet actions()}
      <Button disabled={!name.trim() || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (making = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if adding}
  <Dialog open={true} title="Add to {adding.name}" onclose={() => (adding = null)}>
    <label class="f">{adding.kind === 'count' ? 'How much' : 'Reading'} <input bind:value={value} inputmode="decimal" /></label>
    <label class="f">A note, if you like <input bind:value={note} /></label>
    {#snippet actions()}
      <Button disabled={!value.trim() || busy === 'entry'} onclick={() => void addEntry()}>Add</Button>
      <Button variant="secondary" onclick={() => (adding = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .progress { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .bar { height: 12px; border: 2px solid var(--c-line); border-radius: var(--r-field); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--c-accent); }
  .marks { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s1); color: var(--c-muted); font-size: var(--font-hint); }
  .marks .done { color: var(--c-text); }
  .who { border: 2px solid var(--c-line); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2); display: grid; gap: var(--s2); min-width: 0; }
  .mark { display: grid; gap: var(--s1); }
  .inline { grid-template-columns: 1fr; }
  .chart { width: 100%; height: 48px; color: var(--c-accent); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .check { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
