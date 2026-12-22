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
  <p class="quiet">{toolCount(list)}</p>
  <ul class="list">
    {#each shownTools as t (t.id)}
      <li class="tool">
        <div class="grow">
          <div class="title">{t.label}</div>
          <div class="quiet">{t.description}</div>
          <div class="quiet">{whatItDoes(t, group.isGroupAdmin)}</div>
          {#if shortcutNote(t)}<div class="quiet">{shortcutNote(t)}</div>{/if}
        </div>
        <div class="acts">
          {#if group.isGroupAdmin && t.available}
            <Button busy={busy === 'e' + t.id} variant={t.enabled ? 'secondary' : 'primary'} onclick={() => act('e' + t.id, () => api.setToolEnabled(group.groupId, t.id, !t.enabled))}>{t.enabled ? `Switch off ${t.label}` : `Switch on ${t.label}`}</Button>
          {/if}
          {#if t.enabled && (t.id === 'timers' || t.id === 'timelines' || t.id === 'progress' || t.id === 'meeting')}
            <Button onclick={() => (open = open === t.id ? '' : t.id)}>{open === t.id ? `Close ${t.label}` : `Open ${t.label}`}</Button>
          {/if}
          {#if t.available}
            <Button variant="secondary" busy={busy === 'h' + t.id} onclick={() => act('h' + t.id, () => api.setToolHidden(group.groupId, t.id, !t.hidden))}>{t.hidden ? `Show my ${t.label} shortcut` : `Hide my ${t.label} shortcut`}</Button>
          {/if}
        </div>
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
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .tool { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); }
  .grow { flex: 1 1 14rem; min-width: 0; overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
  .space { flex-basis: 100%; min-width: 0; max-width: 100%; }
</style>
