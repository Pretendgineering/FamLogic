<script lang="ts">
  // The Chores tab: what is to do now, what was done, what waits for a grown-up
  // and the trades between people. Everything here is decided on the server; a
  // button the person may not use simply answers with a plain reason.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type ChoreOccurrence, type ChoreTrade, type GroupMembership, type Member, type PendingChoreCredit } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import { KIND_CHORE_COMPLETE, lostConnection, offlineChanges, waitingChoreIds } from '../lib/offlineChanges';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import ChoreSetup from './ChoreSetup.svelte';
  import ChoreDays from './ChoreDays.svelte';
  import Rewards from './Rewards.svelte';
  import Fairness from './Fairness.svelte';
  import { allowed } from './stars';
  import { canClaim, canOffer, canRelease, earned, tradeLine, tradeStatus, waitingNote, whoFor } from './labels';
  import { showTime } from '../tasks/kinds';

  let { api, group, members, refresh, onchanged }: { api: Api; group: GroupMembership; members: Member[]; refresh: number; onchanged?: () => void } = $props();

  let view = $state<'open' | 'done' | 'stars' | 'fair'>('open');
  let canSee = $state(false);
  let list = $state<ChoreOccurrence[]>([]);
  let trades = $state<ChoreTrade[]>([]);
  let pending = $state<PendingChoreCredit[]>([]);
  let editingDays = $state<{ id: string; title: string } | null>(null);
  let loading = $state(true);
  let error = $state('');
  let busy = $state('');
  let setup = $state(false);
  let offering = $state<ChoreOccurrence | null>(null);
  let offerTo = $state('');
  let offerStars = $state('0');
  let declining = $state<{ kind: 'credit'; id: string } | { kind: 'trade'; id: string } | null>(null);
  let reason = $state('');

  const me = $derived(group.membershipId);
  const names = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const others = $derived(members.filter((m) => m.membershipId !== me && !m.suspended));
  const liveTrades = $derived(trades.filter((t) => t.status === 'offered' || t.status === 'accepted'));
  const title = (id: string) => list.find((o) => o.id === id)?.title ?? 'a chore';

  onMount(() => {
    api.permissions(group.groupId, group.membershipId).then((p) => (canSee = allowed(p.entries, 'tasks', 'assign'))).catch(() => {});
  });

  async function load() {
    try {
      const [o, t] = await Promise.all([api.choreOccurrences(group.groupId, view === 'done' ? 'done' : 'open'), api.choreTrades(group.groupId)]);
      list = o.occurrences;
      trades = t.trades;
      // Only a grown-up with the approve grant can read the queue; for anyone else it is simply empty.
      pending = await api.pendingChoreCredits(group.groupId).then((r) => r.credits).catch(() => []);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load chores.';
    } finally {
      loading = false;
    }
  }
  let waitingIds = $state(new Set<string>());
  async function loadQueue() {
    waitingIds = waitingChoreIds(await offlineChanges.waiting(group.groupId));
  }
  onMount(() => {
    void load();
    void loadQueue();
    return offlineChanges.subscribe(() => {
      void loadQueue();
      void load();
    });
  });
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
      onchanged?.();
    }
  }
  // Marking a chore done may wait for the connection. Taking it back, claiming,
  // giving up and trading need the server to decide, so they say so instead.
  async function done(o: ChoreOccurrence) {
    const changeId = newChangeId();
    const keep = async () => {
      const ok = await offlineChanges.add({ kind: KIND_CHORE_COMPLETE, groupId: group.groupId, recordId: o.id, payload: {} });
      error = ok ? '' : 'This browser cannot keep changes safely while you are offline. Try again when you are online.';
    };
    if (!navigator.onLine) return keep();
    await act(o.id, async () => {
      try {
        await api.completeChore(group.groupId, o.id, changeId);
      } catch (e) {
        if (lostConnection(e)) return keep();
        throw e;
      }
    });
  }
  const undo = (o: ChoreOccurrence) => act(o.id, () => api.undoChore(group.groupId, o.id));
  const claim = (o: ChoreOccurrence) => act(o.id, () => api.claimChore(group.groupId, o.id));
  const release = (o: ChoreOccurrence) => act(o.id, () => api.releaseChore(group.groupId, o.id));

  function startOffer(o: ChoreOccurrence) {
    offering = o;
    offerTo = others[0]?.membershipId ?? '';
    offerStars = '0';
  }
  async function sendOffer() {
    const o = offering;
    if (!o || !offerTo) return;
    offering = null;
    await act(o.id, () => api.offerChoreTrade(group.groupId, o.id, { recipient: offerTo, amount: Number(offerStars) || 0, changeId: newChangeId() }));
  }
  const answer = (t: ChoreTrade, action: 'accept' | 'decline' | 'withdraw' | 'approve') => act(t.id, () => api.answerChoreTrade(group.groupId, t.id, action));
  async function sendDecline() {
    const d = declining;
    if (!d || !reason.trim()) return;
    declining = null;
    const why = reason.trim();
    reason = '';
    await act(d.id, () => (d.kind === 'credit' ? api.declineChoreCredit(group.groupId, d.id, why) : api.rejectChoreTrade(group.groupId, d.id, why)));
  }
  function switchView(v: 'open' | 'done') {
    view = v;
    loading = true;
    void load();
  }
