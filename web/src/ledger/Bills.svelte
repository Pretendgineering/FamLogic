<script lang="ts">
  // Bills: what is due, what is paid, what is late. A bill has terms (an amount and a schedule) that can
  // change from a day on without touching earlier months. Paying records a payment against one due date;
  // it never moves money. Skipped, disputed and scheduled are notes on one due date.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerAccount, type LedgerBill, type LedgerBillOccurrence, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import { editableMinor, formatMinor, parseMinor } from './money';

  let { api, group, accounts, currencies, refresh = 0, shared = false, canAdd = true }: { api: Api; group: GroupMembership; accounts: LedgerAccount[]; currencies: { code: string; digits: number }[]; refresh?: number; shared?: boolean; canAdd?: boolean } = $props();

  let bills = $state<LedgerBill[]>([]);
  let occurrences = $state<LedgerBillOccurrence[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  const digitsOf = (code: string) => currencies.find((c) => c.code === code)?.digits ?? 2;
  const money = (n: number, code: string) => formatMinor(n, code, digitsOf(code));
  const dayKey = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const today = () => dayKey(new Date());
  const dayWords = (k: string) => new Date(`${k}T12:00:00`).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
  const statusWords: Record<string, string> = {
    upcoming: 'Coming up', due_soon: 'Due soon', due_today: 'Due today', grace: 'Just past due', overdue: 'Overdue',
    partial: 'Part paid', scheduled: 'Scheduled', paid: 'Paid', skipped: 'Skipped', disputed: 'Disputed',
  };
  const repeats = [
    { rule: 'FREQ=MONTHLY', label: 'Every month' },
    { rule: 'FREQ=MONTHLY;INTERVAL=3', label: 'Every three months' },
    { rule: 'FREQ=YEARLY', label: 'Every year' },
    { rule: 'FREQ=WEEKLY', label: 'Every week' },
    { rule: 'FREQ=WEEKLY;INTERVAL=2', label: 'Every two weeks' },
    { rule: '', label: 'Once' },
  ];

  async function load() {
    try {
      const d = new Date();
      const from = new Date(d.getFullYear(), d.getMonth() - 1, 1);
      const to = new Date(d.getFullYear(), d.getMonth() + 3, 1);
      const [b, o] = await Promise.all([api.ledgerBills(group.groupId, shared), api.ledgerBillOccurrences(group.groupId, dayKey(from), dayKey(to), shared)]);
      bills = b.bills;
      occurrences = o.occurrences;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the bills.';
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

  // What is open now comes first; what is settled is below it.
  const open = $derived(occurrences.filter((o) => !['paid', 'skipped'].includes(o.status)));
  const settled = $derived(occurrences.filter((o) => ['paid', 'skipped'].includes(o.status)).slice().reverse());
  // The month's total is per currency: nothing adds across currencies.
  const monthKey = today().slice(0, 7);
  const monthTotals = $derived.by(() => {
    const t = new Map<string, { expected: number; paid: number }>();
    for (const o of occurrences) {
      if (!o.date.startsWith(monthKey) || o.status === 'skipped') continue;
      const c = t.get(o.currency) ?? { expected: 0, paid: 0 };
      c.expected += o.expected;
      c.paid += o.paid;
      t.set(o.currency, c);
    }
    return [...t.entries()];
  });
  const billOf = (id: string) => bills.find((b) => b.id === id);

  // Add or change a bill.
  let form = $state<'new' | LedgerBill | null>(null);
  let fName = $state('');
  let fPayee = $state('');
  let fCurrency = $state('USD');
  let fAmount = $state('');
  let fVariable = $state(false);
  let fStart = $state('');
  let fRule = $state('FREQ=MONTHLY');
  let fFrom = $state('');
  let fAutopay = $state(false);
  let fChore = $state(0);
  let fWho = $state<string[]>([]);
  let people = $state<Member[]>([]);
  const leads = [
    { days: 0, label: 'No chore' },
    { days: 1, label: 'The day before' },
    { days: 3, label: '3 days before' },
    { days: 7, label: '1 week before' },
    { days: 14, label: '2 weeks before' },
  ];
  async function loadPeople() {
    if (!shared || people.length) return;
    try {
      people = (await api.members(group.groupId)).members.filter((m) => !m.suspended);
    } catch {
      people = [];
    }
  }
  function toggleWho(id: string) {
    fWho = fWho.includes(id) ? fWho.filter((x) => x !== id) : [...fWho, id];
  }
  let fError = $state('');
  function start(b: 'new' | LedgerBill) {
    form = b;
    fError = '';
    if (b === 'new') {
      fName = fPayee = fAmount = '';
      fCurrency = accounts[0]?.currency ?? currencies[0]?.code ?? 'USD';
      fVariable = false;
      fStart = today();
      fRule = 'FREQ=MONTHLY';
      fFrom = '';
      fAutopay = false;
      fChore = 0;
      fWho = [];
      void loadPeople();
      return;
    }
    const t = b.terms[b.terms.length - 1];
    fName = b.name;
    fPayee = b.payee ?? '';
    fCurrency = b.currency;
    fAmount = editableMinor(t?.amount ?? 0, digitsOf(b.currency));
    fVariable = t?.variable ?? false;
    fStart = t?.start ?? today();
    fRule = t?.rule ?? '';
    fFrom = today();
    fAutopay = b.autopay;
    fChore = b.choreLead ?? 0;
    fWho = [...(b.choreAssignees ?? [])];
    void loadPeople();
  }
  async function save() {
    const f = form;
    if (!f) return;
    const d = digitsOf(fCurrency);
    const v = fVariable && !fAmount.trim() ? 0 : parseMinor(fAmount, d);
    if (v === null || v < 0 || (v === 0 && !fVariable)) {
      fError = `Enter the amount as a number above zero with up to ${d} decimals, or tick that it changes.`;
      return;
    }
    const body = {
      name: fName.trim(),
      payee: fPayee.trim() || undefined,
      currency: f === 'new' ? fCurrency : undefined,
      amount: v,
      variable: fVariable,
      start: fStart,
      rule: fRule,
      autopay: fAutopay,
      choreLead: fChore,
      choreAssignees: shared && fChore > 0 ? fWho : [],
      effectiveFrom: f === 'new' ? undefined : fFrom || undefined,
      changeId: newChangeId(),
    };
    if (await act('save', () => api.saveLedgerBill(group.groupId, f === 'new' ? null : f.id, body, shared))) form = null;
  }

  // Pay toward one due date.
  let paying = $state<LedgerBillOccurrence | null>(null);
  let pAmount = $state('');
  let pDate = $state('');
  let pNote = $state('');
  let pAccount = $state('');
  let pError = $state('');
  function startPay(o: LedgerBillOccurrence) {
    paying = o;
    pAmount = editableMinor(o.outstanding > 0 ? o.outstanding : o.expected, digitsOf(o.currency));
    pDate = today();
    pNote = '';
    pAccount = '';
    pError = '';
  }
  const payAccounts = $derived(paying && !shared ? accounts.filter((a) => !a.archived && a.currency === paying!.currency) : []);
  async function pay() {
    const o = paying;
    if (!o) return;
    const d = digitsOf(o.currency);
    const v = parseMinor(pAmount, d);
    if (v === null || v <= 0) {
      pError = `Enter an amount above zero with up to ${d} decimals.`;
      return;
    }
    const body = { occurrence: o.date, amount: v, date: pDate || today(), note: pNote.trim() || undefined, newEntry: pAccount ? { accountId: pAccount } : undefined, changeId: newChangeId() };
    if (await act('pay', () => api.payLedgerBill(group.groupId, o.billId, body, shared))) paying = null;
  }
  const mark = (o: LedgerBillOccurrence, state: 'skipped' | 'disputed' | 'scheduled' | undefined) =>
    act('m' + o.billId + o.date, () => api.markLedgerBill(group.groupId, o.billId, o.date, { state, changeId: newChangeId() }, shared));
  // A match is an expense that is exactly what was expected; linking one counts it as the payment.
  const useMatch = (o: LedgerBillOccurrence, txId: string) =>
    act('x' + o.billId + o.date, () => api.payLedgerBill(group.groupId, o.billId, { occurrence: o.date, amount: o.outstanding > 0 ? o.outstanding : o.expected, date: today(), transactionId: txId, changeId: newChangeId() }, shared));
</script>

<section class="bills" aria-label="Bills">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if shared}<p class="quiet">Shared with the grown-ups. A payment here is only a note: it never links to anyone's own accounts.</p>{/if}
  {#if canAdd}<div class="acts"><Button onclick={() => start('new')}>Add a bill</Button></div>{/if}
  {#if monthTotals.length}
    <ul class="plain totals" aria-label="This month">
      {#each monthTotals as [code, t] (code)}
        <li class="card"><strong>This month in {code}</strong><span class="quiet">{money(t.paid, code)} paid of {money(t.expected, code)} expected</span></li>
      {/each}
    </ul>
  {/if}
  {#if loaded && bills.length === 0}
    <EmptyState what={shared ? 'No family bills yet.' : 'No bills yet. Add one to see what is due and when.'} />
  {:else}
    {#if open.length}
      <p class="section-label">Due and coming up</p>
      <ul class="plain" aria-label="Due and coming up">
        {#each open as o (o.billId + o.date)}
          <li class="card">
            <div class="head"><strong>{o.name}</strong><span class={['status', o.overdue && 'late']}>{statusWords[o.status] ?? o.status}</span></div>
            <p class="quiet">{dayWords(o.date)}{o.payee ? `, ${o.payee}` : ''}: {o.variable && o.expected === 0 ? 'amount changes' : money(o.expected, o.currency)}{o.paid > 0 ? `, ${money(o.paid, o.currency)} paid, ${money(o.outstanding, o.currency)} left` : ''}{o.autopay ? ', paid automatically' : ''}</p>
            {#each o.payments as p (p.id)}
              <p class="quiet">Paid {money(p.amount, o.currency)} on {dayWords(p.date)}{p.note ? `: ${p.note}` : ''} <Button variant="link" disabled={busy === 'dp' + p.id} onclick={() => void act('dp' + p.id, () => api.deleteLedgerBillPayment(group.groupId, o.billId, p.id, shared))}>Remove payment of {money(p.amount, o.currency)}</Button></p>
            {/each}
            <div class="acts">
              <Button variant="tonal" onclick={() => startPay(o)}>Pay {o.name}</Button>
              {#each (o.matches ?? []).slice(0, 1) as m (m)}
                <Button variant="link" disabled={busy === 'x' + o.billId + o.date} onclick={() => void useMatch(o, m)}>Use the matching expense for {o.name}</Button>
              {/each}
              {#if o.mark === 'skipped' || o.mark === 'disputed' || o.mark === 'scheduled'}
                <Button variant="link" onclick={() => void mark(o, undefined)}>Clear the note on {o.name}</Button>
              {:else}
                <Button variant="link" onclick={() => void mark(o, 'scheduled')}>Mark {o.name} scheduled</Button>
                <Button variant="link" onclick={() => void mark(o, 'disputed')}>Dispute {o.name}</Button>
                <Button variant="link" onclick={() => void mark(o, 'skipped')}>Skip {o.name} this time</Button>
              {/if}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    {#if settled.length}
      <p class="section-label">Settled</p>
      <ul class="plain" aria-label="Settled">
        {#each settled as o (o.billId + o.date)}
          <li class="card"><div class="head"><strong>{o.name}</strong><span class="quiet">{statusWords[o.status] ?? o.status}</span></div><p class="quiet">{dayWords(o.date)}: {money(o.status === 'paid' ? o.paid : o.expected, o.currency)}</p></li>
        {/each}
      </ul>
    {/if}
    {#if bills.length}
      <p class="section-label">{shared ? "The family's bills" : "Your bills"}</p>
      <ul class="plain" aria-label={shared ? "The family's bills" : "Your bills"}>
        {#each bills as b (b.id)}
          <li class="card">
            <div class="head"><strong>{b.name}</strong><span class="quiet">{b.currency}</span></div>
            <p class="quiet">{repeats.find((r) => r.rule === (b.terms[b.terms.length - 1]?.rule ?? ''))?.label ?? 'Own schedule'}, {b.terms[b.terms.length - 1]?.variable ? 'amount changes' : money(b.terms[b.terms.length - 1]?.amount ?? 0, b.currency)}</p>
            <div class="acts">
              <Button variant="link" onclick={() => start(b)}>Change {b.name}</Button>
              <Button variant="link" disabled={busy === 'del' + b.id} onclick={() => void act('del' + b.id, () => api.deleteLedgerBill(group.groupId, b.id, shared))}>Delete {b.name}</Button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

{#if form}
  <Dialog open={true} title={form === 'new' ? 'Add a bill' : 'Change this bill'} onclose={() => (form = null)}>
    <Field label="Name" bind:value={fName} required />
    <Field label="Who it is paid to" bind:value={fPayee} />
    {#if form === 'new'}
      <label class="f">Currency
        <select bind:value={fCurrency}>{#each currencies as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select>
      </label>
    {/if}
    <Field label="Amount in {fCurrency}" bind:value={fAmount} error={fError} />
    <label class="check"><input type="checkbox" bind:checked={fVariable} /> The amount changes each time</label>
    <Field label={form === 'new' ? 'First due date' : 'Next due date'} type="date" bind:value={fStart} />
    <label class="f">Repeats
      <select bind:value={fRule}>{#each repeats as r (r.rule)}<option value={r.rule}>{r.label}</option>{/each}</select>
    </label>
    {#if form !== 'new'}
      <Field label="New amount and schedule start on" type="date" bind:value={fFrom} />
      <p class="quiet">Earlier months keep what they had.</p>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={fAutopay} /> Paid automatically</label>
    <p class="quiet">Paid automatically is only a note. It never marks anything paid.</p>
    <label class="f">Make a chore ahead of each due date
      <select bind:value={fChore}>{#each leads as l (l.days)}<option value={l.days}>{l.label}</option>{/each}</select>
    </label>
    {#if fChore > 0}
      {#if shared}
        <fieldset class="who">
          <legend>Who the chore is for</legend>
          {#each people as m (m.membershipId)}
            <label class="check"><input type="checkbox" checked={fWho.includes(m.membershipId)} onchange={() => toggleWho(m.membershipId)} /> {m.displayName}</label>
          {/each}
        </fieldset>
        <p class="quiet">Only people who can see the family's bills are given it. Finishing the chore never marks the bill paid.</p>
      {:else}
        <p class="quiet">The chore is private to you. Finishing it never marks the bill paid.</p>
      {/if}
    {/if}
    {#snippet actions()}
      <Button disabled={!fName.trim() || !fStart || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (form = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if paying}
  <Dialog open={true} title="Pay {paying.name}" onclose={() => (paying = null)}>
    <p class="quiet">Due {dayWords(paying.date)}. This notes a payment; it does not move money.</p>
    <Field label="Amount in {paying.currency}" bind:value={pAmount} error={pError} />
    <Field label="Paid on" type="date" bind:value={pDate} />
    <Field label="Note" bind:value={pNote} />
    {#if !shared}
      <label class="f">Also add it as an expense
        <select bind:value={pAccount}>
          <option value="">No, only note the payment</option>
          {#each payAccounts as a (a.id)}<option value={a.id}>In {a.name}</option>{/each}
        </select>
      </label>
    {/if}
    {#snippet actions()}
      <Button disabled={!pAmount.trim() || busy === 'pay'} onclick={() => void pay()}>Save</Button>
      <Button variant="secondary" onclick={() => (paying = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .bills { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .status { font-size: var(--font-hint); }
  .status.late { color: var(--c-danger, var(--c-text)); font-weight: 700; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  select { width: 100%; box-sizing: border-box; }
  .who { border: 0; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .who legend { padding: 0; margin-bottom: var(--s2); color: var(--c-muted); }
</style>
