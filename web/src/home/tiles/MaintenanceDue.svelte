<script lang="ts">
  // What home, vehicle and appliance upkeep is due, across the chosen groups.
  // Each group is read through its own permissions. Tapping opens Maintenance.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';
  import { featureHash } from '../../shell/features';
  import { dueText, sortDue, type DueRow } from '../maintenanceDue';
  import ActionBadge from '../ActionBadge.svelte';
  import { badgeGroups } from '../badges';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  let rows = $state<DueRow[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let badgeIn = $state(new Set<string>());
  const many = $derived(sources.length > 1);

  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => (await api.maintenanceDue(g.groupId)).items.map((i): DueRow => ({ ...i, group: g.groupName, groupId: g.groupId }))),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<DueRow[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    rows = sortDue(ok.flatMap((r) => r.value));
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
  const late = $derived(rows.filter((d) => d.overdue && badgeIn.has(d.groupId)).length);
  const shown = $derived(rows.slice(0, h >= 2 ? 4 : 1));
  const more = $derived(rows.length - shown.length);
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-maint" href={readOnly ? undefined : featureHash('maintenance')} aria-label={readOnly ? undefined : "Open maintenance"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load maintenance.</p>
  {:else if rows.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    <ActionBadge count={late} what="overdue" />
    {#each shown as d (d.group + d.assetId + d.ruleId)}
      <div class={d.overdue ? "row late" : "row"}><span>{d.assetName}: {d.title}{#if many} <span class="from">{d.group}</span>{/if}</span><span class="from">{dueText(d)}</span></div>
    {/each}
    {#if more > 0}<div class="quiet">{more} more</div>{/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-maint { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .row { display: grid; gap: 2px; overflow-wrap: anywhere; }
  .row.late .from { color: var(--c-danger); }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
