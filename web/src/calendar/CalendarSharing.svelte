<script lang="ts">
  // Who a calendar is shared with and at what level (03F). One choice covers
  // everyone; a person's own choice replaces it (03G). The server enforces every
  // level, and the group's own permissions still apply on top.
  import { onMount } from 'svelte';
  import { Api, ApiError, type Calendar, type CalendarShareRule, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { draftOf, effectiveText, levels, rulesOf, type Choice, type Draft } from './sharing';

  let { api, groupId, calendar, onsaved, onclose }: {
    api: Api;
    groupId: string;
    calendar: Calendar;
    onsaved: () => void;
    onclose: () => void;
  } = $props();
  // An outside calendar can only be shown to people to look at.
  const shownLevels = $derived(calendar.source === 'ics' ? levels.filter((l) => l.id === 'view') : levels);

  let members = $state<Member[]>([]);
  let draft = $state<Draft>({ everyone: 'none', people: {} });
  let custom = $state<Record<string, CalendarShareRule>>({});
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');

  const others = $derived(members.filter((m) => m.membershipId !== calendar.owner));

  onMount(async () => {
    try {
      const [m, s] = await Promise.all([api.members(groupId), api.calendarSharing(groupId, calendar.id)]);
      members = m.members;
      ({ draft, custom } = draftOf(s.rules));
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the sharing.';
    } finally {
      loading = false;
    }
  });

  async function save() {
    busy = true;
    error = '';
    try {
      await api.setCalendarSharing(groupId, calendar.id, rulesOf(draft, custom), newChangeId());
      onsaved();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the sharing.';
    } finally {
      busy = false;
    }
  }
  const personChoice = (id: string): Choice => draft.people[id] ?? 'inherit';
  function setPerson(id: string, c: Choice) {
    draft.people[id] = c;
  }
</script>

<Dialog open={true} title={`Sharing: ${calendar.name}`} {onclose}>
  {#if loading}
    <Skeleton lines={4} />
  {:else}
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <p class="quiet">You always have full access to a calendar you made. A person's own choice replaces the one for everyone, and the group's permissions still apply on top.</p>
    <div class="row">
      <label for="share-all">Everyone in the group</label>
      <select id="share-all" bind:value={draft.everyone}>
        <option value="none">Not shared</option>
        {#each shownLevels as l}<option value={l.id}>{l.label}</option>{/each}
        {#if draft.everyone === 'custom'}<option value="custom">Custom</option>{/if}
      </select>
    </div>
    <ul class="people">
      {#each others as m (m.membershipId)}
        <li class="row">
          <label for={`share-${m.membershipId}`}>{m.displayName}<span class="quiet">&nbsp;· {effectiveText(draft, m.membershipId)}</span></label>
          <select id={`share-${m.membershipId}`} value={personChoice(m.membershipId)} onchange={(e) => setPerson(m.membershipId, e.currentTarget.value as Choice)}>
            <option value="inherit">Same as everyone</option>
            <option value="none">No access</option>
            {#each shownLevels as l}<option value={l.id}>{l.label}</option>{/each}
            {#if personChoice(m.membershipId) === 'custom'}<option value="custom">Custom (kept as it is)</option>{/if}
          </select>
        </li>
      {/each}
    </ul>
    <dl class="help">
      {#each shownLevels as l}
        <dt>{l.label}</dt>
        <dd>{l.help}</dd>
      {/each}
    </dl>
  {/if}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    <Button onclick={save} {busy} disabled={loading}>Save sharing</Button>
  {/snippet}
</Dialog>

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s2) var(--s3);
    min-height: var(--control-min);
  }
  .people {
    list-style: none;
    padding: 0;
    margin: var(--s3) 0;
    display: grid;
    gap: var(--s2);
  }
  select {
    min-height: var(--control-min);
    min-width: 11rem;
    max-width: 100%;
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .help {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: var(--s1) var(--s3);
    margin: var(--s3) 0 0;
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .help dt {
    font-weight: 600;
  }
  .help dd {
    margin: 0;
  }
</style>
