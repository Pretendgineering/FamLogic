<script lang="ts">
  // Days (or sleeps) until the next events on the calendars this person can see, and the trips they can read when that is switched on.
  // It only counts; it never starts a timer. Tapping it opens the calendar.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';
  import { rowsFor, type Upcoming } from '../upcoming';
  import { countdownRows, countdownText, daysUntil, tripRows, withTrips } from '../countdown';

  let { api, sources, w, h, unit = 'days', trips = false, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; unit?: 'days' | 'sleeps'; trips?: boolean; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  let list = $state<Upcoming[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  const many = $derived(sources.length > 1);

  // Each group is read through its own permissions; one that refuses drops out.
  async function load() {
    const from = new Date();
    const to = new Date(from.getTime() + 366 * 86400000);
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        const r = await api.calendarOccurrences(g.groupId, from.toISOString(), to.toISOString());
        const events = r.occurrences.map((o): Upcoming => ({ ...o, group: g.groupName }));
        if (!trips) return events;
        // Trips this person can read in the group; a group that refuses them still shows its events.
        const t = await api.trips(g.groupId).catch(() => ({ trips: [] }));
        return withTrips(events, tripRows(t.trips, g.groupName, new Date()));
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Upcoming[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    list = ok.flatMap((r) => r.value);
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
  const shown = $derived(countdownRows(list, now, rowsFor(w, h)));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-count" href={readOnly ? undefined : '#/calendar'} aria-label={readOnly ? undefined : 'Open the calendar'}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the calendar.</p>
  {:else if shown.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as o (o.group + o.eventId)}
      <div class="row"><span>{o.title}{#if many} <span class="from">{o.group}</span>{/if}</span><strong class="n">{countdownText(daysUntil(o.start, now), unit)}</strong></div>
    {/each}
  {/if}
</svelte:element>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-count { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .row { display: flex; justify-content: space-between; align-items: baseline; gap: var(--s2); overflow-wrap: anywhere; }
  .n { white-space: nowrap; font-size: var(--font-card); }
  .from { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
