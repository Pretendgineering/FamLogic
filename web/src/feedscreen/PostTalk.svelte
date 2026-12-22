<script lang="ts">
  // Reactions and comments under one post. Only what the person may do is
  // offered; the server still checks every request.
  import { Api, ApiError, type FeedComment, type FeedPost, type GroupMembership, type Member } from '../api/client';
  import Polls from '../polls/Polls.svelte';
  import { newChangeId } from '../lib/ids';
  import { REACTIONS, withReaction } from './feedscreen';

  let { api, group, post, canInteract, nameOf, members = [], onchange }: {
    api: Api;
    group: GroupMembership;
    post: FeedPost;
    canInteract: boolean;
    nameOf: (membershipId: string) => string;
    members?: Member[];
    onchange: (p: FeedPost) => void;
  } = $props();

  let open = $state(false);
  let polling = $state(false);
  let comments = $state<FeedComment[]>([]);
  let loaded = $state(false);
  let text = $state('');
  let error = $state('');
  let busy = $state(false);
  let changeId = newChangeId();

  const items = $derived(REACTIONS.map((r) => ({ r, c: post.reactions.find((x) => x.kind === r.kind) })));

  async function react(kind: (typeof REACTIONS)[number]['kind']) {
    const mine = post.reactions.find((x) => x.kind === kind)?.mine ?? false;
    error = '';
    try {
      if (mine) await api.removeFeedReaction(group.groupId, post.id, kind);
      else await api.addFeedReaction(group.groupId, post.id, kind);
      onchange({ ...post, reactions: withReaction(post.reactions, kind, !mine) });
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not do that.';
    }
  }
  async function toggle() {
    open = !open;
    if (open && !loaded) await load();
  }
  async function load() {
    try {
      comments = (await api.feedComments(group.groupId, post.id)).comments;
      loaded = true;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the comments.';
    }
  }
  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (!text.trim()) return;
    busy = true;
    error = '';
    try {
      const c = await api.createFeedComment(group.groupId, post.id, { text: text.trim(), changeId });
      comments = [...comments, c];
      text = '';
      changeId = newChangeId();
      onchange({ ...post, comments: post.comments + 1 });
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not post that.';
    } finally {
      busy = false;
    }
  }
  async function remove(c: FeedComment) {
    error = '';
    try {
      await api.deleteFeedComment(group.groupId, c.id);
      comments = comments.filter((x) => x.id !== c.id);
      onchange({ ...post, comments: Math.max(0, post.comments - 1) });
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not remove that.';
    }
  }
</script>

<div class="talk">
  <div class="reactions">
    {#each items as { r, c } (r.kind)}
      {#if canInteract}
        <button type="button" class="react" aria-pressed={c?.mine ?? false} aria-label={`${r.label}${c ? `, ${c.count}` : ''}`} onclick={() => react(r.kind)}>
          <span aria-hidden="true">{r.glyph}</span>{#if c} <span class="n">{c.count}</span>{/if}
        </button>
      {:else if c}
        <span class="react shown" role="img" aria-label={`${r.label}, ${c.count}`}><span aria-hidden="true">{r.glyph}</span> <span class="n">{c.count}</span></span>
      {/if}
    {/each}
    {#if canInteract || post.comments > 0}
      <button type="button" class="link" aria-expanded={open} onclick={toggle}>
        {post.comments === 0 ? 'Comment' : post.comments === 1 ? '1 comment' : `${post.comments} comments`}
      </button>
    {/if}
    <button type="button" class="link" aria-expanded={polling} onclick={() => (polling = !polling)}>Polls</button>
  </div>
  {#if polling}<Polls {api} {group} hostId={post.id} {members} />{/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if open}
    {#if loaded}
      <ul>
        {#each comments as c (c.id)}
          <li>
            <strong>{nameOf(c.author)}</strong> <span class="body">{c.text}</span>
            {#if c.canRemove}<button class="link" type="button" onclick={() => remove(c)} aria-label={`Remove comment by ${nameOf(c.author)}`}>Remove</button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if canInteract}
      <form onsubmit={add}>
        <label class="sr" for={`c-${post.id}`}>Write a comment</label>
        <input id={`c-${post.id}`} maxlength="1000" placeholder="Write a comment" bind:value={text} />
        <button type="submit" disabled={busy || !text.trim()}>Send</button>
      </form>
    {/if}
  {/if}
</div>

<style>
  .talk { display: grid; gap: var(--s1); }
  .reactions { display: flex; flex-wrap: wrap; gap: var(--s1); align-items: center; }
  .react { font: inherit; padding: 2px var(--s1); border: 1px solid var(--c-line); border-radius: var(--r-field); background: none; color: inherit; cursor: pointer; }
  .react.shown { cursor: default; }
  .react[aria-pressed='true'] { border-color: var(--c-accent); }
  .n { color: var(--c-muted); font-size: var(--font-hint); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s1); }
  li { border: 0; padding: 0; display: block; }
  .body { overflow-wrap: anywhere; white-space: pre-wrap; }
  form { display: flex; gap: var(--s1); }
  input { flex: 1; font: inherit; padding: var(--s1); min-width: 0; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .err { color: var(--c-danger, #b00020); margin: 0; }
  .link { justify-self: start; background: none; border: 0; padding: 0; color: var(--c-accent); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
