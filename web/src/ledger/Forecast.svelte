<script lang="ts">
  // Forecast: a look ahead at what is already recorded. It guesses no income and moves no money. The bills still
  // to pay, the subscriptions about to renew and the cash accounts today are set side by side, one currency at a
  // time. A past-due bill counts as due today, and a bill with no amount yet is an estimate, marked as one.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerAccount, type LedgerForecast, type LedgerPay } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import { editableMinor, formatMinor, parseMinor } from './money';

  let { api, group, currencies, refresh = 0, shared = false }: { api: Api; group: GroupMembership; currencies: { code: string; digits: number }[]; refresh?: number; shared?: boolean } = $props();

  let days = $state(60);
  let period = $state('month');
  let fc = $state<LedgerForecast | null>(null);
  let loaded = $state(false);
  let error = $state('');
  const aheads = [
    { days: 30, label: '30 days' },
    { days: 60, label: '60 days' },
    { days: 90, label: '90 days' },
    { days: 180, label: '6 months' },
  ];
  const periods = [
    { id: 'week', label: 'Each week' },
    { id: 'fortnight', label: 'Every two weeks' },
    { id: 'month', label: 'Each month' },
  ];
  const digitsOf = (code: string) => currencies.find((c) => c.code === code)?.digits ?? 2;
  const money = (n: number, code: string) => formatMinor(n, code, digitsOf(code));
  const dayWords = (k: string) => new Date(`${k}T12:00:00`).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
  const rangeWords = (a: string, b: string) => `${dayWords(a)} to ${dayWords(b)}`;

  async function load() {
    try {
      fc = await api.ledgerForecast(group.groupId, days, period, shared);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the forecast.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void days;
    void period;
    void load();
  });
  // My pay schedules: money I say I expect, entered by hand. They are private to me, count only in my own forecast
  // and are never read from a bank.
  let pays = $state<LedgerPay[]>([]);
  let accounts = $state<LedgerAccount[]>([]);
  let payForm = $state<'new' | LedgerPay | null>(null);
  let pName = $state('');
  let pAmount = $state('');
  let pCurrency = $state('USD');
  let pStart = $state('');
  let pRule = $state('FREQ=MONTHLY');
  let pAccount = $state('');
  let pError = $state('');
  let busy = $state(false);
  const rules = [
    { rule: 'FREQ=MONTHLY', label: 'Every month' },
    { rule: 'FREQ=WEEKLY;INTERVAL=2', label: 'Every two weeks' },
    { rule: 'FREQ=WEEKLY', label: 'Every week' },
    { rule: '', label: 'Once' },
  ];
  const ruleWords = (r: string | undefined) => rules.find((x) => x.rule === (r ?? ''))?.label ?? 'Every month';
  const dayKey = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  async function loadPays() {
    if (shared) return;
    try {
      const [p, a] = await Promise.all([api.ledgerPays(group.groupId), api.ledgerAccounts(group.groupId)]);
      pays = p.pays ?? [];
      accounts = a.accounts.filter((x) => !x.archived);
    } catch {
      pays = [];
    }
  }
  onMount(() => void loadPays());
  function startPay(p: 'new' | LedgerPay) {
    payForm = p;
    pError = '';
    if (p === 'new') {
      pName = pAmount = pAccount = '';
      pCurrency = accounts[0]?.currency ?? currencies[0]?.code ?? 'USD';
      pStart = dayKey(new Date());
      pRule = 'FREQ=MONTHLY';
      return;
    }
    pName = p.name;
    pCurrency = p.currency;
    pAmount = editableMinor(p.amount, digitsOf(p.currency));
    pStart = p.start;
    pRule = p.rule ?? '';
    pAccount = p.accountId ?? '';
  }
  async function savePay() {
    const f = payForm;
    if (!f) return;
    const d = digitsOf(pCurrency);
    const v = parseMinor(pAmount, d);
    if (v === null || v <= 0) {
      pError = `Enter the amount as a number above zero with up to ${d} decimals.`;
      return;
    }
    busy = true;
    try {
      await api.saveLedgerPay(group.groupId, f === 'new' ? null : f.id, { name: pName.trim(), currency: f === 'new' ? pCurrency : undefined, amount: v, start: pStart, rule: pRule, accountId: pAccount || undefined, changeId: newChangeId() });
      payForm = null;
      await Promise.all([loadPays(), load()]);
    } catch (e) {
      pError = e instanceof ApiError ? e.message : 'Could not save the pay schedule.';
    } finally {
      busy = false;
    }
  }
  async function removePay(p: LedgerPay) {
    busy = true;
    try {
      await api.deleteLedgerPay(group.groupId, p.id);
      await Promise.all([loadPays(), load()]);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not remove the pay schedule.';
    } finally {
      busy = false;
    }
  }
  const payAccounts = $derived(accounts.filter((a) => a.currency === pCurrency));
  const short = $derived((fc?.currencies ?? []).filter((c) => c.short));
  const lowAccounts = $derived((fc?.accounts ?? []).filter((a) => a.short));
</script>

