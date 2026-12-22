<script lang="ts">
  // Private feed links: a secret address another calendar app can subscribe to
  // (read-only). The secret is shown once, when it is made.
  import { onMount } from 'svelte';
  import { Api, ApiError, type Calendar, type CalendarFeed } from '../api/client';
  import { feedUrl } from '../lib/download';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, groupId, calendars, onclose }: { api: Api; groupId: string; calendars: Calendar[]; onclose: () => void } = $props();

  let feeds = $state<CalendarFeed[]>([]);
  let name = $state('');
  let which = $state('');
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let fresh = $state<{ name: string; url: string } | null>(null);
  let copied = $state(false);

  const nameOfCalendar = (id: string) => calendars.find((c) => c.id === id)?.name ?? 'a calendar';

  async function load() {
    try {
      feeds = (await api.calendarFeeds(groupId)).feeds;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the feeds.';
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function make(e: SubmitEvent) {
    e.preventDefault();
    if (!name.trim()) return;
    busy = true;
    error = '';
    copied = false;
    try {
      const r = await api.createCalendarFeed(groupId, name.trim(), which || undefined);
      fresh = { name: r.feed.name, url: feedUrl(r.path, window.location.origin) };
      name = '';
      which = '';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not make the feed.';
    } finally {
      busy = false;
    }
  }
  async function revoke(id: string) {
    error = '';
    try {
      await api.revokeCalendarFeed(groupId, id);
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not stop the feed.';
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(fresh!.url);
      copied = true;
    } catch {
      copied = false;
    }
  }
</script>

<Dialog open={true} title="Calendar feeds" {onclose}>
  {#snippet children()}
    <p class="quiet">A feed is a private address another calendar app can subscribe to. It shows what you can see in FamLogic and changes nothing. Anyone with the address sees your events, so keep it private; stop it here at any time.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if fresh}
      <div class="fresh" role="status">
        <p><strong>{fresh.name}</strong>: copy this address now. It is not shown again.</p>
        <input readonly value={fresh.url} aria-label="Feed address" onfocus={(e) => e.currentTarget.select()} />
        <Button variant="secondary" onclick={copy}>{copied ? 'Copied' : 'Copy address'}</Button>
      </div>
    {/if}
    <form onsubmit={make}>
      <label class="f">Name it, for example the app it is for<input bind:value={name} required maxlength="80" /></label>
      <label class="f">What it shows
        <select bind:value={which}>
          <option value="">Everything I can see</option>
          {#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select>
      </label>
      <Button type="submit" {busy}>Make a feed</Button>
    </form>
    {#if loading}
      <Skeleton lines={2} />
    {:else if feeds.length > 0}
      <ul>
        {#each feeds as f (f.id)}
          <li>
            <span><strong>{f.name}</strong> <span class="quiet">{f.calendarId ? nameOfCalendar(f.calendarId) : 'everything'}{f.lastUsedAt ? '' : ' · never used'}</span></span>
            <Button variant="danger" onclick={() => revoke(f.id)}>Stop</Button>
          </li>
        {/each}
      </ul>
    {/if}
  {/snippet}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: var(--s3);
    margin: var(--s3) 0;
  }
  .f {
    display: flex;
    flex-direction: column;
    gap: var(--s1);
  }
  input,
  select {
    font: inherit;
    min-height: var(--control-min);
    padding: var(--s2) var(--s3);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
  }
  .fresh {
    display: flex;
    flex-direction: column;
    gap: var(--s2);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    padding: var(--s3);
    margin: var(--s3) 0;
  }
  .fresh p {
    margin: 0;
  }
  ul {
    list-style: none;
    padding: 0;
    margin: var(--s3) 0 0;
    display: grid;
    gap: var(--s2);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s2) var(--s3);
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
