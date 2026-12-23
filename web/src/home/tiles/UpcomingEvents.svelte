<script lang="ts">
  // The next events on the calendars this person can see, in one group or several.
  // Tapping it opens the calendar.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';
  import { nextUp, rowsFor, whenText, type Upcoming } from '../upcoming';
  import ActionBadge from '../ActionBadge.svelte';
  import { awaitingReply, badgeGroups } from '../badges';

  let { api, sources, w, h, days = 14, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; days?: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  let list = $state<Upcoming[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let waiting = $state(0);
  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const from = new Date();
    const to = new Date(from.getTime() + days * 86400000);
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        const r = await api.calendarOccurrences(g.groupId, from.toISOString(), to.toISOString());
        return r.occurrences.map((o): Upcoming => ({ ...o, group: g.groupName }));
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Upcoming[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value);
    waiting = 0;
    if (!readOnly) {
      const allowed = await badgeGroups(api, sources);
      const asked = await Promise.allSettled(sources.filter((g) => allowed.has(g.groupId)).map((g) => api.calendarInvitations(g.groupId)));
      const now = new Date();
      for (const a of asked) if (a.status === 'fulfilled') waiting += awaitingReply(a.value.invitations, now);
    }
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
  const shown = $derived(nextUp(list, now, rowsFor(w, h)));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-cal" href={readOnly ? undefined : "#/calendar"} aria-label={readOnly ? undefined : "Open the calendar"}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the calendar.</p>
  {:else if shown.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    <ActionBadge count={waiting} what="to answer" />
    {#each shown as o (o.group + o.eventId + o.occurrenceKey)}
      <div class="ev"><strong>{o.title}</strong><span class="when">{whenText(o, now)}{#if many} · {o.group}{/if}</span></div>
    {/each}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-cal { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .ev { display: grid; gap: 2px; }
  .when { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
