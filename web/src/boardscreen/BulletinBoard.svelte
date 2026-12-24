<script lang="ts">
  // The Bulletin Board: named boards, each with its own audience, holding
  // notices that stay until they expire or are removed. What each person may
  // read, post or remove is decided by the server.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type Board, type BoardNotice, type GroupMembership, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Polls from '../polls/Polls.svelte';
  import { audienceText, priorityLabel, untilText } from './boardscreen';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let boards = $state<Board[]>([]);
  let canMakeShared = $state(false);
  let canMakePrivate = $state(false);
  let notices = $state<BoardNotice[]>([]);
  let canInteract = $state(false);
  let required = $state(false);
  let members = $state<Member[]>([]);
  let current = $state('');
  let loaded = $state(false);
  let error = $state('');
  let busy = $state(false);

  let boardName = $state('');
  let shared = $state(true);
  let title = $state('');
  let text = $state('');
  let priority = $state<'urgent' | 'normal' | 'low'>('normal');
  let pinned = $state(false);
  let expires = $state('');
  let ackBy = $state('');
  let eventId = $state('');
  let eventAt = $state<'start' | 'end'>('end');
  let events = $state<{ id: string; label: string }[]>([]);
  async function loadEvents() {
    try {
      const from = new Date();
      const to = new Date(from.getTime() + 60 * 86400000);
      const seen = new Set<string>();
      const out: { id: string; label: string }[] = [];
      for (const o of (await api.calendarOccurrences(group.groupId, from.toISOString(), to.toISOString())).occurrences) {
        if (seen.has(o.eventId) || o.derived) continue;
        seen.add(o.eventId);
        out.push({ id: o.eventId, label: `${o.title}, ${new Date(o.start).toLocaleDateString([], { day: 'numeric', month: 'short' })}` });
      }
      events = out;
    } catch {
      events = [];
    }
  }

  const board = $derived(boards.find((b) => b.id === current) ?? null);
  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const fail = (e: unknown, fallback: string) => (error = e instanceof ApiError ? e.message : fallback);

  async function loadNotices() {
    archive = null;
    if (!current) {
      notices = [];
      return;
    }
    try {
      const r = await api.boardNotices(group.groupId, current);
      notices = r.notices;
      canInteract = r.canInteract;
      try {
        taken = (await api.boardTakenDown(group.groupId, current)).notices ?? [];
      } catch {
        taken = []; // a board with nothing to put back, or no right to
      }
    } catch (e) {
      // Access taken away: what was on screen goes at once instead of waiting for a reload.
      if (e instanceof ApiError && (e.status === 403 || e.status === 404)) { notices = []; archive = null; canInteract = false; }
      fail(e, 'Could not load the notices.');
    }
  }
  // Notices taken down in the last 30 days that this member may put back.
  let taken = $state<BoardNotice[]>([]);
  let notify = $state(true);
  async function putBack(n: BoardNotice) {
    error = '';
    try {
      await api.putBackBoardNotice(group.groupId, n.id);
      await loadNotices();
    } catch (err) {
      fail(err, 'Could not put that back.');
    }
  }
  // Expired notices are archived, never deleted; they are read here, one board at a time.
  let archive = $state<BoardNotice[] | null>(null);
  async function toggleArchive() {
    if (archive) {
      archive = null;
      return;
    }
    try {
      archive = (await api.boardArchive(group.groupId, current)).notices;
    } catch (e) {
      fail(e, 'Could not load the expired notices.');
    }
  }
  async function load() {
    try {
      const [b, m] = await Promise.all([api.boards(group.groupId), api.members(group.groupId)]);
      boards = b.boards;
      canMakeShared = b.canMakeShared;
      canMakePrivate = b.canMakePrivate;
      members = m.members;
      if (!boards.some((x) => x.id === current)) current = boards[0]?.id ?? '';
      error = '';
      await loadNotices();
    } catch (e) {
      fail(e, 'Could not load the boards.');
    } finally {
      loaded = true;
    }
  }
  async function addBoard(e: SubmitEvent) {
    e.preventDefault();
    if (!boardName.trim()) return;
    busy = true;
    error = '';
    try {
      const b = await api.createBoard(group.groupId, { name: boardName.trim(), audience: (canMakePrivate ? shared : true) ? { kind: 'everyone' } : undefined, changeId: newChangeId() });
      boardName = '';
      current = b.id;
      await load();
    } catch (err) {
      fail(err, 'Could not make that board.');
    } finally {
      busy = false;
    }
  }
  async function removeBoard() {
    if (!board) return;
    error = '';
    try {
      await api.deleteBoard(group.groupId, board.id);
      current = '';
      await load();
    } catch (err) {
      fail(err, 'Could not remove that board.');
    }
  }
  async function post(e: SubmitEvent) {
    e.preventDefault();
    if (!board || !text.trim()) return;
    busy = true;
    error = '';
    try {
      await api.createBoardNotice(group.groupId, board.id, {
        title: title.trim() || undefined,
        text: text.trim(),
        priority,
        pinned: pinned || undefined,
        notify: notify ? undefined : false,
        required: required || undefined,
        expires: !eventId && expires ? new Date(expires).toISOString() : undefined,
        event: eventId || undefined,
        eventAt: eventId ? eventAt : undefined,
        ackDeadline: required && ackBy ? new Date(ackBy).toISOString() : undefined,
        changeId: newChangeId(),
      });
      title = text = expires = ackBy = eventId = '';
      priority = 'normal';
      pinned = false;
      required = false;
      notify = true;
      await loadNotices();
    } catch (err) {
      fail(err, 'Could not post that.');
    } finally {
      busy = false;
    }
  }
  async function acknowledge(n: BoardNotice) {
    error = '';
    try {
      await api.acknowledgeBoardNotice(group.groupId, n.id);
      notices = notices.map((x) => (x.id === n.id ? { ...x, acknowledged: true } : x));
    } catch (err) {
      fail(err, 'Could not do that.');
    }
  }
  async function removeNotice(n: BoardNotice) {
    error = '';
    try {
      await api.deleteBoardNotice(group.groupId, n.id);
      notices = notices.filter((x) => x.id !== n.id);
      await loadNotices();
    } catch (err) {
      fail(err, 'Could not take that down.');
    }
  }
  onMount(() => {
    void load();
    void loadEvents();
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });
</script>

