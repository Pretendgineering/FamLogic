<script lang="ts">
  // What the Wake Up Clock says right now for each schedule the person can see:
  // the words and a shape, so it never relies on colour. Read only here.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type WakeState } from '../../api/client';

  let { api, sources, h, refresh, empty, title }: { api: Api; sources: GroupMembership[]; w: number; h: number; refresh: number; empty: string; title: string } = $props();
  let states = $state<WakeState[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  // The tool is switched off for the group (the server says 409 and why): that is a state, not a fault.
  let off = $state('');

  async function load() {
    const g = sources[0];
    if (!g) {
      failed = true;
      loaded = true;
      return;
    }
    try {
      const { schedules } = await api.wakeSchedules(g.groupId);
      const got = await Promise.allSettled(schedules.slice(0, 3).map((s) => api.wakeNow(g.groupId, s.id)));
      states = got.filter((r): r is PromiseFulfilledResult<WakeState> => r.status === 'fulfilled').map((r) => r.value);
      failed = false;
      off = '';
    } catch (e) {
      off = e instanceof ApiError && e.status === 409 ? e.message : '';
      failed = !off;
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
  // Re-read when the clock is due to change, so the tile stays right without a refresh.
  $effect(() => {
    const next = states.map((s) => Date.parse(s.changeAt)).filter((t) => t > Date.now()).sort((a, b) => a - b)[0];
    if (!next) return;
    const id = setTimeout(() => void load(), Math.min(next - Date.now() + 1000, 3_600_000));
    return () => clearTimeout(id);
  });
  const shown = $derived(states.slice(0, h >= 2 ? 3 : 1));
</script>

<div class="tile-wake" role="group" aria-label={title}>
  <strong class="tt">{title}</strong>
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else if off}
    <p class="quiet">{off.charAt(0).toUpperCase() + off.slice(1)}.</p>
  {:else if failed || states.length === 0}
    <p class="quiet">{failed ? 'Could not load the clock.' : empty}</p>
  {:else}
    {#each shown as s (s.scheduleId)}
      <div class="clock">
        <svg viewBox="0 0 24 24" width="28" height="28" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
          {#if s.symbol === 'moon'}
            <path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z" />
          {:else if s.symbol === 'sunrise'}
            <path d="M4 18h16M7 18a5 5 0 0 1 10 0M12 6v3M5.6 10.6l1.7 1.7M18.4 10.6l-1.7 1.7" />
          {:else}
            <circle cx="12" cy="12" r="4" /><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4" />
          {/if}
        </svg>
        <div><div class="words">{s.words}</div><div class="quiet">{s.label}</div></div>
      </div>
    {/each}
  {/if}
</div>

<style>
  .tt { display: block; font-size: var(--font-hint); color: var(--c-muted); margin-bottom: var(--s1); }
  .tile-wake { display: grid; align-content: start; height: 100%; gap: var(--s1); }
  .clock { display: flex; align-items: center; gap: var(--s2); }
  .words { font-size: var(--font-card); font-weight: 600; overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