<section class="forecast" aria-label="Forecast">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <p class="quiet">{shared ? 'What the family\'s bills and subscriptions ask for. Income is not guessed, and nothing here moves money.' : 'What is coming due against what you hold. Income is not guessed, and nothing here moves money.'}</p>
  <div class="controls">
    <label class="f">Look ahead
      <select bind:value={days}>{#each aheads as a (a.days)}<option value={a.days}>{a.label}</option>{/each}</select>
    </label>
    <label class="f">Group by
      <select bind:value={period}>{#each periods as p (p.id)}<option value={p.id}>{p.label}</option>{/each}</select>
    </label>
  </div>
  {#if !shared}
    <p class="section-label">Your pay</p>
    <p class="quiet">Money you expect, typed in by you. It stays private to you and counts only in your own forecast.</p>
    {#if pays.length}
      <ul class="plain" aria-label="Your pay">
        {#each pays as p (p.id)}
          <li class="card">
            <div class="head"><strong>{p.name}</strong><span>{money(p.amount, p.currency)}</span></div>
            <p class="quiet">{ruleWords(p.rule)}, next on {dayWords(p.start)}</p>
            <div class="acts">
              <Button variant="link" onclick={() => startPay(p)}>Change {p.name}</Button>
              <Button variant="link" disabled={busy} onclick={() => void removePay(p)}>Remove {p.name}</Button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    <div class="acts"><Button variant="secondary" onclick={() => startPay('new')}>Add pay you expect</Button></div>
  {/if}
  {#if loaded && fc && fc.items.length === 0}
    <EmptyState what={shared ? 'Nothing from the family is due in this time.' : 'Nothing is due in this time. Add bills or subscriptions to see what is coming.'} />
  {:else if fc}
    {#each short as c (c.currency)}
      <Banner kind="warn">What falls due in {c.currency} is {money(c.obligations, c.currency)}, which is {money(-c.left, c.currency)} more than the {money(c.available, c.currency)} on hand in your cash accounts{(c.income ?? 0) > 0 ? ` plus ${money(c.income ?? 0, c.currency)} of expected pay` : ''}.</Banner>
    {/each}
    {#each lowAccounts as a (a.id)}
      <Banner kind="warn">{a.name} would go below zero on {dayWords(a.lowestOn)} if its bills are paid on their days.</Banner>
    {/each}
    <p class="section-label">What falls due, {rangeWords(fc.from, fc.to)}</p>
    <ul class="plain" aria-label="What falls due">
      {#each fc.currencies as c (c.currency)}
        <li class="card">
          <strong>{money(c.obligations, c.currency)} due</strong>
          {#if c.estimated > 0}<span class="quiet">{money(c.estimated, c.currency)} of that is an estimate.</span>{/if}
          {#if (c.income ?? 0) > 0}<span class="quiet">{money(c.income ?? 0, c.currency)} of pay you said to expect is counted.</span>{/if}
          {#if c.known}
            <span class="quiet">{money(c.available, c.currency)} on hand in cash accounts, {c.left >= 0 ? `${money(c.left, c.currency)} left after` : `${money(-c.left, c.currency)} short after`}.</span>
          {:else if !shared}
            <span class="quiet">No cash account in {c.currency} to compare with.</span>
          {/if}
        </li>
      {/each}
    </ul>
    {#if fc.accounts.length}
      <p class="section-label">How accounts run</p>
      <ul class="plain" aria-label="How accounts run">
        {#each fc.accounts as a (a.id)}
          <li class="card">
            <div class="head"><strong>{a.name}</strong><span class={['status', a.short && 'late']}>{a.short ? 'Goes below zero' : 'Stays above zero'}</span></div>
            <p class="quiet">{money(a.balance, a.currency)} today, lowest {money(a.lowest, a.currency)} on {dayWords(a.lowestOn)}, {money(a.ending, a.currency)} at the end.</p>
          </li>
        {/each}
      </ul>
    {/if}
    <p class="section-label">By pay period</p>
    <ul class="plain" aria-label="By pay period">
      {#each fc.periods as p (p.currency + p.start)}
        <li class="card"><div class="head"><strong>{rangeWords(p.start, p.end)}</strong><span>{money(p.obligations, p.currency)}</span></div><p class="quiet">{p.count} {p.count === 1 ? 'payment' : 'payments'} in {p.currency}</p></li>
      {/each}
    </ul>
    <p class="section-label">Coming up</p>
    <ul class="plain" aria-label="Coming up">
      {#each fc.items as it, i (i)}
        <li class="card">
          <div class="head"><strong>{it.name}</strong><span>{money(it.amount, it.currency)}{it.estimated ? ' (estimate)' : ''}</span></div>
          <p class="quiet">{it.overdue ? 'Past due, counted as today' : dayWords(it.date)}, {it.kind === 'subscription' ? 'renews' : 'bill'}</p>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if payForm}
  <Dialog open={true} title={payForm === 'new' ? 'Add pay you expect' : 'Change this pay'} onclose={() => (payForm = null)}>
    <Field label="Name" bind:value={pName} required />
    {#if payForm === 'new'}
      <label class="f">Currency
        <select bind:value={pCurrency}>{#each currencies as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select>
      </label>
    {/if}
    <Field label="Amount in {pCurrency}" bind:value={pAmount} error={pError} />
    <Field label="Next pay day" type="date" bind:value={pStart} />
    <label class="f">Repeats
      <select bind:value={pRule}>{#each rules as r (r.rule)}<option value={r.rule}>{r.label}</option>{/each}</select>
    </label>
    <label class="f">Paid into
      <select bind:value={pAccount}><option value="">No account in particular</option>{#each payAccounts as a (a.id)}<option value={a.id}>{a.name}</option>{/each}</select>
    </label>
    <p class="quiet">This is only a note of what you expect. FamLogic reads no bank and never guesses income.</p>
    {#snippet actions()}
      <Button disabled={!pName.trim() || !pStart || busy} onclick={() => void savePay()}>Save</Button>
      <Button variant="secondary" onclick={() => (payForm = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .forecast { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .controls { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .status { font-size: var(--font-hint); }
  .status.late { color: var(--c-danger, var(--c-text)); font-weight: 700; }
</style>
