<script lang="ts">
  import { Api, ApiError, type GroupMembership, type Member, type Routine, type RoutineInput } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, group, members, canSet, me }: { api: Api; group: GroupMembership; members: Member[]; canSet: boolean; me: string } = $props();

  type Absence = { id: string; memberId: string; from: string; until: string; reason?: string };
  let list = $state<Absence[]>([]);
  let who = $state('');
  let from = $state('');
  let until = $state('');
  let reason = $state('');
  let error = $state('');
  let busy = $state(false);
  let loaded = $state(false);
  let routines = $state<Routine[]>([]);
  let share = $state(false);
  let household = $state(false);
  let leftOut = $state<string[]>([]);

  const nameOf = (id: string) => (id === me ? 'You' : (members.find((m) => m.membershipId === id)?.displayName ?? 'Someone'));
  const today = () => new Date().toISOString().slice(0, 10);

  async function guard(f: () => Promise<void>) {
    error = '';
    busy = true;
    try {
      await f();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
  const load = () => guard(async () => {
    list = (await api.choreAbsences(group.groupId)).absences.filter((a) => a.until >= today());
    if (!who) who = me;
    try {
      share = (await api.mySettings(group.groupId)).settings.find((x) => x.key === 'away.share')?.value === true;
    } catch {
      share = false;
    }
    try {
      routines = (await api.routines(group.groupId)).routines;
    } catch {
      routines = [];
    }
    loaded = true;
  });
  $effect(() => {
    void group.groupId;
    void load();
  });
  // Routines that start on a schedule and would pause for the people about to be away.
  const pausing = $derived(
    routines.filter((r) => r.kind === 'routine' && !r.retired && !r.essential && !!r.start && r.members.some((m) => (household ? !leftOut.includes(m) : m === who))),
  );
  const keep = (r: Routine) => guard(async () => {
    const body: RoutineInput = {
      id: r.id, title: r.title, emoji: r.emoji, kind: r.kind, members: r.members, start: r.start, zone: r.zone, rule: r.rule,
      endsAfterMin: r.endsAfterMin, endWhenDone: r.endWhenDone, carryover: r.carryover, guided: r.guided, essential: true,
      steps: r.steps.map((st) => ({ id: st.id, text: st.text, picture: st.picture, durationKind: st.durationKind, durationSecs: st.durationSecs })),
    };
    const saved = await api.saveRoutine(group.groupId, body);
    routines = routines.map((x) => (x.id === saved.id ? saved : x));
  });
  const setShare = () => guard(async () => {
    const on = !share;
    await api.setMySetting(group.groupId, 'away.share', on);
    share = on;
  });
  const toggleLeft = (id: string) => (leftOut = leftOut.includes(id) ? leftOut.filter((x) => x !== id) : [...leftOut, id]);
  const addHousehold = () => guard(async () => {
    await api.setHouseholdAway(group.groupId, { from, until: until || from, ...(reason.trim() ? { reason: reason.trim() } : {}), ...(leftOut.length ? { except: leftOut } : {}) });
    from = until = reason = '';
    household = false;
    leftOut = [];
    list = (await api.choreAbsences(group.groupId)).absences.filter((a) => a.until >= today());
  });
  const add = () => guard(async () => {
    await api.addChoreAbsence(group.groupId, { memberId: who, from, until: until || from, ...(reason.trim() ? { reason: reason.trim() } : {}) });
    from = until = reason = '';
    list = (await api.choreAbsences(group.groupId)).absences.filter((a) => a.until >= today());
  });
  const back = (id: string) => guard(async () => {
    await api.returnFromChoreAbsence(group.groupId, id);
    list = (await api.choreAbsences(group.groupId)).absences.filter((a) => a.until >= today());
  });
  const remove = (id: string) => guard(async () => {
    await api.removeChoreAbsence(group.groupId, id);
    list = list.filter((a) => a.id !== id);
  });
</script>

<Card title="Away">
  <p class="quiet">Someone who is away is passed over in a chore rotation for those days, and the days are not counted against them. Everyone sees the dates. The reason is seen only by the person and by people who may set absences.</p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <label class="check"><input type="checkbox" checked={share} disabled={busy} onchange={() => void setShare()} /> Show on my profile when I am away</label>
  {#if loaded && list.length === 0}<p class="quiet">Nobody is away now or coming up.</p>{/if}
  <ul>
    {#each list as a (a.id)}
      <li>{nameOf(a.memberId)}: {a.from}{a.until !== a.from ? ` to ${a.until}` : ''}{a.reason ? `. ${a.reason}` : ''}
        {#if (canSet || a.memberId === me) && a.from <= today()}<Button variant="secondary" disabled={busy} onclick={() => void back(a.id)}>{a.memberId === me ? 'I am back' : 'Back now'}</Button>{/if}
        {#if canSet}<Button variant="secondary" disabled={busy} onclick={() => void remove(a.id)}>Remove</Button>{/if}</li>
    {/each}
  </ul>
  {#if canSet}
    <h3>Add time away</h3>
    <label class="check"><input type="checkbox" bind:checked={household} /> The whole household</label>
    {#if household}
      <fieldset>
        <legend>Not away</legend>
        {#each members.filter((m) => !m.suspended) as m (m.membershipId)}
          <label class="check"><input type="checkbox" checked={leftOut.includes(m.membershipId)} onchange={() => toggleLeft(m.membershipId)} /> {m.membershipId === me ? 'Me' : m.displayName}</label>
        {/each}
      </fieldset>
    {:else}
    <label class="f">Who
      <select bind:value={who}>
        <option value={me}>Me</option>
        {#each members.filter((m) => m.membershipId !== me) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    {/if}
    <div class="row">
      <Field label="First day" type="date" bind:value={from} />
      <Field label="Last day (optional)" type="date" bind:value={until} />
    </div>
    <Field label="Reason (optional, private)" bind:value={reason} />
    {#if pausing.length > 0}
      <p class="quiet">These routines will not start while {household ? 'they are' : 'this person is'} away. Keep one running if it must not stop, such as medication or animal care.</p>
      <ul>
        {#each pausing as r (r.id)}
          <li>{r.title} <Button variant="secondary" disabled={busy} onclick={() => void keep(r)}>Keep running</Button></li>
        {/each}
      </ul>
    {/if}
    <div class="acts"><Button disabled={busy || !from} onclick={() => void (household ? addHousehold() : add())}>{household ? 'Set everyone away' : 'Add'}</Button></div>
  {/if}
</Card>

<style>
  ul { margin: 0 0 var(--s3); padding-left: var(--s4); overflow-wrap: anywhere; }
  li { margin-bottom: var(--s2); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); }
  .row { display: grid; gap: var(--s2); grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr)); margin-bottom: var(--s3); }
  .acts { display: flex; gap: var(--s2); }
  h3 { margin: var(--s3) 0 var(--s1); }
  .quiet { color: var(--c-muted); }
  .check { display: flex; gap: var(--s2); align-items: center; margin-bottom: var(--s2); }
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); }
</style>
