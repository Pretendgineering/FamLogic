<script lang="ts">
  // The open tasks that are mine: assigned to me, or private to me.
  import { onMount, untrack } from 'svelte';
  import { Api, type Task } from '../../api/client';

  let { api, groupId, membershipId, w, h, refresh, empty }: { api: Api; groupId: string; membershipId: string; w: number; h: number; refresh: number; empty: string } = $props();
  let list = $state<Task[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    try {
      const r = await api.tasks(groupId, 'tasks');
      list = r.tasks.filter((t) => t.status === 'open' && (t.assignees.includes(membershipId) || (t.private && t.owner === membershipId)) && !t.waiting.blocked);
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
  const rows = $derived(h >= 2 ? 4 : 1);
  const shown = $derived(list.slice(0, rows));
  const more = $derived(list.length - shown.length);
</script>

<div class="tile-tasks">
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load tasks.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#if h < 2}<div class="count">{list.length} open</div>{/if}
    <ul>
      {#each shown as t (t.id)}<li>{t.title}</li>{/each}
    </ul>
    {#if more > 0}<div class="quiet">{more} more</div>{/if}
  {/if}
</div>

<style>
  .tile-tasks { display: grid; align-content: start; height: 100%; gap: var(--s1); }
  .count { font-weight: 700; font-size: var(--font-card); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s1); }
  li { overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
