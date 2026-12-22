<script lang="ts">
  // Timers and stopwatches. The screen counts down to the instants the server
  // holds, so a second device, a restart or time offline all agree.
  import { onDestroy, onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Timer, type TimerPreset } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { actionsFor, clock, elapsed, secsLeft, stateWords, stopwatchClock, used } from './clock';

  let { api, group, members, refresh = 0 }: { api: Api; group: GroupMembership; members: Member[]; refresh?: number } = $props();

  let list = $state<Timer[]>([]);
  let presets = $state<TimerPreset[]>([]);
  let now = $state(Date.now());
  let error = $state('');
  let busy = $state('');
  let making = $state(false);
  let sharing = $state<Timer | null>(null);
  let name = $state('');
  let kind = $state<'timer' | 'stopwatch'>('timer');
  let minutes = $state('10');
  let shared = $state(false);
  let who = $state('');
  let level = $state<'view' | 'manage' | 'none'>('view');

  const names = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId && !m.suspended));
  let tick: ReturnType<typeof setInterval> | undefined;

  async function load() {
    try {
      const [t, p] = await Promise.all([api.timers(group.groupId), api.timerPresets(group.groupId).catch(() => ({ presets: [] as TimerPreset[] }))]);
      list = t.timers;
      presets = p.presets;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load timers.';
    }
  }
  onMount(() => {
    void load();
    tick = setInterval(() => {
      now = Date.now();
      // A timer that reached its end needs the server's word on what follows (a next timer).
      if (list.some((t) => t.state === 'running' && t.endsAt && Date.parse(t.endsAt) <= now - 500)) void load();
    }, 250);
  });
  onDestroy(() => clearInterval(tick));
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function act(key: string, fn: () => Promise<unknown>) {
    busy = key;
    error = '';
    try {
      await fn();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not do that.';
    } finally {
      busy = '';
      await load();
    }
  }
  async function make(n = name.trim(), k = kind, secs = Math.round((Number(minutes) || 0) * 60), sh = shared) {
    if (!n) return;
    making = false;
    name = '';
    await act('make', () => api.createTimer(group.groupId, { name: n, kind: k, durationSecs: k === 'timer' ? secs : undefined, shared: sh }));
  }
  const word = (a: string) => ({ start: 'Start', pause: 'Pause', resume: 'Resume', reset: 'Reset', cancel: 'Cancel' })[a] ?? a;
</script>

<section class="timers" aria-label="Timers">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <div class="acts">
    <Button onclick={() => (making = true)}>New timer</Button>
    {#each presets as p (p.id)}
      <Button variant="secondary" onclick={() => make(p.name, 'timer', p.durationSecs, false)}>{p.name}, {clock(p.durationSecs)}</Button>
    {/each}
  </div>
  {#if list.length === 0}
    <EmptyState what="No timers yet. Make one for the pasta, the homework or a lap around the garden." />
  {:else}
    <ul class="list">
      {#each list as t (t.id)}
        <li class="card">
          <div class="head">
            <div class="grow">
              <div class="title">{t.name}</div>
              <div class="meta">
                <span>{stateWords[t.state]}</span>
                {#if t.audience === 'group'}<span>Shown to the group</span>{/if}
                {#if t.ownerId !== group.membershipId}<span>{names.get(t.ownerId) ?? 'Someone'}'s</span>{/if}
                {#if t.sourceRef}<span>For {t.sourceRef}</span>{/if}
              </div>
            </div>
            <div class="digits" role="timer" aria-label="{t.name}, {t.kind === 'timer' ? clock(secsLeft(t, now)) + ' left' : stopwatchClock(elapsed(t, now))}">
              {t.kind === 'timer' ? clock(secsLeft(t, now)) : stopwatchClock(elapsed(t, now))}
            </div>
          </div>
          {#if t.kind === 'timer'}
            <div class="bar" aria-hidden="true"><div class="fill" style:width="{Math.round(used(t, now) * 100)}%"></div></div>
          {/if}
          {#if t.laps?.length}
            <ol class="laps">
              {#each t.laps as l (l.n)}<li>Lap {l.n}: {stopwatchClock(l.splitMs)}, at {stopwatchClock(l.atMs)}</li>{/each}
            </ol>
          {/if}
          {#if t.can.includes('manage')}
            <div class="acts">
              {#each actionsFor(t) as a (a)}
                <Button variant={a === 'start' || a === 'resume' ? 'primary' : 'secondary'} busy={busy === t.id + a} onclick={() => act(t.id + a, () => api.actOnTimer(group.groupId, t.id, a))}>{word(a)} {t.name}</Button>
              {/each}
              {#if t.kind === 'stopwatch' && t.state === 'running'}
                <Button variant="secondary" onclick={() => act(t.id + 'lap', () => api.lapTimer(group.groupId, t.id))}>Lap {t.name}</Button>
              {/if}
              {#if t.kind === 'stopwatch' && t.state !== 'idle' && t.state !== 'cancelled'}
                <Button variant="secondary" onclick={() => act(t.id + 'save', () => api.saveTimerResult(group.groupId, t.id))}>Save result of {t.name}</Button>
              {/if}
              {#if t.can.includes('share')}<Button variant="secondary" onclick={() => { sharing = t; who = others[0]?.membershipId ?? ''; }}>Share {t.name}</Button>{/if}
            </div>
          {:else}
            <div class="meta"><span>You can watch this one but not change it.</span></div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if making}
  <Dialog open={true} title="New timer" onclose={() => (making = false)}>
    <label class="f">Name
      <input bind:value={name} maxlength="80" />
    </label>
    <label class="f">What it is
      <select bind:value={kind}><option value="timer">A timer that counts down</option><option value="stopwatch">A stopwatch that counts up</option></select>
    </label>
    {#if kind === 'timer'}
      <label class="f">Minutes
        <input type="number" min="0.5" step="0.5" bind:value={minutes} />
      </label>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={shared} /> Show it to everyone in the group</label>
    {#snippet actions()}
      <Button disabled={!name.trim() || (kind === 'timer' && !(Number(minutes) > 0))} onclick={() => void make()}>Make timer</Button>
      <Button variant="secondary" onclick={() => (making = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if sharing}
  <Dialog open={true} title="Share {sharing.name}" onclose={() => (sharing = null)}>
    <p class="quiet">Watching and changing are separate. A person who can only watch sees the name and the time, never what it is for.</p>
    <label class="f">With
      <select bind:value={who}>{#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select>
    </label>
    <label class="f">They can
      <select bind:value={level}><option value="view">Watch it</option><option value="manage">Watch and change it</option><option value="none">Stop sharing</option></select>
    </label>
    {#snippet actions()}
      <Button disabled={!who} onclick={() => { const t = sharing; sharing = null; if (t) void act('share', () => api.shareTimer(group.groupId, t.id, who, level)); }}>Save</Button>
      <Button variant="secondary" onclick={() => (sharing = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .timers { display: grid; gap: var(--s3); min-width: 0; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .list > li { min-width: 0; }
  .card { min-width: 0; display: grid; gap: var(--s2); background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .grow { flex: 1 1 10rem; min-width: 0; overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .digits { overflow-wrap: anywhere; font-size: 2rem; font-weight: 700; font-variant-numeric: tabular-nums; }
  .bar { height: 0.5rem; border-radius: 0.25rem; background: var(--c-line); overflow: hidden; }
  .fill { height: 100%; background: var(--c-text); }
  .laps { margin: 0; padding-left: var(--s4); color: var(--c-muted); font-size: var(--font-hint); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; min-width: 0; }
  .acts :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
  .quiet { color: var(--c-muted); }
</style>
