<script lang="ts">
  // The newest posts in the Family Feed. Tapping it opens the feed.
  import { onMount, untrack } from 'svelte';
  import { Api, type FeedPost, type Member } from '../../api/client';

  let { api, groupId, w, h, refresh, empty, title }: { api: Api; groupId: string; w: number; h: number; refresh: number; empty: string; title: string } = $props();
  let list = $state<FeedPost[]>([]);
  let members = $state<Member[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    try {
      const [p, m] = await Promise.all([api.feedPosts(groupId, undefined, 2), api.members(groupId)]);
      list = p.posts;
      members = m.members;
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
  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const shown = $derived(list.slice(0, w >= 4 ? 2 : 1));
</script>

<a class="tile-feed" href="#/feed" aria-label="Open the Family Feed">
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the feed.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as p (p.id)}
      <div class="post"><strong>{nameOf(p.author)}</strong><span class="text">{p.text}</span></div>
    {/each}
  {/if}
</a>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-feed { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .post { display: grid; gap: 2px; }
  .text { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
