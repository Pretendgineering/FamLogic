<script lang="ts">
  // Savings goals: a note of what to save toward. Nothing moves between accounts. The plan splits what is
  // left across the months to the deadline so the parts add up exactly.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerGoal } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import { editableMinor, formatMinor, parseMinor } from './money';

  let { api, group, currencies, refresh = 0 }: { api: Api; group: GroupMembership; currencies: { code: string; digits: number }[]; refresh?: number } = $props();

  let goals = $state<LedgerGoal[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  const digitsOf = (code: string) => currencies.find((c) => c.code === code)?.digits ?? 2;
  const money = (n: number, code: string) => formatMinor(n, code, digitsOf(code));
  const today = () => new Date().toISOString().slice(0, 10);

  async function load() {
    try {
      goals = (await api.ledgerGoals(group.groupId)).goals;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the goals.';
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

  let form = $state<'new' | LedgerGoal | null>(null);
  let fName = $state('');
  let fCurrency = $state('USD');
  let fTarget = $state('');
  let fDeadline = $state('');
  let fError = $state('');
  function start(g: 'new' | LedgerGoal) {
    form = g;
    fError = '';
    fName = g === 'new' ? '' : g.name;
    fCurrency = g === 'new' ? 'USD' : g.currency;
    fTarget = g === 'new' ? '' : editableMinor(g.target, digitsOf(g.currency));
    fDeadline = g === 'new' ? '' : (g.deadline ?? '');
  }
  async function save() {
    const f = form;
    if (!f) return;
    const d = digitsOf(fCurrency);
    const t = parseMinor(fTarget, d);
    if (t === null || t <= 0) {
      fError = `Enter the target as a number above zero with up to ${d} decimals.`;
      return;
    }
    const body = { name: fName.trim(), currency: fCurrency, target: t, deadline: fDeadline || undefined, changeId: newChangeId() };
    if (await act('save', () => api.saveLedgerGoal(group.groupId, f === 'new' ? null : f.id, body))) form = null;
  }

  let putting = $state<LedgerGoal | null>(null);
  let pDir = $state<'in' | 'out'>('in');
  let pAmount = $state('');
  let pNote = $state('');
  let pError = $state('');
  async function put() {
    const g = putting;
    if (!g) return;
    const d = digitsOf(g.currency);
    const v = parseMinor(pAmount, d);
    if (v === null || v <= 0) {
      pError = `Enter an amount above zero with up to ${d} decimals.`;
      return;
    }
    if (await act('put', () => api.addLedgerContribution(group.groupId, g.id, { date: today(), amount: pDir === 'in' ? v : -v, note: pNote.trim() || undefined, changeId: newChangeId() }))) putting = null;
  }
  function planWords(g: LedgerGoal): string {
    const p = g.plan ?? [];
    if (!p.length) return '';
    return p.length === 1 ? `Put by ${money(p[0], g.currency)} this month.` : `Put by about ${money(p[0], g.currency)} a month for ${p.length} months.`;
  }
</script>

<section class="goals" aria-label="Savings goals">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <div class="acts"><Button onclick={() => start('new')}>Add a goal</Button></div>
  {#if loaded && goals.length === 0}
    <EmptyState what="No savings goals yet." />
  {:else}
    <ul class="plain">
      {#each goals as g (g.id)}
        <li class="card">
          <div class="head"><strong>{g.name}</strong><span class="quiet">{g.reached ? 'Reached' : `${Math.floor(g.permille / 10)}%`}</span></div>
          <div class="bar" role="progressbar" aria-label="{g.name} progress" aria-valuemin="0" aria-valuemax="1000" aria-valuenow={g.permille}><span style:width="{g.permille / 10}%"></span></div>
          <p class="quiet">{money(g.saved, g.currency)} of {money(g.target, g.currency)}{g.deadline ? `, by ${g.deadline}` : ''}</p>
          {#if planWords(g)}<p class="quiet">{planWords(g)}</p>{/if}
          <div class="acts">
            {#if !g.archived}<Button onclick={() => { putting = g; pDir = 'in'; pAmount = pNote = pError = ''; }}>Put toward {g.name}</Button>{/if}
            <Button variant="secondary" onclick={() => start(g)}>Change {g.name}</Button>
            <Button variant="secondary" disabled={busy === 'del' + g.id} onclick={() => void act('del' + g.id, () => api.deleteLedgerGoal(group.groupId, g.id))}>Delete {g.name}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if form}
  <Dialog open={true} title={form === 'new' ? 'Add a goal' : 'Change this goal'} onclose={() => (form = null)}>
    <Field label="Name" bind:value={fName} required />
    {#if form === 'new'}
      <label class="f">Currency
        <select bind:value={fCurrency}>{#each currencies as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select>
      </label>
    {/if}
    <Field label="Target amount" bind:value={fTarget} error={fError} />
    <Field label="By when, if there is a date" type="date" bind:value={fDeadline} />
    <p class="quiet">A goal is a note of what to save. It does not move any money.</p>
    {#snippet actions()}
      <Button disabled={!fName.trim() || !fTarget.trim() || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (form = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if putting}
  <Dialog open={true} title="{putting.name}" onclose={() => (putting = null)}>
    <label class="f">Money
      <select bind:value={pDir}>
        <option value="in">Put toward the goal</option>
        <option value="out">Take back out</option>
      </select>
    </label>
    <Field label="Amount in {putting.currency}" bind:value={pAmount} error={pError} />
    <Field label="Note" bind:value={pNote} />
    {#snippet actions()}
      <Button disabled={!pAmount.trim() || busy === 'put'} onclick={() => void put()}>Save</Button>
      <Button variant="secondary" onclick={() => (putting = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .goals { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .bar { height: 12px; border: 2px solid var(--c-line); border-radius: var(--r-field); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--c-accent); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
