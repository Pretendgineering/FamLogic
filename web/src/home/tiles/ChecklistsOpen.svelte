<script lang="ts">
  import TileHead from './TileHead.svelte';
  // Open checklists across the chosen groups: how many lines are left, and on a
  // taller tile each list with its first lines. Tapping opens Tasks.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership } from '../../api/client';
  import { newChangeId } from '../../lib/ids';
  import { openLists, type ListView } from '../checklists';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = ListView & { group: string; groupId: string };
  let lists = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);

  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => openLists((await api.tasks(g.groupId, 'checklists')).tasks).map((v): Shown => ({ ...v, group: g.groupName, groupId: g.groupId }))),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    lists = ok.flatMap((r) => r.value);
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
  const total = $derived(lists.reduce((n, l) => n + l.open, 0));
  const shown = $derived(lists.slice(0, h >= 2 ? 2 : 0));
  let note = $state('');
  // Ticking a line here is the same change as ticking it in Tasks, made against the version shown.
  async function tick(l: Shown, itemId: string, done: boolean) {
    note = '';
    try {
      await api.setTaskItem(l.groupId, l.id, itemId, l.revision, newChangeId(), done);
    } catch (e) {
      note = e instanceof ApiError ? e.message : 'Could not tick that line.';
    }
    await load();
  }
</script>

<div class="tile-lists">
  <svelte:element this={readOnly ? 'div' : 'a'} class="head" href={readOnly ? undefined : '#/tasks'} aria-label={readOnly ? undefined : 'Open checklists'}>
    <TileHead id="checklists" title={title} />
  </svelte:element>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load checklists.</p>
  {:else if lists.length === 0}
    <p class="quiet">{empty}</p>
  {:else if h < 2}
    <div class="big">{total}</div>
    <div class="quiet">{total === 1 ? 'line left' : 'lines left'}</div>
  {:else}
    {#each shown as l (l.groupId + l.id)}
      <div class="row"><strong>{l.title}</strong>{#if many} <span class="from">{l.group}</span>{/if}<span class="from">{l.open} left</span></div>
      {#each l.openItems.slice(0, 3) as it (it.id)}
        {#if readOnly}
          <div class="line"><span class="ghost" aria-hidden="true"></span>{it.text}</div>
        {:else}
          <label class="line"><input type="checkbox" class="tick" checked={false} onchange={(e) => void tick(l, it.id, e.currentTarget.checked)} /> <span>{it.text}</span></label>
        {/if}
      {/each}
    {/each}
    {#if lists.length > shown.length}<div class="quiet">{lists.length - shown.length} more</div>{/if}
    {#if note}<p class="quiet" role="alert">{note}</p>{/if}
  {/if}
</div>

<style>
  .tile-lists { display: grid; align-content: start; height: 100%; gap: var(--s1); }
  .head { color: inherit; text-decoration: none; display: block; }
  .big { font-size: var(--font-card); font-weight: 600; }
  .row { display: flex; align-items: baseline; gap: var(--s1); overflow-wrap: anywhere; }
  .row .from:last-child { margin-left: auto; }
  .line { display: flex; align-items: center; gap: var(--s1); min-height: var(--control-min); overflow-wrap: anywhere; }
  .ghost { width: 1.25rem; height: 1.25rem; border: 2px solid var(--c-line); border-radius: 0.3rem; flex: none; }
  .from { color: var(--c-muted); font-size: var(--font-hint); white-space: nowrap; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
