<script lang="ts">
  // A shopping checklist's items, shown by a store's aisle order when the list names a store. It only
  // changes how the list is shown: the items and their own order are untouched, and a list with no
  // store looks as it always did. The store is chosen here for any checklist, once the group has stores.
  import type { Snippet } from 'svelte';
  import type { AisleGrouping, ShopStore, Task } from '../api/client';

  let { task, stores, grouping, onlink, row }: {
    task: Task;
    stores: ShopStore[];
    grouping: AisleGrouping | undefined;
    onlink: (storeId: string) => void;
    row: Snippet<[Task['items'][number]]>;
  } = $props();

  const byId = $derived(new Map(task.items.map((i) => [i.id, i])));
  const grouped = $derived(grouping && grouping.groups.length > 0 ? grouping : null);
</script>

{#if stores.length > 0}
  <label class="shopat">Shop at
    <select value={grouped?.storeId ?? ''} onchange={(e) => onlink((e.currentTarget as HTMLSelectElement).value)}>
      <option value="">No store</option>
      {#each stores as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
    </select>
  </label>
{/if}
{#if grouped}
  {#each grouped.groups as g (g.aisle)}
    <h4 class="aisle section-label">{g.aisle}</h4>
    <ul class="items" aria-label="{g.aisle} in {grouped.store}">
      {#each g.itemIds as id (id)}
        {@const it = byId.get(id)}
        {#if it}{@render row(it)}{/if}
      {/each}
    </ul>
  {/each}
{:else}
  <ul class="items">
    {#each task.items as it (it.id)}{@render row(it)}{/each}
  </ul>
{/if}

<style>
  .shopat { display: flex; align-items: center; gap: var(--s2); margin-top: var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .aisle { margin: var(--s2) 0 0; }
</style>
