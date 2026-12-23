<script lang="ts">
  // Save a page or the whole layout as a file, and add pages from a file (spec 03K, IDEA-023). A file carries
  // structure only; tiles that point at a person's own checklist, camera or board ask to be chosen again.
  import Button from '../ui/Button.svelte';
  import { place, readFile, toFile, type CatalogTile, type LayoutFile, type Placed } from './layoutfile';
  import { pageLabel } from './pages';
  import type { Layout } from './grid';

  let { layout, pages, catalog, onadd }: { layout: Layout; pages: number; catalog: CatalogTile[]; onadd: (next: Layout, said: string) => void } = $props();

  let problem = $state('');
  let loaded = $state<{ file: LayoutFile; placed: Placed } | null>(null);
  let input: HTMLInputElement | undefined = $state();
  const pagesWithTiles = $derived(new Set(layout.items.map((i) => Math.floor(i.row / layout.pageRows))).size);
  const v = $derived(loaded?.placed.preview);

  const ids = (tile: string, n: number) => `${tile}-${Date.now().toString(36)}${n}`;

  function save(page?: number) {
    const name = page === undefined ? 'home-layout' : `home-page-${page + 1}`;
    const blob = new Blob([JSON.stringify(toFile(layout, page), null, 2)], { type: 'application/json' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = `${name}.json`;
    a.click();
    URL.revokeObjectURL(a.href);
  }
  async function pick(e: Event) {
    problem = '';
    loaded = null;
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    if (f.size > 1_000_000) { problem = 'This layout file is too large.'; return; }
    const r = readFile(await f.text());
    if ('error' in r) { problem = r.error; return; }
    const placed = place(layout, r.file, catalog, ids);
    if (placed.preview.pages === 0 || placed.preview.tiles === 0) { problem = 'Nothing in this file fits this screen.'; return; }
    loaded = { file: r.file, placed };
  }
  function add() {
    if (!loaded) return;
    const { layout: next, preview } = loaded.placed;
    loaded = null;
    if (input) input.value = '';
    onadd(next, `${preview.pages} ${preview.pages === 1 ? 'page' : 'pages'} added.`);
  }
  function cancel() {
    loaded = null;
    problem = '';
    if (input) input.value = '';
  }
</script>

<fieldset class="files">
  <legend>Layout files</legend>
  <div class="row">
    {#each Array(Math.min(pages, 20)) as _, p (p)}
      {#if layout.items.some((i) => Math.floor(i.row / layout.pageRows) === p)}<Button variant="secondary" onclick={() => save(p)}>Save {pageLabel(layout.pageNames, p)} as a file</Button>{/if}
    {/each}
    {#if pagesWithTiles > 1}<Button variant="secondary" onclick={() => save()}>Save all pages as a file</Button>{/if}
  </div>
  <div class="row"><Button variant="secondary" onclick={() => input?.click()}>Add pages from a file</Button></div>
  <input bind:this={input} class="hidden" type="file" accept="application/json,.json" aria-label="Layout file" tabindex="-1" onchange={pick} />
  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
  {#if loaded && v}
    <div class="preview" role="group" aria-label="What this file adds">
      <p>This file adds {v.pages} {v.pages === 1 ? 'page' : 'pages'} with {v.tiles} {v.tiles === 1 ? 'tile' : 'tiles'} after your own. Nothing you have is changed.</p>
      {#if v.needChoosing > 0}<p>{v.needChoosing} {v.needChoosing === 1 ? 'tile needs' : 'tiles need'} you to choose what it shows.</p>{/if}
      {#if v.skipped.length > 0}<p>Left out: {v.skipped.join('; ')}.</p>{/if}
      <div class="row"><Button onclick={add}>Add these pages</Button><Button variant="secondary" onclick={cancel}>Cancel</Button></div>
    </div>
  {/if}
</fieldset>

<style>
  .files { border: 2px solid var(--c-line); border-radius: var(--r-card); padding: var(--s3); margin: var(--s3) 0; display: grid; gap: var(--s2); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .hidden { display: none; }
  .problem { color: var(--c-danger); margin: 0; }
  .preview { display: grid; gap: var(--s2); }
  .preview p { margin: 0; }
</style>
