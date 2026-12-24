<script lang="ts">
  // Make or change a routine: its words, who it is for, when it starts, and its steps.
  import { untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Routine, type RoutineInput } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { wallClock } from '../chores/labels';
  import { routineRepeats } from './labels';

  let { api, group, members, routine, ondone, onclose }: { api: Api; group: GroupMembership; members: Member[]; routine: Routine | null; ondone: () => void; onclose: () => void } = $props();

  const init = untrack(() => routine);
  const zone = init?.zone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const soon = () => {
    const d = new Date();
    d.setHours(19, 0, 0, 0);
    const p = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
  };
  type Row = { id?: string; text: string; picture: string; minutes: string; kind: 'none' | 'suggested' | 'minimum' };

  let title = $state(init?.title ?? '');
  let emoji = $state(init?.emoji ?? '');
  let kind = $state<'routine' | 'reference'>(init?.kind ?? 'routine');
  let who = $state<string[]>([...(init?.members ?? [])]);
  let scheduled = $state(init ? init.start !== undefined && init.start !== '' : true);
  let repeat = $state(routineRepeats.find((r) => r.rule === init?.rule)?.id ?? 'daily');
  let start = $state(init?.start ? init.start.slice(0, 16) : soon());
  let lengthMin = $state(String(init?.endsAfterMin ?? 120));
  let endWhenDone = $state(init?.endWhenDone ?? true);
  let carryover = $state(init?.carryover ?? false);
  let guided = $state(init?.guided ?? false);
  let essential = $state(init?.essential ?? false);
  let onlyKinds = $state<string[]>([...(init?.onlyKinds ?? [])]);
  let exceptKinds = $state<string[]>([...(init?.exceptKinds ?? [])]);
  let dayKinds = $state<{ id: string; name: string }[]>([]);
  let leaving = $state(init?.endsOnLeaving ?? '');
  let arriving = $state(init?.startsOnArriving ?? '');
  let placeList = $state<{ id: string; name: string }[]>([]);
  $effect(() => {
    void api.places(group.groupId).then((l) => (placeList = l.places.map((p) => ({ id: p.id, name: p.name })))).catch(() => (placeList = []));
  });
  $effect(() => {
    void api
      .dayKinds(group.groupId)
      .then((l) => (dayKinds = l.profiles.map((p) => ({ id: p.id, name: p.name }))))
      .catch(() => (dayKinds = []));
  });
  const flip = (list: string[], id: string) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);
  let rows = $state<Row[]>(
    init?.steps.map((s) => ({ id: s.id, text: s.text, picture: s.picture ?? '', minutes: s.durationSecs ? String(Math.round(s.durationSecs / 6) / 10) : '', kind: s.durationKind ?? 'none' })) ?? [{ text: '', picture: '', minutes: '', kind: 'none' }],
  );
  let error = $state('');
  let busy = $state(false);

  const active = $derived(members.filter((m) => !m.suspended));
  const filled = $derived(rows.filter((r) => r.text.trim() !== ''));
  const valid = $derived(title.trim() !== '' && filled.length > 0 && (kind === 'reference' || !scheduled || (start !== '' && who.length > 0)));

  const toggle = (id: string) => (who = who.includes(id) ? who.filter((x) => x !== id) : [...who, id]);
  const move = (i: number, d: number) => {
    const j = i + d;
    if (j < 0 || j >= rows.length) return;
    [rows[i], rows[j]] = [rows[j], rows[i]];
  };

  async function save() {
    error = '';
    busy = true;
    try {
      const body: RoutineInput = {
        id: init?.id,
        title: title.trim(),
        emoji: emoji.trim(),
        kind,
        members: who,
        endWhenDone,
        carryover,
        guided,
        essential,
        onlyKinds,
        exceptKinds,
        endsOnLeaving: leaving,
        startsOnArriving: arriving,
        steps: filled.map((r) => ({
          id: r.id,
          text: r.text.trim(),
          picture: r.picture.trim(),
          durationKind: r.kind !== 'none' && Number(r.minutes) > 0 ? r.kind : 'none',
          durationSecs: r.kind !== 'none' && Number(r.minutes) > 0 ? Math.round(Number(r.minutes) * 60) : 0,
        })),
      };
      if (kind === 'routine' && scheduled) {
        body.start = wallClock(start);
        body.zone = zone;
        body.rule = routineRepeats.find((r) => r.id === repeat)!.rule;
        body.endsAfterMin = Math.max(0, Math.round(Number(lengthMin) || 0));
      }
      await api.saveRoutine(group.groupId, body);
      ondone();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title={init ? 'Change routine' : 'New routine'} {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <label class="f">Name
    <input bind:value={title} maxlength="100" />
  </label>
  <label class="f">Picture (optional)
    <input bind:value={emoji} maxlength="8" />
  </label>
  <label class="f">What it is
    <select bind:value={kind}><option value="routine">A routine to follow and tick off</option><option value="reference">A reference to read</option></select>
  </label>
  {#if kind === 'routine'}
    <fieldset class="f">
      <legend>Who it is for</legend>
      {#each active as m (m.membershipId)}
        <label class="check"><input type="checkbox" checked={who.includes(m.membershipId)} onchange={() => toggle(m.membershipId)} /> {m.displayName}</label>
      {/each}
    </fieldset>
    <label class="check"><input type="checkbox" bind:checked={scheduled} /> Starts by itself</label>
    {#if scheduled}
      <label class="f">How often
        <select bind:value={repeat}>{#each routineRepeats as r (r.id)}<option value={r.id}>{r.label}</option>{/each}</select>
      </label>
      <label class="f">First start
        <input type="datetime-local" bind:value={start} />
      </label>
      <label class="f">Lasts (minutes, 0 for until the next one)
        <input type="number" min="0" max="10080" bind:value={lengthMin} />
      </label>
      <p class="quiet">Times are in {zone}.</p>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={endWhenDone} /> Ends when every step is done</label>
    <label class="check"><input type="checkbox" bind:checked={carryover} /> Bring steps left undone to the next time</label>
    {#if placeList.length > 0}
      <label class="f">Starts when they arrive at
        <select bind:value={arriving}>
          <option value="">No place</option>
          {#each placeList as pl (pl.id)}<option value={pl.id}>{pl.name}</option>{/each}
        </select>
      </label>
      <label class="f">Ends when they leave
        <select bind:value={leaving}>
          <option value="">No place</option>
          {#each placeList as pl (pl.id)}<option value={pl.id}>{pl.name}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={guided} /> Guided: one step at a time with times</label>
    {#if scheduled && dayKinds.length > 0}
      <fieldset>
        <legend>Only on these kinds of day (none ticked means every day)</legend>
        {#each dayKinds as k (k.id)}
          <label class="check"><input type="checkbox" checked={onlyKinds.includes(k.id)} onchange={() => (onlyKinds = flip(onlyKinds, k.id))} /> {k.name}</label>
        {/each}
      </fieldset>
      <fieldset>
        <legend>Not on these kinds of day</legend>
        {#each dayKinds as k (k.id)}
          <label class="check"><input type="checkbox" checked={exceptKinds.includes(k.id)} onchange={() => (exceptKinds = flip(exceptKinds, k.id))} /> {k.name}</label>
        {/each}
      </fieldset>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={essential} /> Essential: keeps starting for someone who is away (medication, animals, a safety check)</label>
  {/if}
  <p class="steps-title"><strong>Steps</strong></p>
  {#each rows as r, i (i)}
    <div class="row">
      <label class="f grow">Step {i + 1}
        <input bind:value={r.text} maxlength="200" />
      </label>
      <label class="f pic">Picture
        <input bind:value={r.picture} maxlength="8" />
      </label>
      {#if guided}
        <label class="f">Timing
          <select bind:value={r.kind}><option value="none">No timing</option><option value="suggested">About</option><option value="minimum">At least</option></select>
        </label>
        {#if r.kind !== 'none'}
          <label class="f">Minutes
            <input type="number" min="0.5" step="0.5" bind:value={r.minutes} />
          </label>
        {/if}
      {/if}
      <div class="acts">
        <Button variant="secondary" disabled={i === 0} onclick={() => move(i, -1)}>Move step {i + 1} up</Button>
        <Button variant="secondary" disabled={i === rows.length - 1} onclick={() => move(i, 1)}>Move step {i + 1} down</Button>
        <Button variant="secondary" disabled={rows.length === 1} onclick={() => (rows = rows.filter((_, j) => j !== i))}>Remove step {i + 1}</Button>
      </div>
    </div>
  {/each}
  <Button variant="secondary" onclick={() => (rows = [...rows, { text: '', picture: '', minutes: '', kind: 'none' }])}>Add a step</Button>
  {#snippet actions()}
    <Button {busy} disabled={!valid} onclick={() => void save()}>Save routine</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
  {/snippet}
</Dialog>

<style>
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; border: 0; padding: 0; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: end; border-bottom: 1px solid var(--c-line); margin-bottom: var(--s2); }
  .grow { flex: 1 1 12rem; }
  .pic { width: 6rem; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; margin-bottom: var(--s3); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
  .quiet { color: var(--c-muted); }
  .steps-title { margin: var(--s3) 0 var(--s2); }
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); }
</style>
