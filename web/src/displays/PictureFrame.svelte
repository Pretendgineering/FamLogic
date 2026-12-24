<script lang="ts">
  // A picture frame on a shared screen: one picture at a time from the albums the screen was given.
  // Pictures are fetched with the screen's own token and held only as long as they are listed; a
  // picture the server no longer lists (album taken off the screen, photo removed) is dropped at the
  // next refresh, and its in-memory copy is released.
  import { onDestroy, onMount, untrack } from 'svelte';
  import type { AlbumPhoto } from '../api/client';
  import type { ScreenApi } from './screenApi';

  let { api, w, h, refresh, empty, title, seconds = 15, fit = 'cover', order = 'sequential', album = '' }: { api: ScreenApi; w: number; h: number; refresh: number; empty: string; title: string; seconds?: number; fit?: string; order?: string; album?: string } = $props();

  let list = $state<AlbumPhoto[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let at = $state(0);
  let url = $state('');
  const held = new Map<string, string>();

  function release(keep: Set<string>) {
    for (const [id, u] of held) {
      if (!keep.has(id)) {
        URL.revokeObjectURL(u);
        held.delete(id);
      }
    }
  }

  async function picture(id: string): Promise<string> {
    const have = held.get(id);
    if (have) return have;
    const u = URL.createObjectURL(await api.pictureFile(id));
    held.set(id, u);
    return u;
  }

  function shuffled(l: AlbumPhoto[]): AlbumPhoto[] {
    const out = [...l];
    for (let i = out.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [out[i], out[j]] = [out[j], out[i]];
    }
    return out;
  }

  async function load() {
    try {
      const got = (await api.displayPhotos(album)).photos;
      const same = got.length === list.length && got.every((p, i) => p.id === list[i]?.id);
      if (!same) list = order === 'shuffle' ? shuffled(got) : got;
      release(new Set(list.map((p) => p.fileId)));
      failed = false;
      if (at >= list.length) at = 0;
      await show();
    } catch {
      failed = true;
      release(new Set());
      list = [];
      url = '';
    } finally {
      loaded = true;
    }
  }

  async function show() {
    const p = list[at];
    if (!p) {
      url = '';
      return;
    }
    try {
      url = await picture(p.fileId);
    } catch {
      // Taken off this screen between the list and the picture: leave it out until the next refresh.
      url = '';
      list = list.filter((x) => x.id !== p.id);
      release(new Set(list.map((x) => x.fileId)));
      if (list.length) {
        at = at % list.length;
        await show();
      }
      return;
    }
    // Get the next one ready so the change is quick.
    const next = list[(at + 1) % list.length];
    if (next && next.id !== p.id) void picture(next.fileId).catch(() => {});
  }

  let timer: ReturnType<typeof setInterval> | undefined;
  function restart() {
    if (timer) clearInterval(timer);
    timer = setInterval(() => {
      if (list.length > 1) {
        at = (at + 1) % list.length;
        void show();
      }
    }, Math.max(3, seconds) * 1000);
  }
  onMount(() => {
    void load();
    restart();
  });
  onDestroy(() => {
    if (timer) clearInterval(timer);
    release(new Set());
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
  const caption = $derived(list[at]?.caption ?? '');
</script>

<div class="frame" role="group" aria-label={title} data-w={w} data-h={h}>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the pictures.</p>
  {:else if list.length === 0 || !url}
    <p class="quiet">{empty}</p>
  {:else}
    <img src={url} alt={caption} class={fit === 'contain' ? 'contain' : ''} />
    {#if caption}<p class="caption">{caption}</p>{/if}
  {/if}
</div>

<style>
  .frame { position: relative; width: 100%; height: 100%; min-height: 0; overflow: hidden; display: grid; place-items: center; }
  img { width: 100%; height: 100%; object-fit: cover; display: block; }
  img.contain { object-fit: contain; }
  .caption { position: absolute; left: 0; right: 0; bottom: 0; margin: 0; padding: var(--s2); background: rgba(0, 0, 0, 0.55); color: #fff; font-size: var(--font-card); overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
