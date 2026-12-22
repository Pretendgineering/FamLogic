<script lang="ts">
  // The most important notices across the boards this person can read.
  // Tapping it opens the Bulletin Board.
  import { onMount, untrack } from 'svelte';
  import { Api, type BoardNotice } from '../../api/client';
  import { byImportance } from '../../boardscreen/boardscreen';

  let { api, groupId, w, refresh, empty, title }: { api: Api; groupId: string; w: number; h: number; refresh: number; empty: string; title: string } = $props();
  let list = $state<BoardNotice[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    try {
      const bs = (await api.boards(groupId)).boards.slice(0, 5);
      const all = await Promise.all(bs.map((b) => api.boardNotices(groupId, b.id).then((r) => r.notices)));
      list = all.flat().sort(byImportance);
      failed = false;
    } catch {
      failed = true;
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
  const shown = $derived(list.slice(0, w >= 4 ? 2 : 1));
</script>

<a class="tile-board" href="#/board" aria-label="Open the Bulletin Board">
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the board.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as n (n.id)}
      <div class="notice"><strong>{n.title || 'Notice'}</strong><span class="text">{n.text}</span></div>
    {/each}
  {/if}
</a>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-board { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .notice { display: grid; gap: 2px; }
  .text { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
