<script lang="ts">
  // Another time for an event (06Q). Someone who may edit it proposes a new date and time;
  // invitees answer yes or no and are told if it overlaps something on their own calendar (never
  // what); the organiser applies one and the event moves.
  import { onMount } from 'svelte';
  import { ApiError, type Api, type CalendarProposal, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { fromInput } from './rules';
  import { everyDateStart, sameLength, standing, timeText } from './proposals';

  let { api, groupId, eventId, me, canEdit, occurrence, allDay, start, end, revision, onapplied }: {
    api: Api;
    groupId: string;
    eventId: string;
    me: string;
    canEdit: boolean;
    /** The date being looked at, for a repeating event. */
    occurrence: string | null;
    allDay: boolean;
    start: string;
    end: string;
    revision: number;
    onapplied: () => void;
  } = $props();

  let list = $state<CalendarProposal[]>([]);
  let invited = $state(false);
  let members = $state<Member[]>([]);
  let when = $state('');
  let everyDate = $state(false);
  let newTime = $state('');
  let busy = $state(false);
  let error = $state('');

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';

  async function load() {
    try {
      list = (await api.eventProposals(groupId, eventId)).proposals;
    } catch {
      list = [];
    }
  }
  onMount(async () => {
    await load();
    try {
      invited = (await api.eventInvites(groupId, eventId)).invites.some((i) => i.member === me);
    } catch {
      invited = false; // people who cannot see the list are not invitees
    }
    if (canEdit) void api.members(groupId).then((r) => (members = r.members)).catch(() => {});
  });

  async function run(f: () => Promise<unknown>, fail: string) {
    busy = true;
    error = '';
    try {
      await f();
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : fail;
    } finally {
      busy = false;
    }
  }
  const propose = () => {
    if (everyDate) {
      const st = everyDateStart(occurrence ?? '', newTime);
      if (!st) {
        error = 'Choose the new time first.';
        return;
      }
      const e = sameLength(start, end, st);
      return run(async () => {
        await api.proposeEventTime(groupId, eventId, { start: st, ...(e ? { end: e } : {}), occurrenceKey: occurrence!, allDates: true });
        newTime = '';
      }, 'Could not propose that time.');
    }
    if (!when) {
      error = 'Choose the new date and time first.';
      return;
    }
    const s = fromInput(when, allDay);
    const e = allDay ? '' : sameLength(start, end, s);
    return run(async () => {
      await api.proposeEventTime(groupId, eventId, { start: s, ...(e ? { end: e } : {}), ...(occurrence ? { occurrenceKey: occurrence } : {}) });
      when = '';
    }, 'Could not propose that time.');
  };
  const vote = (id: string, v: 'yes' | 'no') => run(() => api.voteOnProposal(groupId, id, v), 'Could not save your answer.');
  const withdraw = (id: string) => run(() => api.withdrawProposal(groupId, id), 'Could not withdraw that time.');
  async function apply(id: string) {
    busy = true;
    error = '';
    try {
      await api.applyProposal(groupId, id, { baseRevision: revision, changeId: newChangeId() });
      onapplied();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not move the event.';
    } finally {
      busy = false;
    }
  }
</script>

{#if canEdit || list.length > 0}
  <fieldset class="props">
    <legend>Other times</legend>
    {#each list as p (p.id)}
      <div class="one">
        <strong>{timeText(p.start, p.end)}</strong>{#if p.allDates}<span class="quiet"> Every date, at this time of day</span>{/if}
        <span class="quiet">{standing({ yes: p.yesCount, no: p.noCount, myVote: p.myVote, myClash: p.myClash })}</span>
        {#if p.votes && p.votes.length > 0}
          <ul>
            {#each p.votes as v (v.memberId)}<li>{nameOf(v.memberId)}: {v.vote}{v.clash ? ', overlaps something of theirs' : ''}</li>{/each}
          </ul>
        {/if}
        <div class="row">
          {#if invited}
            <Button variant="secondary" {busy} onclick={() => vote(p.id, 'yes')}>Works for me</Button>
            <Button variant="secondary" {busy} onclick={() => vote(p.id, 'no')}>Does not work</Button>
          {/if}
          {#if canEdit}
            <Button {busy} onclick={() => apply(p.id)}>Move the event here</Button>
          {/if}
          {#if canEdit || p.proposedBy === me}
            <Button variant="secondary" {busy} onclick={() => withdraw(p.id)}>Withdraw</Button>
          {/if}
        </div>
      </div>
    {/each}
    {#if canEdit}
      {#if occurrence && !allDay}
        <label class="check"><input type="checkbox" bind:checked={everyDate} /> Change the time of every date</label>
      {/if}
      {#if everyDate}
        <label>New time for every date
          <input type="time" bind:value={newTime} />
        </label>
      {:else}
        <label>Propose another {allDay ? 'date' : 'date and time'}
          <input type={allDay ? 'date' : 'datetime-local'} bind:value={when} />
        </label>
      {/if}
      <div class="row"><Button variant="secondary" {busy} onclick={propose}>Propose this time</Button></div>
    {/if}
    {#if error}<Banner kind="error">{error}</Banner>{/if}
  </fieldset>
{/if}

<style>
  .props { border: 1px solid var(--c-line); border-radius: var(--r-field); display: grid; gap: var(--s3); padding: var(--s3); }
  .one { display: grid; gap: var(--s2); }
  label { display: grid; gap: var(--s1); }
  .check { display: flex; align-items: center; gap: var(--s2); }
  input { min-height: var(--control-min); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s3); background: var(--c-surface); color: var(--c-text); font: inherit; }
  ul { margin: 0; padding-left: var(--s4); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .quiet { color: var(--c-muted); }
</style>
