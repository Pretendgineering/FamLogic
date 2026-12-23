<script lang="ts">
  import { Api, ApiError, type DayAssignments, type DayPreview, type DayProfileList, type DayResolution, type GroupMembership, type Member } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import DayChanges from './DayChanges.svelte';
  import Away from './Away.svelte';
  import SchoolCalendar from './SchoolCalendar.svelte';

  let { api, group }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const dayNames = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
  const today = () => new Date().toISOString().slice(0, 10);

  let kinds = $state<DayProfileList | null>(null);
  let members = $state<Member[]>([]);
  let assignments = $state<DayAssignments>({ rules: [], overrides: [] });
  let days = $state<DayResolution[]>([]);
  let error = $state('');
  let busy = $state(false);
  let loaded = $state(false);

  // Who the days are for: a member id, or "group" for everyone in the group.
  let who = $state('');
  let kindId = $state('');
  let weekdays = $state<boolean[]>([false, false, false, false, false, false, false]);
  let everyWeeks = $state('1');
  let from = $state('');
  let to = $state('');
  let aboveRules = $state(false);
  let preview = $state<DayPreview | null>(null);

  let newName = $state('');
  let newColor = $state('#3366aa');
  let newHandover = $state(false);

  const nameOf = (id: string) => kinds?.profiles.find((p) => p.id === id)?.name ?? 'A removed kind of day';
  const personName = (id?: string) => (!id ? 'Everyone in the group' : id === kinds?.me ? 'You' : (members.find((m) => m.membershipId === id)?.displayName ?? 'Someone'));
  const forGroup = $derived(who === 'group');
  const subject = $derived(forGroup ? (kinds?.me ?? '') : who);
  const canSetHere = $derived(!!kinds && (kinds.canAssign || (who === kinds.me && !!kinds.canSetMine)));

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

  async function reloadPerson() {
    if (!kinds || !who) return;
    const [a, d] = await Promise.all([api.dayAssignments(group.groupId, subject), api.dayProfileDays(group.groupId, subject, today(), 14)]);
    assignments = a;
    days = d.days;
  }

  async function load() {
    await guard(async () => {
      kinds = await api.dayKinds(group.groupId);
      members = (await api.members(group.groupId)).members;
      who = kinds.me;
      kindId = kinds.profiles[0]?.id ?? '';
      await reloadPerson();
      loaded = true;
    });
  }
  $effect(() => {
    void group.groupId;
    void load();
  });

  // Changing who or what is chosen makes an earlier look out of date.
  $effect(() => {
    void [who, kindId, weekdays.join(), from, to, aboveRules, everyWeeks];
    preview = null;
  });
  let lastWho = '';
  $effect(() => {
    if (loaded && who !== lastWho) {
      lastWho = who;
      void guard(reloadPerson);
    }
  });

  const picked = () => weekdays.flatMap((on, i) => (on ? [i] : []));
  const ruleBody = () => ({ profileId: kindId, group: forGroup || undefined, subject: forGroup ? undefined : who, weekdays: picked(), ...(from ? { from } : {}), ...(to ? { to } : {}), ...(from && Number(everyWeeks) > 1 ? { everyWeeks: Number(everyWeeks) } : {}) });
  const overrideBody = () => ({ profileId: kindId, group: forGroup || undefined, subject: forGroup ? undefined : who, from, to: to || from });
  const ready = $derived(!!kindId && (aboveRules ? !!from : true));

  const look = () => guard(async () => {
    preview = await api.previewDayChange(group.groupId, {
      subject,
      from: today(),
      days: 14,
      group: forGroup,
      ...(aboveRules ? { override: overrideBody() } : { rule: ruleBody() }),
    });
  });
  const save = () => guard(async () => {
    if (aboveRules) await api.addDayOverride(group.groupId, overrideBody());
    else await api.addDayRule(group.groupId, ruleBody());
    await reloadPerson();
  });
  const remove = (id: string) => guard(async () => {
    await api.removeDayAssignment(group.groupId, id);
    await reloadPerson();
  });
  const addKind = () => guard(async () => {
    await api.makeDayKind(group.groupId, { name: newName.trim(), color: newColor, ...(newHandover ? { handover: true } : {}) });
    newHandover = false;
    newName = '';
    kinds = await api.dayKinds(group.groupId);
    kindId ||= kinds.profiles[0]?.id ?? '';
  });
  const retire = (id: string) => guard(async () => {
    await api.retireDayKind(group.groupId, id);
    kinds = await api.dayKinds(group.groupId);
    if (kindId === id) kindId = kinds.profiles[0]?.id ?? '';
    await reloadPerson();
  });
  const toggleHandover = (p: { id: string; name: string; color: string; icon?: string; handover?: boolean }) => guard(async () => {
    await api.saveDayKind(group.groupId, p.id, { name: p.name, color: p.color, icon: p.icon, handover: !p.handover });
    kinds = await api.dayKinds(group.groupId);
  });
  const savePacking = (p: { id: string; name: string; color: string; icon?: string }, text: string) => guard(async () => {
    await api.saveDayKind(group.groupId, p.id, { name: p.name, color: p.color, icon: p.icon, packing: text.trim() });
    kinds = await api.dayKinds(group.groupId);
  });
  const when = (a: { weekdays?: number[]; from?: string; to?: string; everyWeeks?: number }) => {
    const wd = a.weekdays && a.weekdays.length ? a.weekdays.map((d) => dayNames[d]).join(', ') : 'Every day';
    const rep = a.everyWeeks && a.everyWeeks > 1 ? (a.everyWeeks === 2 ? ', every other week' : `, every ${a.everyWeeks} weeks`) : '';
    return `${wd}${rep}${a.from ? ` from ${a.from}` : ''}${a.to ? ` to ${a.to}` : ''}`;
  };
  const label = (r?: { profileId?: string }) => (r?.profileId ? nameOf(r.profileId) : 'Nothing set');