</script>

<section class="chores" aria-label="Chores">
  <div class="top">
    <div class="seg" role="group" aria-label="Show">
      <button type="button" aria-pressed={view === 'open'} onclick={() => switchView('open')}>To do</button>
      <button type="button" aria-pressed={view === 'done'} onclick={() => switchView('done')}>Done</button>
      <button type="button" aria-pressed={view === 'stars'} onclick={() => (view = 'stars')}>Stars</button>
      {#if canSee}<button type="button" aria-pressed={view === 'fair'} onclick={() => (view = 'fair')}>Fairness</button>{/if}
    </div>
    {#if view === 'open' || view === 'done'}<Button onclick={() => (setup = true)}>New chore</Button>{/if}
  </div>
  {#if view === 'stars'}
    <Rewards {api} {group} {members} {refresh} />
  {:else if view === 'fair'}
    <Fairness {api} {group} {members} />
  {:else}
  {#if error}<Banner kind="error">{error}</Banner>{/if}

  {#if pending.length}
    <div class="panel" aria-label="Waiting for a grown-up">
      <h3>Waiting for a grown-up</h3>
      <ul class="plain">
        {#each pending as p (p.occurrenceId)}
          <li>
            <div class="grow">
              <strong>{p.title}</strong>
              <div class="meta">Done by {p.performers.map((id) => names.get(id) ?? 'Someone').join(', ')}
                {#if p.starsPending} · {p.stars ?? 0} stars{/if}{#if p.bonusPending} · bonus {p.bonus ?? 0}{/if}</div>
            </div>
            <Button busy={busy === p.occurrenceId} onclick={() => act(p.occurrenceId, () => api.approveChoreCredit(group.groupId, p.occurrenceId))}>Approve</Button>
            <Button variant="secondary" onclick={() => (declining = { kind: 'credit', id: p.occurrenceId })}>Decline</Button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if liveTrades.length}
    <div class="panel" aria-label="Trades">
      <h3>Trades</h3>
      <ul class="plain">
        {#each liveTrades as t (t.id)}
          <li>
            <div class="grow">
              <div>{tradeLine(t, me, names)}</div>
              <div class="meta">{tradeStatus(t)}</div>
            </div>
            {#if t.status === 'offered' && t.recipient === me}
              <Button busy={busy === t.id} onclick={() => void answer(t, 'accept')}>Accept</Button>
              <Button variant="secondary" onclick={() => void answer(t, 'decline')}>No thanks</Button>
            {:else if t.offerer === me}
              <Button variant="secondary" onclick={() => void answer(t, 'withdraw')}>Take it back</Button>
            {/if}
            {#if t.status === 'accepted' && t.offerer !== me && t.recipient !== me}
              <Button busy={busy === t.id} onclick={() => void answer(t, 'approve')}>Approve</Button>
              <Button variant="secondary" onclick={() => (declining = { kind: 'trade', id: t.id })}>Say no</Button>
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if loading}
    <Skeleton lines={3} />
  {:else if list.length === 0}
    <EmptyState what={view === 'open' ? 'Nothing to do right now. Set up a chore with New chore.' : 'Nothing finished yet.'} />
  {:else}
    <ul class="list">
      {#each list as o (o.id)}
        <li class={['card', o.status !== 'open' && 'done']}>
          {#if o.status === 'open'}
            <button class="box" aria-label="Done: {o.title}" disabled={busy === o.id || waitingIds.has(o.id)} onclick={() => void done(o)}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3.5" y="3.5" width="17" height="17" rx="4" /></svg>
            </button>
          {:else if o.status === 'completed'}
            <button class="box" aria-label="Undo: {o.title}" aria-pressed="true" disabled={busy === o.id} onclick={() => void undo(o)}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3.5" y="3.5" width="17" height="17" rx="4" /><path d="m8 12.5 3 3 5-6.5" /></svg>
            </button>
          {:else}
            <span class="box" aria-hidden="true"></span>
          {/if}
          <div class="main">
            <div class="title">{o.title}</div>
            <div class="meta">
              <span>{whoFor(o, me, names)}</span>
              {#if o.status === 'open'}<span>Due {showTime(o.dueAt)}</span>{/if}
              {#if o.status === 'missed'}<span>Missed</span>{/if}
              {#if o.status === 'skipped'}<span>{o.note ?? 'Skipped'}</span>{/if}
              {#if o.status === 'open' && o.stars}<span>{o.stars} {o.stars === 1 ? 'star' : 'stars'}</span>{/if}
              {#if o.status === 'open' && o.bonus}<span class="chip">Bonus {o.bonus}</span>{/if}
              {#if o.completion}<span>Done by {o.completion.performers.map((id) => names.get(id) ?? 'Someone').join(', ')}</span>{/if}
              {#if earned(o)}<span>{earned(o)}</span>{/if}
            </div>
            {#if waitingNote(o)}<div class="waiting">{waitingNote(o)}</div>{/if}
            {#if waitingIds.has(o.id)}<div class="waiting">Waiting to send</div>{/if}
            {#if o.status === 'open'}
              <div class="acts">
                {#if canClaim(o)}<Button variant="secondary" busy={busy === o.id} onclick={() => void claim(o)}>Claim</Button>{/if}
                {#if canRelease(o, me)}<Button variant="secondary" onclick={() => void release(o)}>Give up</Button>{/if}
                {#if canOffer(o, me)}<Button variant="secondary" onclick={() => startOffer(o)}>Trade</Button>{/if}
                <Button variant="secondary" onclick={() => (editingDays = { id: o.choreId, title: o.title })}>Days</Button>
              </div>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
  {/if}
</section>

{#if editingDays}
  <ChoreDays {api} {group} choreId={editingDays.id} title={editingDays.title} ondone={() => { editingDays = null; void load(); }} onclose={() => (editingDays = null)} />
{/if}

{#if setup}
  <ChoreSetup {api} {group} {members} ondone={() => { setup = false; void load(); onchanged?.(); }} onclose={() => (setup = false)} />
{/if}

{#if offering}
  <Dialog open={true} title="Trade {offering.title}" onclose={() => (offering = null)}>
    <p class="quiet">It stays yours until they agree{others.length ? '' : '.'}. A child needs a grown-up to approve too.</p>
    {#if others.length === 0}
      <Banner kind="error">There is nobody else in this group to trade with.</Banner>
    {:else}
      <label class="f">Offer it to
        <select bind:value={offerTo}>{#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select>
      </label>
      <label class="f">Stars you pay them when it is done (0 for none)
        <input type="number" min="0" max="1000" bind:value={offerStars} />
      </label>
    {/if}
    {#snippet actions()}
      <Button disabled={!offerTo} onclick={() => void sendOffer()}>Offer</Button>
      <Button variant="secondary" onclick={() => (offering = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if declining}
  <Dialog open={true} title="Why not?" onclose={() => { declining = null; reason = ''; }}>
    <p class="quiet">{declining.kind === 'credit' ? 'The chore stays done and no stars are paid.' : 'Everything stays as it was.'} The reason is kept with the chore.</p>
    <label class="f">Reason
      <input bind:value={reason} maxlength="300" />
    </label>
    {#snippet actions()}
      <Button disabled={!reason.trim()} onclick={() => void sendDecline()}>Send</Button>
      <Button variant="secondary" onclick={() => { declining = null; reason = ''; }}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .chores { display: grid; gap: var(--s3); }
  .top { display: flex; justify-content: space-between; align-items: center; gap: var(--s3); flex-wrap: wrap; }
  .seg { display: inline-flex; border: 2px solid var(--c-line); border-radius: var(--r-field); overflow: hidden; }
  .seg button {
    font: inherit;
    min-height: var(--control-min);
    padding: 0 var(--s4);
    border: 0;
    background: var(--c-surface);
    color: var(--c-text);
    cursor: pointer;
  }
  .seg button[aria-pressed='true'] { background: var(--c-accent); color: var(--c-on-accent); font-weight: 700; }
  .panel { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s3); background: var(--c-surface); }
  h3 { margin: 0 0 var(--s2); font-size: var(--font-card); }
  .plain { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .plain li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .grow { flex: 1 1 14rem; min-width: 0; overflow-wrap: anywhere; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s3); }
  .card { display: flex; gap: var(--s2); align-items: flex-start; background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); }
  .main { flex: 1; min-width: 0; padding-top: var(--s2); }
  .title { font-weight: 600; overflow-wrap: anywhere; }
  .done .title { color: var(--c-muted); }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .chip { border: 1px solid var(--c-accent); border-radius: var(--r-field); padding: 0 var(--s2); color: var(--c-text); }
  .waiting { font-size: var(--font-hint); margin-top: var(--s1); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; margin: var(--s2) 0; }
  .box { flex: none; width: var(--control-min); height: var(--control-min); display: grid; place-items: center; border: 0; background: transparent; color: var(--c-accent); cursor: pointer; padding: 0; }
  .box:disabled { color: var(--c-muted); cursor: not-allowed; }
  svg { width: 1.6em; height: 1.6em; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input, select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
  .quiet { color: var(--c-muted); }
</style>
