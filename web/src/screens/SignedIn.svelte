<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Me } from '../api/client';
  import { chooseActive, loadActive, saveActive, usable, whyUnavailable } from '../lib/groups';
  import { Feed } from '../lib/feed';
  import { Live, type LiveState } from '../lib/live';
  import { browserStorage, Outbox, sealedStorage } from '../lib/outbox';
  import OfflineBanner from './OfflineBanner.svelte';

  let { api, me, onSignOut }: { api: Api; me: Me; onSignOut: () => void } = $props();

  let groups = $state<GroupMembership[]>([]);
  let unread = $state<Record<string, number>>({});
  let activeId = $state<string | null>(null);
  let loading = $state(true);
  let error = $state('');
  let creating = $state(false);
  let newName = $state('');
  let newDisplay = $state('');
  let busy = $state(false);
  let liveState = $state<LiveState>('connecting');
  let changesSeen = $state(0);
  let browserOnline = $state(navigator.onLine);
  let pending = $state(0);
  let outbox: Outbox | null = null;
  const offline = $derived(!browserOnline || liveState === 'offline');

  let feed: Feed | null = null;
  let live: Live | null = null;

  const active = $derived(groups.find((g) => g.groupId === activeId) ?? null);

  function startLive() {
    feed = new Feed(api, localStorage, (_g, c) => (changesSeen += c.length));
    live = new Live(
      () => localStorage.getItem('famlogic.session') && JSON.parse(localStorage.getItem('famlogic.session')!).token,
      (h) => {
        // Something moved in a group: catch up the one in view, and refresh the counters.
        if (h.group === activeId) void feed?.catchUp(h.group).catch(() => {});
        void api.unread().then((u) => (unread = { ...u.counts, ...(activeId ? { [activeId]: 0 } : {}) })).catch(() => {});
      },
      (s) => (liveState = s),
    );
    live.start();
  }

  async function refresh() {
    try {
      const [gs, un] = await Promise.all([api.groups(), api.unread()]);
      groups = gs.groups;
      unread = un.counts;
      activeId = chooseActive(groups, loadActive(localStorage))?.groupId ?? null;
      if (activeId) await open(activeId, false);
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      loading = false;
    }
  }

  async function open(groupId: string, remember = true) {
    activeId = groupId;
    if (remember) saveActive(localStorage, groupId);
    try {
      await api.openGroup(groupId);
      unread = { ...unread, [groupId]: 0 };
    } catch {
      /* the count clears next time */
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const made = await api.createGroup(newName.trim(), newDisplay.trim() || me.username);
      groups = [...groups, made];
      await open(made.groupId);
      creating = false;
      newName = '';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function countPending() {
    try {
      if (!outbox) {
        const { storage, key } = await browserStorage('famlogic-outbox');
        outbox = new Outbox(sealedStorage(storage, key));
      }
      pending = await outbox.pendingCount();
    } catch {
      /* the outbox is unavailable in this browser; the count stays at zero */
    }
  }

  const goOnline = () => (browserOnline = true);
  const goOffline = () => (browserOnline = false);

  onMount(() => {
    window.addEventListener('online', goOnline);
    window.addEventListener('offline', goOffline);
    void countPending();
    void refresh().then(() => {
      startLive();
      if (activeId) void feed?.catchUp(activeId).catch(() => {});
    });
  });
  onDestroy(() => {
    live?.stop();
    window.removeEventListener('online', goOnline);
    window.removeEventListener('offline', goOffline);
  });
</script>

{#if offline}<OfflineBanner {pending} />{/if}

<section class="card">
  <h2>Hello, {me.username}</h2>
  {#if loading}
    <p class="quiet" role="status">Loading your groups</p>
  {:else if active}
    <p class="current">Viewing <strong>{active.groupName}</strong></p>
    <p class="quiet">Calendar, tasks and the rest of this group arrive in later updates.</p>
    {#if !offline}
    <p class="status" aria-live="polite">
      Live updates: {liveState === 'live' ? 'on' : liveState === 'connecting' ? 'connecting' : 'reconnecting'}
      {#if changesSeen > 0} · {changesSeen} {changesSeen === 1 ? 'change' : 'changes'} seen{/if}
    </p>
    {/if}
  {:else}
    <p class="quiet">You are not in a usable group yet. Create one below, or ask a group admin for an invitation.</p>
  {/if}
</section>

{#if !loading && groups.length > 0}
  <h3>Your groups</h3>
  <ul class="groups">
    {#each groups as g (g.groupId)}
      <li class={g.groupId === activeId ? 'active' : ''}>
        <button type="button" class="group" disabled={!usable(g)} onclick={() => open(g.groupId)} aria-current={g.groupId === activeId ? 'true' : undefined}>
          <span class="name">{g.groupName}</span>
          <span class="meta">
            {g.isGroupAdmin ? 'Group admin' : 'Member'} as {g.displayName}
          </span>
          {#if unread[g.groupId]}
            <span class="badge" aria-label="{unread[g.groupId]} unread">{unread[g.groupId]}</span>
          {/if}
        </button>
        {#if whyUnavailable(g)}<p class="why">{whyUnavailable(g)}</p>{/if}
      </li>
    {/each}
  </ul>
{/if}

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if !loading}
  {#if creating}
    <form class="card" onsubmit={create}>
      <h2>New group</h2>
      <label>
        Group name
        <input bind:value={newName} placeholder="Lake cabin" required />
      </label>
      <label>
        Your name in this group
        <input bind:value={newDisplay} placeholder={me.username} />
      </label>
      <div class="row">
        <button type="submit" disabled={busy}>Create group</button>
        <button type="button" class="plain" onclick={() => (creating = false)}>Cancel</button>
      </div>
    </form>
  {:else}
    <div class="row">
      <button type="button" onclick={() => (creating = true)}>New group</button>
      <button type="button" class="plain" onclick={onSignOut}>Sign out</button>
    </div>
  {/if}
{/if}

<style>
  .quiet {
    color: var(--quiet);
  }
  .status {
    margin: 0.5rem 0 0;
    font-size: 0.85rem;
    color: var(--quiet);
  }
  .current {
    margin: 0 0 0.25rem;
  }
  h3 {
    margin: 1.5rem 0 0.6rem;
    font-size: 1rem;
    color: var(--quiet);
  }
  .groups {
    list-style: none;
    margin: 0 0 1.25rem;
    padding: 0;
    display: grid;
    gap: 0.6rem;
  }
  .group {
    width: 100%;
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 0.1rem 0.75rem;
    text-align: left;
    background: var(--card);
    color: var(--ink);
    border: 1px solid var(--line);
    border-radius: 0.8rem;
    padding: 0.85rem 1rem;
  }
  li.active .group {
    border-color: var(--accent);
    box-shadow: inset 0 0 0 1px var(--accent);
  }
  .group:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .name {
    font-weight: 700;
  }
  .meta {
    grid-column: 1;
    color: var(--quiet);
    font-size: 0.9rem;
  }
  .badge {
    grid-row: 1 / span 2;
    grid-column: 2;
    align-self: center;
    min-width: 1.5rem;
    text-align: center;
    background: var(--accent);
    color: var(--accent-ink);
    border-radius: 1rem;
    padding: 0.1rem 0.5rem;
    font-weight: 700;
  }
  .why {
    margin: 0.3rem 0.2rem 0;
    color: var(--quiet);
    font-size: 0.9rem;
  }
  .error {
    color: var(--danger);
  }
  .row {
    display: flex;
    gap: 0.6rem;
    flex-wrap: wrap;
  }
  form {
    display: grid;
    gap: 0.9rem;
  }
  label {
    display: grid;
    gap: 0.3rem;
    font-weight: 600;
  }
  input {
    font: inherit;
    padding: 0.55rem 0.65rem;
    border: 1px solid var(--line);
    border-radius: 0.5rem;
  }
  .plain {
    background: transparent;
    color: var(--ink);
    border-color: var(--line);
  }
</style>
