<script lang="ts">
  // A gallery of every tile that can be added, each size drawn to scale on this
  // device's grid with what it shows at that size. Choosing a size adds the tile.
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { previewBox, showsAt, sizeWords, sorted, type GalleryTile } from './gallery';

  let { tiles, columns, onadd, onclose }: {
    tiles: GalleryTile[];
    columns: number;
    onadd: (tile: string, size: string) => void;
    onclose: () => void;
  } = $props();
  const MOCK = 12; // rem: the width of a mock Home, so previews keep the device's proportions
  const list = $derived(sorted(tiles));
</script>

<Dialog open={true} title="Add a tile" {onclose}>
  <p class="hint">Each size is drawn to scale on this device's grid, {columns} columns wide. Choose one to add it.</p>
  <ul class="gallery">
    {#each list as t (t.id)}
      <li>
        <strong>{t.label}</strong>
        <div class="sizes">
          {#each t.sizes as s (s)}
            <button type="button" class="size" aria-label={`Add ${t.label}, ${sizeWords(s)}: ${showsAt(t, s)}`} onclick={() => onadd(t.id, s)}>
              <span class="mock" style:width="{previewBox(s, columns, MOCK).w}rem" style:height="{previewBox(s, columns, MOCK).h}rem" aria-hidden="true"></span>
              <span class="cap" aria-hidden="true">{sizeWords(s)}</span>
              <span class="words" aria-hidden="true">{showsAt(t, s)}</span>
            </button>
          {/each}
        </div>
      </li>
    {/each}
  </ul>
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .hint { color: var(--c-muted); font-size: var(--font-hint); margin: 0 0 var(--s2); }
  .gallery { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s3); }
  .sizes { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: flex-end; margin-top: var(--s1); }
  .size { display: grid; gap: 2px; justify-items: start; background: none; border: 0; padding: 0; font: inherit; color: inherit; cursor: pointer; }
  .mock { display: block; box-sizing: border-box; overflow: hidden; border: 1px solid var(--c-line); border-radius: var(--r-tile); background: var(--c-surface); }
  .size:hover .mock, .size:focus-visible .mock { border-color: var(--c-accent); }
  .words { display: block; max-inline-size: 10rem; font-size: var(--font-hint); color: var(--c-muted); }
  .cap { font-size: var(--font-hint); color: var(--c-muted); }
</style>
