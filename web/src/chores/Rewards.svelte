<script lang="ts">
  // Stars: my balance and history, the rewards on offer, requests waiting for a
  // grown-up, and the grown-up tools to add rewards and correct a balance.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Habit, type HabitSettings, type Member, type PermissionEntry, type RewardEntry, type RewardItem, type RewardRequest } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { allowed, entryTitle, requestStatus, stars, whyNot } from './stars';
  import { showTime } from '../tasks/kinds';

  let { api, group, members, refresh }: { api: Api; group: GroupMembership; members: Member[]; refresh: number } = $props();

  let balance = $state(0);
  let entries = $state<RewardEntry[]>([]);
  let items = $state<RewardItem[]>([]);
  let requests = $state<RewardRequest[]>([]);
  let perms = $state<PermissionEntry[]>([]);
  let loading = $state(true);
  let error = $state('');
  let busy = $state('');
  let adding = $state(false);
  let adjusting = $state(false);
  let declining = $state<string | null>(null);
  let reason = $state('');
  let title = $state('');
  let cost = $state('5');
  let approval = $state<'required' | 'none'>('required');
  let who = $state('');
  let amount = $state('1');
  let why = $state('');
  let showAll = $state(false);
  let habitSettings = $state<HabitSettings>({ enabled: false, deductions: false });
  let habits = $state<Habit[]>([]);
  let addingHabit = $state(false);
  let recording = $state<Habit | null>(null);
  let hTitle = $state('');
  let hPoints = $state('1');
  let hKind = $state<'build' | 'deduct'>('build');
  let hWho = $state('');
  let hReason = $state('');

  const names = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const canApprove = $derived(allowed(perms, 'rewards', 'approve'));
  const canManage = $derived(allowed(perms, 'rewards', 'manage_catalog'));
  const canAdjust = $derived(allowed(perms, 'rewards', 'adjust'));
  const liveHabits = $derived(habits.filter((h) => !h.retired && (h.kind === 'build' || habitSettings.deductions)));
  const shownEntries = $derived(showAll ? entries : entries.slice(0, 5));

  async function load() {
    try {
      const [l, c, r, p] = await Promise.all([
        api.starLedger(group.groupId),
        api.rewardCatalog(group.groupId),
        api.rewardRequests(group.groupId),
        api.permissions(group.groupId, group.membershipId),
      ]);
      balance = l.balance;
      entries = l.entries;
      items = c.items;
      requests = r.requests;
      perms = p.entries;
      habitSettings = await api.habitSettings(group.groupId).catch(() => habitSettings);
      habits = habitSettings.enabled ? await api.habits(group.groupId).then((h) => h.habits).catch(() => []) : [];
      who ||= members.find((m) => m.membershipId !== group.membershipId)?.membershipId ?? group.membershipId;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load stars.';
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
  const ask = (i: RewardItem) => act(i.id, () => api.requestReward(group.groupId, i.id, newChangeId()));
  async function addReward() {
    const t = title.trim();
    if (!t) return;
    adding = false;
    title = '';
    await act('add', () => api.addReward(group.groupId, { title: t, cost: Number(cost) || 1, approval }));
  }
  async function adjust() {
    const r = why.trim();
    if (!r || !Number(amount)) return;
    adjusting = false;
    why = '';
    await act('adjust', () => api.adjustStars(group.groupId, { memberId: who, amount: Number(amount), reason: r, changeId: newChangeId() }));
  }
  const toggle = (patch: Partial<HabitSettings>) => act('habits', () => api.setHabitSettings(group.groupId, { ...habitSettings, ...patch }));
  async function addHabit() {
    const t = hTitle.trim();
    if (!t) return;
    addingHabit = false;
    hTitle = '';
    await act('addhabit', () => api.addHabit(group.groupId, { title: t, kind: hKind, points: Number(hPoints) || 1 }));
  }
  async function record() {
    const h = recording;
    if (!h) return;
    const r = hReason.trim();
    if (h.kind === 'deduct' && !r) return;
    recording = null;
    hReason = '';
    await act(h.id, () => api.recordHabit(group.groupId, h.id, { memberId: hWho, reason: r || undefined, changeId: newChangeId() }));
  }
  async function decline() {
    const id = declining;
    const r = reason.trim();
    if (!id || !r) return;
    declining = null;
    reason = '';
    await act(id, () => api.declineRewardRequest(group.groupId, id, r));
  }
</script>

<section class="stars" aria-label="Stars">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={3} />
  {:else}
    <div class="balance" role="status"><span class="num">{balance}</span> <span>{balance === 1 ? 'star' : 'stars'} to spend</span></div>

    <h3>Rewards</h3>
    {#if items.length === 0}
      <EmptyState what={canManage ? 'No rewards yet. Add one for the family to work towards.' : 'No rewards yet. A grown-up can add some.'} />
    {:else}
      <ul class="list">
        {#each items as i (i.id)}
          <li class="card">
            <div class="grow">
              <div class="title">{i.title}</div>
              <div class="meta"><span>{stars(i.cost)}</span>{#if i.approval === 'none'}<span>No approval needed</span>{/if}{#if whyNot(i, balance)}<span>{whyNot(i, balance)}</span>{/if}</div>
            </div>
            <Button variant="secondary" busy={busy === i.id} disabled={!!whyNot(i, balance)} onclick={() => void ask(i)}>{i.approval === 'none' ? 'Get it' : 'Ask for it'}</Button>
            {#if canManage}<Button variant="secondary" onclick={() => act(i.id, () => api.retireReward(group.groupId, i.id))}>Remove</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    <div class="acts">
      {#if canManage}<Button onclick={() => (adding = true)}>Add a reward</Button>{/if}
      {#if canAdjust}<Button variant="secondary" onclick={() => (adjusting = true)}>Change someone's stars</Button>{/if}
    </div>

    {#if requests.length}
      <h3>{canApprove ? 'Requests' : 'My requests'}</h3>
      <ul class="list">
        {#each requests as r (r.id)}
          <li class="card">
            <div class="grow">
              <div class="title">{r.title}</div>
              <div class="meta"><span>{names.get(r.memberId) ?? 'Someone'}</span><span>{stars(r.cost)}</span><span>{requestStatus(r)}</span></div>
            </div>
            {#if r.status === 'pending' && canApprove}
              <Button busy={busy === r.id} onclick={() => act(r.id, () => api.answerRewardRequest(group.groupId, r.id, 'approve'))}>Approve</Button>
              <Button variant="secondary" onclick={() => (declining = r.id)}>Decline</Button>
            {:else if r.status === 'pending' && r.memberId === group.membershipId}
              <Button variant="secondary" onclick={() => act(r.id, () => api.answerRewardRequest(group.groupId, r.id, 'cancel'))}>Cancel</Button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    {#if canManage || (habitSettings.enabled && liveHabits.length)}
      <h3>Habits</h3>
      {#if canManage}
        <div class="acts">
          <label class="chk"><input type="checkbox" checked={habitSettings.enabled} onchange={(e) => void toggle({ enabled: e.currentTarget.checked })} /> Use habits</label>
          {#if habitSettings.enabled}
            <label class="chk"><input type="checkbox" checked={habitSettings.deductions} onchange={(e) => void toggle({ deductions: e.currentTarget.checked })} /> Allow taking stars off</label>
          {/if}
        </div>
      {/if}
      {#if habitSettings.enabled}
        <ul class="list">
          {#each liveHabits as h (h.id)}
            <li class="card">
              <div class="grow">
                <div class="title">{h.title}</div>
                <div class="meta"><span>{h.kind === 'build' ? 'Earns' : 'Takes off'} {stars(h.points)}</span></div>
              </div>
              {#if canAdjust}<Button variant="secondary" onclick={() => { recording = h; hWho ||= members.find((m) => m.membershipId !== group.membershipId)?.membershipId ?? group.membershipId; }}>Record</Button>{/if}
              {#if canManage}<Button variant="secondary" onclick={() => act(h.id, () => api.retireHabit(group.groupId, h.id))}>Remove</Button>{/if}
            </li>
          {/each}
        </ul>
        {#if canManage}<div class="acts"><Button onclick={() => (addingHabit = true)}>Add a habit</Button></div>{/if}
      {/if}
    {/if}

    <h3>History</h3>
    {#if entries.length === 0}
      <EmptyState what="Nothing yet. Stars from finished chores show up here." />
    {:else}
      <ul class="list">
        {#each shownEntries as e (e.id)}
          <li class="card">
            <div class="grow">
              <div class="title">{entryTitle(e)}</div>
              <div class="meta"><span>{showTime(e.at)}</span>{#if e.reversedBy}<span>Corrected later</span>{/if}{#if e.kind === 'adjust' && e.reason && !e.habitTitle}<span>{e.reason}</span>{:else if e.habitTitle && e.reason}<span>{e.reason}</span>{/if}</div>
            </div>
            <div class={['amt', e.amount < 0 && 'neg']} aria-label="{e.amount > 0 ? 'Plus' : 'Minus'} {stars(Math.abs(e.amount))}">{e.amount > 0 ? '+' : '-'}{Math.abs(e.amount)}</div>
          </li>
        {/each}
      </ul>
      {#if entries.length > 5}<Button variant="secondary" onclick={() => (showAll = !showAll)}>{showAll ? 'Show fewer' : `Show all ${entries.length}`}</Button>{/if}
    {/if}
  {/if}
</section>

{#if adding}
  <Dialog open={true} title="Add a reward" onclose={() => (adding = false)}>
    <label class="f">Reward
      <input bind:value={title} maxlength="100" />
    </label>
    <label class="f">Stars it costs
      <input type="number" min="1" max="100000" bind:value={cost} />
    </label>
    <label class="f">A grown-up approves it
      <select bind:value={approval}><option value="required">Yes, every time</option><option value="none">No, it is spent at once</option></select>
    </label>
    {#snippet actions()}
      <Button disabled={!title.trim()} onclick={() => void addReward()}>Add</Button>
      <Button variant="secondary" onclick={() => (adding = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if adjusting}
  <Dialog open={true} title="Change someone's stars" onclose={() => (adjusting = false)}>
    <p class="quiet">Everyone can see why. A balance never goes below zero this way.</p>
    <label class="f">Who
      <select bind:value={who}>{#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select>
    </label>
    <label class="f">Stars to add (use a minus to take some off)
      <input type="number" bind:value={amount} />
    </label>
    <label class="f">Reason
      <input bind:value={why} maxlength="300" />
    </label>
    {#snippet actions()}
      <Button disabled={!why.trim() || !Number(amount)} onclick={() => void adjust()}>Save</Button>
      <Button variant="secondary" onclick={() => (adjusting = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if addingHabit}
  <Dialog open={true} title="Add a habit" onclose={() => (addingHabit = false)}>
    <label class="f">Habit
      <input bind:value={hTitle} maxlength="100" />
    </label>
    <label class="f">What it does
      <select bind:value={hKind}><option value="build">Earns stars</option>{#if habitSettings.deductions}<option value="deduct">Takes stars off</option>{/if}</select>
    </label>
    <label class="f">Stars
      <input type="number" min="1" max="1000" bind:value={hPoints} />
    </label>
    {#snippet actions()}
      <Button disabled={!hTitle.trim()} onclick={() => void addHabit()}>Add</Button>
      <Button variant="secondary" onclick={() => (addingHabit = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if recording}
  <Dialog open={true} title={recording.title} onclose={() => { recording = null; hReason = ''; }}>
    <label class="f">Who
      <select bind:value={hWho}>{#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select>
    </label>
    {#if recording.kind === 'deduct'}
      <p class="quiet">Never takes a balance below zero. The person and the grown-ups who see everyone's stars can read the reason.</p>
      <label class="f">Reason
        <input bind:value={hReason} maxlength="300" />
      </label>
    {/if}
    {#snippet actions()}
      <Button disabled={recording?.kind === 'deduct' && !hReason.trim()} onclick={() => void record()}>Record</Button>
      <Button variant="secondary" onclick={() => { recording = null; hReason = ''; }}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if declining}
  <Dialog open={true} title="Why not?" onclose={() => { declining = null; reason = ''; }}>
    <p class="quiet">The stars stay where they are. The reason is shown to the person who asked.</p>
    <label class="f">Reason
      <input bind:value={reason} maxlength="300" />
    </label>
    {#snippet actions()}
      <Button disabled={!reason.trim()} onclick={() => void decline()}>Send</Button>
      <Button variant="secondary" onclick={() => { declining = null; reason = ''; }}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .stars { display: grid; gap: var(--s3); }
  .balance { display: flex; align-items: baseline; gap: var(--s2); padding: var(--s3); border: 1px solid var(--c-line); border-radius: var(--r-tile); background: var(--c-surface); }
  .num { font-size: 2rem; font-weight: 700; }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .card { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); }
  .grow { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
  .amt { font-weight: 700; font-size: var(--font-card); }
  .neg { color: var(--c-text); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
  .quiet { color: var(--c-muted); }
  .chk { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .chk input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
</style>
