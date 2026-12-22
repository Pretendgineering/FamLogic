<script lang="ts">
  // The group's shopping checklist: its first open lines. Which checklist is a
  // tile setting; with none chosen it is the first one that looks like shopping.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';
  import { shoppingList, type ListView } from '../checklists';

  let { api, sources, w, h, refresh, empty, title, list = '', readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; list?: string; readOnly?: boolean } = $props();
  let view = $state<ListView | undefined>(undefined);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    const g = sources[0];
    if (!g) {
      failed = true;
      loaded = true;
      return;
    }
    try {
      view = shoppingList((await api.tasks(g.groupId, 'checklists')).tasks, list);
      failed = false;
    } catch {
      failed = true;
    }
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
  const room = $derived(h >= 2 ? (w >= 4 ? 8 : 5) : 2);
  const shown = $derived(view?.lines.slice(0, room) ?? []);
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-shop" href={readOnly ? undefined : "#/tasks"} aria-label={readOnly ? undefined : "Open the shopping list"}>
  <strong class="tt">{view ? view.title : title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the shopping list.</p>
  {:else if !view || view.open === 0}
    <p class="quiet">{empty}</p>
  {:else}
    <ul class={w >= 4 ? "wide" : ""}>
      {#each shown as line, i (i)}<li>{line}</li>{/each}
    </ul>
    {#if view.open > shown.length}<div class="quiet">{view.open - shown.length} more</div>{/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-shop { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 2px; }
  ul.wide { grid-template-columns: 1fr 1fr; column-gap: var(--s2); }
  li { overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
