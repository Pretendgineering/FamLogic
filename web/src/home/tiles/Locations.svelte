<script lang="ts">
  import TileHead from './TileHead.svelte';
  // Who is sharing a position with this person, in words. The server decides what each viewer may
  // see; this tile shows exactly what it returns and never anything more. Tapping opens the map.
  import { onMount, untrack } from 'svelte';
  import { Api, type GroupMembership, type LocationPerson, type Member, type Place } from '../../api/client';
  import { stateLine, whereLine } from '../../map/words';
  import { badgeFill, badgeInk } from '../people';

  let { api, sources, w, h, refresh, empty, title, readOnly = false }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string; readOnly?: boolean } = $props();
  type Shown = { key: string; name: string; where: string; fresh: string; fill: string };
  let list = $state<Shown[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load() {
    const results = await Promise.allSettled(
      sources.map(async (g) => {
        const [m, pl, pe, pr] = await Promise.all([api.members(g.groupId), api.places(g.groupId).catch(() => ({ places: [] as Place[] })), api.locationPeople(g.groupId), api.profiles(g.groupId).then((r) => r.profiles, () => [])]);
        const nameOf = (id: string) => m.members.find((x: Member) => x.membershipId === id)?.displayName ?? 'Someone';
        return pe.people.map((p: LocationPerson): Shown => {
          const at = Math.max(0, m.members.findIndex((x: Member) => x.membershipId === p.membershipId));
          return { key: g.groupId + p.membershipId, name: nameOf(p.membershipId), where: whereLine(p, pl.places), fresh: stateLine(p), fill: badgeFill(pr.find((x) => x.member === p.membershipId)?.color ?? '', at) };
        });
      }),
    );
    const ok = results.filter((r): r is PromiseFulfilledResult<Shown[]> => r.status === 'fulfilled');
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
  const shown = $derived(list.slice(0, h < 2 ? 1 : w >= 4 ? 6 : 4));
</script>

<svelte:element this={readOnly ? 'div' : 'a'} class="tile-loc" href={readOnly ? undefined : '#/groups/map'} aria-label={readOnly ? undefined : 'Open the map'}>
  <TileHead id="locations" {title} />
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if failed}
    <p class="quiet">Could not load locations.</p>
  {:else if list.length === 0}
    <p class="quiet">{empty}</p>
  {:else}
    {#each shown as p (p.key)}
      <div class="row">
        <span class="badge" style:background={p.fill} style:color={badgeInk(p.fill)} aria-hidden="true">{Array.from(p.name)[0]?.toUpperCase() ?? '?'}</span>
        <span class="who"><strong>{p.name}</strong><span class="where">{p.where || p.fresh}{#if w >= 4 && p.where} · {p.fresh}{/if}</span></span>
      </div>
    {/each}
    {#if list.length > shown.length}<p class="quiet">{list.length - shown.length} more</p>{/if}
  {/if}
</svelte:element>

<style>
  .tile-loc { display: grid; align-content: start; height: 100%; gap: var(--s1); color: inherit; text-decoration: none; }
  .row { display: flex; align-items: center; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; padding-block: 2px; }
  .badge { flex: none; width: 1.8rem; height: 1.8rem; border-radius: 50%; display: inline-grid; place-items: center; font-weight: 700; font-size: var(--font-hint); }
  .who { display: grid; gap: 2px; min-width: 0; }
  .where { color: var(--c-muted); font-size: var(--font-hint); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
