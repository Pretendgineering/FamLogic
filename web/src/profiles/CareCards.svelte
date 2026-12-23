<script lang="ts">
  // The Care Cards of one profile: make one, see exactly what the recipient sees,
  // when it was opened, and stop it at once.
  import { onMount } from 'svelte';
  import { Api, ApiError, type CareCard, type CareCardView, type Profile, type ProfileDetail } from '../api/client';
  import { careLink, cardStatus, expiresIn, expiryChoices, templates } from '../lib/care';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import CareCardBody from './CareCardBody.svelte';
  import { sectionTitle } from './kinds';

  let { api, groupId, detail }: { api: Api; groupId: string; detail: ProfileDetail } = $props();
  const profile: Profile = $derived(detail.profile);

  let cards = $state<CareCard[]>([]);
  let error = $state('');
  let making = $state(false);
  let preview = $state<{ card: CareCard; view: CareCardView; log: string[] } | null>(null);
  let shown = $state<{ link: string; recipient: string } | null>(null);
  let copied = $state(false);
  const now = new Date();

  // Gift ideas are never offered: a Care Card cannot include them.
  const sections = $derived(detail.sections.filter((s) => s.kind !== 'gifts'));

  let recipient = $state('');
  let template = $state('babysitter');
  let days = $state(2);
  let allowPrint = $state(false);
  let ticked = $state<Record<string, boolean>>({});
  let busy = $state(false);

  async function load() {
    try {
      cards = (await api.careCards(groupId, profile.id)).cards;
      error = '';
    } catch (e) {
      // People who may not share just do not get this block.
      error = e instanceof ApiError && e.status === 403 ? '' : e instanceof Error ? e.message : 'Could not load care cards.';
      if (e instanceof ApiError && e.status === 403) cards = [];
    }
  }
  onMount(load);

  function pickTemplate(id: string) {
    template = id;
    const t = templates.find((x) => x.id === id)!;
    days = t.days;
    const next: Record<string, boolean> = {};
    for (const s of sections) if (t.kinds.includes(s.kind)) for (const f of s.fields) next[f.id] = true;
    ticked = next;
  }
  function open() {
    recipient = '';
    allowPrint = false;
    pickTemplate('babysitter');
    making = true;
  }
  const count = $derived(Object.values(ticked).filter(Boolean).length);

  async function create() {
    error = '';
    if (!recipient.trim()) {
      error = 'Say who this card is for.';
      return;
    }
    if (count === 0) {
      error = 'Tick at least one detail to include.';
      return;
    }
    busy = true;
    try {
      const picks = sections.map((s) => ({ section: s.id, fields: s.fields.filter((f) => ticked[f.id]).map((f) => f.id) })).filter((p) => p.fields.length);
      const r = await api.createCareCard(groupId, profile.id, { recipient: recipient.trim(), template, picks, expiresAt: expiresIn(days, new Date()), allowPrint });
      making = false;
      copied = false;
      shown = { link: careLink(location.origin, r.secret), recipient: r.card.recipient };
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not make this card.';
    } finally {
      busy = false;
    }
  }

  async function look(c: CareCard) {
    try {
      const [view, log] = await Promise.all([api.previewCareCard(groupId, c.id), api.careCardAccess(groupId, c.id)]);
      preview = { card: c, view, log: log.openings };
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not open the preview.';
    }
  }
  async function stop(c: CareCard) {
    try {
      await api.revokeCareCard(groupId, c.id);
      preview = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not stop this card.';
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(shown!.link);
      copied = true;
    } catch {
      copied = false;
    }
  }
  const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
</script>

