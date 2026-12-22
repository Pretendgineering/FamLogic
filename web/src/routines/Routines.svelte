<script lang="ts">
  // Routines: what is running for me now, the bank of routines, and for grown-ups
  // the requests for more time or help.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Routine, type RoutineHelp, type RoutineRun } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { allowed } from '../chores/stars';
  import Guided from './Guided.svelte';
  import RoutineSetup from './RoutineSetup.svelte';
  import { currentStep, helpLine, progress, runNote, stepTime, whenLine } from './labels';

  let { api, group, members, refresh }: { api: Api; group: GroupMembership; members: Member[]; refresh: number } = $props();

  let runs = $state<RoutineRun[]>([]);
  let bank = $state<Routine[]>([]);
  let help = $state<RoutineHelp[]>([]);
  let canManage = $state(false);
  let loading = $state(true);
  let error = $state('');
  let busy = $state('');
  let editing = $state<Routine | 'new' | null>(null);
  let guidedId = $state<string | null>(null);
  const guided = $derived(runs.find((r) => r.id === guidedId));

  // "Done for today": an optional, still message when a routine of mine is finished. It is off until
  // a person turns it on, kept on this device only, never covers anything and is dismissed in one tap.
  const celebrateKey = 'famlogic.doneForToday';
  let celebrate = $state(localStorage.getItem(celebrateKey) === 'on');
  let finished = $state('');
  const setCelebrate = (on: boolean) => {
    celebrate = on;
    localStorage.setItem(celebrateKey, on ? 'on' : 'off');
  };

  const names = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const me = $derived(group.membershipId);
  const who = (id: string) => (id === me ? 'You' : (names.get(id) ?? 'Someone'));
  const stepText = (runId: string, pos: number) => runs.find((r) => r.id === runId)?.steps[pos]?.text ?? 'a step';

  async function load() {
    try {
      const perms = await api.permissions(group.groupId, group.membershipId).then((p) => p.entries, () => []);
      canManage = allowed(perms, 'tasks', 'assign');
      const [r, b] = await Promise.all([api.routineRuns(group.groupId, canManage), api.routines(group.groupId)]);
      runs = r.runs;
      bank = b.routines;
      help = canManage ? await api.routineHelp(group.groupId).then((h) => h.help, () => []) : [];
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load routines.';
    } finally {
      loading = false;
    }
  }
  onMount(() => void load());
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function act(key: string, fn: () => Promise<unknown>) {
    error = '';
    busy = key;
    try {
      await fn();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not do that.';
    } finally {
      busy = '';
      await load();
    }
  }
  const tick = async (r: RoutineRun, pos: number, done: boolean) => {
    await act(r.id + pos, () => (done ? api.undoRoutineStep(group.groupId, r.id, pos) : api.completeRoutineStep(group.groupId, r.id, pos)));
    const now = runs.find((x) => x.id === r.id);
    if (!done && celebrate && r.memberId === me && now && progress(now).done === progress(now).total) finished = r.title;
  };
  const asked = (r: RoutineRun, pos: number) => (r.help ?? []).filter((h) => h.position === pos).map((h) => h.kind);
</script>

