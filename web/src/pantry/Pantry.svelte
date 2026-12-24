<script lang="ts">
  // The pantry: what is on hand. Stock changes only as dated events with a
  // reason, and only a confirmed purchase adds what was bought.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type PantryAdjustment, type PantryItem, type PantryLot, type PantryReason } from '../api/client';
  import { amount, parseQuantity } from '../recipes/words';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import CanMake from './CanMake.svelte';
  import Stores from './Stores.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const reasons: { id: PantryReason; label: string }[] = [
    { id: 'used', label: 'Used' },
    { id: 'discarded', label: 'Thrown away' },
    { id: 'donated', label: 'Given away' },
    { id: 'frozen', label: 'Moved to the freezer' },
    { id: 'correction', label: 'Correction' },
  ];

  let items = $state<PantryItem[]>([]);
  let error = $state('');
  let busy = $state('');
  let loaded = $state(false);
  let lots = $state<PantryLot[]>([]);
  let remind = $state(0);
  // A batch is due soon when its date is within a week or already past. A date passing removes nothing.
  const soon = $derived(lots.filter((l) => l.due && l.days <= 7));
  const dateWords = (d: string) => new Date(d + 'T12:00:00').toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
  const lotWords = (l: PantryLot) => {
    if (!l.due) return '';
    const label = l.dueKind === 'use_by' ? 'Use by' : 'Best before';
    const rel = l.days < 0 ? `${-l.days} ${l.days === -1 ? 'day' : 'days'} ago` : l.days === 0 ? 'today' : `in ${l.days} ${l.days === 1 ? 'day' : 'days'}`;
    return `${label} ${dateWords(l.due)}, ${rel}`;
  };
  const closings: { id: 'used' | 'discarded' | 'donated' | 'frozen'; label: string }[] = [
    { id: 'used', label: 'Used' },
    { id: 'discarded', label: 'Thrown away' },
    { id: 'donated', label: 'Given away' },
    { id: 'frozen', label: 'Frozen' },
  ];
  let lotQty = $state('');
  let lotUseBy = $state('');
  let lotBest = $state('');
  let lotBought = $state('');
  let lotOpened = $state('');
  let storing = $state(false);

  let making = $state(false);
  let adding = $state(false);
  let name = $state('');
  let unit = $state('');
  let location = $state('');

  let buying = $state(false);
  let buyName = $state('');
  let buyQty = $state('');
  let buyUnit = $state('');

  let open = $state<PantryItem | null>(null);
  let change = $state('');
  let reason = $state<PantryReason>('used');
  let history = $state<PantryAdjustment[]>([]);

  async function load() {
    try {
      items = (await api.pantry(group.groupId)).items;
      lots = (await api.pantryLots(group.groupId)).lots;
      remind = (await api.pantryReminder(group.groupId)).days;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the pantry.';
    } finally {
      loaded = true;
    }
  }
  async function setRemind(days: number) {
    try {
      remind = (await api.setPantryReminder(group.groupId, days)).days;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the reminder.';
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
      error = e instanceof ApiError ? e.message : 'That did not work.';
      return false;
    } finally {
      busy = '';
    }
  }

  async function add() {
    if (await act('add', () => api.addPantryItem(group.groupId, { name: name.trim(), unit: unit.trim() || undefined, location: location.trim() || undefined }))) {
      adding = false;
      name = unit = location = '';
    }
  }
  async function buy() {
    const q = parseQuantity(buyQty);
    if (q === undefined || q <= 0) {
      error = 'Enter how much came home, such as 2 or 0.5.';
      return;
    }
    if (await act('buy', () => api.confirmPurchase(group.groupId, [{ name: buyName.trim(), quantity: q, unit: buyUnit.trim() || undefined }]))) {
      buying = false;
      buyName = buyQty = buyUnit = '';
    }
  }
  async function show(i: PantryItem) {
    open = i;
    change = '';
    reason = 'used';
    history = [];
    try {
      history = (await api.pantryHistory(group.groupId, i.id)).adjustments;
    } catch {
      /* the history is a convenience */
    }
  }
  async function adjust() {
    const i = open;
    const q = parseQuantity(change);
    if (!i || q === undefined || q <= 0) {
      error = 'Enter how much, such as 1 or 0.5.';
      return;
    }
    // Used, thrown away, given away and frozen take stock out; a correction is signed by the amount typed.
    const delta = reason === 'correction' ? q : -q;
    if (await act('adjust', () => api.adjustPantry(group.groupId, i.id, { delta, reason }))) open = null;
  }
  async function addLot() {
    const i = open;
    const q = parseQuantity(lotQty);
    if (!i || q === undefined || q <= 0) {
      error = 'Enter how much is in this batch, such as 1 or 0.5.';
      return;
    }
    if (!lotUseBy && !lotBest) {
      error = 'Give a use-by day or a best-before day.';
      return;
    }
    const ok = await act('lot', () => api.addPantryLot(group.groupId, i.id, { quantity: q, useBy: lotUseBy || undefined, bestBefore: lotBest || undefined, boughtOn: lotBought || undefined, openedOn: lotOpened || undefined }));
    if (ok) lotQty = lotUseBy = lotBest = lotBought = lotOpened = '';
  }
  async function closeLot(l: PantryLot, how: 'used' | 'discarded' | 'donated' | 'frozen') {
    await act('c' + l.id, () => api.closePantryLot(group.groupId, l.id, how));
    if (open) open = items.find((x) => x.id === open?.id) ?? null;
  }
  async function retire() {
    const i = open;
    if (i && (await act('retire', () => api.retirePantryItem(group.groupId, i.id)))) open = null;
  }