</script>

{#if error}<Banner kind="error">{error}</Banner>{/if}

<Card title="Day profiles">
  <p class="quiet">
    A kind of day, such as School day or Sick day, set for a person. Only the person and people allowed to set days for others can see what is set for someone.
    Shared screens never show it.
  </p>
  {#if kinds}
    {#if kinds.profiles.length === 0}
      <EmptyState what={kinds.canMake ? 'No kinds of day yet. Add School day, Sick day or any other below.' : 'No kinds of day yet. A grown-up can add some.'} />
    {:else}
      <ul class="kinds">
        {#each kinds.profiles as p (p.id)}
          <li><span class="dot" style:background={p.color}></span>{p.name}
            {#if p.handover}<span class="tag">Change of home</span>{/if}
            {#if p.handover && kinds.canAssign}
              <label class="packing">Packing note
                <input value={p.packing ?? ''} maxlength="500" placeholder="Swim kit, school bag, charger" onchange={(e) => void savePacking(p, (e.currentTarget as HTMLInputElement).value)} />
              </label>
            {/if}
            {#if kinds.canMake}<Button variant="secondary" disabled={busy} onclick={() => void toggleHandover(p)}>{p.handover ? 'Not a change of home' : 'Make a change of home'}</Button>{/if}
            {#if kinds.canMake}<Button variant="secondary" disabled={busy} onclick={() => void retire(p.id)}>Remove</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if kinds.canMake}
      <div class="row">
        <Field label="New kind of day" bind:value={newName} />
        <Field label="Color" type="color" bind:value={newColor} />
        <Button disabled={busy || !newName.trim()} onclick={() => void addKind()}>Add</Button>
      </div>
      <label class="pick"><input type="checkbox" bind:checked={newHandover} /> A change into or out of it is a change of home (the people who set this person's days are reminded the day before)</label>
    {/if}
  {/if}
</Card>

{#if kinds && kinds.profiles.length > 0}
  <Card title="Days">
    {#if kinds.canAssign}
      <label class="f">For
        <select bind:value={who}>
          <option value={kinds.me}>Me</option>
          {#each members.filter((m) => m.membershipId !== kinds?.me) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
          <option value="group">Everyone in the group</option>
        </select>
      </label>
    {/if}
    {#if !forGroup}
      <h3>The next 14 days</h3>
      <ul class="days">
        {#each days as d (d.date)}
          <li><span class="d">{d.date}</span> {label(d)}{#if d.packing} <span class="pack">Pack: {d.packing}</span>{/if}{#if d.conflict} <span class="warn">Two settings disagree here; the newest is used.</span>{/if}</li>
        {/each}
      </ul>
    {/if}
    <h3>What is set</h3>
    {#if assignments.rules.length + assignments.overrides.length === 0}
      <p class="quiet">Nothing is set.</p>
    {:else}
      <ul>
        {#each assignments.overrides as o (o.id)}
          <li>{nameOf(o.profileId)}, {o.from} to {o.to}, above the usual week ({personName(o.subject)})
            {#if canSetHere || o.subject === kinds.me}<Button variant="secondary" disabled={busy} onclick={() => void remove(o.id)}>Remove</Button>{/if}</li>
        {/each}
        {#each assignments.rules as r (r.id)}
          <li>{nameOf(r.profileId)}: {when(r)} ({personName(r.subject)})
            {#if canSetHere || r.subject === kinds.me}<Button variant="secondary" disabled={busy} onclick={() => void remove(r.id)}>Remove</Button>{/if}</li>
        {/each}
      </ul>
    {/if}

    {#if canSetHere}
      <h3>Set a kind of day</h3>
      <label class="f">Kind of day
        <select bind:value={kindId}>{#each kinds.profiles as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
      </label>
      <label class="pick"><input type="checkbox" bind:checked={aboveRules} /> Just for these dates, above the usual week</label>
      {#if !aboveRules}
        <fieldset>
          <legend>Days of the week (none ticked means every day)</legend>
          {#each dayNames as n, i (n)}
            <label class="pick"><input type="checkbox" bind:checked={weekdays[i]} /> {n}</label>
          {/each}
        </fieldset>
      {/if}
      <div class="row">
        <Field label={aboveRules ? 'First day' : 'From (optional)'} type="date" bind:value={from} />
        <Field label={aboveRules ? 'Last day (optional)' : 'To (optional)'} type="date" bind:value={to} />
      </div>
      {#if !aboveRules && from}
        <label class="f">Repeats
          <select bind:value={everyWeeks}>
            <option value="1">Every week</option>
            <option value="2">Every other week, counting the week of the first day</option>
            <option value="3">Every 3 weeks</option>
            <option value="4">Every 4 weeks</option>
          </select>
        </label>
      {/if}
      {#if preview}
        <h3>What would change in the next 14 days</h3>
        {#if preview.changes.length === 0}
          <p class="quiet">Nothing would change.</p>
        {:else}
          <ul>{#each preview.changes as c (c.date)}<li>{c.date}: {label(c.before)} becomes {label(c.after)}</li>{/each}</ul>
        {/if}
      {/if}
      <div class="acts">
        <Button variant="secondary" disabled={busy || !ready} onclick={() => void look()}>See what changes</Button>
        <Button disabled={busy || !ready} onclick={() => void save()}>Save</Button>
      </div>
    {/if}
  </Card>
{/if}

{#if kinds && loaded}
  <Away {api} {group} {members} me={kinds.me} canSet={kinds.canAssign} />
{/if}

{#if kinds && kinds.canAssign && kinds.profiles.length > 0 && loaded}
  <SchoolCalendar {api} {group} {kinds} {members} />
  <DayChanges {api} {group} {kinds} {members} />
{/if}

<style>
  .kinds, .days, ul { margin: 0 0 var(--s3); padding-left: var(--s4); overflow-wrap: anywhere; }
  .kinds { list-style: none; padding: 0; display: grid; gap: var(--s2); }
  .kinds li { display: flex; gap: var(--s2); align-items: center; flex-wrap: wrap; }
  .dot { width: 1rem; height: 1rem; border-radius: 50%; flex: none; }
  .d { color: var(--c-muted); }
  .warn { color: var(--c-danger, inherit); }
  .row { display: grid; gap: var(--s2); grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr)); align-items: end; margin-bottom: var(--s3); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); }
  .pick { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .pick input { width: 1.5rem; height: 1.5rem; flex: none; }
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); }
  legend { font-weight: 600; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  h3 { margin: var(--s3) 0 var(--s1); }
  .quiet { color: var(--c-muted); }
  .tag { margin: 0 var(--s2); padding: 0 var(--s2); border: 1px solid var(--c-line); border-radius: var(--r-badge); font-size: var(--font-hint); color: var(--c-muted); }
  .packing { display: grid; gap: var(--s1); margin: var(--s1) 0; }
  .pack { color: var(--c-muted); }
</style>
