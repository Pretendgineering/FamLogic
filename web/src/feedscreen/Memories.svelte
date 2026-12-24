<script lang="ts">
  // Memories: posts from earlier years that fall on today's date. They are read under today's
  // access rules, and a person can turn them off or hide one post, one person's posts or this
  // day of the year. Hiding changes only their own Memories and never touches a post.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type FeedMemories, type FeedMemorySettings, type FeedPost } from '../api/client';
  import { monthDay, today, yearsAgo } from './memories';

  let { api, groupId, nameOf, refresh = 0 }: { api: Api; groupId: string; nameOf: (id: string) => string; refresh?: number } = $props();

  let data = $state<FeedMemories | null>(null);
  let settings = $state<FeedMemorySettings | null>(null);
  let error = $state('');
  const date = today();
  const hidden = $derived(settings ? settings.hiddenPosts.length + settings.hiddenPeople.length + settings.hiddenDates.length : 0);

  async function load() {
    try {
      const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
      [data, settings] = await Promise.all([api.feedMemories(groupId, date, zone), api.feedMemorySettings(groupId)]);
      error = '';
    } catch (e) {
      data = null;
      error = e instanceof ApiError && e.status === 404 ? '' : 'Could not load Memories.';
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

  async function save(next: FeedMemorySettings) {
    try {
      settings = await api.setFeedMemorySettings(groupId, next);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change Memories.';
    }
  }
  const change = (patch: Partial<FeedMemorySettings>) => save({ ...(settings as FeedMemorySettings), ...patch });
  const hidePost = (p: FeedPost) => change({ hiddenPosts: [...(settings?.hiddenPosts ?? []), p.id] });
  const hidePerson = (p: FeedPost) => change({ hiddenPeople: [...new Set([...(settings?.hiddenPeople ?? []), p.author])] });
  const hideDay = () => change({ hiddenDates: [...new Set([...(settings?.hiddenDates ?? []), monthDay(date)])] });
  const showAgain = () => change({ hiddenPosts: [], hiddenPeople: [], hiddenDates: [] });
</script>

{#if error}
  <p class="quiet" role="status">{error}</p>
{:else if data && settings}
  {#if !data.enabled}
    <p class="quiet">Memories are off. <button class="link" type="button" onclick={() => change({ enabled: true })}>Turn them on</button></p>
  {:else if data.posts.length > 0 || hidden > 0}
    <section class="memories" aria-label="Memories">
      <h3>On this day</h3>
      {#if data.posts.length === 0}<p class="quiet">Nothing to show today from earlier years.</p>{/if}
      <ul>
        {#each data.posts as p (p.id)}
          <li>
            <div class="meta"><strong>{nameOf(p.author)}</strong> <span class="quiet">{yearsAgo(p.posted, date)}, {new Date(p.posted).toLocaleDateString([], { dateStyle: 'long' })}</span></div>
            <p class="body">{p.text}</p>
            <div class="acts">
              <button class="link" type="button" onclick={() => hidePost(p)}>Hide this memory</button>
              <button class="link" type="button" onclick={() => hidePerson(p)}>Hide memories from {nameOf(p.author)}</button>
              <button class="link" type="button" onclick={hideDay}>Hide this day every year</button>
            </div>
          </li>
        {/each}
      </ul>
      <p class="quiet">
        <button class="link" type="button" onclick={() => change({ enabled: false })}>Turn Memories off</button>
        {#if hidden > 0}<button class="link" type="button" onclick={showAgain}>Show what I hid again</button>{/if}
      </p>
    </section>
  {/if}
{/if}

<style>
  .memories { display: grid; gap: var(--s2); padding: var(--s3); background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); }
  h3 { margin: 0; font-size: var(--font-hint); color: var(--c-muted); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); padding: var(--s3); background: var(--c-surface-2); border-radius: var(--r-field); }
  .body { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .quiet { color: var(--c-muted); margin: 0; font-size: var(--font-hint); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); }
  .link { background: none; border: 0; padding: 0; color: var(--c-accent); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
