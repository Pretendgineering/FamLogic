<script lang="ts">
  // Forecast: a look ahead at what is already recorded. It guesses no income and moves no money. The bills still
  // to pay, the subscriptions about to renew and the cash accounts today are set side by side, one currency at a
  // time. A past-due bill counts as due today, and a bill with no amount yet is an estimate, marked as one.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerForecast } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { formatMinor } from './money';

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
  {#if loaded && fc && fc.items.length === 0}
    <EmptyState what={shared ? 'Nothing from the family is due in this time.' : 'Nothing is due in this time. Add bills or subscriptions to see what is coming.'} />
  {:else if fc}
    {#each short as c (c.currency)}
      <Banner kind="warn">What falls due in {c.currency} is {money(c.obligations, c.currency)}, which is {money(-c.left, c.currency)} more than the {money(c.available, c.currency)} on hand in your cash accounts.</Banner>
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

<style>
  .forecast { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .controls { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .status { font-size: var(--font-hint); }
  .status.late { color: var(--c-danger, var(--c-text)); font-weight: 700; }
</style>
