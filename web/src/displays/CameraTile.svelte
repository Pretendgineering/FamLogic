<script lang="ts">
  // Cameras on a shared screen: only the cameras an admin granted to this one screen. A picture is fetched
  // with the screen's own token, shown, and released at the next one; nothing is kept once the tile goes.
  import { onDestroy, onMount, untrack } from 'svelte';
  import type { ScreenApi } from './screenApi';
  import { cameraCount, cameraSeconds } from './cameras';

  let { api, w, h, refresh, empty, title, seconds = 10 }: { api: ScreenApi; w: number; h: number; refresh: number; empty: string; title: string; seconds?: number } = $props();

  type Shown = { id: string; name: string; url: string };
  let cams = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;
  let gone = false;

  function drop(c: Shown) {
    if (c.url) URL.revokeObjectURL(c.url);
  }

  async function load() {
    try {
      const list = (await api.displayCameras()).cameras.slice(0, cameraCount(w, h));
      if (gone) return;
      // A camera taken off this screen is let go at once, with its last picture.
      for (const c of cams) if (!list.some((x) => x.id === c.id)) drop(c);
      cams = list.map((x) => ({ id: x.id, name: x.name, url: cams.find((c) => c.id === x.id)?.url ?? '' }));
      failed = false;
      await Promise.all(cams.map((c) => update(c.id)));
    } catch {
      failed = true;
      for (const c of cams) drop(c);
      cams = [];
    } finally {
      loaded = true;
    }
  }

  async function update(id: string) {
    if (gone || (typeof document !== 'undefined' && document.hidden)) return;
    try {
      const blob = await api.cameraSnapshot(id);
      if (gone) return;
      const next = URL.createObjectURL(blob);
      cams = cams.map((c) => {
        if (c.id !== id) return c;
        drop(c);
        return { ...c, url: next };
      });
    } catch {
      // Too soon, the camera is off, or the grant was taken back: show nothing rather than an old picture.
      cams = cams.map((c) => {
        if (c.id !== id) return c;
        drop(c);
        return { ...c, url: '' };
      });
    }
  }

  function restart() {
    if (timer) clearInterval(timer);
    timer = setInterval(() => void load(), cameraSeconds(seconds) * 1000);
  }

  onMount(() => {
    void load();
    restart();
  });
  onDestroy(() => {
    gone = true;
    if (timer) clearInterval(timer);
    for (const c of cams) drop(c);
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });
  $effect(() => {
    void seconds;
    restart();
  });
</script>

<div class="cams" role="group" aria-label={title} data-w={w} data-h={h} data-count={cams.length}>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the cameras. Check the connection and try again.</p>
  {:else if cams.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each cams as c (c.id)}
      <figure>
        {#if c.url}<img src={c.url} alt={c.name} />{:else}<p class="quiet">No picture from {c.name} right now.</p>{/if}
        <figcaption>{c.name}</figcaption>
      </figure>
    {/each}
  {/if}
</div>

<style>
  .cams { width: 100%; height: 100%; min-height: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(45%, 1fr)); gap: var(--s2); }
  .cams[data-count='1'] { grid-template-columns: 1fr; }
  figure { position: relative; margin: 0; min-height: 0; overflow: hidden; display: grid; place-items: center; background: var(--c-surface); border-radius: var(--r-tile); }
  img { width: 100%; height: 100%; object-fit: cover; display: block; }
  figcaption { position: absolute; left: 0; right: 0; bottom: 0; padding: var(--s1) var(--s2); background: rgba(0, 0, 0, 0.55); color: #fff; font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
