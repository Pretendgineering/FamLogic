<script lang="ts">
  // Import a statement: choose a CSV, OFX or QFX file for one account. The file is read here and sent to this
  // server only; the preview shows what is new and what may already be in the account, and nothing is added
  // until the person confirms the rows they want.
  import { Api, ApiError, type GroupMembership, type LedgerAccount, type LedgerCsvMapping, type LedgerImportPreview } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { formatMinor } from './money';

  let { api, group, account, digits, ondone, onclose }: { api: Api; group: GroupMembership; account: LedgerAccount; digits: number; ondone: () => void; onclose: () => void } = $props();

  let fileInput: HTMLInputElement | undefined = $state();
  let content = $state('');
  let fileName = $state('');
  let format = $state<'csv' | 'ofx' | 'qfx'>('csv');
  let pv = $state<LedgerImportPreview | null>(null);
  let mapping = $state<LedgerCsvMapping | null>(null);
  let picked = $state<Record<number, boolean>>({});
  let error = $state('');
  let busy = $state(false);
  const money = (n: number) => formatMinor(n, account.currency, digits);

  const ext = (n: string): 'csv' | 'ofx' | 'qfx' => (/\.qfx$/i.test(n) ? 'qfx' : /\.ofx$/i.test(n) ? 'ofx' : 'csv');

  async function choose(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    if (f.size > 1_000_000) {
      error = 'That file is over 1 MB. Import a long statement in parts.';
      return;
    }
    content = await f.text();
    fileName = f.name;
    format = ext(f.name);
    mapping = null;
    await read();
  }

  async function read() {
    busy = true;
    try {
      const r = await api.previewLedgerImport(group.groupId, { accountId: account.id, format, content, mapping: mapping ?? undefined });
      pv = r;
      mapping = r.mapping ?? null;
      picked = Object.fromEntries(r.rows.map((x) => [x.index, x.status === 'new']));
      error = '';
    } catch (e) {
      pv = null;
      error = e instanceof ApiError ? e.message : 'Could not read that file.';
    } finally {
      busy = false;
    }
  }

  const chosen = $derived(pv ? pv.rows.filter((r) => picked[r.index]) : []);
  async function add() {
    if (!pv) return;
    busy = true;
    try {
      await api.importLedgerRows(group.groupId, {
        accountId: account.id,
        rows: chosen.map((r) => ({ date: r.date, amount: r.amount, payee: r.payee ?? undefined, note: r.note ?? undefined, fitid: r.fitid ?? undefined })),
        changeId: newChangeId(),
      });
      ondone();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not add the rows.';
    } finally {
      busy = false;
    }
  }
  const words = (s: string) => (s === 'duplicate' ? 'Already there' : s === 'possible' ? 'May already be there' : 'New');
  const col = (k: 'date' | 'amount' | 'debit' | 'credit' | 'payee' | 'note') => String(mapping ? mapping[k] : -1);
  function setCol(k: 'date' | 'amount' | 'debit' | 'credit' | 'payee' | 'note', v: string) {
    if (mapping) mapping[k] = Number(v);
  }
</script>

<Dialog open={true} title="Import into {account.name}" onclose={onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <p class="quiet">Choose a CSV, OFX or QFX file from your bank. It is read on this device and sent only to this server. Nothing is added until you confirm.</p>
  <input bind:this={fileInput} type="file" accept=".csv,.ofx,.qfx,text/csv" hidden onchange={(e) => void choose(e)} />
  <div class="acts"><Button variant="secondary" onclick={() => fileInput?.click()}>{fileName ? 'Choose another file' : 'Choose a file'}</Button>{#if fileName}<span class="quiet">{fileName}</span>{/if}</div>

  {#if pv && format === 'csv' && mapping && pv.headers}
    <div class="map">
      {#each [['date', 'Date column'], ['amount', 'Amount column'], ['debit', 'Money out column'], ['credit', 'Money in column'], ['payee', 'Payee column'], ['note', 'Note column']] as [k, label] (k)}
        <label class="f">{label}
          <select value={col(k as 'date')} onchange={(e) => setCol(k as 'date', e.currentTarget.value)}>
            <option value="-1">None</option>
            {#each pv.headers as h, i (i)}<option value={String(i)}>{h || `Column ${i + 1}`}</option>{/each}
          </select>
        </label>
      {/each}
      <label class="f">Dates are written
        <select value={mapping.dateOrder ?? ''} onchange={(e) => { if (mapping) mapping.dateOrder = (e.currentTarget.value || undefined) as never; }}>
          <option value="">Work it out</option>
          <option value="iso">Year first, 2026-12-24</option>
          <option value="mdy">Month first, 12/24/2026</option>
          <option value="dmy">Day first, 24/12/2026</option>
        </select>
      </label>
      <label class="f">Numbers are written
        <select value={mapping.decimal ?? ''} onchange={(e) => { if (mapping) mapping.decimal = (e.currentTarget.value || undefined) as never; }}>
          <option value="">Work it out</option>
          <option value=".">1,234.50</option>
          <option value=",">1.234,50</option>
        </select>
      </label>
      <div class="acts"><Button variant="secondary" disabled={busy} onclick={() => void read()}>Read the file again</Button></div>
    </div>
  {/if}

  {#if pv?.problem}<Banner kind="warn">{pv.problem}</Banner>{/if}
  {#each pv?.warnings ?? [] as w (w)}<p class="quiet">{w}</p>{/each}
  {#if pv && pv.rows.length}
    <p class="quiet">{pv.rows.length} rows read. {pv.rows.filter((r) => r.status === 'new').length} are new. Tick the ones to add.</p>
    <ul class="plain">
      {#each pv.rows as r (r.index)}
        <li class="row">
          <label class="check">
            <input type="checkbox" bind:checked={picked[r.index]} />
            <span class="what">{r.date} {r.payee ?? 'No payee'}</span>
          </label>
          <span class="amt">{money(r.amount)}</span>
          <span class="quiet">{words(r.status)}</span>
        </li>
      {/each}
    </ul>
  {/if}
  {#snippet actions()}
    <Button disabled={busy || chosen.length === 0} onclick={() => void add()}>Add {chosen.length} {chosen.length === 1 ? 'row' : 'rows'}</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
  {/snippet}
</Dialog>

<style>
  .quiet { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; margin-bottom: var(--s3); }
  .map { display: grid; gap: var(--s1); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .row { display: grid; grid-template-columns: 1fr auto; gap: var(--s1) var(--s2); border-bottom: 1px solid var(--c-line); padding-bottom: var(--s2); min-width: 0; }
  .what { overflow-wrap: anywhere; }
  .amt { font-weight: 700; text-align: right; }
  .row .quiet { grid-column: 1 / -1; margin: 0; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s2); min-width: 0; }
  .check { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--control-min); min-width: 0; }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
