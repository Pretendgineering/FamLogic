<script lang="ts">
  // The open tasks that are mine: assigned to me, or private to me.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership, type Task } from '../../api/client';
  import ActionBadge from '../ActionBadge.svelte';
  import TileHead from './TileHead.svelte';
  import { badgeGroups, isPast } from '../badges';

  let { api, sources, w, h, refresh, empty, title = 'My tasks' }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title?: string } = $props();
  type Shown = Task & { group: string; groupId: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let badgeIn = $state(new Set<string>());

  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        const r = await api.tasks(g.groupId, 'tasks');
        return r.tasks
          .filter((t) => t.status === 'open' && (t.assignees.includes(g.membershipId) || (t.private && t.owner === g.membershipId)) && !t.waiting.blocked)
          .map((t): Shown => ({ ...t, group: g.groupName, groupId: g.groupId }));
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value);
    badgeIn = await badgeGroups(api, sources);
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
  const late = $derived(list.filter((t) => badgeIn.has(t.groupId) && isPast(t.due, new Date())).length);
  const rows = $derived(h >= 2 ? 4 : 1);
  const shown = $derived(list.slice(0, rows));
  const more = $derived(list.length - shown.length);
</script>

<div class="tile-tasks">
  <TileHead id="tasks" {title} />
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load tasks.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    <ActionBadge count={late} what="overdue" />
    {#if h < 2}<div class="count">{list.length} open</div>{/if}
    <ul>
      {#each shown as t (t.group + t.id)}<li>{t.title}{#if many} <span class="from">{t.group}</span>{/if}</li>{/each}
    </ul>
    {#if more > 0}<div class="quiet">{more} more</div>{/if}
  {/if}
</div>

<style>
  .tile-tasks { display: grid; align-content: start; height: 100%; gap: var(--s1); }
  .count { font-weight: 700; font-size: var(--font-card); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s1); }
  li { overflow-wrap: anywhere; }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
