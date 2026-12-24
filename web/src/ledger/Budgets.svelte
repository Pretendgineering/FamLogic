<script lang="ts">
  // Budgets: a plan for a month, a week or a custom range in one currency, laid against what really happened.
  // Transfers and other currencies never count. With rollover, what a line leaves unspent carries into the next period.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerBudget, type LedgerBudgetReport, type LedgerCategory } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import { editableMinor, formatMinor, parseMinor } from './money';

  let { api, group, categories, currencies, refresh = 0 }: { api: Api; group: GroupMembership; categories: LedgerCategory[]; currencies: { code: string; digits: number }[]; refresh?: number } = $props();

  let budgets = $state<LedgerBudget[]>([]);
  let selected = $state('');
  let day = $state('');
  let report = $state<LedgerBudgetReport | null>(null);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  const digitsOf = (code: string) => currencies.find((c) => c.code === code)?.digits ?? 2;
  const money = (n: number, code: string) => formatMinor(n, code, digitsOf(code));
  const catName = (id: string) => categories.find((c) => c.id === id)?.name ?? 'A removed category';
  const catLabel = (c: LedgerCategory) => (c.parentId ? `${catName(c.parentId)}: ${c.name}` : c.name);
  const current = $derived(budgets.find((b) => b.id === selected));

  async function loadReport() {
    if (!selected) {
      report = null;
      return;
    }
    try {
      report = await api.ledgerBudgetReport(group.groupId, selected, day || undefined);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the budget.';
    }
  }
  async function load() {
    try {
      budgets = (await api.ledgerBudgets(group.groupId)).budgets;
      if (!budgets.some((b) => b.id === selected)) selected = budgets.find((b) => !b.archived)?.id ?? budgets[0]?.id ?? '';
      error = '';
      await loadReport();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the budgets.';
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
  const shift = (iso: string, days: number) => new Date(Date.parse(iso + 'T00:00:00Z') + days * 86400000).toISOString().slice(0, 10);
  async function move(dir: -1 | 1) {
    if (!report) return;
    day = dir < 0 ? shift(report.start, -1) : shift(report.end, 1);
    await loadReport();
  }
  const pick = async (id: string) => {
    selected = id;
    day = '';
    await loadReport();
  };

  let form = $state<'new' | LedgerBudget | null>(null);
  let bName = $state('');
  let bCurrency = $state('USD');
  let bPeriod = $state<'month' | 'week' | 'custom'>('month');
  let bStart = $state('');
  let bEnd = $state('');
  let bRoll = $state(false);
  let bLines = $state<{ categoryId: string; limit: string }[]>([]);
  let bError = $state('');
  function start(b: 'new' | LedgerBudget) {
    form = b;
    bError = '';
    bName = b === 'new' ? '' : b.name;
    bCurrency = b === 'new' ? 'USD' : b.currency;
    bPeriod = b === 'new' ? 'month' : b.period;
    bStart = b === 'new' ? '' : (b.start ?? '');
    bEnd = b === 'new' ? '' : (b.end ?? '');
    bRoll = b === 'new' ? false : b.rollover;
    bLines = b === 'new' ? [{ categoryId: '', limit: '' }] : b.lines.map((l) => ({ categoryId: l.categoryId, limit: editableMinor(l.limit, digitsOf(b.currency)) }));
  }
  async function save() {
    const f = form;
    if (!f) return;
    const d = digitsOf(bCurrency);
    const lines: { categoryId: string; limit: number }[] = [];
    for (const l of bLines) {
      const v = parseMinor(l.limit, d);
      if (!l.categoryId || v === null || v <= 0) {
        bError = `Every line needs a category and an amount above zero with up to ${d} decimals.`;
        return;
      }
      lines.push({ categoryId: l.categoryId, limit: v });
    }
    const body = { name: bName.trim(), currency: bCurrency, period: bPeriod, start: bPeriod === 'custom' ? bStart : undefined, end: bPeriod === 'custom' ? bEnd : undefined, rollover: bPeriod !== 'custom' && bRoll, archived: f === 'new' ? false : f.archived, lines, changeId: newChangeId() };
    if (await act('save', () => api.saveLedgerBudget(group.groupId, f === 'new' ? null : f.id, body))) form = null;
  }
  const free = (cur: string) => categories.filter((c) => !c.archived && (c.id === cur || !bLines.some((l) => l.categoryId === c.id)));
  const percent = (actual: number, avail: number) => (avail <= 0 ? 100 : Math.min(100, Math.round((actual * 100) / avail)));
</script>

<section class="budgets" aria-label="Budgets">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <div class="acts"><Button onclick={() => start('new')}>Make a budget</Button></div>
  {#if loaded && budgets.length === 0}
    <EmptyState what="No budgets yet." />
  {:else}
    <div class="acts" role="group" aria-label="Choose a budget">
      {#each budgets as b (b.id)}
        <Button variant={b.id === selected ? 'primary' : 'secondary'} onclick={() => void pick(b.id)}>{b.name}</Button>
      {/each}
    </div>
    {#if current && report}
      <div class="head">
        <strong>{current.name}</strong>
        <span class="quiet">{report.start} to {report.end}, in {report.currency}</span>
      </div>
      {#if current.period !== 'custom'}
        <div class="acts">
          <Button variant="secondary" onclick={() => void move(-1)}>Earlier period</Button>
          <Button variant="secondary" onclick={() => void move(1)}>Later period</Button>
        </div>
      {/if}
      <ul class="plain">
        {#each report.lines as l (l.categoryId)}
          <li class="card">
            <div class="head"><strong>{catName(l.categoryId)}</strong><span class="quiet">{l.flow === 'income' ? 'Income' : 'Spending'}</span></div>
            <div class="bar" class:over={l.left < 0} role="progressbar" aria-label="{catName(l.categoryId)} used" aria-valuemin="0" aria-valuemax="100" aria-valuenow={percent(l.actual, l.available)}><span style:width="{percent(l.actual, l.available)}%"></span></div>
            <p class="quiet">
              {money(l.actual, report.currency)} of {money(l.available, report.currency)}{l.carry ? ` (${money(l.carry, report.currency)} carried in)` : ''}.
              {#if l.left >= 0}{money(l.left, report.currency)} {l.flow === 'income' ? 'still to come' : 'left'}.{:else}{money(-l.left, report.currency)} over.{/if}
            </p>
          </li>
        {/each}
      </ul>
      <p class="quiet">Planned spending {money(report.planned.expense, report.currency)}, spent {money(report.actual.expense, report.currency)}. Planned income {money(report.planned.income, report.currency)}, received {money(report.actual.income, report.currency)}.</p>
      {#if report.unassigned.expense || report.unassigned.income}
        <p class="quiet">Not in any line: {money(report.unassigned.expense, report.currency)} spent and {money(report.unassigned.income, report.currency)} received.</p>
      {/if}
      <div class="acts">
        <Button variant="secondary" onclick={() => start(current)}>Change {current.name}</Button>
        <Button variant="secondary" disabled={busy === 'del'} onclick={() => void act('del', () => api.deleteLedgerBudget(group.groupId, current.id))}>Delete {current.name}</Button>
      </div>
    {/if}
  {/if}
</section>

{#if form}
  <Dialog open={true} title={form === 'new' ? 'Make a budget' : 'Change this budget'} onclose={() => (form = null)}>
    <Field label="Name" bind:value={bName} required />
    <label class="f">Currency
      <select bind:value={bCurrency} disabled={form !== 'new'}>{#each currencies as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select>
    </label>
    <label class="f">Runs
      <select bind:value={bPeriod}>
        <option value="month">By the month</option>
        <option value="week">By the week, Monday to Sunday</option>
        <option value="custom">Over one range of days</option>
      </select>
    </label>
    {#if bPeriod === 'custom'}
      <Field label="First day" type="date" bind:value={bStart} />
      <Field label="Last day" type="date" bind:value={bEnd} />
    {:else}
      <label class="check"><input type="checkbox" bind:checked={bRoll} /> Carry what is left over into the next period</label>
    {/if}
    {#each bLines as l, i (i)}
      <div class="part">
        <label class="f">Category
          <select bind:value={l.categoryId}>
            <option value="">Choose</option>
            {#each free(l.categoryId) as c (c.id)}<option value={c.id}>{catLabel(c)}</option>{/each}
          </select>
        </label>
        <Field label="Amount for each period" bind:value={l.limit} />
      </div>
    {/each}
    {#if bError}<p class="err" role="alert">{bError}</p>{/if}
    <div class="acts">
      <Button variant="secondary" onclick={() => (bLines = [...bLines, { categoryId: '', limit: '' }])}>Add another line</Button>
      {#if bLines.length > 1}<Button variant="secondary" onclick={() => (bLines = bLines.slice(0, -1))}>Remove the last line</Button>{/if}
    </div>
    {#snippet actions()}
      <Button disabled={!bName.trim() || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (form = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .budgets { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .err { margin: 0; color: var(--c-text); font-weight: 700; }
  .bar { height: 12px; border: 2px solid var(--c-line); border-radius: var(--r-field); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--c-accent); }
  .bar.over { border-style: dashed; }
  .part { display: grid; gap: var(--s2); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .check { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--control-min); margin-bottom: var(--s2); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
