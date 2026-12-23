<script lang="ts">
  import { Api, ApiError, type DayProfileList, type GroupMembership, type Member, type Timeline, type WakeSchedule } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, group, kinds, members }: { api: Api; group: GroupMembership; kinds: DayProfileList; members: Member[] } = $props();

  type Times = { nearly: number; wake: number; bedtime: number };
  let schedules = $state<WakeSchedule[]>([]);
  let timelines = $state<Timeline[]>([]);
  // subject -> kind -> timeline id
  let followed = $state<Record<string, Record<string, string>>>({});
  let draft = $state<Record<string, Times>>({}); // key: schedule id + kind id
  let error = $state('');
  let saved = $state('');
  let busy = $state(false);

  const clock = (m: number) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
  const minutes = (v: string) => {
    const [h, m] = v.split(':').map(Number);
    return (h || 0) * 60 + (m || 0);
  };
  const key = (sid: string, kid: string) => `${sid}|${kid}`;
  const who = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';

  async function guard(f: () => Promise<void>, done = '') {
    error = '';
    saved = '';
    busy = true;
    try {
      await f();
      saved = done;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function load() {
    await guard(async () => {
      schedules = await api.wakeSchedules(group.groupId).then((r) => r.schedules).catch(() => []);
      timelines = await api.timelines(group.groupId).then((r) => r.timelines).catch(() => []);
      const next: Record<string, Record<string, string>> = {};
      for (const t of timelines) {
        const m = await api.timelineKindAssignments(group.groupId, t.id).then((r) => r.assignments).catch(() => ({}) as Record<string, string[]>);
        for (const [sub, ks] of Object.entries(m)) for (const k of ks) (next[sub] ??= {})[k] = t.id;
      }
      followed = next;
    });
  }
  $effect(() => {
    void group.groupId;
    void load();
  });

  const current = (s: WakeSchedule, kid: string): Times | undefined => draft[key(s.id, kid)] ?? s.kindDays?.[kid];
  const shown = (s: WakeSchedule, kid: string): Times => current(s, kid) ?? s.days['0'] ?? { nearly: 390, wake: 420, bedtime: 1200 };
  const edit = (s: WakeSchedule, kid: string, part: keyof Times, v: string) => {
    const base = current(s, kid) ?? s.days['0'] ?? { nearly: 390, wake: 420, bedtime: 1200 };
    draft[key(s.id, kid)] = { ...base, [part]: minutes(v) };
  };
  const request = (s: WakeSchedule, kindDays: Record<string, Times>) => ({
    subjectId: s.subjectId, label: s.label, icon: s.icon, color: s.color, homeZone: s.homeZone,
    ...(s.travelZone ? { travelZone: s.travelZone } : {}), days: s.days, kindDays,
  });
  const saveTimes = (s: WakeSchedule, kid: string) => guard(async () => {
    const t = current(s, kid);
    if (!t) return;
    const updated = await api.saveWakeSchedule(group.groupId, s.id, request(s, { ...(s.kindDays ?? {}), [kid]: t }));
    schedules = schedules.map((x) => (x.id === s.id ? updated : x));
    delete draft[key(s.id, kid)];
  }, 'Saved.');
  const clearTimes = (s: WakeSchedule, kid: string) => guard(async () => {
    const rest = { ...(s.kindDays ?? {}) };
    delete rest[kid];
    const updated = await api.saveWakeSchedule(group.groupId, s.id, request(s, rest));
    schedules = schedules.map((x) => (x.id === s.id ? updated : x));
    delete draft[key(s.id, kid)];
  }, 'Saved.');

  const pickTimeline = (sub: string, kid: string, id: string) => guard(async () => {
    const was = followed[sub]?.[kid];
    if (was && was !== id) {
      const keep = Object.entries(followed[sub] ?? {}).filter(([k, t]) => t === was && k !== kid).map(([k]) => k);
      await api.assignTimelineKinds(group.groupId, was, sub, keep);
    }
    if (id) {
      const keep = Object.entries(followed[sub] ?? {}).filter(([k, t]) => t === id && k !== kid).map(([k]) => k);
      await api.assignTimelineKinds(group.groupId, id, sub, [...keep, kid]);
    }
    const mine = { ...(followed[sub] ?? {}) };
    if (id) mine[kid] = id;
    else delete mine[kid];
    followed[sub] = mine;
  }, 'Saved.');
</script>

{#if schedules.length > 0 || timelines.length > 0}
  <Card title="What a kind of day changes">
    <p class="quiet">On a day of that kind, a clock or timeline uses these times instead of the usual ones. The screen and the child's device see only the times, never the name of the day.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if saved}<Banner kind="info">{saved}</Banner>{/if}
    {#each schedules as s (s.id)}
      <h3>Wake Up Clock: {s.label} ({who(s.subjectId)})</h3>
      {#each kinds.profiles as k (k.id)}
        <fieldset>
          <legend>{k.name}</legend>
          <div class="times">
            <label>Nearly time <input type="time" value={clock(shown(s, k.id).nearly)} onchange={(e) => edit(s, k.id, 'nearly', e.currentTarget.value)} /></label>
            <label>Time to get up <input type="time" value={clock(shown(s, k.id).wake)} onchange={(e) => edit(s, k.id, 'wake', e.currentTarget.value)} /></label>
            <label>Bedtime <input type="time" value={clock(shown(s, k.id).bedtime)} onchange={(e) => edit(s, k.id, 'bedtime', e.currentTarget.value)} /></label>
          </div>
          <p class="quiet">{s.kindDays?.[k.id] ? 'Set for this kind of day.' : 'Same as usual. Change a time and save to set it.'}</p>
          <div class="acts">
            <Button disabled={busy || !draft[key(s.id, k.id)]} onclick={() => void saveTimes(s, k.id)}>Save</Button>
            {#if s.kindDays?.[k.id]}<Button variant="secondary" disabled={busy} onclick={() => void clearTimes(s, k.id)}>Same as usual</Button>{/if}
          </div>
        </fieldset>
      {/each}
    {/each}
    {#if timelines.length > 0}
      <h3>Timelines</h3>
      {#each members as m (m.membershipId)}
        {#each kinds.profiles as k (k.id)}
          <label class="line">{m.displayName}, {k.name}
            <select value={followed[m.membershipId]?.[k.id] ?? ''} onchange={(e) => void pickTimeline(m.membershipId, k.id, e.currentTarget.value)} disabled={busy}>
              <option value="">Usual timeline</option>
              {#each timelines as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
            </select>
          </label>
        {/each}
      {/each}
    {/if}
  </Card>
{/if}

<style>
  h3 { margin: var(--s3) 0 var(--s1); }
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); }
  legend { font-weight: 600; }
  .times { display: grid; gap: var(--s2); grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); }
  label { display: grid; gap: var(--s1); }
  .line { grid-template-columns: 1fr; margin-bottom: var(--s2); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .quiet { color: var(--c-muted); }
</style>
