<script lang="ts">
  // How many stars I have, in one group or several.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = { group: string; balance: number; latest: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g): Promise<Shown> => {
        const r = await api.starLedger(g.groupId);
        const e = r.entries[0] as { reason?: string; amount?: number } | undefined;
        return { group: g.groupName, balance: r.balance, latest: e ? `${(e.amount ?? 0) > 0 ? '+' : ''}${e.amount ?? 0}${e.reason ? ` ${e.reason}` : ''}` : '' };
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.map((r) => r.value);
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
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-stars" href={readOnly ? undefined : "#/tasks"} aria-label={readOnly ? undefined : "Open stars"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load stars.</p>
  {:else if list.every((x) => x.balance === 0 && !x.latest)}
    <p class="quiet">{empty}</p>
  {:else}
    {#each list as x (x.group)}
      <div class="bal"><span class="n">{x.balance}</span> <span>{x.balance === 1 ? 'star' : 'stars'}</span>{#if many} <span class="from">{x.group}</span>{/if}</div>
      {#if h >= 2 && x.latest}<div class="from">{x.latest}</div>{/if}
    {/each}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-stars { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .n { font-weight: 700; font-size: var(--font-card); }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
