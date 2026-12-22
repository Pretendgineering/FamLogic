<script lang="ts">
  // The people in the group as badges, and by name on a bigger tile. Each group
  // is read through its own permissions. Tapping opens the people list.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';
  import { featureHash } from '../../shell/features';
  import { badgeOf, people, ringOf, shownName } from '../people';

  let { api, sources, w, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = { key: string; name: string; badge: string; ring: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => people((await api.profiles(g.groupId)).profiles).map((p): Shown => ({ key: g.groupId + p.id, name: shownName(p), badge: badgeOf(p), ring: ringOf(p) }))),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value);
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
  const named = $derived(h >= 2);
  const room = $derived(named ? (w >= 4 ? 12 : 6) : 8);
  const shown = $derived(list.slice(0, room));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-people" href={readOnly ? undefined : featureHash('people')} aria-label={readOnly ? undefined : "Open the people list"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load people.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    <ul class={named ? 'named' : 'badges'}>
      {#each shown as m (m.key)}
        <li><span class="badge" style:border-color={m.ring || undefined} aria-hidden="true">{m.badge}</span>{#if named}<span class="nm">{m.name}</span>{:else}<span class="sr">{m.name}</span>{/if}</li>
      {/each}
    </ul>
    {#if list.length > shown.length}<div class="quiet">{list.length - shown.length} more</div>{/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-people { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: var(--s1); }
  ul.named { display: grid; grid-template-columns: repeat(auto-fill, minmax(8rem, 1fr)); }
  li { display: flex; align-items: center; gap: var(--s1); min-width: 0; }
  .badge { display: inline-grid; place-items: center; width: 2rem; height: 2rem; border-radius: 50%; border: 2px solid var(--c-line); background: var(--c-surface); font-size: var(--font-hint); flex: none; }
  .nm { overflow-wrap: anywhere; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
