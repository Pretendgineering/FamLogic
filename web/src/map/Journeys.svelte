<script lang="ts">
  // Journeys: "I'm leaving now" with a destination, the people told and my own estimate;
  // my active journeys; journeys coming to me; saved trips. A recipient is told that I left,
  // my ETA, or both, as separate choices, and never sees where I am.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type IncomingJourney, type Journey, type Member, type Place, type SavedJourney } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { choiceGrants, choiceOf, etaWords, recipientChoices, type RecipientChoice } from './journeyWords';

  let { api, group, members, places, refresh = 0 }: { api: Api; group: GroupMembership; members: Member[]; places: Place[]; refresh?: number } = $props();

  let mine = $state<Journey[]>([]);
  let incoming = $state<IncomingJourney[]>([]);
  let saved = $state<SavedJourney[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let note = $state('');
  let busy = $state('');

  let placeId = $state('');
  let destination = $state('');
  let minutes = $state('');
  let nearM = $state('0');
  let tripName = $state('');
  let choices = $state<Record<string, RecipientChoice>>({});
  let newEta = $state<Record<string, string>>({});

  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));
  const name = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const ready = $derived(placeId !== '' || destination.trim() !== '');
  const now = () => new Date();

  async function load() {
    try {
      [mine, incoming, saved] = await Promise.all([
        api.myJourneys(group.groupId).then((r) => r.journeys),
        api.incomingJourneys(group.groupId).then((r) => r.journeys),
        api.savedJourneys(group.groupId).then((r) => r.journeys),
      ]);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load journeys.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  let seen = 0;
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  function recipients() {
    return others
      .map((m) => ({ member: m.membershipId, ...choiceGrants(choices[m.membershipId] ?? 'none') }))
      .filter((r) => r.departure || r.eta);
  }
  const body = () => ({
    destination: placeId ? undefined : destination.trim(),
    placeId: placeId || undefined,
    recipients: recipients(),
    minutes: Number(minutes) > 0 ? Number(minutes) : 0,
    proximityM: placeId ? Number(nearM) : 0,
  });

  async function act(key: string, fn: () => Promise<unknown>, done = '') {
    busy = key;
    note = '';
    try {
      await fn();
      note = done;
      error = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not do that.';
    } finally {
      busy = '';
    }
  }
  async function start() {
    await act('start', async () => {
      await api.startJourney(group.groupId, body());
      destination = '';
      placeId = '';
      minutes = '';
    }, 'You are on your way.');
  }
  const saveTrip = () => act('save', async () => {
    await api.saveJourney(group.groupId, { name: tripName.trim(), ...body() });
    tripName = '';
  }, 'Trip saved.');
</script>

<Card title="Journeys">
  <section class="journeys" aria-label="Journeys">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}

    <h3>Leaving now</h3>
    <label class="f">Where to
      <select bind:value={placeId}>
        <option value="">Type a name</option>
        {#each places as pl (pl.id)}<option value={pl.id}>{pl.name}</option>{/each}
      </select>
    </label>
    {#if placeId === ''}<label class="f">Destination <input bind:value={destination} maxlength="120" /></label>{/if}
    {#if placeId !== ''}
      <label class="f">Tell people with my ETA when I am nearly there
        <select bind:value={nearM}>
          <option value="0">No</option>
          <option value="250">Within about 250 m</option>
          <option value="500">Within about 500 m</option>
          <option value="1000">Within about 1 km</option>
        </select>
      </label>
    {/if}
    <label class="f">My estimate in minutes, if I know <input inputmode="numeric" bind:value={minutes} /></label>
    {#if others.length > 0}
      <fieldset>
        <legend>Who is told</legend>
        {#each others as m (m.membershipId)}
          <label class="f">{m.displayName}
            <select bind:value={choices[m.membershipId]}>
              {#each recipientChoices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
            </select>
          </label>
        {/each}
        <p class="quiet">Nobody you tell here ever sees where you are.</p>
      </fieldset>
    {/if}
    <div class="acts"><Button disabled={!ready || busy === 'start'} onclick={() => void start()}>I am leaving now</Button></div>
    <label class="f">Name this trip to save it <input bind:value={tripName} maxlength="120" /></label>
    <div class="acts"><Button variant="secondary" disabled={!ready || tripName.trim() === '' || busy === 'save'} onclick={() => void saveTrip()}>Save trip</Button></div>

    <h3>My journeys</h3>
    {#if loaded && mine.length === 0}
      <EmptyState what="No journeys under way." />
    {:else}
      <ul class="plain">
        {#each mine as j (j.id)}
          <li class="card">
            <strong>{j.destination}</strong>
            <span class="quiet">{etaWords(j.etaAt, j.etaState, now())}. {j.recipients.length === 0 ? 'Nobody is told.' : `Told: ${j.recipients.map((r) => `${name(r.member)} (${choiceOf(r.departure, r.eta) === 'both' ? 'left and ETA' : r.eta ? 'ETA' : 'left'})`).join(', ')}.`}</span>
            <label class="f">New estimate in minutes <input inputmode="numeric" bind:value={newEta[j.id]} /></label>
            <div class="acts">
              <Button variant="secondary" disabled={!(Number(newEta[j.id]) > 0) || busy === 'eta' + j.id} onclick={() => void act('eta' + j.id, () => api.journeyEta(group.groupId, j.id, Number(newEta[j.id])), 'Estimate updated.')}>Update estimate for {j.destination}</Button>
              <Button onclick={() => void act('arr' + j.id, () => api.arriveJourney(group.groupId, j.id), 'Arrived.')}>I got to {j.destination}</Button>
              <Button variant="secondary" onclick={() => void act('can' + j.id, () => api.cancelJourney(group.groupId, j.id), 'Journey cancelled.')}>Cancel journey to {j.destination}</Button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}

    <h3>Coming to me</h3>
    {#if loaded && incoming.length === 0}
      <EmptyState what="No journeys coming to you." />
    {:else}
      <ul class="plain">
        {#each incoming as j (j.id)}
          <li><strong>{j.traveller}</strong> is going to {j.destination}. <span class="quiet">{etaWords(j.etaAt, j.etaState, now())}{j.nearAt ? '. Nearly there.' : ''}</span></li>
        {/each}
      </ul>
    {/if}

    <h3>Saved trips</h3>
    {#if loaded && saved.length === 0}
      <EmptyState what="No saved trips yet." />
    {:else}
      <ul class="plain">
        {#each saved as t (t.id)}
          <li class="row">
            <span><strong>{t.name}</strong> <span class="quiet">to {t.destination}</span></span>
            <span class="acts">
              <Button disabled={busy === 'go' + t.id} onclick={() => void act('go' + t.id, () => api.startSavedJourney(group.groupId, t.id), 'You are on your way.')}>Start {t.name}</Button>
              <Button variant="secondary" onclick={() => void act('rm' + t.id, () => api.removeSavedJourney(group.groupId, t.id), 'Trip removed.')}>Remove {t.name}</Button>
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</Card>

<style>
  .journeys { display: grid; gap: var(--s3); min-width: 0; }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s3); }
  .card { display: grid; gap: var(--s2); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input, .f select { min-height: var(--control-min); min-width: 0; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
</style>
