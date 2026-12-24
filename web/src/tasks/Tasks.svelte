<script lang="ts">
  // Tasks, Checklists, Chores and Routines: four views of the same records.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type AisleGrouping, type GroupMembership, type Member, type ShopStore, type Task, type TaskTab } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import { commandToTaskChange, lostConnection, offlineChanges, overlayTasks, KIND_TASK_COMPLETE, KIND_TASK_ITEM, type TaskChange } from '../lib/offlineChanges';
  import type { Command } from '../lib/outbox';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import Tabs from '../ui/Tabs.svelte';
  import AisleItems from './AisleItems.svelte';
  import ConvertDialog from './ConvertDialog.svelte';
  import Snooze from '../snooze/Snooze.svelte';
  import TaskEditor from './TaskEditor.svelte';
  import { wantedRecord } from '../search/plan';
  import Templates from './Templates.svelte';
  import Rejected from './Rejected.svelte';
  import Routines from '../routines/Routines.svelte';
  import Chores from '../chores/Chores.svelte';
  import { kindTab, showTime, tabs } from './kinds';

  let { api, group, refresh, onchanged }: { api: Api; group: GroupMembership; refresh: number; onchanged?: () => void } = $props();

  let tab = $state<TaskTab>('tasks');
  let all = $state<Task[]>([]);
  let members = $state<Member[]>([]);
  let loading = $state(true);
  let error = $state('');
  let quick = $state('');
  let firstItem = $state('');
  let adding = $state(false);
  let editing = $state<Task | 'new' | null>(null);
  let converting = $state<Task | null>(null);
  let snoozing = $state<Task | null>(null);

  const who = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  let waiting = $state<TaskChange[]>([]);
  let rejected = $state<(Command & { key: string })[]>([]);
  const shown = $derived(overlayTasks(all, waiting).filter((t) => kindTab[t.kind] === tab));

  async function loadQueue() {
    const w = await offlineChanges.waiting(group.groupId);
    waiting = w.map(commandToTaskChange).filter((c): c is TaskChange => c !== null);
    rejected = await offlineChanges.rejected(group.groupId);
  }
  async function keep(kind: string, t: Task, payload: Record<string, unknown>): Promise<boolean> {
    const ok = await offlineChanges.add({ kind, groupId: group.groupId, recordId: t.id, expectedRevision: t.revision, payload });
    error = ok ? '' : 'This browser cannot keep changes safely while you are offline. Try again when you are online.';
    if (!ok) await load();
    return ok;
  }
  const waitingIds = $derived(new Set(waiting.map((w) => w.taskId)));
  const dismissRejected = (key: string) => offlineChanges.dismiss(key);

  // Stores and each checklist's aisle grouping. Both are optional: a group with no stores, or someone
  // who may not see them, gets the plain list.
  let shopStores = $state<ShopStore[]>([]);
  let aisles = $state<Record<string, AisleGrouping>>({});
  async function loadAisles() {
    try {
      shopStores = (await api.shopStores(group.groupId)).stores;
    } catch {
      shopStores = [];
    }
    if (shopStores.length === 0) {
      aisles = {};
      return;
    }
    const next: Record<string, AisleGrouping> = {};
    await Promise.all(
      all.filter((t) => t.kind === 'checklist' && t.items.length > 0).map(async (t) => {
        try {
          next[t.id] = await api.checklistAisles(group.groupId, t.id);
        } catch {
          /* shown plain */
        }
      }),
    );
    aisles = next;
  }
  async function linkStore(t: Task, storeId: string) {
    try {
      aisles = { ...aisles, [t.id]: await api.linkChecklistStore(group.groupId, t.id, storeId) };
    } catch (e) {
      error = e instanceof ApiError && e.status === 403 ? 'You may not change which store a list is for.' : 'Could not change the store.';
    }
  }

  async function load() {
    try {
      const lists = await Promise.all(tabs.map((t) => api.tasks(group.groupId, t.id)));
      all = lists.flatMap((l) => l.tasks);
      error = '';
      void loadAisles();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load tasks.';
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    void (async () => {
      try {
        members = (await api.members(group.groupId)).members;
      } catch {
        /* naming people is optional; the list still works */
      }
      await load();
      // A search result opens its task straight away (#/tasks?task=...), once.
      const want = wantedRecord(location.hash, 'task');
      if (want) {
        history.replaceState(null, '', '#/tasks');
        const t = all.find((x) => x.id === want);
        if (t) {
          tab = kindTab[t.kind] ?? tab;
          editing = t;
        }
      }
      await loadQueue();
    })();
    return offlineChanges.subscribe(() => {
      void loadQueue();
      void load();
    });
  });
  // A change somewhere else (another device, another person) reloads the list.
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function addQuick(e: Event) {
    e.preventDefault();
    const title = quick.trim();
    if (!title) return;
    adding = true;
    try {
      const item = firstItem.trim();
      await api.createTask(group.groupId, { title, items: tab === 'checklists' && item ? [item] : undefined, changeId: newChangeId() });
      quick = '';
      firstItem = '';
      await load();
      onchanged?.();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not add that.';
    } finally {
      adding = false;
    }
  }
  const canAdd = $derived(tab === 'tasks' || (tab === 'checklists' && firstItem.trim() !== ''));

  async function toggle(t: Task) {
    error = '';
    const done = t.status !== 'done';
    try {
      if (!navigator.onLine) {
        await keep(KIND_TASK_COMPLETE, t, { done });
        return;
      }
      if (done) await api.completeTask(group.groupId, t.id, t.revision, newChangeId());
      else await api.reopenTask(group.groupId, t.id, t.revision, newChangeId());
      await load();
      onchanged?.();
    } catch (e) {
      if (lostConnection(e)) {
        await keep(KIND_TASK_COMPLETE, t, { done });
        return;
      }
      error = e instanceof ApiError ? e.message : 'Could not change that.';
      await load();
    }
  }
  async function tick(t: Task, itemId: string, done: boolean) {
    error = '';
    try {
      if (!navigator.onLine) {
        await keep(KIND_TASK_ITEM, t, { itemId, done });
        return;
      }
      await api.setTaskItem(group.groupId, t.id, itemId, t.revision, newChangeId(), done);
      await load();
      onchanged?.();
    } catch (e) {
      if (lostConnection(e)) {
        await keep(KIND_TASK_ITEM, t, { itemId, done });
        return;
      }
      error = e instanceof ApiError ? e.message : 'Could not change that.';
      await load();
    }
  }
  async function remove(t: Task) {
    editing = null;
    try {
      await api.deleteTask(group.groupId, t.id);
      await load();
      onchanged?.();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete that.';
    }
  }
  const progress = (t: Task) => `${t.items.filter((i) => i.done).length} of ${t.items.length} done`;
  const names = (ids: string[]) => ids.map((i) => who.get(i) ?? 'Someone').join(', ');
  const blockedBy = (t: Task) => {
    const parts = t.waiting.blockers.map((b) => b.title);
    if (t.waiting.hidden > 0) parts.push(t.waiting.hidden === 1 ? 'something you cannot see' : `${t.waiting.hidden} things you cannot see`);
    return parts.join(', ');
  };
