<script lang="ts">
  // Tools: the catalog of small tools. A Group Admin switches each on for the
  // group; anyone can hide their own shortcut.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Tool } from '../api/client';
  import Timers from '../timers/Timers.svelte';
  import Timelines from '../timelines/Timelines.svelte';
  import Progress from '../progress/Progress.svelte';
  import Meetings from '../meetings/Meetings.svelte';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import { shortcutNote, toolCount, whatItDoes } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();
  let members = $state<Member[]>([]);
  let open = $state('');

  let list = $state<Tool[]>([]);
  let error = $state('');
  let busy = $state('');

  async function load() {
    try {
      list = (await api.tools(group.groupId)).tools;
      if (members.length === 0) members = await api.members(group.groupId).then((r) => r.members, () => []);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load tools.';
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

  // Only a Group Admin sees tools that are off or not built; everyone else sees what they can use.
  const shownTools = $derived(group.isGroupAdmin ? list : list.filter((t) => t.available && t.enabled));

  async function act(key: string, fn: () => Promise<unknown>) {
    busy = key;
    error = '';
    try {
      await fn();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not do that.';
    } finally {
      busy = '';
      await load();
    }
  }
</script>

<Card title="Tools">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <p class="quiet count">{toolCount(list)}</p>
  <ul class="rows">
    {#each shownTools as t (t.id)}
      <li class="tool">
        <div class="head">
          <div class="grow">
            <div class="title">{t.label}</div>
            <div class="quiet">{t.description}</div>
            {#if !t.available}<div class="quiet">{whatItDoes(t, group.isGroupAdmin)}</div>{/if}
          </div>
          {#if t.enabled && (t.id === 'timers' || t.id === 'timelines' || t.id === 'progress' || t.id === 'meeting')}
            <Button variant="secondary" onclick={() => (open = open === t.id ? '' : t.id)}>{open === t.id ? `Close ${t.label}` : `Open ${t.label}`}</Button>
          {/if}
        </div>
        {#if t.available}
          <div class="opts">
            {#if group.isGroupAdmin}
              <label class="check"><input type="checkbox" checked={t.enabled} disabled={busy === 'e' + t.id} onchange={() => act('e' + t.id, () => api.setToolEnabled(group.groupId, t.id, !t.enabled))} /> On for this group</label>
              <p class="quiet">{whatItDoes(t, true)}</p>
            {/if}
            <label class="check"><input type="checkbox" checked={!t.hidden} disabled={busy === 'h' + t.id} onchange={() => act('h' + t.id, () => api.setToolHidden(group.groupId, t.id, !t.hidden))} /> Show my shortcut</label>
            {#if t.hidden}<p class="quiet">{shortcutNote(t)}</p>{/if}
          </div>
        {/if}
        {#if open === t.id && t.id === 'timers'}
          <div class="space"><Timers {api} {group} {members} {refresh} /></div>
        {:else if open === t.id && t.id === 'meeting'}
          <div class="space"><Meetings {api} {group} {members} {refresh} /></div>
        {:else if open === t.id && t.id === 'timelines'}
          <div class="space"><Timelines {api} {group} {members} {refresh} /></div>
        {:else if open === t.id && t.id === 'progress'}
          <div class="space"><Progress {api} {group} {refresh} /></div>
        {/if}
      </li>
    {/each}
  </ul>
</Card>

<style>
  /* Rows divided by lines, never boxes: dividers between items only. */
  .rows { list-style: none; margin: 0; padding: 0; display: grid; min-width: 0; }
  .tool { display: grid; gap: var(--s2); padding: var(--s3) 0; min-width: 0; }
  .tool + .tool { border-top: 1px solid var(--c-line); }
  .tool:first-child { padding-top: 0; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .grow { flex: 1 1 14rem; min-width: 0; overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .count { margin-bottom: var(--s3); }
  .opts { display: grid; gap: var(--s1); min-width: 0; }
  .space { min-width: 0; max-width: 100%; }
</style>
