<script lang="ts">
  // The next family meeting in the chosen groups: when it is and, on a taller
  // tile, who chairs it and its agenda. Tapping it opens Tools, where meetings live.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership, type Meeting } from '../../api/client';
  import { featureHash } from '../../shell/features';
  import { whenText } from '../upcoming';

  let { api, sources, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Row = { meeting: Meeting; group: string; chair: string };
  let rows = $state<Row[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g): Promise<Row | null> => {
        const [n, members] = await Promise.all([api.nextMeeting(g.groupId), api.members(g.groupId)]);
        if (!n.meeting) return null;
        return { meeting: n.meeting, group: g.groupName, chair: members.members.find((m) => m.membershipId === n.meeting!.chair)?.displayName ?? '' };
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Row | null> => r.status === 'fulfilled');
    failed = ok.length === 0;
    rows = ok.flatMap((r) => (r.value ? [r.value] : [])).sort((a, b) => (a.meeting.scheduled < b.meeting.scheduled ? -1 : 1));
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
  const now = new Date();
  const first = $derived(rows[0]);
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-meet" href={readOnly ? undefined : featureHash('tools')} aria-label={readOnly ? undefined : 'Open family meetings'}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load family meetings.</p>
  {:else if !first}
    <p class="quiet">{empty}</p>
  {:else}
    <div class="when"><strong>{first.meeting.title}</strong><span class="from">{whenText({ start: first.meeting.scheduled, allDay: false }, now)}{#if many} · {first.group}{/if}</span></div>
    {#if h >= 2}
      {#if first.chair}<div class="from">Chair: {first.chair}</div>{/if}
      {#each first.meeting.items.slice(0, 3) as it (it.id)}<div class="item">{it.title}</div>{/each}
      {#if first.meeting.items.length > 3}<div class="quiet">{first.meeting.items.length - 3} more</div>{/if}
    {/if}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-meet { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .when { display: grid; gap: 2px; overflow-wrap: anywhere; }
  .item { overflow-wrap: anywhere; }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
