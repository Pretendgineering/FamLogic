<script lang="ts">
  import TileHead from './TileHead.svelte';
  // A way into the map with how many people are sharing with this person and the saved places.
  // No positions are drawn here: the Map screen shows those, within what the server allows.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership } from '../../api/client';

  let { api, sources, w, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  let sharing = $state(0);
  let places = $state<string[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        const [pe, pl] = await Promise.all([api.locationPeople(g.groupId), api.places(g.groupId).catch(() => ({ places: [] }))]);
        return { n: pe.people.filter((p) => p.state === 'live' || p.state === 'recent').length, places: pl.places.map((x) => x.name) };
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<{ n: number; places: string[] }> => r.status === 'fulfilled');
    failed = ok.length === 0;
    sharing = ok.reduce((n, r) => n + r.value.n, 0);
    places = ok.flatMap((r) => r.value.places);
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
</script>

<div class="tile-map">
  <TileHead id="map" {title} />
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load the map.</p>
  {:else}
    <div class="big">{sharing}</div>
    <div class="quiet">{sharing === 1 ? 'person sharing now' : 'people sharing now'}</div>
    {#if sharing === 0}<p class="quiet">{empty}</p>{/if}
    {#if w >= 4 && places.length}<div class="chips">{#each places.slice(0, 5) as pl (pl)}<span class="chip">{pl}</span>{/each}</div>{/if}
  {/if}
  {#if !readOnly}<a class="pill" href="#/groups/map">Open the map</a>{/if}
</div>

<style>
  .tile-map { display: grid; align-content: start; height: 100%; gap: var(--s1); }
  .big { font-size: var(--font-title); font-weight: 600; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--s1); }
  .chip { background: var(--c-surface-2); border-radius: 999px; padding: 0 var(--s2); font-size: var(--font-hint); }
  .pill { justify-self: start; display: inline-flex; align-items: center; min-height: var(--control-min); padding: 0 var(--s3); border-radius: 999px; background: var(--c-accent-soft); color: var(--c-text); text-decoration: none; font-weight: 600; }
</style>
