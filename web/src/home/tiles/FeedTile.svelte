<script lang="ts">
  // The newest posts in the Family Feed. Tapping it opens the feed.
  import { onMount, untrack } from 'svelte';
  import { Api, type FeedPost, type GroupMembership, type Member } from '../../api/client';

  let { api, sources, w, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = FeedPost & { group: string; names: Member[] };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        // A shared screen is told first names with the posts and cannot read the member list.
        const [p, m] = await Promise.all([api.feedPosts(g.groupId, undefined, 2), readOnly ? Promise.resolve({ members: [] as Member[] }) : api.members(g.groupId)]);
        return p.posts.map((x): Shown => ({ ...x, group: g.groupName, names: m.members }));
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value).sort((a, b) => (a.posted < b.posted ? 1 : -1));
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
  const nameOf = (p: Shown) => p.authorName ?? p.names.find((m) => m.membershipId === p.author)?.displayName ?? 'Someone';
  const shown = $derived(list.slice(0, w >= 4 ? 2 : 1));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-feed" href={readOnly ? undefined : "#/feed"} aria-label={readOnly ? undefined : "Open the Family Feed"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the feed.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as p (p.id)}
      <div class="post"><strong>{nameOf(p)}</strong><span class="text">{p.text}</span>{#if many}<span class="from">{p.group}</span>{/if}</div>
    {/each}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-feed { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .post { display: grid; gap: 2px; }
  .text { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
