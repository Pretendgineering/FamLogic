<script lang="ts">
  import TileHead from './TileHead.svelte';
  // Three small looks at a person's own budget: the bills coming up, this month's bills paid against expected,
  // and the account balances. Each is read through the person's own ledger, so a shared screen, which has no
  // person, is refused by the server and shows the tile's refusal line. Currencies are never added together.
  import { onMount, untrack } from 'svelte';
  import { Api, type LedgerForecast } from '../../api/client';
  import { formatMinor } from '../../ledger/money';

  let { api, groupId, kind, h, refresh, empty, denied, title }: { api: Api; groupId: string; kind: 'bills' | 'month' | 'balances'; h: number; refresh: number; empty: string; denied: string; title: string } = $props();
  type Line = { key: string; left: string; right: string; late?: boolean };
  let lines = $state<Line[]>([]);
  let loaded = $state(false);
  let outcome = $state<'ok' | 'denied' | 'failed'>('ok');

  const digitsIn = (list: { code: string; digits: number }[], code: string) => list.find((c) => c.code === code)?.digits ?? 2;
  const dayWords = (k: string) => new Date(`${k}T12:00:00`).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
  const dayKey = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

  async function load() {
    try {
      const { currencies } = await api.ledgerAccounts(groupId);
      const money = (n: number, code: string) => formatMinor(n, code, digitsIn(currencies, code));
      if (kind === 'bills') {
        const f: LedgerForecast = await api.ledgerForecast(groupId, 30, 'month');
        lines = f.items
          .filter((i) => i.kind === 'bill')
          .slice(0, h >= 2 ? 4 : 1)
          .map((i, n) => ({ key: `${n}${i.name}${i.date}`, left: `${i.name}`, right: `${i.overdue ? 'Past due' : dayWords(i.date)}, ${money(i.amount, i.currency)}${i.estimated ? ' (estimate)' : ''}`, late: i.overdue }));
      } else if (kind === 'month') {
        const now = new Date();
        const first = dayKey(new Date(now.getFullYear(), now.getMonth(), 1));
        const last = dayKey(new Date(now.getFullYear(), now.getMonth() + 1, 0));
        const { occurrences } = await api.ledgerBillOccurrences(groupId, first, last);
        const t = new Map<string, { expected: number; paid: number }>();
        for (const o of occurrences) {
          if (o.status === 'skipped') continue;
          const c = t.get(o.currency) ?? { expected: 0, paid: 0 };
          c.expected += o.expected;
          c.paid += o.paid;
          t.set(o.currency, c);
        }
        lines = [...t.entries()].sort(([a], [b]) => (a < b ? -1 : 1)).slice(0, h >= 2 ? 4 : 1).map(([code, v]) => ({ key: code, left: code, right: `${money(v.paid, code)} paid of ${money(v.expected, code)}` }));
      } else {
        const { totals } = await api.ledgerAccounts(groupId);
        lines = totals.slice(0, h >= 2 ? 4 : 1).map((t) => ({ key: t.currency, left: t.currency, right: money(t.balance, t.currency) }));
      }
      outcome = 'ok';
    } catch (e) {
      const status = (e as { status?: number }).status;
      outcome = status === 403 || status === 404 ? 'denied' : 'failed';
    } finally {
      loaded = true;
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
</script>

<a class="tile-budget" href="#/groups/ledger" aria-label="Open Budget">
  <TileHead id="budget" {title} />
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if outcome === 'denied'}
    <p class="quiet">{denied}</p>
  {:else if outcome === 'failed'}
    <p class="quiet">Could not load your budget.</p>
  {:else if lines.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each lines as l (l.key)}
      <div class={l.late ? 'row late' : 'row'}><span>{l.left}</span><span class="from">{l.right}</span></div>
    {/each}
  {/if}
</a>

<style>
  .tile-budget { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .row { display: grid; gap: 2px; overflow-wrap: anywhere; }
  .row.late .from { color: var(--c-danger); }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
