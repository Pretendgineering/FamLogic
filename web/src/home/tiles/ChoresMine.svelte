<script lang="ts">
  // The chores that are mine and still open, in one group or several.
  import { onMount, untrack } from 'svelte';
  import { Api, type ChoreOccurrence, type GroupMembership } from '../../api/client';
  import ActionBadge from '../ActionBadge.svelte';
  import { badgeGroups, isPast } from '../badges';

  let { api, sources, w, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = ChoreOccurrence & { group: string; groupId: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let badgeIn = $state(new Set<string>());
  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => (await api.choreOccurrences(g.groupId, 'open', true)).occurrences.map((o): Shown => ({ ...o, group: g.groupName, groupId: g.groupId }))),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value).sort((a, b) => (a.dueAt < b.dueAt ? -1 : 1));
    badgeIn = readOnly ? new Set() : await badgeGroups(api, sources); // a shared screen has no person to badge, and reads no group route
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
  const late = $derived(list.filter((o) => badgeIn.has(o.groupId) && isPast(o.dueAt, new Date())).length);
  const shown = $derived(list.slice(0, h >= 2 ? 4 : 1));
  const more = $derived(list.length - shown.length);
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-chores" href={readOnly ? undefined : "#/tasks"} aria-label={readOnly ? undefined : "Open chores"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load chores.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    <ActionBadge count={late} what="overdue" />
    {#if h < 2}<div class="count">{list.length} open</div>{/if}
    {#each shown as o (o.group + o.id)}
      <div class="row"><span>{o.title}{#if many} <span class="from">{o.group}</span>{/if}</span>{#if o.stars}<span class="stars">{o.stars} stars</span>{/if}</div>
    {/each}
    {#if more > 0}<div class="quiet">{more} more</div>{/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-chores { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .count { font-weight: 700; font-size: var(--font-card); }
  .row { display: flex; justify-content: space-between; gap: var(--s2); overflow-wrap: anywhere; }
  .stars, .from { color: var(--c-muted); font-size: var(--font-hint); white-space: nowrap; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
