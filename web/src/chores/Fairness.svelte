<script lang="ts">
  // How household work was shared this week. For adults with the assign grant only.
  // Members are listed in the order they joined, never ranked.
  import { onMount } from 'svelte';
  import { Api, ApiError, type ChoreFairness, type FairnessMeasure, type GroupMembership, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { measureLabels, mondayOf, shareLine, shiftWeek, valueText, weekTitle } from './fairness';

  let { api, group, members }: { api: Api; group: GroupMembership; members: Member[] } = $props();

  let week = $state(mondayOf(new Date()));
  let data = $state<ChoreFairness | null>(null);
  let error = $state('');
  let loading = $state(true);
  const names = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const thisWeek = mondayOf(new Date());
  const top = $derived(Math.max(1, ...(data?.members.map((m) => m.value) ?? [0])));

  async function load(measure = '') {
    loading = true;
    try {
      data = await api.choreFairness(group.groupId, week, measure);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load this week.';
    } finally {
      loading = false;
    }
  }
  onMount(() => void load());
  const go = (n: number) => {
    week = shiftWeek(week, n);
    void load(data?.measure);
  };
  async function choose(e: Event) {
    const m = (e.currentTarget as HTMLSelectElement).value as FairnessMeasure;
    try {
      await api.setFairnessMeasure(group.groupId, m);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not save that.';
    }
    await load(m);
  }
</script>

<section class="fair" aria-label="Fairness">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <div class="bar">
    <Button variant="secondary" onclick={() => go(-1)}>Earlier week</Button>
    <strong>{weekTitle(week)}</strong>
    <Button variant="secondary" disabled={week >= thisWeek} onclick={() => go(1)}>Later week</Button>
  </div>
  <label class="f">Count by
    <select value={data?.measure ?? 'count'} onchange={choose}>
      {#each Object.entries(measureLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
    </select>
  </label>
  {#if loading && !data}
    <Skeleton lines={3} />
  {:else if data}
    <ul class="list">
      {#each data.members as s (s.memberId)}
        <li class="card">
          <div class="row"><span class="title">{names.get(s.memberId) ?? 'Someone'}</span><span>{valueText(data.measure, s.value)}</span></div>
          <div class="track" aria-hidden="true"><div class="fill" style:width="{Math.round((s.value / top) * 100)}%"></div></div>
          <div class="meta">{shareLine(s)}</div>
        </li>
      {/each}
    </ul>
    <p class="quiet">Days away are not held against anyone. This is only for grown-ups who hand out chores.</p>
  {/if}
</section>

<style>
  .fair { display: grid; gap: var(--s3); }
  .bar { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); flex-wrap: wrap; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .card { background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s1); }
  .row { display: flex; justify-content: space-between; gap: var(--s2); flex-wrap: wrap; }
  .title { font-weight: 600; }
  .track { height: 0.5rem; border-radius: 0.25rem; background: var(--c-line); overflow: hidden; }
  .fill { height: 100%; background: var(--c-text); }
  .meta, .quiet { color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); max-width: 20rem; }
  select { font: inherit; min-height: var(--control-min); border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
