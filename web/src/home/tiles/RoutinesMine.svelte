<script lang="ts">
  // The routines that are mine, in one group or several. Tapping opens Tasks.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership, type Routine } from '../../api/client';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = Routine & { group: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) =>
        (await api.routines(g.groupId)).routines
          .filter((r) => r.kind === 'routine' && !r.retired && r.members.includes(g.membershipId))
          .map((r): Shown => ({ ...r, group: g.groupName })),
      ),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value).sort((a, b) => (a.start ?? '').localeCompare(b.start ?? ''));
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
  const more = $derived(list.length - shown.length);
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-routines" href={readOnly ? undefined : "#/tasks"} aria-label={readOnly ? undefined : "Open routines"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load routines.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as r (r.group + r.id)}
      <div class="row"><span>{#if r.emoji}{r.emoji} {/if}{r.title}{#if many} <span class="from">{r.group}</span>{/if}</span>{#if r.start}<span class="from">{r.start}</span>{/if}</div>
    {/each}
    {#if more > 0}<div class="quiet">{more} more</div>{/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-routines { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .row { display: flex; justify-content: space-between; gap: var(--s2); overflow-wrap: anywhere; }
  .from { color: var(--c-muted); font-size: var(--font-hint); white-space: nowrap; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
