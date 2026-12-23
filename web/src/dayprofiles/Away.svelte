<script lang="ts">
  import { Api, ApiError, type GroupMembership, type Member } from '../api/client';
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
    loaded = true;
  });
  $effect(() => {
    void group.groupId;
    void load();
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
    <label class="f">Who
      <select bind:value={who}>
        <option value={me}>Me</option>
        {#each members.filter((m) => m.membershipId !== me) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <div class="row">
      <Field label="First day" type="date" bind:value={from} />
      <Field label="Last day (optional)" type="date" bind:value={until} />
    </div>
    <Field label="Reason (optional, private)" bind:value={reason} />
    <div class="acts"><Button disabled={busy || !from} onclick={() => void add()}>Add</Button></div>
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
</style>
