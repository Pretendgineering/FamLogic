<script lang="ts">
  // The Family Feed: posts from the people in the group, newest first, with
  // pinned posts on top. Who may post or remove is decided by the server.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type FeedActivity, type FeedPost, type Member } from '../api/client';
  import type { GroupMembership } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Kudos from './Kudos.svelte';
  import PostTalk from './PostTalk.svelte';
  import Memories from './Memories.svelte';
  import { activityHref, activityText, combined, oldestDay, filterActivity, filterPosts, filtering, grouped, pageBefore, type ActivityKind } from './feedscreen';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const PAGE = 30;
  let posts = $state<FeedPost[]>([]);
  let canPost = $state(false);
  let canInteract = $state(false);
  type View = 'combined' | 'posts' | 'activity';
  let view = $state<View>('combined');
  let activity = $state<FeedActivity[]>([]);
  let activityNext = $state<number | undefined>(undefined);
  let members = $state<Member[]>([]);
  let feedWindow = $state<{ activityDays: number; options: number[]; canChange: boolean; kindDays?: Record<string, number> } | null>(null);
  let loaded = $state(false);
  let more = $state(false);
  let error = $state('');
  let text = $state('');
  let pinned = $state(false);
  let busy = $state(false);
  let thanking = $state(false);
  let changeId = newChangeId();

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  let kinds = $state<ActivityKind[]>([]);
  let from = $state('');
  let by = $state('');
  let reaching = $state(false);
  const filter = $derived({ kinds, from, by });
  const shownPosts = $derived(filterPosts(posts, filter));
  const shownActivity = $derived(filterActivity(activity, filter));
  const kindNames: { id: ActivityKind; label: string }[] = [{ id: 'event', label: 'Events' }, { id: 'notice', label: 'Notices' }, { id: 'task', label: 'Tasks' }];
  const toggleKind = (k: ActivityKind) => (kinds = kinds.includes(k) ? kinds.filter((x) => x !== k) : [...kinds, k]);
  const days = $derived(grouped(shownPosts));
  const mixed = $derived(combined(shownPosts, shownActivity));
  const moreShown = $derived(view === 'posts' ? more : view === 'activity' ? !!activityNext : more || !!activityNext);
  async function chooseKindWindow(kind: ActivityKind, days: number) {
    if (!feedWindow) return;
    try {
      feedWindow = await api.setFeedSettings(group.groupId, feedWindow.activityDays, { ...(feedWindow.kindDays ?? {}), [kind]: days });
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change how far back Activity reaches.';
    }
  }
  async function chooseWindow(days: number) {
    try {
      feedWindow = await api.setFeedSettings(group.groupId, days);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change how far back Activity reaches.';
    }
  }
  const when = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

  async function load() {
    try {
      const [p, m, a] = await Promise.all([api.feedPosts(group.groupId, undefined, PAGE), api.members(group.groupId), api.feedActivity(group.groupId, undefined, PAGE)]);
      posts = p.posts;
      activity = a.items;
      activityNext = a.next;
      canPost = p.canPost;
      canInteract = p.canInteract;
      members = m.members;
      more = p.posts.filter((x) => !x.pinned).length >= PAGE;
      error = '';
      api.feedSettings(group.groupId).then((w) => (feedWindow = w)).catch(() => (feedWindow = null));
    } catch (e) {
      // Access taken away: what was on screen goes at once instead of waiting for a reload.
      if (e instanceof ApiError && (e.status === 403 || e.status === 404)) { posts = []; activity = []; activityNext = undefined; more = false; canPost = false; canInteract = false; }
      error = e instanceof ApiError ? e.message : 'Could not load the feed.';
    } finally {
      loaded = true;
    }
  }
  async function older() {
    try {
      if (view !== 'activity' && more) {
        const p = await api.feedPosts(group.groupId, pageBefore(posts), PAGE);
        const have = new Set(posts.map((x) => x.id));
        posts = [...posts, ...p.posts.filter((x) => !have.has(x.id))];
        more = p.posts.length >= PAGE;
      }
      if (view !== 'posts' && activityNext) {
        const a = await api.feedActivity(group.groupId, activityNext, PAGE);
        const have = new Set(activity.map((x) => x.seq));
        activity = [...activity, ...a.items.filter((x) => !have.has(x.seq))];
        activityNext = a.next;
      }
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load older posts.';
    }
  }
  /** Loads older pages until the chosen date is on screen or nothing older is left (at most 30 pages). */
  async function reach() {
    reaching = true;
    try {
      for (let i = 0; i < 30 && from && moreShown; i++) {
        const oldest = oldestDay(posts, activity, view);
        if (oldest && oldest < from) break;
        await older();
        if (error) break;
      }
    } finally {
      reaching = false;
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
  function changed(p: FeedPost) {
    posts = posts.map((x) => (x.id === p.id ? p : x));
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
  <h2 class="sr">Family Feed</h2>
  <div class="top">
    <a href="#/home">Back to Home</a>
  </div>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <div class="tabs" role="group" aria-label="Show">
    <button type="button" aria-pressed={view === 'combined'} onclick={() => (view = 'combined')}>Combined</button>
    <button type="button" aria-pressed={view === 'posts'} onclick={() => (view = 'posts')}>Posts</button>
    <button type="button" aria-pressed={view === 'activity'} onclick={() => (view = 'activity')}>Activity</button>
  </div>
  <div class="filter" role="group" aria-label="Filter the Feed">
    {#if view !== 'posts'}
      {#each kindNames as k (k.id)}
        <button type="button" aria-pressed={kinds.includes(k.id)} onclick={() => toggleKind(k.id)}>{k.label}</button>
      {/each}
    {/if}
    <label class="since">From <input type="date" bind:value={from} onchange={reach} /></label>
    <label class="since">From person <select bind:value={by}><option value="">Everyone</option>{#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select></label>
    {#if reaching}<span class="quiet" role="status">Loading older entries</span>{/if}
    {#if filtering(filter)}<button type="button" onclick={() => { kinds = []; from = ''; by = ''; }}>Show everything</button>{/if}
  </div>
  <div class="thanks">
    <button type="button" aria-expanded={thanking} onclick={() => (thanking = !thanking)}>{thanking ? 'Hide thank-yous' : 'Thank someone'}</button>
  </div>
  {#if thanking}<Kudos {api} {group} {members} {canPost} onposted={load} />{/if}
  {#if canPost && view !== 'activity'}<form onsubmit={post}>
    <label for="feed-text">Write a post</label>
    <textarea id="feed-text" rows="3" maxlength="4000" bind:value={text}></textarea>
    <label class="check"><input type="checkbox" bind:checked={pinned} /> Pin to the top</label>
    <Button type="submit" disabled={busy || !text.trim()}>Post</Button>
  </form>{/if}
  {#if loaded && view !== 'activity' && !filtering(filter)}<Memories {api} groupId={group.groupId} {nameOf} refresh={refresh} />{/if}
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if view === 'activity'}
    {#if feedWindow?.canChange}
      <label class="window">Show activity from the last
        <select value={feedWindow.activityDays} onchange={(e) => void chooseWindow(Number((e.currentTarget as HTMLSelectElement).value))}>
          {#each feedWindow.options as d (d)}<option value={d}>{d} days</option>{/each}
        </select>
      </label>
      {#each kindNames as k (k.id)}
        <label class="window">{k.label} from the last
          <select value={feedWindow.kindDays?.[k.id] ?? 0} onchange={(e) => void chooseKindWindow(k.id, Number((e.currentTarget as HTMLSelectElement).value))}>
            <option value={0}>Same as above</option>
            {#each feedWindow.options as d (d)}<option value={d}>{d} days</option>{/each}
          </select>
        </label>
      {/each}
      <p class="quiet">This only changes this list. The tasks, events and notices themselves are never deleted.</p>
    {/if}
    {#if shownActivity.length === 0}
      <p class="quiet">{activity.length === 0 ? 'No activity yet' : 'Nothing matches. Change the filter above.'}</p>
    {:else}
      <ul>
        {#each shownActivity as a (a.seq)}
          <li>
            <div class="meta"><span class="quiet">{new Date(a.at).toLocaleDateString([], { day: 'numeric', month: 'short' })} {when(a.at)}</span></div>
            <p class="body">{activityText(a, nameOf(a.actor))}</p>
            <a class="link" href={activityHref(a)}>Open</a>
          </li>
        {/each}
      </ul>
    {/if}
  {:else if (view === 'posts' ? shownPosts.length : shownPosts.length + shownActivity.length) === 0}
    <p class="quiet">{filtering(filter) ? 'Nothing matches. Change the filter above.' : view === 'posts' ? 'No posts yet' : 'Nothing yet'}</p>
  {:else if view === 'posts'}
    {#each days as d (d.heading)}
      <h3>{d.heading}</h3>
      <ul>
        {#each d.posts as p (p.id)}
          <li>
            <div class="meta"><strong>{nameOf(p.author)}</strong> <span class="quiet">{when(p.posted)}</span></div>
            <p class="body">{p.text}</p>
            <PostTalk {api} {group} post={p} {canInteract} {nameOf} {members} onchange={changed} />
            {#if p.canRemove}<button class="link" type="button" onclick={() => remove(p)} aria-label={`Remove post by ${nameOf(p.author)}`}>Remove</button>{/if}
          </li>
        {/each}
      </ul>
    {/each}
  {:else}
    {#each mixed as d (d.heading)}
      <h3>{d.heading}</h3>
      <ul>
        {#each d.rows as r (r.post?.id ?? `a${r.activity?.seq}`)}
          <li>
            {#if r.post}
              <div class="meta"><strong>{nameOf(r.post.author)}</strong> <span class="quiet">{when(r.post.posted)}</span></div>
              <p class="body">{r.post.text}</p>
              <PostTalk {api} {group} post={r.post} {canInteract} {nameOf} {members} onchange={changed} />
              {#if r.post.canRemove}<button class="link" type="button" onclick={() => remove(r.post!)} aria-label={`Remove post by ${nameOf(r.post.author)}`}>Remove</button>{/if}
            {:else if r.activity}
              <div class="meta"><span class="quiet">{when(r.activity.at)}</span></div>
              <p class="body">{activityText(r.activity, nameOf(r.activity.actor))}</p>
              <a class="link" href={activityHref(r.activity)}>Open</a>
            {/if}
          </li>
        {/each}
      </ul>
    {/each}
  {/if}
  {#if loaded && moreShown}<Button variant="secondary" onclick={older}>{view === 'posts' ? 'Older posts' : 'Older'}</Button>{/if}
</section>

<style>
  .filter { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-bottom: var(--s2); }
  /* Chips: a pill with a soft outline; a chosen chip is filled softly. */
  .filter button { min-height: var(--control-min); padding: 0 var(--s4); border: 1px solid var(--c-secondary); border-radius: var(--r-button); background: transparent; color: var(--c-text); font: inherit; cursor: pointer; }
  .filter button[aria-pressed='true'] { background: var(--c-accent-soft); }
  .thanks button { font: inherit; font-weight: 600; min-height: var(--control-min); padding: 0 var(--s5); border: 0; border-radius: var(--r-button); background: var(--c-accent-soft); color: var(--c-text); cursor: pointer; }
  .since { display: flex; align-items: center; gap: var(--s2); }
  .since input { min-height: var(--control-min); }
  .window { display: grid; gap: var(--s1); margin-bottom: var(--s2); }
  .window select { min-height: var(--control-min); }
  .feed { display: grid; gap: var(--s2); max-width: 40rem; }
  .top { display: flex; justify-content: space-between; align-items: baseline; gap: var(--s2); }
  .top a { color: var(--c-accent); }
  h2, h3 { margin: 0; }
  /* Day headings are small uppercase section labels. */
  h3 { font-family: inherit; font-size: var(--font-hint); font-weight: 700; letter-spacing: 0.07em; text-transform: uppercase; color: var(--c-muted); }
  form { display: grid; gap: var(--s1); }
  textarea { width: 100%; box-sizing: border-box; }
  .check { display: flex; gap: var(--s1); align-items: center; font-weight: 400; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); padding: var(--s3); background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); }
  .body { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .quiet { color: var(--c-muted); margin: 0; }
  .tabs { display: flex; gap: var(--s1); }
  /* The three views of the Feed: a pill track, the chosen one raised. */
  .tabs { display: flex; flex-wrap: wrap; gap: var(--s1); background: var(--c-surface-2); border-radius: calc(var(--control-min) / 2 + var(--s1)); padding: var(--s1); }
  .tabs button { flex: 1 0 auto; font: inherit; min-height: var(--control-min); padding: 0 var(--s3); border: 0; border-radius: var(--r-button); background: transparent; color: var(--c-muted); cursor: pointer; }
  .tabs button[aria-pressed='true'] { color: var(--c-text); font-weight: 700; background: var(--c-surface); box-shadow: 0 1px 3px rgb(0 0 0 / 0.15); }
  .link { justify-self: start; background: none; border: 0; padding: 0; color: var(--c-accent); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