<section class="cc">
  <h4>Care Cards</h4>
  <p class="hint">Give a sitter or relative a link to only the details you choose. It expires and can be stopped at any time.</p>
  {#if error && !making}<Banner kind="error">{error}</Banner>{/if}
  {#if cards.length > 0}
    <ul>
      {#each cards as c (c.id)}
        <li>
          <button type="button" class="row" onclick={() => void look(c)}>
            <span class="who">{c.recipient}</span>
            <span class="hint">{cardStatus(c, now)} · opened {c.opened} {c.opened === 1 ? 'time' : 'times'}</span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  <Button variant="secondary" onclick={open}>New care card</Button>
</section>

{#if making}
  <Dialog open={true} title="New care card" onclose={() => (making = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <form onsubmit={(e) => { e.preventDefault(); void create(); }}>
      <label class="f">Who is it for
        <input bind:value={recipient} maxlength="80" required />
      </label>
      <label class="f">Starting point
        <select value={template} onchange={(e) => pickTemplate(e.currentTarget.value)}>
          {#each templates as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
        </select>
      </label>
      <label class="f">Works for
        <select bind:value={days}>
          {#each expiryChoices as c (c.days)}<option value={c.days}>{c.label}</option>{/each}
        </select>
      </label>
      {#each sections as s (s.id)}
        <fieldset>
          <legend>{sectionTitle(s)}</legend>
          {#each s.fields as f (f.id)}
            <label class="check"><input type="checkbox" bind:checked={ticked[f.id]} /> <span><strong>{f.label}</strong> {f.value}</span></label>
          {/each}
        </fieldset>
      {:else}
        <p class="hint">Add details to this profile first, then choose which to share.</p>
      {/each}
      <label class="check"><input type="checkbox" bind:checked={allowPrint} /> Allow printing</label>
      {#if allowPrint}<p class="hint">A printed copy cannot be taken back if you stop the card later.</p>{/if}
    </form>
    {#snippet actions()}
      <Button busy={busy} onclick={() => void create()}>Make card</Button>
      <Button variant="secondary" onclick={() => (making = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if shown}
  <Dialog open={true} title="Care card ready" onclose={() => (shown = null)}>
    <p>Send this link to {shown.recipient}. It is shown only now; make a new card if you lose it.</p>
    <input class="link" readonly value={shown.link} onfocus={(e) => e.currentTarget.select()} aria-label="Care card link" />
    {#if copied}<p class="hint">Copied.</p>{/if}
    {#snippet actions()}
      <Button onclick={() => void copy()}>Copy link</Button>
      <Button variant="secondary" onclick={() => (shown = null)}>Done</Button>
    {/snippet}
  </Dialog>
{/if}

{#if preview}
  <Dialog open={true} title="Care card for {preview.card.recipient}" onclose={() => (preview = null)}>
    {#if preview.view.hidden}
      <p class="hint">This is what {preview.card.recipient} sees, except {preview.view.hidden === 1 ? 'one section' : `${preview.view.hidden} sections`} you cannot read yourself. {cardStatus(preview.card, now)}.</p>
    {:else}
      <p class="hint">This is exactly what {preview.card.recipient} sees. {cardStatus(preview.card, now)}.</p>
    {/if}
    <CareCardBody view={preview.view} />
    <h4>Opened</h4>
    {#if preview.log.length === 0}<p class="hint">Not opened yet.</p>{:else}
      <ul class="log">{#each preview.log as at, i (i)}<li>{when(at)}</li>{/each}</ul>
    {/if}
    {#snippet actions()}
      {#if preview && preview.card.live}<Button variant="danger" onclick={() => preview && void stop(preview.card)}>Stop this card now</Button>{/if}
      <Button variant="secondary" onclick={() => (preview = null)}>Close</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .cc { border-top: 1px solid var(--c-line); padding: var(--s3) 0; }
  h4 { margin: 0; font-size: var(--font-body); }
  .hint { margin: var(--s1) 0; color: var(--c-muted); font-size: var(--font-hint); }
  ul { list-style: none; margin: var(--s2) 0; padding: 0; display: grid; gap: var(--s2); }
  .log { gap: var(--s1); }
  .row {
    font: inherit;
    width: 100%;
    min-height: var(--control-min);
    display: grid;
    text-align: left;
    background: var(--c-surface);
    color: var(--c-text);
    border: 2px solid var(--c-line);
    border-radius: var(--r-tile);
    padding: var(--s2) var(--s3);
    cursor: pointer;
  }
  .who { font-weight: 700; }
  form { display: grid; gap: var(--s3); }
  .f { display: grid; gap: var(--s1); }
  input:not([type='checkbox']), select {
    font: inherit;
    min-height: var(--control-min);
    width: 100%;
    box-sizing: border-box;
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); }
  .check { display: flex; align-items: flex-start; gap: var(--s2); min-height: var(--control-min); align-items: center; }
  .check input { width: 1.25rem; height: 1.25rem; flex: none; }
</style>
