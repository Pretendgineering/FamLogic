<script lang="ts">
  // Open checklists across the chosen groups: how many lines are left, and on a
  // taller tile each list with its first lines. Tapping opens Tasks.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';
  import { openLists, type ListView } from '../checklists';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = ListView & { group: string };
  let lists = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);

  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => openLists((await api.tasks(g.groupId, 'checklists')).tasks).map((v): Shown => ({ ...v, group: g.groupName }))),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    lists = ok.flatMap((r) => r.value);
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
  const total = $derived(lists.reduce((n, l) => n + l.open, 0));
  const shown = $derived(lists.slice(0, 3));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-lists" href={readOnly ? undefined : "#/tasks"} aria-label={readOnly ? undefined : "Open checklists"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load checklists.</p>
  {:else if lists.length === 0}
    <p class="quiet">{empty}</p>
  {:else if h < 2}
    <div class="big">{total}</div>
    <div class="quiet">{total === 1 ? 'line left' : 'lines left'}</div>
  {:else}
    {#each shown as l (l.group + l.id)}
      <div class="row"><span>{l.title}{#if many} <span class="from">{l.group}</span>{/if}</span><span class="from">{l.open} left</span></div>
      <div class="first">{l.lines.slice(0, 2).join(', ')}</div>
    {/each}
    {#if lists.length > shown.length}<div class="quiet">{lists.length - shown.length} more</div>{/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-lists { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .big { font-size: var(--font-card); font-weight: 600; }
  .row { display: flex; justify-content: space-between; gap: var(--s2); overflow-wrap: anywhere; }
  .first { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .from { color: var(--c-muted); font-size: var(--font-hint); white-space: nowrap; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
