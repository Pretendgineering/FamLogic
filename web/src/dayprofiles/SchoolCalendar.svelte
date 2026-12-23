<script lang="ts">
  // Read a school's calendar file and mark its days off for one child, as a kind of day.
  import { Api, ApiError, type DayProfileList, type GroupMembership, type Member } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, group, kinds, members }: { api: Api; group: GroupMembership; kinds: DayProfileList; members: Member[] } = $props();

  type Result = { spans: { from: string; to: string }[]; skipped: number; replaced: number; saved: boolean };
  let who = $state('');
  let kindId = $state('');
  let ics = $state('');
  let fileName = $state('');
  let result = $state<Result | null>(null);
  let error = $state('');
  let busy = $state(false);

  const people = $derived(members.filter((m) => !m.suspended));
  $effect(() => {
    if (!who && people.length > 0) who = people[0].membershipId;
    if (!kindId && kinds.profiles.length > 0) kindId = kinds.profiles[0].id;
  });

  async function pick(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    result = null;
    if (!f) return;
    fileName = f.name;
    ics = await f.text();
  }
  async function run(apply: boolean) {
    error = '';
    busy = true;
    try {
      result = await api.importSchoolCalendar(group.groupId, { subject: who, kindId, ics, apply, zone: Intl.DateTimeFormat().resolvedOptions().timeZone });
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
  const range = (s: { from: string; to: string }) => (s.from === s.to ? s.from : `${s.from} to ${s.to}`);
</script>

<Card title="School calendar">
  <p class="quiet">Choose a school calendar file (.ics). Every all-day event in it, such as a holiday or a training day, sets the kind of day you pick for that child. Their weekly rules stay as they are. Importing again replaces the last import for that child and nothing else.</p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <label class="f">Child
    <select bind:value={who}>
      {#each people as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
    </select>
  </label>
  <label class="f">Kind of day for the days off
    <select bind:value={kindId}>
      {#each kinds.profiles as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
    </select>
  </label>
  <label class="f">Calendar file
    <input type="file" accept=".ics,text/calendar" onchange={(e) => void pick(e)} />
  </label>
  <div class="acts">
    <Button variant="secondary" disabled={busy || !ics || !who || !kindId} onclick={() => void run(false)}>See what it sets</Button>
    <Button disabled={busy || !ics || !who || !kindId} onclick={() => void run(true)}>Import</Button>
  </div>
  {#if result}
    {#if result.saved}<Banner kind="success">Imported {result.spans.length} stretches of days{fileName ? ` from ${fileName}` : ''}.</Banner>{/if}
    {#if result.spans.length === 0}
      <p class="quiet">No days off from today on were found in this file.</p>
    {:else}
      <ul>
        {#each result.spans as s (s.from)}<li>{range(s)}</li>{/each}
      </ul>
    {/if}
    {#if result.skipped > 0}<p class="quiet">{result.skipped} events were not all-day events or could not be read, so they were left out.</p>{/if}
    {#if !result.saved && result.replaced > 0}<p class="quiet">Importing replaces {result.replaced} stretches from the last import.</p>{/if}
  {/if}
</Card>

<style>
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); }
  .acts { display: flex; gap: var(--s2); margin-bottom: var(--s3); }
  ul { margin: 0 0 var(--s3); padding-left: var(--s4); }
  .quiet { color: var(--c-muted); }
</style>