</script>

<section class="tasks" aria-label="Tasks">
  <h2 class="sr">Tasks</h2>
  <Tabs {tabs} bind:selected={tab} />
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <Rejected rows={rejected} ondismiss={dismissRejected} />

  {#if tab === 'chores'}
    <Chores {api} {group} {members} {refresh} {onchanged} />
  {:else if tab === 'routines'}
    <Routines {api} {group} {members} {refresh} />
  {:else}
  <form class="quick" onsubmit={addQuick}>
    <label class="f">{tab === 'checklists' ? 'New checklist' : 'Add a task'}
      <input bind:value={quick} placeholder={tab === 'checklists' ? 'List name' : 'What needs doing?'} maxlength="200" />
    </label>
    {#if tab === 'checklists'}
      <label class="f">First item
        <input bind:value={firstItem} maxlength="300" />
      </label>
    {/if}
    <Button type="submit" busy={adding} disabled={!canAdd || !quick.trim()}>Add</Button>
    <Button variant="secondary" onclick={() => (editing = 'new')}>More options</Button>
  </form>
  {#if loading}
    <Skeleton lines={3} />
  {:else if shown.length === 0}
    <EmptyState what={tab === 'tasks' ? 'Nothing to do. Add a task above.' : tab === 'checklists' ? 'No checklists yet.' : 'No routines yet.'} />
  {:else}
    <ul class="list">
      {#each shown as t (t.id)}
        <li class={['card', t.status === 'done' && 'done']}>
          <button
            class="box"
            aria-pressed={t.status === 'done'}
            aria-label={t.status === 'done' ? `Reopen ${t.title}` : `Complete ${t.title}`}
            disabled={t.waiting.blocked && t.status !== 'done'}
            onclick={() => void toggle(t)}
          >
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <rect x="3.5" y="3.5" width="17" height="17" rx="4" />
              {#if t.status === 'done'}<path d="m8 12.5 3 3 5-6.5" />{/if}
            </svg>
          </button>
          <div class="main">
            <div class="title">{t.title}</div>
            <div class="meta">
              {#if t.private}<span>Only you</span>{/if}
              {#if t.priority === 'high' || t.priority === 'urgent'}<span class="chip">{t.priority === 'urgent' ? 'Urgent' : 'High priority'}</span>{/if}
              {#if t.due}<span>Due {showTime(t.due)}</span>{/if}
              {#if t.assignees.length}<span>For {names(t.assignees)}</span>{/if}
              {#if t.items.length}<span>{progress(t)}</span>{/if}
              {#if t.repeat}<span>Repeats</span>{/if}
            </div>
            {#if t.waiting.blocked && t.status !== 'done'}<div class="waiting">Waiting on {blockedBy(t)}</div>{/if}
            {#if waitingIds.has(t.id)}<div class="waiting">Waiting to send</div>{/if}
            {#snippet row(it: Task['items'][number])}
              <li>
                <label class="item"><input type="checkbox" checked={it.done} onchange={(e) => void tick(t, it.id, (e.currentTarget as HTMLInputElement).checked)} /> <span class={it.done ? 'struck' : ''}>{it.text}</span></label>
                {#if it.done && it.by}<span class="by">{who.get(it.by) ?? 'Someone'}{it.via ? `, through ${it.via}` : ''}</span>{/if}
              </li>
            {/snippet}
            {#if t.items.length}
              {#if t.kind === 'checklist' && shopStores.length > 0}
                <AisleItems task={t} stores={shopStores} grouping={aisles[t.id]} onlink={(id) => void linkStore(t, id)} {row} />
              {:else}
                <ul class="items">
                  {#each t.items as it (it.id)}{@render row(it)}{/each}
                </ul>
              {/if}
            {/if}
          </div>
          {#if t.status !== 'done' && tab === 'tasks'}
            <button class="snoozebtn" aria-label="Snooze {t.title}" onclick={() => (snoozing = t)}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="13" r="7.5" /><path d="M12 9v4l2.5 2M9 3.5h6" /></svg>
            </button>
          {/if}
          <button class="more" aria-label="Change {t.title}" onclick={() => (editing = t)}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="5" cy="12" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="19" cy="12" r="1.6" /></svg>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if tab === 'checklists'}<Templates {api} groupId={group.groupId} {members} onstarted={() => void load().then(() => onchanged?.())} />{/if}
  {/if}
</section>

{#if snoozing}
  <Snooze {api} groupId={group.groupId} recordRef={snoozing.id} title={snoozing.title} ondone={() => (snoozing = null)} onclose={() => (snoozing = null)} />
{/if}

{#if editing}
  <TaskEditor
    {api}
    groupId={group.groupId}
    task={editing === 'new' ? null : editing}
    {members}
    others={all}
    onsaved={() => { editing = null; void load().then(() => onchanged?.()); }}
    onconvert={(t) => { editing = null; converting = t; }}
    ondelete={(t) => void remove(t)}
    onclose={() => (editing = null)}
  />
{/if}
{#if converting}
  <ConvertDialog {api} groupId={group.groupId} task={converting} ondone={() => { converting = null; void load().then(() => onchanged?.()); }} onclose={() => (converting = null)} />
{/if}

<style>
  .tasks { margin: var(--s4) 0; }
  h2 { margin: 0 0 var(--s2); font-size: var(--font-card); }
  .quick { display: flex; flex-wrap: wrap; gap: var(--s3); align-items: end; margin: var(--s3) 0; }
  .f { display: grid; gap: var(--s1); flex: 1 1 12rem; min-width: 0; }
  input {
    font: inherit;
    min-height: var(--control-min);
    width: 100%;
    box-sizing: border-box;
    border: 2px solid transparent;
    border-radius: var(--r-field);
    background: var(--c-surface-2);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
  input[type='checkbox'] { width: var(--control-min); height: var(--control-min); flex: none; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s3); }
  .card {
    display: flex;
    gap: var(--s2);
    align-items: flex-start;
    background: var(--c-surface);
    border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent);
    border-radius: var(--r-tile);
    box-shadow: var(--shadow);
    padding: var(--s2) var(--s3);
  }
  .main { flex: 1; min-width: 0; padding-top: var(--s2); }
  .title { font-weight: 600; overflow-wrap: anywhere; }
  .done .title { text-decoration: line-through; color: var(--c-muted); }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .chip { border: 1px solid var(--c-accent); border-radius: var(--r-field); padding: 0 var(--s2); color: var(--c-text); }
  .waiting { color: var(--c-text); font-size: var(--font-hint); margin-top: var(--s1); }
  .items { list-style: none; margin: var(--s2) 0 0; padding: 0; }
  .item { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .struck { text-decoration: line-through; color: var(--c-muted); }
  .by { color: var(--c-muted); font-size: var(--font-hint); margin-left: calc(var(--control-min) + var(--s2)); }
  .box, .more, .snoozebtn {
    flex: none;
    width: var(--control-min);
    height: var(--control-min);
    display: grid;
    place-items: center;
    border: 0;
    background: transparent;
    color: var(--c-accent);
    cursor: pointer;
    padding: 0;
  }
  .box:disabled { color: var(--c-muted); cursor: not-allowed; }
  svg { width: 1.6em; height: 1.6em; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .more svg { fill: currentColor; stroke: none; }
  .snoozebtn svg { fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
</style>
