<script lang="ts">
  // Layout files, personal templates and layouts sent between members (spec 03K, IDEA-023). A file, template or offer
  // carries structure only; tiles that point at a person's own checklist, camera or board ask to be chosen again.
  // Whatever comes in is previewed first, added after the person's own pages, and never replaces anything.
  import { onMount } from 'svelte';
  import { ApiError, type Api, type Member } from '../api/client';
  import Button from '../ui/Button.svelte';
  import { place, readFile, toFile, type CatalogTile, type LayoutFile, type Placed } from './layoutfile';
  import { pageLabel } from './pages';
  import type { Layout } from './grid';

  type Summary = { id: string; name: string; pages: number; tiles: number; from?: string; fromName?: string; to?: string; state?: string };
  let { api, groupId, me, layout, pages, catalog, onadd }: { api: Api; groupId: string; me: string; layout: Layout; pages: number; catalog: CatalogTile[]; onadd: (next: Layout, said: string) => void } = $props();

  let problem = $state('');
  /** What is being previewed, and where it came from: a file, a template or an offer. */
  let loaded = $state<{ file: LayoutFile; placed: Placed; offerId?: string } | null>(null);
  let input: HTMLInputElement | undefined = $state();
  let templates = $state<Summary[]>([]);
  let incoming = $state<Summary[]>([]);
  let sent = $state<Summary[]>([]);
  let members = $state<Member[]>([]);
  let tplName = $state('');
  let sendName = $state('');
  let sendTo = $state('');
  let working = $state(false);
  const pagesWithTiles = $derived(new Set(layout.items.map((i) => Math.floor(i.row / layout.pageRows))).size);
  const v = $derived(loaded?.placed.preview);
  const others = $derived(members.filter((m) => m.membershipId !== me && !m.suspended));
  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';

  const ids = (tile: string, n: number) => `${tile}-${Date.now().toString(36)}${n}`;
  const fail = (e: unknown, fallback: string) => (problem = e instanceof ApiError ? e.message : fallback);

  async function refresh() {
    try {
      const [t, i, o, m] = await Promise.all([api.homeTemplates(groupId), api.homeOffers(groupId, 'in'), api.homeOffers(groupId, 'out'), api.members(groupId)]);
      templates = t.items;
      incoming = i.items;
      sent = o.items.filter((x) => x.state === 'pending');
      members = m.members;
    } catch {
      // Sharing is an extra; Home still works without it.
    }
  }
  onMount(() => void refresh());

  function save(page?: number) {
    const name = page === undefined ? 'home-layout' : `home-page-${page + 1}`;
    const blob = new Blob([JSON.stringify(toFile(layout, page), null, 2)], { type: 'application/json' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = `${name}.json`;
    a.click();
    URL.revokeObjectURL(a.href);
  }
  function preview(file: LayoutFile, offerId?: string) {
    const placed = place(layout, file, catalog, ids);
    if (placed.preview.pages === 0 || placed.preview.tiles === 0) { problem = 'Nothing in this layout fits this screen.'; return; }
    loaded = { file, placed, offerId };
  }
  async function pick(e: Event) {
    problem = '';
    loaded = null;
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    if (f.size > 1_000_000) { problem = 'This layout file is too large.'; return; }
    const r = readFile(await f.text());
    if ('error' in r) { problem = r.error; return; }
    preview(r.file);
  }
  async function useTemplate(t: Summary) {
    problem = '';
    try {
      const r = await api.homeTemplate(groupId, t.id);
      const parsed = readFile(JSON.stringify(r.package));
      if ('error' in parsed) { problem = parsed.error; return; }
      preview(parsed.file);
    } catch (e) { fail(e, 'Could not open this template.'); }
  }
  async function openOffer(o: Summary) {
    problem = '';
    try {
      const r = await api.homeOffer(groupId, o.id);
      const parsed = readFile(JSON.stringify(r.package));
      if ('error' in parsed) { problem = parsed.error; return; }
      preview(parsed.file, o.id);
    } catch (e) { fail(e, 'Could not open this layout.'); }
  }
  async function add() {
    if (!loaded) return;
    const { layout: next, preview: pv } = loaded.placed;
    const offerId = loaded.offerId;
    loaded = null;
    if (input) input.value = '';
    onadd(next, `${pv.pages} ${pv.pages === 1 ? 'page' : 'pages'} added.`);
    if (offerId) {
      try { await api.answerHomeOffer(groupId, offerId, 'accept'); } catch { /* the pages are added either way */ }
      await refresh();
    }
  }
  async function answer(id: string, action: 'decline' | 'withdraw') {
    problem = '';
    try {
      await api.answerHomeOffer(groupId, id, action);
      if (loaded?.offerId === id) loaded = null;
      await refresh();
    } catch (e) { fail(e, action === 'decline' ? 'Could not decline this layout.' : 'Could not take this layout back.'); }
  }
  function cancel() {
    loaded = null;
    problem = '';
    if (input) input.value = '';
  }
  async function keep(page?: number) {
    problem = '';
    if (!tplName.trim()) { problem = 'Give the template a name first.'; return; }
    working = true;
    try {
      await api.saveHomeTemplate(groupId, tplName.trim(), toFile(layout, page));
      tplName = '';
      await refresh();
    } catch (e) { fail(e, 'Could not keep this template.'); } finally { working = false; }
  }
  async function dropTemplate(id: string) {
    problem = '';
    try { await api.deleteHomeTemplate(groupId, id); await refresh(); } catch (e) { fail(e, 'Could not delete this template.'); }
  }
  async function send() {
    problem = '';
    if (!sendTo) { problem = 'Choose who to send it to.'; return; }
    if (!sendName.trim()) { problem = 'Give the layout a name first.'; return; }
    working = true;
    try {
      await api.offerHomeLayout(groupId, sendTo, sendName.trim(), toFile(layout));
      sendName = '';
      sendTo = '';
      await refresh();
    } catch (e) { fail(e, 'Could not send this layout.'); } finally { working = false; }
  }
</script>

<fieldset class="files">
  <legend>Layout files and sharing</legend>
  <div class="row">
    {#each Array(Math.min(pages, 20)) as _, p (p)}
      {#if layout.items.some((i) => Math.floor(i.row / layout.pageRows) === p)}<Button variant="secondary" onclick={() => save(p)}>Save {pageLabel(layout.pageNames, p)} as a file</Button>{/if}
    {/each}
    {#if pagesWithTiles > 1}<Button variant="secondary" onclick={() => save()}>Save all pages as a file</Button>{/if}
  </div>
  <div class="row"><Button variant="secondary" onclick={() => input?.click()}>Add pages from a file</Button></div>
  <input bind:this={input} class="hidden" type="file" accept="application/json,.json" aria-label="Layout file" tabindex="-1" onchange={pick} />

  {#if incoming.length > 0}
    <p class="sub">Layouts sent to you</p>
    <ul class="list">
      {#each incoming as o (o.id)}
        <li><span><strong>{o.name}</strong> from {o.fromName ?? nameOf(o.from ?? '')}, {o.pages} {o.pages === 1 ? 'page' : 'pages'}</span>
          <span class="row"><Button variant="secondary" onclick={() => void openOffer(o)}>Preview {o.name}</Button><Button variant="secondary" onclick={() => void answer(o.id, 'decline')}>No thanks to {o.name}</Button></span></li>
      {/each}
    </ul>
  {/if}

  <p class="sub">Your templates</p>
  {#if templates.length === 0}<p class="quiet">None kept yet.</p>{/if}
  <ul class="list">
    {#each templates as t (t.id)}
      <li><span><strong>{t.name}</strong>, {t.pages} {t.pages === 1 ? 'page' : 'pages'}</span>
        <span class="row"><Button variant="secondary" onclick={() => void useTemplate(t)}>Use {t.name}</Button><Button variant="secondary" onclick={() => void dropTemplate(t.id)}>Delete {t.name}</Button></span></li>
    {/each}
  </ul>
  <div class="form">
    <label>Template name <input maxlength="60" bind:value={tplName} /></label>
    <div class="row">
      <Button variant="secondary" disabled={working} onclick={() => void keep()}>Keep all pages as a template</Button>
    </div>
  </div>

  {#if others.length > 0}
    <p class="sub">Send your layout to someone</p>
    <div class="form">
      <label>Send to
        <select bind:value={sendTo}><option value="">Choose a person</option>{#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select>
      </label>
      <label>Layout name <input maxlength="60" bind:value={sendName} /></label>
      <p class="quiet">They see a preview first and choose whether to add it. Nothing of theirs changes unless they say so, and nothing private goes with it.</p>
      <div class="row"><Button variant="secondary" disabled={working} onclick={() => void send()}>Send</Button></div>
    </div>
    {#if sent.length > 0}
      <ul class="list">
        {#each sent as o (o.id)}
          <li><span>{o.name} to {nameOf(o.to ?? '')}, waiting</span><Button variant="secondary" onclick={() => void answer(o.id, 'withdraw')}>Take back {o.name}</Button></li>
        {/each}
      </ul>
    {/if}
  {/if}

  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
  {#if loaded && v}
    <div class="preview" role="group" aria-label="What this adds">
      <p>This adds {v.pages} {v.pages === 1 ? 'page' : 'pages'} with {v.tiles} {v.tiles === 1 ? 'tile' : 'tiles'} after your own. Nothing you have is changed.</p>
      {#if v.needChoosing > 0}<p>{v.needChoosing} {v.needChoosing === 1 ? 'tile needs' : 'tiles need'} you to choose what it shows.</p>{/if}
      {#if v.skipped.length > 0}<p>Left out: {v.skipped.join('; ')}.</p>{/if}
      <div class="row"><Button onclick={() => void add()}>Add these pages</Button><Button variant="secondary" onclick={cancel}>Cancel</Button></div>
    </div>
  {/if}
</fieldset>

<style>
  .files { border: 2px solid var(--c-line); border-radius: var(--r-card); padding: var(--s3); margin: var(--s3) 0; display: grid; gap: var(--s2); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .hidden { display: none; }
  .problem { color: var(--c-danger); margin: 0; }
  .quiet { color: var(--c-muted); margin: 0; }
  .preview, .form { display: grid; gap: var(--s2); }
  .preview p, .form p { margin: 0; }
  .sub { margin: 0; font-weight: 600; }
  .form label { display: grid; gap: var(--s1); }
  .form input, .form select { font: inherit; min-height: var(--control-min); padding: 0 var(--s2); min-width: 0; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .list li { display: grid; gap: var(--s2); }
</style>