<section class="board" aria-label="Bulletin Board">
  <h2 class="sr">Bulletin Board</h2>
  <div class="top">
    <a href="#/home">Back to Home</a>
  </div>
  {#if error}<Banner kind="error">{error}</Banner>{/if}

  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else}
    {#if boards.length > 0}
      <div class="pick">
        <label for="board-pick">Board</label>
        <select id="board-pick" bind:value={current} onchange={loadNotices}>
          {#each boards as b (b.id)}<option value={b.id}>{b.name} ({audienceText(b)})</option>{/each}
        </select>
        {#if board?.canRemove}<button class="link" type="button" onclick={removeBoard}>Remove this board</button>{/if}
      </div>
    {:else}
      <p class="quiet">{canMakeShared || canMakePrivate ? 'No boards yet. Make one below.' : 'No boards yet'}</p>
    {/if}

    {#if board}
      {#if board.canPost}<form onsubmit={post}>
        <label for="notice-title">Title (optional)</label>
        <input id="notice-title" maxlength="120" bind:value={title} />
        <label for="notice-text">Notice</label>
        <textarea id="notice-text" rows="3" maxlength="4000" bind:value={text}></textarea>
        <div class="row">
          <label for="notice-priority">Priority</label>
          <select id="notice-priority" bind:value={priority}>
            <option value="urgent">Urgent</option>
            <option value="normal">Normal</option>
            <option value="low">Low</option>
          </select>
          <label class="check"><input type="checkbox" bind:checked={notify} /> Send a notification</label>
          <label class="check"><input type="checkbox" bind:checked={pinned} /> Pin to the top</label>
          <label class="check"><input type="checkbox" bind:checked={required} /> Ask people to acknowledge it</label>
        </div>
        {#if required}
          <label for="notice-ackby">Acknowledge by (optional)</label>
          <input id="notice-ackby" type="datetime-local" bind:value={ackBy} />
          <p class="quiet">People who have not acknowledged are reminded in the last day and once it has passed. You are told once, with a count.</p>
        {/if}
        {#if events.length}
          <label for="notice-event">Take it down with an event (optional)</label>
          <select id="notice-event" bind:value={eventId}>
            <option value="">No event</option>
            {#each events as ev (ev.id)}<option value={ev.id}>{ev.label}</option>{/each}
          </select>
          {#if eventId}
            <select aria-label="Take it down when the event" bind:value={eventAt}>
              <option value="end">when the event ends</option>
              <option value="start">when the event starts</option>
            </select>
            <p class="quiet">If the event moves, so does this. If it is removed, the notice stops showing.</p>
          {/if}
        {/if}
        {#if !eventId}
          <label for="notice-expires">Take it down on (optional)</label>
          <input id="notice-expires" type="date" bind:value={expires} />
        {/if}
        <Button type="submit" disabled={busy || !text.trim()}>Post notice</Button>
      </form>{/if}

      {#if notices.length === 0}
        <p class="quiet">No notices right now</p>
      {:else}
        <ul>
          {#each notices as n (n.id)}
            <li>
              <div class="meta">
                {#if n.pinned}<span class="tag">Pinned</span>{/if}
                {#if n.priority !== 'normal'}<span class="tag">{priorityLabel[n.priority]}</span>{/if}
                <strong>{n.title || nameOf(n.author)}</strong>
              </div>
              <p class="body">{n.text}</p>
              <div class="meta quiet">{nameOf(n.author)}{#if untilText(n.expires)} · {untilText(n.expires)}{/if}</div>
              {#if n.required}
                {#if n.ackDeadline}<p class="quiet">Acknowledge by {new Date(n.ackDeadline).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}</p>{/if}
                {#if n.acknowledged}
                  <p class="quiet">You have acknowledged this</p>
                {:else if canInteract}
                  <Button variant="secondary" onclick={() => acknowledge(n)}>I have read this</Button>
                {/if}
                {#if n.acknowledgedBy.length > 0}
                  <p class="quiet">Acknowledged by {n.acknowledgedBy.map(nameOf).join(', ')}</p>
                {:else if n.author === group.membershipId}
                  <p class="quiet">Nobody has acknowledged this yet</p>
                {/if}
              {/if}
              {#if n.canRemove}<button class="link" type="button" onclick={() => removeNotice(n)} aria-label={`Take down notice ${n.title || n.text.slice(0, 30)}`}>Take down</button>{/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if taken.length > 0}
        <div class="archive">
          <p class="section-label">Taken down in the last 30 days</p>
          <ul aria-label="Taken down">
            {#each taken as n (n.id)}
              <li>
                <div class="meta"><strong>{n.title || nameOf(n.author)}</strong></div>
                <p class="body">{n.text}</p>
                <div class="meta quiet">{nameOf(n.author)}</div>
                <div><Button variant="tonal" onclick={() => void putBack(n)}>Put back{n.title ? ` ${n.title}` : ''}</Button></div>
              </li>
            {/each}
          </ul>
        </div>
      {/if}
      <div class="archive">
        <Button variant="secondary" onclick={() => void toggleArchive()}>{archive ? 'Hide expired notices' : 'Expired notices'}</Button>
        {#if archive}
          {#if archive.length === 0}
            <p class="quiet">No expired notices</p>
          {:else}
            <ul aria-label="Expired notices">
              {#each archive as n (n.id)}
                <li>
                  <div class="meta"><strong>{n.title || nameOf(n.author)}</strong></div>
                  <p class="body">{n.text}</p>
                  <div class="meta quiet">{nameOf(n.author)}{#if n.expires} · Expired {new Date(n.expires).toLocaleDateString([], { day: 'numeric', month: 'long' })}{/if}</div>
                </li>
              {/each}
            </ul>
          {/if}
        {/if}
      </div>
      {#key board.id}<Polls {api} {group} hostId={board.id} {members} />{/key}
    {/if}

    {#if canMakeShared || canMakePrivate}
      <form onsubmit={addBoard} class="newboard">
        <label for="board-name">New board name</label>
        <input id="board-name" maxlength="80" bind:value={boardName} />
        {#if canMakeShared && canMakePrivate}
          <label class="check"><input type="checkbox" bind:checked={shared} /> Share with everyone in the group</label>
        {:else if canMakeShared}
          <p class="quiet">Shared with everyone in the group</p>
        {/if}
        <Button type="submit" variant="secondary" disabled={busy || !boardName.trim()}>Make board</Button>
      </form>
    {/if}
  {/if}
</section>

<style>
  .board { display: grid; gap: var(--s2); max-width: 40rem; }
  .top { display: flex; justify-content: space-between; align-items: baseline; gap: var(--s2); }
  .top a { color: var(--c-accent); }
  h2 { margin: 0; }
  form { display: grid; gap: var(--s1); }
  textarea, input:not([type='checkbox']), select { width: 100%; box-sizing: border-box; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; }
  .row select { width: auto; }
  .check { display: flex; gap: var(--s1); align-items: center; font-weight: 400; }
  .pick { display: grid; gap: var(--s1); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); padding: var(--s3); background: var(--c-surface); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-card); box-shadow: var(--shadow); }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1); align-items: baseline; }
  .tag { font-size: var(--font-hint); border: 1px solid var(--c-secondary); border-radius: var(--r-badge); padding: 0 var(--s2); }
  .body { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .quiet { color: var(--c-muted); margin: 0; }
  .archive { display: grid; gap: var(--s2); margin-top: var(--s3); justify-items: start; }
  .archive ul { justify-self: stretch; }
  .link { justify-self: start; background: none; border: 0; padding: 0; color: var(--c-accent); text-decoration: underline; cursor: pointer; font: inherit; }
  .newboard { border-top: 1px solid var(--c-line); padding-top: var(--s2); }
</style>