</script>

<Card title="Pantry">
  <section class="pantry" aria-label="Pantry">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <div class="acts">
      <Button variant="secondary" onclick={() => (buying = true)}>Record a purchase</Button>
      <Button variant="secondary" onclick={() => (adding = true)}>Add a stock item</Button>
      <Button variant="secondary" onclick={() => (making = true)}>What can I make</Button>
      <Button variant="secondary" onclick={() => (storing = true)}>Stores and aisles</Button>
    </div>
    <label class="remind">Remind me when food is due
      <select value={remind} onchange={(e) => void setRemind(Number(e.currentTarget.value))}>
        <option value={0}>Never</option>
        {#each [1, 2, 3, 5, 7, 14] as d (d)}<option value={d}>{d === 1 ? 'Within 1 day' : `Within ${d} days`}</option>{/each}
      </select>
    </label>
    <p class="quiet">One notice a day at most. It says only that some food is due soon.</p>
    {#if soon.length > 0}
      <h3 class="h section-label">Use soon</h3>
      <ul class="plain cards">
        {#each soon as l (l.id)}
          <li class="row-card">
            <strong>{l.name}</strong>
            <span class="quiet">{amount(l.quantity)}{l.unit ? ` ${l.unit}` : ''}. {lotWords(l)}.{l.days < 0 ? ' The date has passed: check it yourself before you use it.' : ''}</span>
            <div class="acts">
              {#each closings as c (c.id)}<Button variant="secondary" disabled={busy === 'c' + l.id} onclick={() => void closeLot(l, c.id)}>{c.label}<span class="sr"> {l.name}</span></Button>{/each}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    {#if loaded && items.length === 0}
      <EmptyState what="No stock yet." />
    {:else}
      <ul class="plain">
        {#each items as i (i.id)}
          <li><button class="row" onclick={() => void show(i)}>{i.name}<span class="quiet"> {amount(i.quantity)}{i.unit ? ` ${i.unit}` : ''}{i.location ? `, ${i.location}` : ''}</span></button></li>
        {/each}
      </ul>
    {/if}
  </section>
</Card>

{#if making}
  <CanMake {api} {group} onclose={() => (making = false)} />
{/if}

{#if adding}
  <Dialog open={true} title="Add a stock item" onclose={() => (adding = false)}>
    <label class="f">Name <input bind:value={name} /></label>
    <label class="f">Unit, such as g or tins <input bind:value={unit} /></label>
    <label class="f">Where it is kept <input bind:value={location} /></label>
    {#snippet actions()}
      <Button disabled={!name.trim() || busy === 'add'} onclick={() => void add()}>Add</Button>
      <Button variant="secondary" onclick={() => (adding = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if storing}<Stores {api} {group} onclose={() => (storing = false)} />{/if}

{#if buying}
  <Dialog open={true} title="Record a purchase" onclose={() => (buying = false)}>
    <p class="quiet">Only what actually came home. Checking a shopping line does not change the pantry.</p>
    <label class="f">What <input bind:value={buyName} /></label>
    <label class="f">How much <input bind:value={buyQty} inputmode="decimal" /></label>
    <label class="f">Unit <input bind:value={buyUnit} /></label>
    {#snippet actions()}
      <Button disabled={!buyName.trim() || !buyQty.trim() || busy === 'buy'} onclick={() => void buy()}>Add to the pantry</Button>
      <Button variant="secondary" onclick={() => (buying = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if open}
  <Dialog open={true} title={open.name} onclose={() => (open = null)}>
    <p>On hand: {amount(open.quantity)}{open.unit ? ` ${open.unit}` : ''}</p>
    <label class="f">What happened
      <select bind:value={reason}>{#each reasons as r (r.id)}<option value={r.id}>{r.label}</option>{/each}</select>
    </label>
    <label class="f">How much <input bind:value={change} inputmode="decimal" /></label>
    <h3 class="h section-label">Batches and dates</h3>
    {#each lots.filter((l) => l.itemId === open?.id) as l (l.id)}
      <div class="row-card">
        <span>{amount(l.quantity)}{l.unit ? ` ${l.unit}` : ''}{l.due ? `. ${lotWords(l)}` : ''}{l.openedOn ? `. Opened ${dateWords(l.openedOn)}` : ''}</span>
        <div class="acts">
          {#each closings as c (c.id)}<Button variant="secondary" disabled={busy === 'c' + l.id} onclick={() => void closeLot(l, c.id)}>{c.label}</Button>{/each}
        </div>
      </div>
    {/each}
    <p class="quiet">A date is only a note. Nothing is taken off the stock until you say what happened to a batch. FamLogic cannot tell you a food is safe.</p>
    <label class="f">How much is in the batch <input bind:value={lotQty} inputmode="decimal" /></label>
    <label class="f">Use by <input type="date" bind:value={lotUseBy} /></label>
    <label class="f">Best before <input type="date" bind:value={lotBest} /></label>
    <label class="f">Opened on, if it is <input type="date" bind:value={lotOpened} /></label>
    <div class="acts"><Button variant="secondary" disabled={busy === 'lot'} onclick={() => void addLot()}>Add the batch</Button></div>
    {#snippet actions()}
      <Button disabled={!change.trim() || busy === 'adjust'} onclick={() => void adjust()}>Save</Button>
      <Button variant="secondary" disabled={busy === 'retire'} onclick={() => void retire()}>Remove this item</Button>
    {/snippet}
    {#if history.length > 0}
      <h3 class="h section-label">History</h3>
      <ul class="plain">
        {#each history as h (h.id)}<li>{h.delta > 0 ? '+' : ''}{amount(h.delta)}, {h.reason}<span class="quiet"> {h.at.slice(0, 10)}</span></li>{/each}
      </ul>
    {/if}
  </Dialog>
{/if}

<style>
  .pantry { display: grid; gap: var(--s3); min-width: 0; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s1); }
  .row { all: unset; box-sizing: border-box; display: block; width: 100%; min-height: var(--control-min); cursor: pointer; overflow-wrap: anywhere; }
  .row:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input, select { font: inherit; width: 100%; box-sizing: border-box; }
  .h { margin: var(--s3) 0 var(--s1); }
  .cards { gap: var(--s2); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .remind {
    display: flex;
    gap: var(--s2);
    align-items: center;
    flex-wrap: wrap;
  }
  .remind select {
    min-height: var(--control-min);
    border-radius: var(--r-field);
    border: 1px solid var(--c-line);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
</style>