<section class="routines" aria-label="Routines">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={3} />
  {:else}
    {#if finished}
      <div class="done" role="status">
        <span>Done for today: {finished}</span>
        <Button variant="secondary" onclick={() => (finished = '')}>Dismiss</Button>
      </div>
    {/if}
    <h3>Going on now</h3>
    {#if runs.length === 0}
      <EmptyState what="Nothing is running. Start a routine below, or wait for its time." />
    {:else}
      <ul class="list">
        {#each runs as r (r.id)}
          <li class="card run">
            <div class="head">
              <div class="title">{#if r.emoji}<span aria-hidden="true">{r.emoji}</span> {/if}{r.title}</div>
              <div class="meta">
                <span>{who(r.memberId)}</span><span>{progress(r).done} of {progress(r).total} done</span>{#if runNote(r)}<span>{runNote(r)}</span>{/if}{#if r.source === 'once'}<span>Just this once</span>{/if}
              </div>
              <div class="bar" aria-hidden="true"><div class="fill" style:width="{progress(r).total ? Math.round((progress(r).done / progress(r).total) * 100) : 0}%"></div></div>
            </div>
            <ol class="steps">
              {#each r.steps as s (s.position)}
                <li class={['step', s.doneAt && 'done', currentStep(r)?.position === s.position && 'now']}>
                  <span class="pic" aria-hidden="true">{s.picture || '•'}</span>
                  <div class="grow">
                    <div class="text">{s.text}</div>
                    <div class="meta">
                      {#if stepTime(s)}<span>{stepTime(s)}</span>{/if}
                      {#if s.missedBefore && !s.doneAt}<span>Not finished last time</span>{/if}
                      {#if s.carried}<span>From last time</span>{/if}
                    </div>
                  </div>
                  {#if s.doneAt}
                    <Button variant="secondary" busy={busy === r.id + s.position} onclick={() => tick(r, s.position, true)}>Undo: {s.text}</Button>
                  {:else}
                    <Button busy={busy === r.id + s.position} onclick={() => tick(r, s.position, false)}>Done: {s.text}</Button>
                  {/if}
                </li>
              {/each}
            </ol>
            {#if currentStep(r) && r.memberId === me && !r.closedAt}
              <div class="acts">
                <Button variant="secondary" disabled={asked(r, currentStep(r)!.position).includes('more_time')} onclick={() => act('t' + r.id, () => api.askRoutineHelp(group.groupId, r.id, currentStep(r)!.position, 'more_time'))}>{asked(r, currentStep(r)!.position).includes('more_time') ? 'More time asked for' : 'Ask for more time'}</Button>
                <Button variant="secondary" disabled={asked(r, currentStep(r)!.position).includes('help')} onclick={() => act('h' + r.id, () => api.askRoutineHelp(group.groupId, r.id, currentStep(r)!.position, 'help'))}>{asked(r, currentStep(r)!.position).includes('help') ? 'Help asked for' : 'Ask for help'}</Button>
              </div>
            {/if}
            {#if !r.closedAt && r.memberId === me && currentStep(r)}
              <div class="acts"><Button variant="secondary" onclick={() => (guidedId = r.id)}>One step at a time</Button></div>
            {/if}
            {#if !r.closedAt}
              <div class="acts"><Button variant="secondary" busy={busy === 'e' + r.id} onclick={() => act('e' + r.id, () => api.endRoutineRun(group.groupId, r.id))}>End this routine</Button></div>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    {#if help.length}
      <h3>Waiting for a grown-up</h3>
      <ul class="list">
        {#each help as h (h.id)}
          <li class="card">
            <div class="grow title">{helpLine(h, who(h.memberId), stepText(h.runId, h.position))}</div>
            {#if h.kind === 'more_time'}<Button busy={busy === h.id} onclick={() => act(h.id, () => api.answerRoutineHelp(group.groupId, h.id, 120))}>Give 2 more minutes</Button>{/if}
            <Button variant="secondary" busy={busy === h.id} onclick={() => act(h.id, () => api.answerRoutineHelp(group.groupId, h.id, 0))}>{h.kind === 'help' ? 'I am helping' : 'Not now'}</Button>
          </li>
        {/each}
      </ul>
    {/if}

    <h3>Routines</h3>
    {#if bank.length === 0}
      <EmptyState what={canManage ? 'No routines yet. Make one for mornings, after school or bedtime.' : 'No routines yet. A grown-up can make some.'} />
    {:else}
      <ul class="list">
        {#each bank as r (r.id)}
          <li class="card">
            <div class="grow">
              <div class="title">{#if r.emoji}<span aria-hidden="true">{r.emoji}</span> {/if}{r.title}</div>
              <div class="meta"><span>{whenLine(r, names)}</span><span>{r.steps.length} {r.steps.length === 1 ? 'step' : 'steps'}</span></div>
            </div>
            {#if r.kind === 'routine'}
              <Button busy={busy === 's' + r.id} onclick={() => act('s' + r.id, () => api.startRoutine(group.groupId, r.id, { once: r.members.length > 0 && !r.members.includes(me) }))}>Start {r.title}</Button>
            {/if}
            {#if canManage}
              <Button variant="secondary" onclick={() => (editing = r)}>Edit</Button>
              <Button variant="secondary" onclick={() => act('b' + r.id, () => api.retireRoutine(group.groupId, r.id))}>Bank</Button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if canManage}<div class="acts"><Button onclick={() => (editing = 'new')}>New routine</Button></div>{/if}
    <label class="pref"><input type="checkbox" checked={celebrate} onchange={(e) => setCelebrate(e.currentTarget.checked)} /> Show a message on this device when I finish a routine</label>
  {/if}
</section>

{#if guided}
  <Guided
    run={guided}
    busy={busy.startsWith(guided.id)}
    asked={(pos, kind) => (asked(guided, pos) as string[]).includes(kind)}
    ondone={(pos) => void tick(guided, pos, false)}
    onask={(pos, kind) => void act('g' + guided.id, () => api.askRoutineHelp(group.groupId, guided.id, pos, kind))}
    onclose={() => (guidedId = null)}
  />
{/if}

{#if editing}
  <RoutineSetup {api} {group} {members} routine={editing === 'new' ? null : editing} ondone={() => { editing = null; void load(); }} onclose={() => (editing = null)} />
{/if}

<style>
  .routines { display: grid; gap: var(--s3); }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .card { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); }
  .run { display: grid; }
  .grow { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .bar { height: 0.5rem; border-radius: 0.25rem; background: var(--c-line); overflow: hidden; margin-top: var(--s1); }
  .fill { height: 100%; background: var(--c-text); }
  .steps { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .step { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; padding: var(--s2); border: 1px solid var(--c-line); border-radius: var(--r-field); }
  .step.now { border-width: 2px; border-color: var(--c-text); }
  .step.done .text { text-decoration: line-through; }
  .pic { font-size: 2rem; width: 2.5rem; text-align: center; }
  .done { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; border: 2px solid var(--c-text); border-radius: var(--r-tile); padding: var(--s2) var(--s3); font-weight: 600; }
  .pref { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .pref input { width: var(--control-min); height: var(--control-min); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
</style>
