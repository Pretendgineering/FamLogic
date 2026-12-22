<script lang="ts">
  // The most important notices across the boards this person can read.
  // Tapping it opens the Bulletin Board.
  import { onMount, untrack } from 'svelte';
  import { Api, type BoardNotice, type GroupMembership } from '../../api/client';
  import { byImportance } from '../../boardscreen/boardscreen';

  let { api, sources, boardId = '', w, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; boardId?: string; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = BoardNotice & { group: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions. A group that refuses, for example
  // after access was lost, simply drops out; only a single group shows an error.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        let bs = (await api.boards(g.groupId)).boards;
        if (boardId && sources.length === 1) bs = bs.filter((b) => b.id === boardId);
        const all = await Promise.all(bs.slice(0, 5).map((b) => api.boardNotices(g.groupId, b.id).then((r) => r.notices)));
        return all.flat().map((n): Shown => ({ ...n, group: g.groupName }));
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value).sort(byImportance);
    loaded = true;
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

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-board" href={readOnly ? undefined : "#/board"} aria-label={readOnly ? undefined : "Open the Bulletin Board"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the board.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as n (n.id)}
      <div class="notice"><strong>{n.title || 'Notice'}</strong><span class="text">{n.text}</span>{#if many}<span class="from">{n.group}</span>{/if}</div>
    {/each}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-board { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .notice { display: grid; gap: 2px; }
  .text { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
