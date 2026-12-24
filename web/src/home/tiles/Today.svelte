<script lang="ts">
  import TileHead from './TileHead.svelte';
  // What is on today: events in time order, then tasks due today or earlier. Each group is read
  // through its own permissions. Tapping opens the calendar.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';

  let { api, sources, w, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Row = { key: string; text: string; when: string; at: number };
  let rows = $state<Row[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  const clock = (d: Date) => d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

  async function load() {
    const now = new Date();
    const from = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const to = new Date(from.getTime() + 86400000);
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        const out: Row[] = [];
        const ev = await api.calendarOccurrences(g.groupId, from.toISOString(), to.toISOString());
        for (const o of ev.occurrences) out.push({ key: g.groupId + o.eventId + o.occurrenceKey, text: o.title, when: o.allDay ? 'All day' : clock(new Date(o.start)), at: o.allDay ? from.getTime() : new Date(o.start).getTime() });
        const tk = await api.tasks(g.groupId, 'tasks').catch(() => null);
        for (const t of tk?.tasks ?? []) {
          if (t.status !== 'open' || !t.due || new Date(t.due).getTime() >= to.getTime()) continue;
          out.push({ key: g.groupId + t.id, text: t.title, when: 'Due', at: new Date(t.due).getTime() });
        }
        return out;
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Row[]> => r.status === 'fulfilled');
    failed = ok.length === 0;
    rows = ok.flatMap((r) => r.value).sort((a, b) => a.at - b.at);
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
  const room = $derived(h < 2 ? 1 : w >= 4 ? 7 : 4);
  const shown = $derived(rows.slice(0, room));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-today" href={readOnly ? undefined : '#/calendar'} aria-label={readOnly ? undefined : 'Open the calendar'}>
  <TileHead id="today" {title} />
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load today.</p>
  {:else if rows.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as r (r.key)}
      <div class="row"><span class="when">{r.when}</span><strong>{r.text}</strong></div>
    {/each}
    {#if rows.length > shown.length}<p class="quiet">{rows.length - shown.length} more</p>{/if}
  {/if}
</svelte:element>

<style>
  .tile-today { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .row { display: flex; gap: var(--s2); align-items: baseline; min-width: 0; overflow-wrap: anywhere; }
  .when { color: var(--c-muted); font-size: var(--font-hint); min-width: 4.5rem; flex: none; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
