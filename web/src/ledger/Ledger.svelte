<script lang="ts">
  // Budget: my own private ledger. Accounts hold money in one currency each, transactions are dated
  // amounts, and a transfer moves money between two of my accounts. Only I can see any of it, whatever
  // role anyone has. Amounts are whole minor units; the totals are one per currency and never added together.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LedgerAccount, type LedgerAccountList, type LedgerCategory, type LedgerTransaction } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import Tabs from '../ui/Tabs.svelte';
  import { allowed } from '../chores/stars';
  import Bills from './Bills.svelte';
  import Subscriptions from './Subscriptions.svelte';
  import Forecast from './Forecast.svelte';
  import Budgets from './Budgets.svelte';
  import Goals from './Goals.svelte';
  import Import from './Import.svelte';
  import { editableMinor, formatMinor, parseMinor } from './money';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const kinds: { id: LedgerAccount['kind']; label: string }[] = [
    { id: 'checking', label: 'Checking' },
    { id: 'savings', label: 'Savings' },
    { id: 'cash', label: 'Cash' },
    { id: 'credit', label: 'Credit card' },
    { id: 'loan', label: 'Loan' },
    { id: 'mortgage', label: 'Mortgage' },
    { id: 'other', label: 'Other' },
  ];
  const kindLabel = (k: string) => kinds.find((x) => x.id === k)?.label ?? k;

  let view = $state('accounts');
  // The family's bills are their own area: shown only to people it reaches.
  let familyView = $state(false);
  let familyAdd = $state(false);
  let billView = $state('mine');
  const billViews = [
    { id: 'mine', label: 'Mine' },
    { id: 'family', label: "The family's" },
  ];
  const views = [
    { id: 'accounts', label: 'Accounts' },
    { id: 'budgets', label: 'Budgets' },
    { id: 'bills', label: 'Bills' },
    { id: 'subscriptions', label: 'Subscriptions' },
    { id: 'forecast', label: 'Forecast' },
    { id: 'goals', label: 'Goals' },
  ];

  let data = $state<LedgerAccountList>({ accounts: [], totals: [], currencies: [] });
  let categories = $state<LedgerCategory[]>([]);
  let txns = $state<LedgerTransaction[]>([]);
  let selected = $state('');
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');

  const digitsOf = (code: string) => data.currencies.find((c) => c.code === code)?.digits ?? 2;
  const money = (minor: number, code: string) => formatMinor(minor, code, digitsOf(code));
  const open = $derived(data.accounts.filter((a) => !a.archived));
  const current = $derived(data.accounts.find((a) => a.id === selected));
  const catName = (id?: string) => categories.find((c) => c.id === id)?.name ?? '';
  const catLabel = (c: LedgerCategory) => (c.parentId ? `${catName(c.parentId)}: ${c.name}` : c.name);

  async function loadAll() {
    try {
      const [a, c] = await Promise.all([api.ledgerAccounts(group.groupId), api.ledgerCategories(group.groupId)]);
      data = a;
      categories = c.categories;
      if (!data.accounts.some((x) => x.id === selected)) selected = data.accounts.find((x) => !x.archived)?.id ?? data.accounts[0]?.id ?? '';
      txns = selected ? (await api.ledgerTransactions(group.groupId, selected)).transactions : [];
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load Budget.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => {
    void loadAll();
    void api.permissions(group.groupId, group.membershipId).then((p) => {
      familyView = allowed(p.entries, 'householdbills', 'view');
      familyAdd = allowed(p.entries, 'householdbills', 'create_shared');
    }).catch(() => {});
  });
  $effect(() => {
    void refresh;
    void loadAll();
  });

  async function act(key: string, fn: () => Promise<unknown>): Promise<boolean> {
    busy = key;
    try {
      await fn();
      error = '';
      await loadAll();
      return true;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
      return false;
    } finally {
      busy = '';
    }
  }
  async function choose(id: string) {
    selected = id;
    try {
      txns = (await api.ledgerTransactions(group.groupId, id)).transactions;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the transactions.';
    }
  }

  // New or renamed account
  let accountForm = $state<'new' | LedgerAccount | null>(null);
  let aName = $state('');
  let aKind = $state<LedgerAccount['kind']>('checking');
  let aCurrency = $state('USD');
  let aOpening = $state('');
  let aError = $state('');
  function startAccount(a: 'new' | LedgerAccount) {
    accountForm = a;
    aName = a === 'new' ? '' : a.name;
    aKind = a === 'new' ? 'checking' : a.kind;
    aCurrency = a === 'new' ? (data.accounts[0]?.currency ?? 'USD') : a.currency;
    aOpening = '';
    aError = '';
  }
  async function saveAccount() {
    const f = accountForm;
    if (!f) return;
    if (f === 'new') {
      let opening = 0;
      if (aOpening.trim()) {
        const v = parseMinor(aOpening, digitsOf(aCurrency));
        if (v === null) {
          aError = `Enter the balance as a number with up to ${digitsOf(aCurrency)} decimals.`;
          return;
        }
        opening = v;
      }
      if (await act('account', async () => { const made = await api.createLedgerAccount(group.groupId, { name: aName.trim(), kind: aKind, currency: aCurrency, opening, changeId: newChangeId() }); selected = made.id; })) accountForm = null;
    } else if (await act('account', () => api.updateLedgerAccount(group.groupId, f.id, { name: aName.trim(), archived: f.archived, changeId: newChangeId() }))) accountForm = null;
  }
  const setArchived = (a: LedgerAccount, archived: boolean) => act('arch' + a.id, () => api.updateLedgerAccount(group.groupId, a.id, { name: a.name, archived, changeId: newChangeId() }));

  // Transaction
  let txnForm = $state<'new' | LedgerTransaction | null>(null);
  let tDate = $state('');
  let tDir = $state<'out' | 'in'>('out');
  let tAmount = $state('');
  let tPayee = $state('');
  let tNote = $state('');
  let tCategory = $state('');
  let tStatus = $state<'cleared' | 'pending'>('cleared');
  let tSplit = $state(false);
  let tParts = $state<{ categoryId: string; amount: string }[]>([]);
  let tError = $state('');
  const today = () => new Date().toISOString().slice(0, 10);
  function startTxn(t: 'new' | LedgerTransaction) {
    txnForm = t;
    tError = '';
    if (t === 'new') {
      tDate = today();
      tDir = 'out';
      tAmount = tPayee = tNote = tCategory = '';
      tStatus = 'cleared';
      tSplit = false;
      tParts = [];
      return;
    }
    const d = digitsOf(t.currency);
    tDate = t.date;
    tDir = t.amount < 0 ? 'out' : 'in';
    tAmount = editableMinor(Math.abs(t.amount), d);
    tPayee = t.payee ?? '';
    tNote = t.note ?? '';
    tCategory = t.categoryId ?? '';
    tStatus = t.status;
    tSplit = !!t.splits?.length;
    tParts = (t.splits ?? []).map((s) => ({ categoryId: s.categoryId, amount: editableMinor(Math.abs(s.amount), d) }));
  }
  const tDigits = $derived(digitsOf(current?.currency ?? 'USD'));
  const tTotal = $derived(parseMinor(tAmount, tDigits));
  const partSum = $derived(tParts.reduce((s, p) => s + (parseMinor(p.amount, tDigits) ?? 0), 0));
  const left = $derived(tTotal === null ? null : tTotal - partSum);
  const partsOk = $derived(!tSplit || (tParts.length >= 2 && tParts.every((p) => p.categoryId && (parseMinor(p.amount, tDigits) ?? 0) > 0) && left === 0));
  async function saveTxn() {
    const f = txnForm;
    if (!f || !current) return;
    const total = parseMinor(tAmount, tDigits);
    if (total === null || total <= 0) {
      tError = `Enter an amount above zero with up to ${tDigits} decimals.`;
      return;
    }
    const sign = tDir === 'out' ? -1 : 1;
    const body = {
      accountId: f === 'new' ? current.id : undefined,
      date: tDate,
      amount: sign * total,
      payee: tPayee.trim() || undefined,
      note: tNote.trim() || undefined,
      categoryId: !tSplit && tCategory ? tCategory : undefined,
      splits: tSplit ? tParts.map((p) => ({ categoryId: p.categoryId, amount: sign * (parseMinor(p.amount, tDigits) ?? 0) })) : undefined,
      status: tStatus,
      changeId: newChangeId(),
    };
    const ok = await act('txn', () => (f === 'new' ? api.addLedgerTransaction(group.groupId, body) : api.updateLedgerTransaction(group.groupId, f.id, body)));
    if (ok) txnForm = null;
  }
  const removeTxn = (t: LedgerTransaction) => act('del' + t.id, () => api.deleteLedgerTransaction(group.groupId, t.id));

  // Transfer
  let importing = $state(false);

  let xfer = $state(false);
  let xFrom = $state('');
  let xTo = $state('');
  let xDate = $state('');
  let xAmount = $state('');
  let xNote = $state('');
  let xError = $state('');
  function startTransfer() {
    xfer = true;
    xFrom = current?.id ?? '';
    xTo = open.find((a) => a.id !== xFrom && a.currency === current?.currency)?.id ?? '';
    xDate = today();
    xAmount = xNote = xError = '';
  }
  const xFromAcct = $derived(open.find((a) => a.id === xFrom));
  const xTargets = $derived(open.filter((a) => a.id !== xFrom && a.currency === xFromAcct?.currency));
  $effect(() => {
    if (xfer && !xTargets.some((a) => a.id === xTo)) xTo = xTargets[0]?.id ?? '';
  });
  async function saveTransfer() {
    const d = digitsOf(xFromAcct?.currency ?? 'USD');
    const v = parseMinor(xAmount, d);
    if (v === null || v <= 0) {
      xError = `Enter an amount above zero with up to ${d} decimals.`;
      return;
    }
    if (await act('xfer', () => api.addLedgerTransfer(group.groupId, { fromAccountId: xFrom, toAccountId: xTo, date: xDate, amount: v, note: xNote.trim() || undefined, changeId: newChangeId() }))) xfer = false;
  }

  // Categories
  let cats = $state(false);
  let cName = $state('');
  let cFlow = $state<'expense' | 'income'>('expense');
  let cParent = $state('');
  const parents = $derived(categories.filter((c) => !c.parentId && !c.archived && c.flow === cFlow));
  async function addCategory() {
    if (await act('cat', () => api.createLedgerCategory(group.groupId, { name: cName.trim(), flow: cFlow, parentId: cParent || undefined, changeId: newChangeId() }))) {
      cName = '';
      cParent = '';
    }
  }
  const setCatArchived = (c: LedgerCategory, archived: boolean) => act('c' + c.id, () => api.updateLedgerCategory(group.groupId, c.id, { name: c.name, archived, changeId: newChangeId() }));
  const usable = (flow: 'income' | 'expense') => categories.filter((c) => !c.archived && c.flow === flow);
  const pickable = $derived(usable(tDir === 'out' ? 'expense' : 'income'));
</script>

<section class="ledger" aria-label="Budget">
  {#if !((view === 'bills' || view === 'subscriptions' || view === 'forecast') && billView === 'family' && familyView)}
    <p class="quiet">Only you can see this ledger. Nobody else can see it, or that it exists, whatever their role.</p>
  {/if}
  <Tabs tabs={views} bind:selected={view} />
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if view === 'budgets'}
    <Budgets {api} {group} {categories} currencies={data.currencies} {refresh} />
  {:else if view === 'bills' || view === 'subscriptions' || view === 'forecast'}
    {#if familyView}<Tabs tabs={billViews} bind:selected={billView} />{/if}
    {#if billView === 'family' && familyView}
      {#if view === 'forecast'}
        {#key 'family-forecast'}<Forecast {api} {group} currencies={data.currencies} {refresh} shared />{/key}
      {:else if view === 'bills'}
        {#key 'family-bills'}<Bills {api} {group} accounts={[]} currencies={data.currencies} {refresh} shared canAdd={familyAdd} />{/key}
      {:else}
        {#key 'family-subs'}<Subscriptions {api} {group} currencies={data.currencies} {refresh} shared canAdd={familyAdd} />{/key}
      {/if}
    {:else if view === 'forecast'}
      {#key 'mine-forecast'}<Forecast {api} {group} currencies={data.currencies} {refresh} />{/key}
    {:else if view === 'bills'}
      {#key 'mine-bills'}<Bills {api} {group} accounts={data.accounts} currencies={data.currencies} {refresh} />{/key}
    {:else}
      {#key 'mine-subs'}<Subscriptions {api} {group} currencies={data.currencies} {refresh} />{/key}
    {/if}
  {:else if view === 'goals'}
    <Goals {api} {group} currencies={data.currencies} {refresh} />
  {:else}
  <div class="acts">
    <Button onclick={() => startAccount('new')}>Add an account</Button>
    <Button variant="secondary" onclick={() => (cats = true)}>Categories</Button>
  </div>

  {#if loaded && data.accounts.length === 0}
    <EmptyState what="No accounts yet. Add one to start keeping track." />
  {:else}
    {#if data.totals.length}
      <ul class="plain totals" aria-label="Account totals">
        {#each data.totals as t (t.currency)}
          <li><span class="quiet">All {t.currency} accounts</span> <strong>{money(t.balance, t.currency)}</strong></li>
        {/each}
      </ul>
    {/if}
    <ul class="plain">
      {#each data.accounts as a (a.id)}
        <li class="card" class:on={a.id === selected}>
          <div class="head">
            <strong>{a.name}</strong>
            <span class="quiet">{kindLabel(a.kind)}{a.archived ? ', archived' : ''}</span>
          </div>
          <p class="amount">{money(a.balance, a.currency)}</p>
          {#if a.cleared !== a.balance}<p class="quiet">{money(a.cleared, a.currency)} cleared</p>{/if}
          <div class="acts">
            <Button variant={a.id === selected ? 'tonal' : 'secondary'} onclick={() => void choose(a.id)}>Show {a.name}</Button>
            <Button variant="link" onclick={() => startAccount(a)}>Rename {a.name}</Button>
            <Button variant="link" disabled={busy === 'arch' + a.id} onclick={() => void setArchived(a, !a.archived)}>{a.archived ? 'Bring back' : 'Archive'} {a.name}</Button>
          </div>
        </li>
      {/each}
    </ul>

    {#if current}
      <p class="h"><strong>{current.name}</strong></p>
      <div class="acts">
        {#if !current.archived}<Button onclick={() => startTxn('new')}>Add a transaction</Button>{/if}
        {#if !current.archived}<Button variant="secondary" onclick={() => (importing = true)}>Import a statement</Button>{/if}
        {#if !current.archived && open.some((a) => a.id !== current.id && a.currency === current.currency)}
          <Button variant="secondary" onclick={startTransfer}>Move money between accounts</Button>
        {/if}
      </div>
      {#if txns.length === 0}
        <EmptyState what="No transactions in {current.name} yet." />
      {:else}
        <ul class="plain">
          {#each txns as t (t.id)}
            <li class="card">
              <div class="head">
                <strong>{t.transferId ? 'Transfer' : t.payee || 'No payee'}</strong>
                <span class:out={t.amount < 0} class="amt">{money(t.amount, t.currency)}</span>
              </div>
              <p class="quiet">
                {t.date}{t.status === 'pending' ? ', pending' : ''}{#if t.splits?.length}, split{:else if t.categoryId}, {catName(t.categoryId)}{/if}{#if t.note}, {t.note}{/if}
              </p>
              {#if t.splits?.length}
                <ul class="plain parts">
                  {#each t.splits as s (s.categoryId)}<li class="quiet">{catName(s.categoryId)}: {money(s.amount, t.currency)}</li>{/each}
                </ul>
              {/if}
              <div class="acts">
                {#if !t.transferId}<Button variant="link" onclick={() => startTxn(t)}>Change this transaction</Button>{/if}
                <Button variant="link" disabled={busy === 'del' + t.id} onclick={() => void removeTxn(t)}>Delete this {t.transferId ? 'transfer' : 'transaction'}</Button>
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  {/if}
  {/if}
</section>

{#if accountForm}
  <Dialog open={true} title={accountForm === 'new' ? 'Add an account' : 'Rename account'} onclose={() => (accountForm = null)}>
    <Field label="Name" bind:value={aName} required />
    {#if accountForm === 'new'}
      <label class="f">What kind
        <select bind:value={aKind}>{#each kinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}</select>
      </label>
      <label class="f">Currency
        <select bind:value={aCurrency}>{#each data.currencies as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select>
      </label>
      <Field label="Balance now, if it is not zero" bind:value={aOpening} error={aError} />
      <p class="quiet">An account keeps one currency. A debt, such as a credit card, has a negative balance.</p>
    {/if}
    {#snippet actions()}
      <Button disabled={!aName.trim() || busy === 'account'} onclick={() => void saveAccount()}>Save</Button>
      <Button variant="secondary" onclick={() => (accountForm = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if txnForm && current}
  <Dialog open={true} title={txnForm === 'new' ? `Add to ${current.name}` : 'Change this transaction'} onclose={() => (txnForm = null)}>
    <label class="f">Money
      <select bind:value={tDir}>
        <option value="out">Going out</option>
        <option value="in">Coming in</option>
      </select>
    </label>
    <Field label="Amount in {current.currency}" bind:value={tAmount} error={tError} />
    <Field label="Date" type="date" bind:value={tDate} />
    <Field label="Payee" bind:value={tPayee} />
    {#if !tSplit}
      <label class="f">Category
        <select bind:value={tCategory}>
          <option value="">None</option>
          {#each pickable as c (c.id)}<option value={c.id}>{catLabel(c)}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={tSplit} onchange={() => { if (tSplit && tParts.length < 2) tParts = [{ categoryId: '', amount: '' }, { categoryId: '', amount: '' }]; }} /> Split between categories</label>
    {#if tSplit}
      {#each tParts as p, i (i)}
        <div class="part">
          <label class="f">Category
            <select bind:value={p.categoryId}>
              <option value="">Choose</option>
              {#each pickable as c (c.id)}<option value={c.id}>{catLabel(c)}</option>{/each}
            </select>
          </label>
          <Field label="Amount" bind:value={p.amount} />
        </div>
      {/each}
      <div class="acts">
        <Button variant="secondary" onclick={() => (tParts = [...tParts, { categoryId: '', amount: '' }])}>Add another part</Button>
        {#if tParts.length > 2}<Button variant="secondary" onclick={() => (tParts = tParts.slice(0, -1))}>Remove the last part</Button>{/if}
      </div>
      <p class="quiet" role="status">
        {#if left === null}Enter the amount first.{:else if left === 0}The parts add up to the amount.{:else if left > 0}{formatMinor(left, current.currency, tDigits)} still to place.{:else}{formatMinor(-left, current.currency, tDigits)} too much.{/if}
      </p>
    {/if}
    <Field label="Note" bind:value={tNote} />
    <label class="f">Status
      <select bind:value={tStatus}>
        <option value="cleared">Cleared</option>
        <option value="pending">Pending</option>
      </select>
    </label>
    {#snippet actions()}
      <Button disabled={!tAmount.trim() || !partsOk || busy === 'txn'} onclick={() => void saveTxn()}>Save</Button>
      <Button variant="secondary" onclick={() => (txnForm = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if importing && current}
  <Import {api} {group} account={current} digits={digitsOf(current.currency)} onclose={() => (importing = false)} ondone={() => { importing = false; void loadAll(); }} />
{/if}

{#if xfer}
  <Dialog open={true} title="Move money between accounts" onclose={() => (xfer = false)}>
    <label class="f">From
      <select bind:value={xFrom}>{#each open as a (a.id)}<option value={a.id}>{a.name} ({a.currency})</option>{/each}</select>
    </label>
    <label class="f">To
      <select bind:value={xTo}>{#each xTargets as a (a.id)}<option value={a.id}>{a.name}</option>{/each}</select>
    </label>
    <p class="quiet">Both accounts use {xFromAcct?.currency ?? 'one currency'}. This keeps your records; it does not move any real money.</p>
    <Field label="Amount" bind:value={xAmount} error={xError} />
    <Field label="Date" type="date" bind:value={xDate} />
    <Field label="Note" bind:value={xNote} />
    {#snippet actions()}
      <Button disabled={!xAmount.trim() || !xTo || busy === 'xfer'} onclick={() => void saveTransfer()}>Save</Button>
      <Button variant="secondary" onclick={() => (xfer = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if cats}
  <Dialog open={true} title="Categories" onclose={() => (cats = false)}>
    {#if categories.length === 0}<p class="quiet">No categories yet.</p>{/if}
    <ul class="plain">
      {#each categories as c (c.id)}
        <li class="row">
          <span class:sub={!!c.parentId}>{catLabel(c)}<span class="quiet">, {c.flow === 'income' ? 'income' : 'expense'}{c.archived ? ', archived' : ''}</span></span>
          <Button variant="link" disabled={busy === 'c' + c.id} onclick={() => void setCatArchived(c, !c.archived)}>{c.archived ? 'Bring back' : 'Archive'} {c.name}</Button>
        </li>
      {/each}
    </ul>
    <Field label="New category" bind:value={cName} />
    <label class="f">Kind
      <select bind:value={cFlow}>
        <option value="expense">Expense</option>
        <option value="income">Income</option>
      </select>
    </label>
    <label class="f">Under
      <select bind:value={cParent}>
        <option value="">Nothing, a top-level category</option>
        {#each parents as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
      </select>
    </label>
    {#snippet actions()}
      <Button disabled={!cName.trim() || busy === 'cat'} onclick={() => void addCategory()}>Add category</Button>
      <Button variant="secondary" onclick={() => (cats = false)}>Done</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .ledger { display: grid; gap: var(--s3); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .totals li { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .card { background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .card.on { box-shadow: 0 0 0 2px var(--c-accent), var(--shadow); }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .amount { margin: 0; font-size: var(--font-title); font-weight: 700; }
  .amt.out { color: var(--c-text); }
  .h { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .parts { padding-left: var(--s3); }
  .part { display: grid; gap: var(--s2); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; align-items: center; }
  .sub { padding-left: var(--s3); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .check { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--control-min); margin-bottom: var(--s2); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  select { width: 100%; box-sizing: border-box; }
</style>
