<script lang="ts">
  // A map picture, only when the server admin has switched map pictures on. The pictures come
  // straight from the tile address, so the tile server learns this device's address and roughly the
  // area shown. The list under it says the same in words, so nothing depends on the picture.
  import { plan, tileUrl, type Pt } from './tiles';

  let { points, template, attribution }: { points: Pt[]; template: string; attribution: string } = $props();
  const p = $derived(plan(points));
</script>

{#if p}
  <figure class="pic" aria-label="Map picture">
    <div class="frame" style="aspect-ratio: 1 / 1" aria-hidden="true">
      <div class="grid" style="width: {p.size}px; height: {p.size}px">
        {#each p.tiles as t (t.left + ':' + t.top)}
          <img src={tileUrl(template, p.zoom, t.x, t.y)} alt="" width="256" height="256" loading="lazy" referrerpolicy="no-referrer" style="left: {t.left}px; top: {t.top}px" />
        {/each}
        {#each p.pins as pin (pin.label)}
          <span class="pin" style="left: {pin.left}px; top: {pin.top}px"><span class="dot"></span><span class="tag">{pin.label}</span></span>
        {/each}
      </div>
    </div>
    <figcaption>{attribution}</figcaption>
  </figure>
{/if}

<style>
  .pic { margin: 0; display: grid; gap: var(--s1); min-width: 0; }
  .frame { position: relative; overflow: hidden; border: 1px solid var(--c-line); border-radius: var(--r-field); width: 100%; max-width: 32rem; container-type: inline-size; }
  .grid { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); }
  img { position: absolute; display: block; }
  .pin { position: absolute; transform: translate(-50%, -100%); display: grid; justify-items: center; }
  .dot { width: 14px; height: 14px; border-radius: 50%; background: var(--c-accent); border: 2px solid var(--c-surface); }
  .tag { background: var(--c-surface); color: var(--c-text); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s1); font-size: var(--font-hint); white-space: nowrap; }
  figcaption { color: var(--c-muted); font-size: var(--font-hint); }
</style>
