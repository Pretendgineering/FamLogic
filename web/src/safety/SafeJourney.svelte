<script lang="ts">
  // Safe Journey: a watched walk or trip with a duration, chosen watchers, optional check-ins, extensions
  // and a manual safe arrival. Nobody is shown as watching until they say so. A position is shared only when
  // the person chooses it for that journey, only with people who are watching, and only until it ends.
  // Emergency services are never contacted.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type SafeJourney } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import { journeyStateLine, positionLine, watchingLine } from './words';
  import { positionBody } from './position';

  let { api, group, members }: { api: Api; group: GroupMembership; members: Member[] } = $props();

  let journeys = $state<SafeJourney[]>([]);
  let destination = $state('');
  let placeId = $state('');
  let placeList = $state<{ id: string; name: string }[]>([]);
  let minutes = $state('30');
  let every = $state('0');
  let watchers = $state<string[]>([]);
  let practice = $state(false);
  let share = $state(false);
  let more = $state<Record<string, string>>({});
  let busy = $state('');
  let note = $state('');
  let error = $state('');

  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));
  const hasActive = $derived(journeys.some((j) => j.mine && j.state === 'active'));
  const hhmm = (iso: string) => (iso ? new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '');

  async function load() {
    try {
      journeys = (await api.safeJourneys(group.groupId)).journeys;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not load.';
    }
  }
  onMount(() => {
    void load();
    void api.places(group.groupId).then((l) => (placeList = l.places.map((p) => ({ id: p.id, name: p.name })))).catch(() => (placeList = []));
  });

  // A journey that shares sends the device's newest reading every minute while it is active.
  const sharing = $derived(journeys.find((j) => j.mine && j.state === 'active' && j.shareLocation));
  $effect(() => {
    const id = sharing?.id;
    if (!id) return;
    const send = async () => {
      const where = await positionBody();
      if (where) await api.shareSafeJourneyPosition(group.groupId, id, where).then((j) => (journeys = journeys.map((x) => (x.id === j.id ? j : x)))).catch(() => undefined);
    };
    void send();
    const every = setInterval(() => void send(), 60000);
    return () => clearInterval(every);
  });

  async function act(key: string, fn: () => Promise<unknown>, done: string) {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      note = done;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  const start = () =>
    act('start', () => api.startSafeJourney(group.groupId, { destination: destination.trim(), destinationPlaceId: placeId || undefined, durationMin: Number(minutes), checkInEveryMin: Number(every), watchers, practice, shareLocation: share && !practice }), practice ? 'Practice started. Nobody was asked.' : 'Started. Nobody is watching until they say so.');
</script>

<Card title="Safe Journey">
  <div class="stack">
    <p class="quiet">Ask people to watch while you get somewhere. It ends by itself, and if you have not arrived in time the people watching are warned. Where you are is shared only if you choose it below, and only with people who are watching. It never contacts emergency services.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}
    <ul class="plain">
      {#each journeys as j (j.id)}
        <li>
          <strong>{j.mine ? 'Your journey' : `${j.subject}'s journey`}</strong>{j.destination ? ` to ${j.destination}` : ''}{j.practice ? ' (practice)' : ''}: {journeyStateLine[j.state] ?? j.state}.{#if j.mine && j.state === 'active' && j.detectsArrival} Arriving there ends it by itself.{/if}
          {#if j.state === 'active'}Due by {hhmm(j.expiresAt)}.{/if}
          {#if j.position && j.state === 'active'} {positionLine(j.position)}{/if}
          {#if j.mine}
            {watchingLine(j)}
            {#if j.watchers.some((w) => w.state === 'requested')}<span class="quiet"> Not answered yet: {j.watchers.filter((w) => w.state === 'requested').map((w) => w.name).join(', ')}.</span>{/if}
            {#if j.state === 'active' || j.state === 'missed'}
              <div class="acts">
                <Button busy={busy === `a${j.id}`} onclick={() => void act(`a${j.id}`, () => api.safeJourneyAction(group.groupId, j.id, 'arrived'), 'Marked as arrived. Anyone watching was told.')}>Mark this journey as arrived</Button>
                {#if j.state === 'active'}
                  {#if j.checkInEveryMin > 0}<Button variant="secondary" busy={busy === `c${j.id}`} onclick={() => void act(`c${j.id}`, () => api.safeJourneyAction(group.groupId, j.id, 'checkin'), 'Checked in.')}>Check in</Button>{/if}
                  <label class="f">Add minutes <input inputmode="numeric" bind:value={more[j.id]} /></label>
                  <Button variant="secondary" busy={busy === `x${j.id}`} onclick={() => void act(`x${j.id}`, () => api.extendSafeJourney(group.groupId, j.id, Number(more[j.id] ?? 15)), 'Time added.')}>Add time</Button>
                  <Button variant="secondary" busy={busy === `e${j.id}`} onclick={() => void act(`e${j.id}`, () => api.safeJourneyAction(group.groupId, j.id, 'end'), 'Ended.')}>End without arriving</Button>
                {/if}
              </div>
            {/if}
          {:else if j.state === 'active' || j.state === 'missed'}
            {#if j.watchers.some((w) => w.state === 'requested')}
              <div class="acts"><Button busy={busy === `w${j.id}`} onclick={() => void act(`w${j.id}`, () => api.safeJourneyAction(group.groupId, j.id, 'watch'), 'You are watching. They were told.')}>I will watch</Button></div>
            {:else}<span class="quiet"> You are watching.</span>{/if}
          {/if}
        </li>
      {/each}
    </ul>
    {#if !hasActive}
      <label class="f">Where to, if you want to say <input bind:value={destination} maxlength="80" /></label>
      {#if placeList.length > 0}
        <label class="f">Or a saved place that ends this journey when I arrive
          <select bind:value={placeId}>
            <option value="">No place</option>
            {#each placeList as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
          </select>
        </label>
        {#if placeId}<p class="quiet">Arriving there ends the journey as arrived and tells the people watching, unless a private zone hides the place. You can still mark it arrived yourself.</p>{/if}
      {/if}
      <label class="f">How long, in minutes <input inputmode="numeric" bind:value={minutes} /></label>
      <label class="f">Check in every, in minutes (0 for none) <input inputmode="numeric" bind:value={every} /></label>
      <fieldset>
        <legend>Who to ask to watch</legend>
        {#each others as m (m.membershipId)}
          <label class="check"><input type="checkbox" checked={watchers.includes(m.membershipId)} onchange={(e) => (watchers = e.currentTarget.checked ? [...watchers, m.membershipId] : watchers.filter((x) => x !== m.membershipId))} /> {m.displayName}</label>
        {:else}
          <p class="quiet">Nobody else is in this group yet.</p>
        {/each}
      </fieldset>
      <label class="check"><input type="checkbox" bind:checked={share} disabled={practice} /> Share where I am with the people watching until this ends</label>
      <label class="check"><input type="checkbox" bind:checked={practice} /> Practice journey: ask nobody</label>
      <div class="acts"><Button busy={busy === 'start'} onclick={() => void start()}>Start a Safe Journey</Button></div>
    {/if}
  </div>
</Card>

<style>
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input { min-height: var(--control-min); min-width: 0; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; align-items: end; }
</style>
