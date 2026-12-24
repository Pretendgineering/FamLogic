<script lang="ts">
  // The invitation part of the event editor (06Q): the organiser chooses who is
  // invited and whether each is required, and sees how they answered; an invited
  // person answers for themselves. Invite is separate from who the event is shared
  // with, though an invitee can always open the event.
  import { onMount } from 'svelte';
  import { Api, ApiError, type CalendarInvite, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { answerByText, answerFor, fromLocalInput, responseLabel, responses, summary, toLocalInput, type Response } from './rsvp';

  let { api, groupId, eventId, me, owner, canEdit, occurrence }: {
    api: Api;
    groupId: string;
    eventId: string;
    me: string;
    owner: string;
    canEdit: boolean;
    /** The date being looked at, for a repeating event. */
    occurrence: string | null;
  } = $props();

  let members = $state<Member[]>([]);
  let list = $state<CalendarInvite[]>([]);
  let picked = $state<Record<string, { on: boolean; required: boolean }>>({});
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let saved = $state('');
  let guests = $state(0);
  let thisDateOnly = $state(false);
  let dueAt = $state<string | undefined>(undefined);
  let dueInput = $state('');

  const mine = $derived(list.find((i) => i.member === me));
  const inviteOf = (id: string) => list.find((i) => i.member === id);
  const candidates = $derived(members.filter((m) => m.membershipId !== owner));

  function fill(l: CalendarInvite[]) {
    list = l;
    picked = Object.fromEntries(l.map((i) => [i.member, { on: true, required: i.required }]));
    const m = l.find((i) => i.member === me);
    if (m) guests = answerFor(m, occurrence).guests;
  }

  onMount(async () => {
    try {
      members = (await api.members(groupId)).members;
      fill((await api.eventInvites(groupId, eventId)).invites);
      dueAt = (await api.eventRsvpBy(groupId, eventId)).dueAt;
      dueInput = toLocalInput(dueAt);
    } catch (e) {
      // People who cannot see the list simply get no invitation section.
      if (!(e instanceof ApiError && (e.status === 403 || e.status === 404))) error = e instanceof ApiError ? e.message : 'Could not load the invitations.';
    } finally {
      loading = false;
    }
  });

  async function saveDue() {
    busy = true;
    error = saved = '';
    try {
      dueAt = (await api.setEventRsvpBy(groupId, eventId, fromLocalInput(dueInput))).dueAt;
      dueInput = toLocalInput(dueAt);
      saved = dueAt ? 'Deadline saved.' : 'Deadline removed.';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the deadline.';
    } finally {
      busy = false;
    }
  }
  async function saveList() {
    busy = true;
    error = saved = '';
    try {
      const invites = Object.entries(picked)
        .filter(([, v]) => v.on)
        .map(([member, v]) => ({ member, required: v.required }));
      fill((await api.setEventInvites(groupId, eventId, invites)).invites);
      saved = 'Invitations saved.';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the invitations.';
    } finally {
      busy = false;
    }
  }
  async function answer(response: Response) {
    busy = true;
    error = saved = '';
    try {
      await api.answerInvite(groupId, eventId, { response, guests, ...(occurrence && thisDateOnly ? { occurrence } : {}) });
      fill((await api.eventInvites(groupId, eventId)).invites);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save your answer.';
    } finally {
      busy = false;
    }
  }
  const current = $derived(mine ? answerFor(mine, occurrence && thisDateOnly ? occurrence : null).response : 'awaiting');
</script>

{#if !loading && (canEdit || mine)}
  <fieldset class="inv">
    <legend>Invitations</legend>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if dueAt && !canEdit}<p class="quiet">{answerByText(dueAt)}</p>{/if}
    {#if mine}
      <p class="me">You are invited{mine.required ? ' and are needed there' : ''}. Your answer: <strong>{responseLabel(current)}</strong></p>
      <div class="row">
        {#each responses as r (r.id)}
          <Button variant={current === r.id ? 'primary' : 'secondary'} {busy} onclick={() => answer(r.id)}>{r.label}</Button>
        {/each}
      </div>
      <label class="n">Extra guests<input type="number" min="0" max="20" bind:value={guests} /></label>
      {#if occurrence}<label class="c check"><input type="checkbox" bind:checked={thisDateOnly} /> Answer for this date only</label>{/if}
    {/if}
    {#if canEdit}
      <p class="sum">{list.length === 0 ? 'Nobody is invited yet.' : summary(list, occurrence)}</p>
      <ul>
        {#each candidates as m (m.membershipId)}
          <li>
            <label class="c"><input class="tick" type="checkbox" checked={picked[m.membershipId]?.on ?? false} onchange={(e) => (picked[m.membershipId] = { on: e.currentTarget.checked, required: picked[m.membershipId]?.required ?? false })} /> {m.displayName}</label>
            {#if picked[m.membershipId]?.on}
              <label class="c"><input class="tick" type="checkbox" checked={picked[m.membershipId].required} onchange={(e) => (picked[m.membershipId].required = e.currentTarget.checked)} /> Needed</label>
              {#if inviteOf(m.membershipId)}<span class="quiet">{responseLabel(answerFor(inviteOf(m.membershipId)!, occurrence).response)}</span>{/if}
            {/if}
          </li>
        {/each}
      </ul>
      <label class="n">Answer by (optional)<input type="datetime-local" bind:value={dueInput} /></label>
      <Button variant="secondary" {busy} onclick={saveDue}>{dueInput ? 'Save deadline' : 'No deadline'}</Button>
      <Button variant="secondary" {busy} onclick={saveList}>Save invitations</Button>
      {#if saved}<span class="quiet" role="status">{saved}</span>{/if}
      <p class="quiet">Invited people can open this event but not the rest of its calendar. Who it is shared with is set separately.</p>
    {/if}
  </fieldset>
{/if}

<style>
  .inv {
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    display: flex;
    flex-direction: column;
    gap: var(--s2);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: var(--s1);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s3);
  }
  .c {
    display: inline-flex;
    align-items: center;
    gap: var(--s2);
    min-height: var(--control-min);
  }
  .n {
    display: flex;
    align-items: center;
    gap: var(--s2);
  }
  .n input {
    width: 5rem;
    min-height: var(--control-min);
  }
  input[type='checkbox'] {
    accent-color: var(--c-accent);
  }
  .me,
  .sum {
    margin: 0;
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
    margin: 0;
  }
</style>
