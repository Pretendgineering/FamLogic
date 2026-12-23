<script lang="ts">
  // Safety: check in, who I tell, and arrival windows. Sent and acknowledged are shown apart: sent
  // means handed to the notification outbox, never delivered or seen. Practice sends nothing. This does
  // not contact emergency services, and the screen says so.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type SafetyAlert, type SafetyContact, type SafetyPlan } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { alertLine, dayNames, minutesToTime, timeToMinutes } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let members = $state<Member[]>([]);
  let contacts = $state<SafetyContact[]>([]);
  let alerts = $state<SafetyAlert[]>([]);
  let plans = $state<SafetyPlan[]>([]);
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
      const [m, c, a, p] = await Promise.all([api.members(group.groupId), api.safetyContacts(group.groupId), api.safetyAlerts(group.groupId), api.safetyPlans(group.groupId)]);
      members = m.members;
      contacts = c.contacts;
      alerts = a.alerts;
      plans = p.plans;
      roles = Object.fromEntries(contacts.map((x) => [x.membershipId, x.role]));
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load Safety.';
    }
    loaded = true;
  }
  onMount(() => void load());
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

  <Card title="Who I tell">
    <div class="stack">
      {#if others.length === 0}
        <EmptyState what="other people in this group yet" />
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

  <Card title="Arrival windows">
    <div class="stack">
      {#if loaded && plans.length === 0}
        <EmptyState what="arrival windows yet" />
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

  <Card title="Alerts">
    <div class="stack">
      {#if loaded && alerts.length === 0}
        <EmptyState what="alerts yet" />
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
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; }
</style>
