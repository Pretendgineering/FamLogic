<script lang="ts">
  // The Family Feed: posts from the people in the group, newest first, with
  // pinned posts on top. Who may post or remove is decided by the server.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type FeedPost, type Member } from '../api/client';
  import type { GroupMembership } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { grouped, pageBefore } from './feedscreen';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const PAGE = 30;
  let posts = $state<FeedPost[]>([]);
  let canPost = $state(false);
  let members = $state<Member[]>([]);
  let loaded = $state(false);
  let more = $state(false);
  let error = $state('');
  let text = $state('');
  let pinned = $state(false);
  let busy = $state(false);
  let changeId = newChangeId();

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const days = $derived(grouped(posts));
  const when = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

  async function load() {
    try {
      const [p, m] = await Promise.all([api.feedPosts(group.groupId, undefined, PAGE), api.members(group.groupId)]);
      posts = p.posts;
      canPost = p.canPost;
      members = m.members;
      more = p.posts.filter((x) => !x.pinned).length >= PAGE;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the feed.';
    } finally {
      loaded = true;
    }
  }
  async function older() {
    try {
      const p = await api.feedPosts(group.groupId, pageBefore(posts), PAGE);
      const have = new Set(posts.map((x) => x.id));
      posts = [...posts, ...p.posts.filter((x) => !have.has(x.id))];
      more = p.posts.length >= PAGE;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load older posts.';
    }
  }
  async function post(e: SubmitEvent) {
    e.preventDefault();
    if (!text.trim()) return;
    busy = true;
    error = '';
    try {
      await api.createFeedPost(group.groupId, { text: text.trim(), pinned: pinned || undefined, changeId });
      text = '';
      pinned = false;
      changeId = newChangeId();
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not post that.';
    } finally {
      busy = false;
    }
  }
  async function remove(p: FeedPost) {
    error = '';
    try {
      await api.deleteFeedPost(group.groupId, p.id);
      posts = posts.filter((x) => x.id !== p.id);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not remove that.';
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
</script>

<section class="feed" aria-label="Family Feed">
  <div class="top">
    <h2>Family Feed</h2>
    <a href="#/home">Back to Home</a>
  </div>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if canPost}<form onsubmit={post}>
    <label for="feed-text">Write a post</label>
    <textarea id="feed-text" rows="3" maxlength="4000" bind:value={text}></textarea>
    <label class="check"><input type="checkbox" bind:checked={pinned} /> Pin to the top</label>
    <Button type="submit" disabled={busy || !text.trim()}>Post</Button>
  </form>{/if}
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if posts.length === 0}
    <p class="quiet">No posts yet</p>
  {:else}
    {#each days as d (d.heading)}
      <h3>{d.heading}</h3>
      <ul>
        {#each d.posts as p (p.id)}
          <li>
            <div class="meta"><strong>{nameOf(p.author)}</strong> <span class="quiet">{when(p.posted)}</span></div>
            <p class="body">{p.text}</p>
            {#if p.canRemove}<button class="link" type="button" onclick={() => remove(p)} aria-label={`Remove post by ${nameOf(p.author)}`}>Remove</button>{/if}
          </li>
        {/each}
      </ul>
    {/each}
    {#if more}<Button variant="secondary" onclick={older}>Older posts</Button>{/if}
  {/if}
</section>

<style>
  .feed { display: grid; gap: var(--s2); max-width: 40rem; }
  .top { display: flex; justify-content: space-between; align-items: baseline; gap: var(--s2); }
  .top a { color: var(--c-link); }
  h2, h3 { margin: 0; }
  h3 { font-size: var(--font-hint); color: var(--c-muted); }
  form { display: grid; gap: var(--s1); }
  textarea { font: inherit; width: 100%; box-sizing: border-box; padding: var(--s1); }
  .check { display: flex; gap: var(--s1); align-items: center; font-weight: 400; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); padding: var(--s2); border: 1px solid var(--c-border); border-radius: var(--radius); }
  .body { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .quiet { color: var(--c-muted); margin: 0; }
  .link { justify-self: start; background: none; border: 0; padding: 0; color: var(--c-link); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
