<script lang="ts">
  // Safety: check in, who I tell, and arrival windows. Sent and acknowledged are shown apart: sent
  // means handed to the notification outbox, never delivered or seen. Practice sends nothing. This does
  // not contact emergency services, and the screen says so.
  import { onDestroy, onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type SafetyAlert, type SafetyContact, type SafetyNudge, type SafetyPlan, type SafetyRide, type SafetySos, type Contact } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Tabs from '../ui/Tabs.svelte';
  import EmergencyCard from './EmergencyCard.svelte';
  import SafeJourney from './SafeJourney.svelte';
  import { alertLine, dayNames, minutesToTime, nudgeLabels, nudgeLine, positionLine, callLinkFor, directionsHref, rideAnswerLine, sosRecipientLine, timeToMinutes } from './words';
  import { positionBody } from './position';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  // SOS and check-in come first; the rest is split by what it is for.
  let tab = $state('now');
  const tabs = [
    { id: 'now', label: 'Now' },
    { id: 'watch', label: 'Watch over me' },
    { id: 'people', label: 'People' },
    { id: 'nudges', label: 'Nudges and lifts' },
  ];
  let members = $state<Member[]>([]);
  let contacts = $state<SafetyContact[]>([]);
  let alerts = $state<SafetyAlert[]>([]);
  let plans = $state<SafetyPlan[]>([]);
  let nudges = $state<SafetyNudge[]>([]);
  let rides = $state<SafetyRide[]>([]);
  let sosList = $state<SafetySos[]>([]);
  // Contact cards, only to find a phone number for someone who sent an SOS. If I cannot read any, there is no Call button.
  let cards = $state<Contact[]>([]);
  let counting = $state(0);
  let timer: ReturnType<typeof setInterval> | undefined;
  let sosPractice = $state(false);
  let sosEta = $state<Record<string, string>>({});
  let sosShare = $state<Record<string, boolean>>({});
  let nudgeTo = $state('');
  let rideNote = $state('');
  let rideTo = $state<string[]>([]);
  let etaFor = $state<Record<string, string>>({});
  let loaded = $state(false);
  let error = $state('');
  let note = $state('');
  let busy = $state('');

  let checkNote = $state('');
  let practice = $state(false);
  let roles = $state<Record<string, string>>({});

  let label = $state('');
  let subject = $state('');
  let days = $state<number[]>([1, 2, 3, 4, 5]);
  let start = $state('15:00');
  let end = $state('16:00');
  let grace = $state('15');
  let escalate = $state('0');
  let planPractice = $state(false);
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));
  const name = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';

  async function load() {
    try {
      const [m, c, a, p, n, r, so] = await Promise.all([api.members(group.groupId), api.safetyContacts(group.groupId), api.safetyAlerts(group.groupId), api.safetyPlans(group.groupId), api.safetyNudges(group.groupId), api.safetyRides(group.groupId), api.safetySos(group.groupId)]);
      members = m.members;
      contacts = c.contacts;
      alerts = a.alerts;
      plans = p.plans;
      nudges = n.nudges;
      rides = r.rides;
      sosList = so.sos;
      cards = (await api.contacts(group.groupId).catch(() => ({ contacts: [] as Contact[] }))).contacts;
      roles = Object.fromEntries(contacts.map((x) => [x.membershipId, x.role]));
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load Safety.';
    }
    loaded = true;
  }
  onMount(() => void load());
  onDestroy(() => {
    clearInterval(timer);
    clearInterval(holdTimer);
  });

  // Two deliberate steps, as the style guide and spec 06I ask: the button is held (never tapped) to start,
  // then a short cancel countdown runs, and nothing is sent until it reaches zero. Someone using a keyboard or
  // a screen reader, or who cannot hold a button down, presses Enter or Space instead, which starts the same
  // countdown with its Cancel button.
  const HOLD_MS = 1200;
  let held = $state(0);
  let holdTimer: ReturnType<typeof setInterval> | undefined;
  let holdStart = 0;
  function holdBegin(e: PointerEvent) {
    if (e.pointerType === 'mouse' && e.button !== 0) return;
    // Keep the press even if a finger drifts a little or the page shifts under it; only lifting ends it.
    try {
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    } catch {
      /* a browser without pointer capture still works, it just ends if the pointer leaves */
    }
    holdStart = Date.now();
    held = 1;
    clearInterval(holdTimer);
    holdTimer = setInterval(() => {
      held = Math.min(100, Math.round(((Date.now() - holdStart) / HOLD_MS) * 100));
      if (held >= 100) {
        clearInterval(holdTimer);
        held = 0;
        beginSos();
      }
    }, 50);
  }
  function holdEnd() {
    clearInterval(holdTimer);
    held = 0;
  }
  // A mouse or touch click has a position; Enter, Space and a screen reader's activate do not (detail is 0).
  function sosClick(e: MouseEvent) {
    if (e.detail === 0) beginSos();
  }
  function beginSos() {
    counting = 5;
    clearInterval(timer);
    timer = setInterval(() => {
      counting -= 1;
      if (counting <= 0) {
        clearInterval(timer);
        counting = 0;
        void act('sos', async () => api.startSafetySos(group.groupId, checkNote.trim(), sosPractice, sosPractice ? undefined : await positionBody()), sosPractice ? 'Practice SOS: nothing was sent.' : 'SOS sent.');
      }
    }, 1000);
  }
  // While my own SOS is active, the device's newest reading goes with it every minute. The server keeps only a
  // reading from outside my private zones, and it ends when the SOS ends.
  const mineActive = $derived(sosList.find((x) => x.state === 'active' && !x.practice && x.subjectId === group.membershipId));
  $effect(() => {
    const id = mineActive?.id;
    if (!id) return;
    const send = async () => {
      const where = await positionBody();
      if (where) await api.shareSafetySosPosition(group.groupId, id, where).catch(() => undefined);
    };
    void send();
    const every = setInterval(() => void send(), 60000);
    return () => clearInterval(every);
  });
  function cancelSos() {
    clearInterval(timer);
    counting = 0;
    note = 'Cancelled. Nothing was sent.';
  }
  $effect(() => {
    refresh;
    if (loaded) void load();
  });

  async function act(key: string, fn: () => Promise<unknown>, done: string) {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      if (done) note = done;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  const checkIn = (kind: 'safe' | 'arrived') =>
    act(kind, async () => {
      const c = await api.safetyCheckIn(group.groupId, { kind, note: checkNote.trim(), practice });
      checkNote = '';
      note = c.alertId ? (practice ? 'Practice only: nothing was sent.' : 'Checked in. Your contacts were sent a notice.') : 'Checked in. You have no contacts chosen, so nobody was told.';
    }, '').then(() => undefined);

  const saveContacts = () =>
    act('contacts', () => api.setSafetyContacts(group.groupId, { contacts: Object.entries(roles).filter(([, r]) => r !== '').map(([membershipId, role]) => ({ membershipId, role: role as 'primary' | 'escalation' })) }), 'Contacts saved.');

  function toggleDay(d: number, on: boolean) {
    days = on ? [...days, d].sort() : days.filter((x) => x !== d);
  }

  function addPlan() {
    const s = timeToMinutes(start);
    const e = timeToMinutes(end);
    if (label.trim() === '' || s === undefined || e === undefined || e <= s || days.length === 0) {
      error = 'Give it a name, at least one day, and an end time after the start.';
      return;
    }
    void act('plan', async () => {
      await api.addSafetyPlan(group.groupId, { subject: subject || undefined, label: label.trim(), days, startMin: s, endMin: e, zone, graceMin: Number(grace), escalateMin: Number(escalate), practice: planPractice });
      label = '';
    }, 'Arrival window added.');
  }
</script>

<section class="safety" aria-label="Safety">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if note}<Banner kind="info">{note}</Banner>{/if}

  <Tabs {tabs} bind:selected={tab} />

  {#if tab === 'now'}
  <Card title="SOS">
    <div class="stack">
      <p class="quiet">Tells everyone you chose, at once, even if they have quiet hours on. It does not contact emergency services. If this device can tell where you are, your latest position from outside your private places goes with it, and it stops when the SOS ends. If you need help right now, call emergency services yourself.</p>
      {#if counting > 0}
        <p role="status" class="count">Sending in {counting}. Press Cancel to stop it.</p>
        <div class="acts"><Button variant="secondary" onclick={cancelSos}>Cancel</Button></div>
      {:else}
        <label class="check"><input type="checkbox" bind:checked={sosPractice} /> Practice SOS: send nothing</label>
        <div class="acts">
          <button class="sos" type="button" style:--held="{held}%" onpointerdown={holdBegin} onpointerup={holdEnd} onpointercancel={holdEnd} onlostpointercapture={holdEnd} oncontextmenu={(e) => e.preventDefault()} onclick={sosClick} aria-describedby="sos-how">{held > 0 ? 'Keep holding' : 'Hold for SOS'}</button>
        </div>
        <p id="sos-how" class="quiet">Press and hold the button until it fills. With a keyboard or a screen reader, press Enter or Space. Either way you get a few seconds to cancel.</p>
      {/if}
      {#if contacts.length === 0}<p class="quiet">Nobody is chosen under Who I tell, so an SOS would reach nobody.</p>{/if}
      <ul class="plain">
        {#each sosList as x (x.id)}
          <li>
            <strong>{x.subjectId === group.membershipId ? 'Your SOS' : `SOS from ${x.subject}`}</strong>{x.practice ? ' (practice)' : ''}{x.state === 'resolved' ? ' (ended)' : ''}{x.note ? `: ${x.note}` : ''}
            <ul class="plain sub">
              {#each x.recipients as r (r.membershipId)}<li>{sosRecipientLine(r)}</li>{/each}
              {#if x.position && x.state === 'active'}<li>{positionLine(x.position)}</li>{/if}
              {#if x.state === 'active' && x.subjectId === group.membershipId && x.recipients.length === 0}<li>Nobody was told.</li>{/if}
            </ul>
            {#if x.state === 'active' && x.subjectId === group.membershipId}
              <div class="acts">
                <Button busy={busy === `ok${x.id}`} onclick={() => void act(`ok${x.id}`, () => api.resolveSafetySos(group.groupId, x.id), 'Ended. Your contacts were told.')}>I am OK</Button>
                <Button variant="secondary" busy={busy === 'sos'} onclick={() => void act('sos', () => api.startSafetySos(group.groupId, checkNote.trim(), x.practice), 'Sent again to anyone who has not answered.')}>Send again</Button>
              </div>
            {:else if x.state === 'active'}
              <div class="acts">
                {#if callLinkFor(cards, x.subjectId) !== ''}
                  <Button variant="secondary" onclick={() => window.location.assign(callLinkFor(cards, x.subjectId))}>Call {x.subject}</Button>
                {/if}
                {#if x.position}
                  <Button variant="secondary" onclick={() => window.location.assign(directionsHref(x.position!))}>Directions to {x.subject}</Button>
                {/if}
                <Button variant="secondary" busy={busy === `se${x.id}`} onclick={() => void act(`se${x.id}`, () => api.respondSafetySos(group.groupId, x.id, 'seen', 0), 'Marked as seen.')}>I have seen it</Button>
                <label class="f">Minutes until you get there <input inputmode="numeric" bind:value={sosEta[x.id]} /></label>
                <label class="check"><input type="checkbox" bind:checked={sosShare[x.id]} /> Show {x.subject} roughly how far away I am for the next 90 minutes (only if I am sharing my position with them)</label>
                <Button busy={busy === `om${x.id}`} onclick={() => void act(`om${x.id}`, () => api.respondSafetySos(group.groupId, x.id, 'on_my_way', Number(sosEta[x.id] ?? 0), sosShare[x.id] === true), 'Answered.')}>On my way</Button>
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  </Card>

  <Card title="Check in">
    <div class="stack">
      <p class="quiet">This tells the people you chose. FamLogic does not contact emergency services; call them yourself if you need them.</p>
      <label class="f">A note, if you like <input bind:value={checkNote} maxlength="200" /></label>
      <label class="check"><input type="checkbox" bind:checked={practice} /> Practice only: send nothing</label>
      <div class="acts">
        <Button busy={busy === 'safe'} onclick={() => void checkIn('safe')}>I am safe</Button>
        <Button variant="secondary" busy={busy === 'arrived'} onclick={() => void checkIn('arrived')}>I have arrived</Button>
      </div>
    </div>
  </Card>

  <Card title="Alerts">
    <div class="stack">
      {#if loaded && alerts.length === 0}
        <EmptyState what="No alerts yet." />
      {:else}
        <ul class="plain">
          {#each alerts as a (a.id)}
            <li>
              <strong>{alertLine(a, name(group.membershipId))}</strong>{a.practice ? ' (practice)' : ''}
              <ul class="plain sub">
                {#each a.recipients as r (r.membershipId)}
                  <li class="row">
                    <span>{r.name}: <span class="quiet">{r.state === 'simulated' ? 'Would have been sent' : r.state === 'failed' ? 'Could not be sent' : 'Sent'}{r.acknowledgedAt ? ', seen' : ', not yet seen'}</span></span>
                    {#if r.membershipId === group.membershipId && !r.acknowledgedAt}
                      <Button variant="secondary" busy={busy === `ack${a.id}`} onclick={() => void act(`ack${a.id}`, () => api.acknowledgeSafetyAlert(group.groupId, a.id), 'Marked as seen.')}>I have seen this</Button>
                    {/if}
                  </li>
                {/each}
              </ul>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </Card>

  {:else if tab === 'watch'}
  <Card title="Arrival windows">
    <div class="stack">
      {#if loaded && plans.length === 0}
        <EmptyState what="No arrival windows yet." />
      {:else}
        <ul class="plain">
          {#each plans as p (p.id)}
            <li class="row">
              <span>
                <strong>{p.label}</strong> for {p.subject}
                <span class="quiet">{p.days.map((d) => dayNames[d]).join(', ')}, {minutesToTime(p.startMin)} to {minutesToTime(p.endMin)}{p.practice ? ', practice' : ''}{p.today ? `. Today: ${p.today}` : ''}</span>
              </span>
              {#if p.setById === group.membershipId}
                <Button variant="secondary" busy={busy === `rm${p.id}`} onclick={() => void act(`rm${p.id}`, () => api.removeSafetyPlan(group.groupId, p.id), 'Arrival window removed.')}>Remove {p.label}</Button>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
      <h3>Add an arrival window</h3>
      <label class="f">Name <input bind:value={label} maxlength="80" /></label>
      <label class="f">For
        <select bind:value={subject}>
          <option value="">Me</option>
          {#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
        </select>
      </label>
      <fieldset>
        <legend>Days</legend>
        {#each dayNames as dn, i}
          <label class="check"><input type="checkbox" checked={days.includes(i)} onchange={(e) => toggleDay(i, e.currentTarget.checked)} /> {dn}</label>
        {/each}
      </fieldset>
      <label class="f">From <input type="time" bind:value={start} /></label>
      <label class="f">Until <input type="time" bind:value={end} /></label>
      <label class="f">Extra minutes before anyone is told <input type="number" min="0" max="240" bind:value={grace} /></label>
      <label class="f">Minutes more before the second group is told, 0 for never <input type="number" min="0" max="720" bind:value={escalate} /></label>
      <label class="check"><input type="checkbox" bind:checked={planPractice} /> Practice only: send nothing</label>
      <div class="acts"><Button busy={busy === 'plan'} onclick={addPlan}>Add arrival window</Button></div>
    </div>
  </Card>

  <SafeJourney {api} {group} {members} />

  {:else if tab === 'people'}
  <Card title="Who I tell">
    <div class="stack">
      {#if others.length === 0}
        <EmptyState what="No other people in this group yet." />
      {:else}
        {#each others as m (m.membershipId)}
          <label class="f">{m.displayName}
            <select bind:value={roles[m.membershipId]}>
              <option value="">Not told</option>
              <option value="primary">Told first</option>
              <option value="escalation">Told only if nobody answers</option>
            </select>
          </label>
        {/each}
        <div class="acts"><Button busy={busy === 'contacts'} onclick={() => void saveContacts()}>Save contacts</Button></div>
        <p class="quiet" role="status">
          {contacts.length === 0 ? 'Nobody is chosen, so a check-in tells nobody.' : `A check-in tells ${contacts.filter((c) => c.role === 'primary').map((c) => c.name).join(', ') || 'nobody'}.`}
        </p>
      {/if}
    </div>
  </Card>

  <EmergencyCard {api} {group} {members} />

  {:else}
  <Card title="Nudges">
    <div class="stack">
      <label class="f">Send to
        <select bind:value={nudgeTo}>
          <option value="">Choose a person</option>
          {#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
        </select>
      </label>
      <div class="acts">
        {#each Object.entries(nudgeLabels) as [kind, text]}
          <Button variant="secondary" disabled={nudgeTo === ''} busy={busy === `n${kind}`} onclick={() => void act(`n${kind}`, () => api.sendSafetyNudge(group.groupId, nudgeTo, kind as SafetyNudge['kind']), 'Sent.')}>{text}</Button>
        {/each}
      </div>
      {#if loaded && nudges.length === 0}
        <EmptyState what="No nudges for you yet." />
      {:else}
        <ul class="plain">
          {#each nudges as n (n.id)}
            <li class="row">
              <span>{nudgeLine(n)}</span>
              {#if !n.seen}<Button variant="secondary" busy={busy === `s${n.id}`} onclick={() => void act(`s${n.id}`, () => api.seeSafetyNudge(group.groupId, n.id), '')}>Dismiss</Button>{/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </Card>

  <Card title="Pick me up">
    <div class="stack">
      <p class="quiet">Asks the people you choose for a lift. No position is sent: say where you are in the note. It ends by itself after 90 minutes.</p>
      <label class="f">Where, and anything else <input bind:value={rideNote} maxlength="200" /></label>
      <fieldset>
        <legend>Ask</legend>
        {#each others as m (m.membershipId)}
          <label class="check"><input type="checkbox" checked={rideTo.includes(m.membershipId)} onchange={(e) => (rideTo = e.currentTarget.checked ? [...rideTo, m.membershipId] : rideTo.filter((x) => x !== m.membershipId))} /> {m.displayName}</label>
        {/each}
      </fieldset>
      <div class="acts"><Button disabled={rideTo.length === 0} busy={busy === 'ride'} onclick={() => void act('ride', async () => { await api.requestSafetyRide(group.groupId, rideNote.trim(), rideTo); rideNote = ''; rideTo = []; }, 'Asked.')}>Ask for a lift</Button></div>
      {#if loaded && rides.length === 0}
        <EmptyState what="No lift requests yet." />
      {:else}
        <ul class="plain">
          {#each rides as r (r.id)}
            <li>
              <strong>{r.askerId === group.membershipId ? 'You asked' : `${r.asker} asks`} for a lift</strong>{r.note ? `: ${r.note}` : ''}
              <span class="quiet"> ({r.status === 'open' ? 'open' : r.status === 'done' ? 'picked up' : r.status === 'cancelled' ? 'cancelled' : 'ended'})</span>
              <ul class="plain sub">
                {#each r.answers as a (a.membershipId)}<li>{rideAnswerLine(a)}</li>{/each}
              </ul>
              {#if r.status === 'open' && r.askerId === group.membershipId}
                <div class="acts">
                  <Button variant="secondary" busy={busy === `d${r.id}`} onclick={() => void act(`d${r.id}`, () => api.endSafetyRide(group.groupId, r.id, true), 'Marked as picked up.')}>I was picked up</Button>
                  <Button variant="secondary" busy={busy === `c${r.id}`} onclick={() => void act(`c${r.id}`, () => api.endSafetyRide(group.groupId, r.id, false), 'Cancelled.')}>Cancel</Button>
                </div>
              {:else if r.status === 'open'}
                <div class="acts">
                  <label class="f">Minutes until you get there <input inputmode="numeric" bind:value={etaFor[r.id]} /></label>
                  <Button busy={busy === `w${r.id}`} onclick={() => void act(`w${r.id}`, () => api.answerSafetyRide(group.groupId, r.id, 'on_my_way', Number(etaFor[r.id] ?? 0)), 'Answered.')}>On my way</Button>
                  <Button variant="secondary" busy={busy === `x${r.id}`} onclick={() => void act(`x${r.id}`, () => api.answerSafetyRide(group.groupId, r.id, 'cannot', 0), 'Answered.')}>I cannot</Button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </Card>
  {/if}
</section>

<style>
  .safety { display: grid; gap: var(--s3); min-width: 0; }
  .stack { display: grid; gap: var(--s3); min-width: 0; }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s3); }
  .plain.sub { margin-top: var(--s2); gap: var(--s2); padding-left: var(--s3); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input, .f select { min-height: var(--control-min); min-width: 0; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; align-items: end; }
  .count { font-weight: bold; }
  .sos { --held: 0%; touch-action: none; user-select: none; -webkit-user-select: none; -webkit-touch-callout: none; background-image: linear-gradient(to right, rgb(0 0 0 / 0.28) var(--held), transparent var(--held)); min-height: 64px; min-width: 64px; padding: var(--s3) var(--s5); font: inherit; font-weight: bold; font-size: var(--font-card); border: 0; border-radius: var(--r-field); background: var(--c-sos); color: var(--c-on-sos); cursor: pointer; }
  .sos:focus-visible { outline: 3px solid var(--c-text); outline-offset: 2px; }
</style>
