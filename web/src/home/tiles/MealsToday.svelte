<script lang="ts">
  // Today's planned meals, in one group or several.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership, type Meal } from '../../api/client';
  import { iso } from '../../meals/weeks';
  import { featureHash } from '../../shell/features';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = Meal & { group: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);
  const order = ['Breakfast', 'Lunch', 'Dinner'];

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const today = iso(new Date());
    const results = await Promise.allSettled(
      sources.map(async (g) => (await api.meals(g.groupId, today, 1)).meals.map((m): Shown => ({ ...m, group: g.groupName }))),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value).sort((a, b) => order.indexOf(a.slot) - order.indexOf(b.slot));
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
  const shown = $derived(list.slice(0, h >= 2 ? 4 : 1));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-meals" href={readOnly ? undefined : featureHash('meals')} aria-label={readOnly ? undefined : "Open the meal plan"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the meal plan.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as m (m.group + m.id)}
      <div class="meal"><span class="slot">{m.slot}</span> <strong>{m.title}</strong>{#if many} <span class="slot">{m.group}</span>{/if}</div>
    {/each}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-meals { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .meal { overflow-wrap: anywhere; }
  .slot { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
