<script lang="ts">
  // Subscriptions: what renews on its own and what it costs. Nothing here contacts a provider: a status such as
  // "Plan to cancel" or "Cancelled" only records what the person did or means to do. The yearly cost is exact;
  // the monthly one is that divided by twelve and rounded, for comparing.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerSubscription, type LedgerSubscriptionTotal } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import { editableMinor, formatMinor, parseMinor } from './money';

  let { api, group, currencies, refresh = 0, shared = false, canAdd = true }: { api: Api; group: GroupMembership; currencies: { code: string; digits: number }[]; refresh?: number; shared?: boolean; canAdd?: boolean } = $props();

  let subs = $state<LedgerSubscription[]>([]);
  let totals = $state<LedgerSubscriptionTotal[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  const digitsOf = (code: string) => currencies.find((c) => c.code === code)?.digits ?? 2;
  const money = (n: number, code: string) => formatMinor(n, code, digitsOf(code));
  const dayWords = (k: string) => new Date(`${k}T12:00:00`).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
  const today = () => new Date().toISOString().slice(0, 10);
  const cycleWords: Record<string, string> = { weekly: 'a week', monthly: 'a month', quarterly: 'every three months', yearly: 'a year' };
  const stateWords: Record<string, string> = { keep: 'Keep', review_later: 'Review later', plan_to_cancel: 'Plan to cancel', cancelled: 'Cancelled' };
  const flagWords: Record<string, string> = {
    trial_ending: 'Trial ends soon', cancel_soon: 'Cancel by soon', renews_soon: 'Renews soon', review_due: 'Review due', possible_overlap: 'Possible overlap',
  };
  const reviewWords: Record<string, string> = { none: 'No review reminders', monthly: 'Review every month', quarterly: 'Review every three months', yearly: 'Review every year' };

  async function load() {
    try {
      const r = await api.ledgerSubscriptions(group.groupId, shared);
      subs = r.subscriptions;
      totals = r.totals;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the subscriptions.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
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
      error = e instanceof ApiError ? e.message : 'Could not save that.';
      return false;
    } finally {
      busy = '';
    }
  }

  // The same body again with one thing changed: how a status or a review is recorded.
  const bodyOf = (s: LedgerSubscription, over: Partial<{ state: LedgerSubscription['state']; reviewed: boolean }> = {}) => ({
    name: s.name, provider: s.provider, kind: s.kind, cycle: s.cycle, amount: s.amount, renews: s.renews, trialEnds: s.trialEnds, cancelBy: s.cancelBy,
    cancelUrl: s.cancelUrl, cancelNotes: s.cancelNotes, notes: s.notes, state: over.state ?? s.state, review: s.review, reviewed: over.reviewed, changeId: newChangeId(),
  });
  const setState = (s: LedgerSubscription, state: LedgerSubscription['state']) => act('s' + s.id, () => api.saveLedgerSubscription(group.groupId, s.id, bodyOf(s, { state }), shared));
  const reviewedToday = (s: LedgerSubscription) => act('r' + s.id, () => api.saveLedgerSubscription(group.groupId, s.id, bodyOf(s, { reviewed: true }), shared));

  let form = $state<'new' | LedgerSubscription | null>(null);
  let fName = $state('');
  let fProvider = $state('');
  let fKind = $state('');
  let fCurrency = $state('USD');
  let fCycle = $state<LedgerSubscription['cycle']>('monthly');
  let fAmount = $state('');
  let fRenews = $state('');
  let fTrial = $state('');
  let fCancelBy = $state('');
  let fCancelUrl = $state('');
  let fCancelNotes = $state('');
  let fReview = $state<LedgerSubscription['review']>('none');
  let fFrom = $state('');
  let fError = $state('');
  function start(x: 'new' | LedgerSubscription) {
    form = x;
    fError = '';
    if (x === 'new') {
      fName = fProvider = fKind = fAmount = fTrial = fCancelBy = fCancelUrl = fCancelNotes = fFrom = '';
      fCurrency = currencies[0]?.code ?? 'USD';
      fCycle = 'monthly';
      fRenews = today();
      fReview = 'none';
      return;
    }
    fName = x.name;
    fProvider = x.provider ?? '';
    fKind = x.kind ?? '';
    fCurrency = x.currency;
    fCycle = x.cycle;
    fAmount = editableMinor(x.amount, digitsOf(x.currency));
    fRenews = x.renews;
    fTrial = x.trialEnds ?? '';
    fCancelBy = x.cancelBy ?? '';
    fCancelUrl = x.cancelUrl ?? '';
    fCancelNotes = x.cancelNotes ?? '';
    fReview = x.review;
    fFrom = '';
  }
  async function save() {
    const f = form;
    if (!f) return;
    const d = digitsOf(fCurrency);
    const v = parseMinor(fAmount, d);
    if (v === null || v <= 0) {
      fError = `Enter the price of one cycle as a number above zero with up to ${d} decimals.`;
      return;
    }
    const body = {
      name: fName.trim(), provider: fProvider.trim() || undefined, kind: fKind.trim() || undefined, currency: f === 'new' ? fCurrency : undefined,
      cycle: fCycle, amount: v, renews: fRenews, trialEnds: fTrial || undefined, cancelBy: fCancelBy || undefined, cancelUrl: fCancelUrl.trim() || undefined,
      cancelNotes: fCancelNotes.trim() || undefined, state: f === 'new' ? undefined : f.state, review: fReview, effectiveFrom: f !== 'new' && fFrom ? fFrom : undefined,
      notes: f === 'new' ? undefined : f.notes, changeId: newChangeId(),
    };
    if (await act('save', () => api.saveLedgerSubscription(group.groupId, f === 'new' ? null : f.id, body, shared))) form = null;
  }
  const states: LedgerSubscription['state'][] = ['keep', 'review_later', 'plan_to_cancel', 'cancelled'];
</script>

<section class="subs" aria-label="Subscriptions">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if canAdd}<div class="acts"><Button onclick={() => start('new')}>Add a subscription</Button></div>{/if}
  {#if totals.length}
    <ul class="plain" aria-label="What they cost">
      {#each totals as t (t.currency)}
        <li class="card">
          <strong>{t.count} running in {t.currency}</strong>
          <span class="quiet">{money(t.annual, t.currency)} a year, about {money(t.monthly, t.currency)} a month</span>
          {#if t.savings > 0}<span class="quiet">Planned to cancel: {money(t.savings, t.currency)} a year</span>{/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if loaded && subs.length === 0}
    <EmptyState what={shared ? 'No family subscriptions yet.' : 'No subscriptions yet. Add one to keep an eye on what renews.'} />
  {:else}
    <ul class="plain" aria-label="Subscriptions">
      {#each subs as x (x.id)}
        <li class={['card', x.state === 'cancelled' && 'done']}>
          <div class="head"><strong>{x.name}</strong><span class="quiet">{stateWords[x.state]}</span></div>
          <p class="quiet">{money(x.amount, x.currency)} {cycleWords[x.cycle]}{x.provider ? `, ${x.provider}` : ''}</p>
          <p class="quiet">{money(x.annual, x.currency)} a year, about {money(x.monthly, x.currency)} a month</p>
          {#if x.state !== 'cancelled'}<p class="quiet">Renews {dayWords(x.nextRenewal)}{x.trialEnds ? `. Trial ends ${dayWords(x.trialEnds)}` : ''}{x.cancelBy ? `. Cancel by ${dayWords(x.cancelBy)}` : ''}</p>{/if}
          {#if x.flags.length}
            <ul class="flags" aria-label="Flags for {x.name}">{#each x.flags as f (f)}<li class="badge">{flagWords[f] ?? f}</li>{/each}</ul>
          {/if}
          {#if x.cancelUrl || x.cancelNotes}
            {#if x.cancelNotes}<p class="quiet">{x.cancelNotes}</p>{/if}
            {#if x.cancelUrl}<a class="ext" href={x.cancelUrl} target="_blank" rel="noopener noreferrer">How to cancel {x.name}</a>{/if}
          {/if}
          {#if x.prices.length > 1}
            <ul class="plain prices" aria-label="Price history of {x.name}">
              {#each x.prices as p (p.from + p.amount)}<li class="quiet">{money(p.amount, x.currency)} from {dayWords(p.from)}</li>{/each}
            </ul>
          {/if}
          <div class="acts" role="group" aria-label="Status of {x.name}">
            {#each states as st (st)}
              <Button variant={x.state === st ? 'tonal' : 'link'} disabled={busy === 's' + x.id || x.state === st} onclick={() => void setState(x, st)}>{stateWords[st]}<span class="sr"> for {x.name}</span></Button>
            {/each}
          </div>
          <div class="acts">
            <Button variant="link" disabled={busy === 'r' + x.id} onclick={() => void reviewedToday(x)}>I reviewed {x.name} today</Button>
            <Button variant="link" onclick={() => start(x)}>Change {x.name}</Button>
            <Button variant="link" disabled={busy === 'del' + x.id} onclick={() => void act('del' + x.id, () => api.deleteLedgerSubscription(group.groupId, x.id, shared))}>Delete {x.name}</Button>
          </div>
        </li>
      {/each}
    </ul>
    {#if subs.length}<p class="quiet">A status only records what you did or mean to do. FamLogic never cancels anything with the provider.</p>{/if}
  {/if}
</section>

{#if form}
  <Dialog open={true} title={form === 'new' ? 'Add a subscription' : 'Change this subscription'} onclose={() => (form = null)}>
    <Field label="Name" bind:value={fName} required />
    <Field label="Provider" bind:value={fProvider} />
    <Field label="Kind, such as Music or Video" bind:value={fKind} />
    {#if form === 'new'}
      <label class="f">Currency
        <select bind:value={fCurrency}>{#each currencies as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select>
      </label>
    {/if}
    <label class="f">Billed
      <select bind:value={fCycle}>
        <option value="weekly">Every week</option>
        <option value="monthly">Every month</option>
        <option value="quarterly">Every three months</option>
        <option value="yearly">Every year</option>
      </select>
    </label>
    <Field label="Price of one cycle in {fCurrency}" bind:value={fAmount} error={fError} />
    {#if form !== 'new'}<Field label="A new price starts on, if it changed" type="date" bind:value={fFrom} />{/if}
    <Field label="Renews on" type="date" bind:value={fRenews} />
    <Field label="Trial ends on, if there is one" type="date" bind:value={fTrial} />
    <Field label="Cancel by, if there is a deadline" type="date" bind:value={fCancelBy} />
    <Field label="Link for cancelling (https)" bind:value={fCancelUrl} />
    <Field label="How to cancel" bind:value={fCancelNotes} />
    <label class="f">Review reminders
      <select bind:value={fReview}>{#each ['none', 'monthly', 'quarterly', 'yearly'] as r (r)}<option value={r}>{reviewWords[r]}</option>{/each}</select>
    </label>
    {#snippet actions()}
      <Button disabled={!fName.trim() || !fAmount.trim() || !fRenews || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (form = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .subs { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .card.done { opacity: 0.8; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .flags { margin: 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: var(--s1); }
  .badge { background: var(--c-accent-soft); border-radius: var(--r-pill, 999px); padding: 2px var(--s2); font-size: var(--font-hint); }
  .prices { gap: 2px; }
  .ext { display: inline-flex; align-items: center; min-height: var(--control-min); width: fit-content; color: var(--c-accent); font-weight: 500; padding: 0 var(--s3); text-decoration: underline; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  select { width: 100%; box-sizing: border-box; }
</style>
