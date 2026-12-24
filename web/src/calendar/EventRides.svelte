<script lang="ts">
  // Who is driving (06Q): a drop-off and a pickup, each with a driver, a request
  // waiting on someone, and a record of offers and handovers. Seeing a driver
  // gives no access to where they are. The server decides what each person may do.
  import { onMount } from 'svelte';
  import { Api, ApiError, type CalendarRide, type CalendarRides, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { legs, rideFor, ridePrompts, rideText, type Leg } from './rides';

  let { api, groupId, eventId, me, canEdit, occurrence }: { api: Api; groupId: string; eventId: string; me: string; canEdit: boolean; occurrence: string | null } = $props();

  let members = $state<Member[]>([]);
  let data = $state<CalendarRides>({ rides: [], log: [] });
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let thisDateOnly = $state(false);
  let chosen = $state<Record<string, string>>({});

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const date = $derived(occurrence && thisDateOnly ? occurrence : '');
  const others = $derived(members.filter((m) => m.membershipId !== me));

  onMount(async () => {
    try {
      members = (await api.members(groupId)).members;
      data = await api.eventRides(groupId, eventId);
    } catch (e) {
      if (!(e instanceof ApiError && (e.status === 403 || e.status === 404))) error = e instanceof ApiError ? e.message : 'Could not load who is driving.';
    } finally {
      loading = false;
    }
  });

  async function act(leg: Leg, action: 'offer' | 'ask' | 'swap' | 'accept' | 'decline' | 'step_down') {
    busy = true;
    error = '';
    try {
      const member = action === 'ask' || action === 'swap' ? chosen[leg] : undefined;
      if ((action === 'ask' || action === 'swap') && !member) {
        error = 'Choose who first.';
        return;
      }
      await api.changeRide(groupId, eventId, { leg, action, occurrence: date || undefined, member });
      data = await api.eventRides(groupId, eventId);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = false;
    }
  }

  const ride = (leg: Leg): CalendarRide | undefined => rideFor(data.rides, leg, date || occurrence);
  const view = $derived(legs.map((l) => { const r = ride(l.id); return { l, r, p: ridePrompts(r, me, canEdit) }; }));
  const kindWords: Record<string, string> = { offer: 'offered to drive', ask: 'asked', accept: 'accepted', decline: 'declined', swap: 'asked to hand over to', step_down: 'stepped down' };
  const logLine = (e: CalendarRides['log'][number]) => `${nameOf(e.actor)} ${kindWords[e.kind] ?? e.kind}${e.kind === 'ask' || e.kind === 'swap' ? ' ' + nameOf(e.to) : ''} (${legs.find((l) => l.id === e.leg)?.label.toLowerCase()})`;
</script>

{#if !loading}
  <fieldset class="rides">
    <legend>Who is driving</legend>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if occurrence}<label class="c check"><input type="checkbox" bind:checked={thisDateOnly} /> This date only</label>{/if}
    {#each view as { l, r, p } (l.id)}
      <div class="leg">
        <strong>{l.label}</strong>
        <span>{rideText(r, nameOf, me)}</span>
        <div class="row">
          {#if p.offer}<Button variant="secondary" {busy} onclick={() => act(l.id, 'offer')}>I will drive</Button>{/if}
          {#if p.answer}
            <Button variant="primary" {busy} onclick={() => act(l.id, 'accept')}>Yes, I will drive</Button>
            <Button variant="secondary" {busy} onclick={() => act(l.id, 'decline')}>No</Button>
          {/if}
          {#if p.stepDown}<Button variant="secondary" {busy} onclick={() => act(l.id, 'step_down')}>I cannot drive</Button>{/if}
        </div>
        {#if p.swap || p.ask}
          <div class="row">
            <select aria-label={`Who for ${l.label.toLowerCase()}`} bind:value={chosen[l.id]}>
              <option value="">Choose a person</option>
              {#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
            </select>
            {#if p.swap}<Button variant="secondary" {busy} onclick={() => act(l.id, 'swap')}>Hand over</Button>{:else}<Button variant="secondary" {busy} onclick={() => act(l.id, 'ask')}>Ask</Button>{/if}
          </div>
        {/if}
      </div>
    {/each}
    {#if data.log.length > 0}
      <details>
        <summary>Record</summary>
        <ul>{#each data.log as e (e.at + e.actor + e.kind + e.leg)}<li class="quiet">{logLine(e)}</li>{/each}</ul>
      </details>
    {/if}
    <p class="quiet">Seeing who is driving does not show anyone where they are.</p>
  </fieldset>
{/if}

<style>
  .rides { border: 1px solid var(--c-line); border-radius: var(--r-field); display: flex; flex-direction: column; gap: var(--s2); }
  .leg { display: grid; gap: var(--s1); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; }
  select { min-height: var(--control-min); }
  .c { display: flex; align-items: center; gap: var(--s1); min-height: var(--control-min); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
  ul { margin: 0; padding-left: var(--s4); }
</style>
