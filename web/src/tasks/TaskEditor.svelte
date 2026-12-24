<script lang="ts">
  // Add or change one task. Only the title is needed; the rest is on demand.
  import { untrack } from 'svelte';
  import { Api, ApiError, type Member, type Task } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { toLocalInput, toServerTime } from './kinds';
  import { reminderChoices, reminderLabel, toggleReminder } from '../calendar/rules';

  let { api, groupId, task, members, others, onsaved, onconvert, ondelete, onclose }: {
    api: Api;
    groupId: string;
    task: Task | null;
    members: Member[];
    others: Task[];
    onsaved: () => void;
    onconvert: (t: Task) => void;
    ondelete: (t: Task) => void;
    onclose: () => void;
  } = $props();

  // The editor is opened fresh for each task, so its fields start from the task as it was then.
  const init = untrack(() => task);
  let title = $state(init?.title ?? '');
  let notes = $state(init?.notes ?? '');
  let priority = $state<'low' | 'normal' | 'high' | 'urgent'>(init?.priority ?? 'normal');
  let due = $state(toLocalInput(init?.due ?? ''));
  let assignees = $state<string[]>([...(init?.assignees ?? [])]);
  let prerequisites = $state<string[]>([...(init?.prerequisites ?? [])]);
  let items = $state<{ id?: string; text: string; done: boolean }[]>((init?.items ?? []).map((i) => ({ id: i.id, text: i.text, done: i.done })));
  let reminders = $state<number[]>([...(init?.reminders ?? [])]);
  let onlyKinds = $state<string[]>([...(init?.onlyKinds ?? [])]);
  let exceptKinds = $state<string[]>([...(init?.exceptKinds ?? [])]);
  let placeId = $state(init?.placeId ?? '');
  let placeList = $state<{ id: string; name: string }[]>([]);
  let dayKinds = $state<{ id: string; name: string }[]>([]);
  let held = $state<string[]>([]);
  // Kinds of day are offered only to people allowed to read them.
  $effect(() => {
    void api.dayKinds(groupId).then((l) => (dayKinds = l.profiles.map((p) => ({ id: p.id, name: p.name })))).catch(() => (dayKinds = []));
    void api.places(groupId).then((l) => (placeList = l.places.map((p) => ({ id: p.id, name: p.name })))).catch(() => (placeList = []));
    if (init) void api.heldTaskReminders(groupId, init.id).then((r) => (held = r.due)).catch(() => (held = []));
  });
  let more = $state(!!init);
  let busy = $state(false);
  let error = $state('');

  const choices = $derived(others.filter((o) => o.id !== task?.id && o.status === 'open'));

  function toggle(list: string[], id: string): string[] {
    return list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
  }
  const same = (a: string[], b: string[]) => a.length === b.length && [...a].sort().every((x, i) => x === [...b].sort()[i]);

  async function save() {
    error = '';
    if (!title.trim()) {
      error = 'Give it a title.';
      return;
    }
    busy = true;
    try {
      const itemTexts = items.map((i) => i.text.trim()).filter(Boolean);
      if (!task) {
        const t = await api.createTask(groupId, {
          title: title.trim(),
          notes: notes || undefined,
          priority: priority !== 'normal' ? priority : undefined,
          due: toServerTime(due) || undefined,
          reminders: reminders.length ? reminders : undefined,
          onlyKinds: onlyKinds.length ? onlyKinds : undefined,
          exceptKinds: exceptKinds.length ? exceptKinds : undefined,
          placeId: placeId || undefined,
          assignees: assignees.length ? assignees : undefined,
          items: itemTexts.length ? itemTexts : undefined,
          changeId: newChangeId(),
        });
        if (prerequisites.length) await api.setTaskPrerequisites(groupId, t.id, t.revision, newChangeId(), prerequisites);
      } else {
        let cur = task;
        const patch: Record<string, unknown> = {};
        if (title.trim() !== cur.title) patch.title = title.trim();
        if (notes !== cur.notes) patch.notes = notes;
        if (priority !== cur.priority) patch.priority = priority;
        if ((toServerTime(due) || '') !== cur.due) patch.due = toServerTime(due);
        if (!same(reminders.map(String), (cur.reminders ?? []).map(String))) patch.reminders = reminders;
        if (!same(onlyKinds, cur.onlyKinds ?? [])) patch.onlyKinds = onlyKinds;
        if (!same(exceptKinds, cur.exceptKinds ?? [])) patch.exceptKinds = exceptKinds;
        if (placeId !== (cur.placeId ?? '')) patch.placeId = placeId;
        const nextItems = items.filter((i) => i.text.trim()).map((i) => ({ id: i.id, text: i.text.trim(), done: i.done }));
        const oldItems = JSON.stringify(cur.items.map((i) => [i.id, i.text, i.done]));
        if (JSON.stringify(nextItems.map((i) => [i.id, i.text, i.done])) !== oldItems) patch.items = nextItems;
        if (Object.keys(patch).length) cur = await api.editTask(groupId, cur.id, { baseRevision: cur.revision, changeId: newChangeId(), ...patch });
        if (!same(assignees, cur.assignees)) cur = await api.assignTask(groupId, cur.id, cur.revision, newChangeId(), assignees);
        if (!same(prerequisites, cur.prerequisites)) cur = await api.setTaskPrerequisites(groupId, cur.id, cur.revision, newChangeId(), prerequisites);
      }
      onsaved();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this task.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title={task ? 'Change task' : 'New task'} {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <form onsubmit={(e) => { e.preventDefault(); void save(); }} id="task-form">
    <label class="f">Title
      <input bind:value={title} required maxlength="200" />
    </label>
    {#if !more}
      <button type="button" class="link" onclick={() => (more = true)}>More options</button>
    {:else}
      <label class="f">Notes
        <textarea bind:value={notes} rows="3"></textarea>
      </label>
      <div class="row">
        <label class="f">Priority
          <select bind:value={priority}>
            <option value="low">Low</option><option value="normal">Normal</option><option value="high">High</option><option value="urgent">Urgent</option>
          </select>
        </label>
        <label class="f">Due
          <input type="datetime-local" bind:value={due} />
        </label>
      </div>
      {#if due}
        <fieldset>
          <legend>Remind before it is due</legend>
          {#each [...reminderChoices.map((c) => c.minutes), ...reminders.filter((m) => !reminderChoices.some((c) => c.minutes === m))].sort((a, b) => a - b) as m (m)}
            <label class="check"><input type="checkbox" checked={reminders.includes(m)} onchange={(ev) => (reminders = toggleReminder(reminders, m, ev.currentTarget.checked))} /> {reminderLabel(m)}</label>
          {/each}
          {#if reminders.length && dayKinds.length > 0}
            <p class="quiet">Only remind people on these kinds of day (none ticked means every day):</p>
            {#each dayKinds as k (k.id)}
              <label class="check"><input type="checkbox" checked={onlyKinds.includes(k.id)} onchange={() => (onlyKinds = toggle(onlyKinds, k.id))} /> {k.name}</label>
            {/each}
            <p class="quiet">Do not remind people on these kinds of day:</p>
            {#each dayKinds as k (k.id)}
              <label class="check"><input type="checkbox" checked={exceptKinds.includes(k.id)} onchange={() => (exceptKinds = toggle(exceptKinds, k.id))} /> {k.name}</label>
            {/each}
            <p class="quiet">Someone whose kind of day is not known is still reminded.</p>
          {/if}
          {#if held.length}<p class="quiet">Held for you because of your kind of day: {held.map((h) => h.slice(0, 10)).join(', ')}.</p>{/if}
        </fieldset>
      {/if}
      {#if placeList.length > 0 || placeId}
        <label class="f">Remind me when I arrive at
          <select bind:value={placeId}>
            <option value="">No place</option>
            {#each placeList as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
            {#if placeId && !placeList.some((p) => p.id === placeId)}<option value={placeId}>A place I cannot see</option>{/if}
          </select>
        </label>
        {#if placeId}<p class="quiet">While this is still open, arriving there reminds the people it is assigned to, at most once every half hour.</p>{/if}
      {/if}
      <fieldset>
        <legend>Items</legend>
        {#each items as it, i (i)}
          <div class="item">
            <input aria-label="Item {i + 1}" bind:value={it.text} maxlength="300" />
            <button type="button" class="small" onclick={() => (items = items.filter((_, j) => j !== i))}>Remove<span class="sr"> item {i + 1}</span></button>
          </div>
        {/each}
        <button type="button" class="small" onclick={() => (items = [...items, { text: '', done: false }])}>Add item</button>
      </fieldset>
      {#if members.length > 0}
        <fieldset>
          <legend>For</legend>
          {#each members as m (m.membershipId)}
            <label class="check"><input type="checkbox" checked={assignees.includes(m.membershipId)} onchange={() => (assignees = toggle(assignees, m.membershipId))} /> {m.displayName}</label>
          {/each}
        </fieldset>
      {/if}
      {#if choices.length > 0}
        <fieldset>
          <legend>Waits on</legend>
          {#each choices as o (o.id)}
            <label class="check"><input type="checkbox" checked={prerequisites.includes(o.id)} onchange={() => (prerequisites = toggle(prerequisites, o.id))} /> {o.title}</label>
          {/each}
        </fieldset>
      {/if}
    {/if}
  </form>
  {#snippet actions()}
    <Button type="submit" busy={busy} onclick={() => void save()}>Save</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    {#if task}
      <Button variant="secondary" onclick={() => onconvert(task)}>Convert to...</Button>
      <Button variant="danger" onclick={() => ondelete(task)}>Delete</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input, textarea, select {
    font: inherit;
    min-height: var(--control-min);
    width: 100%;
    box-sizing: border-box;
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: var(--s2);
  }
  input[type='checkbox'] { width: var(--control-min); height: var(--control-min); flex: none; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .row > * { flex: 1 1 10rem; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2) var(--s3); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .item { display: flex; gap: var(--s2); margin-bottom: var(--s2); align-items: center; }
  .small, .link {
    font: inherit;
    min-height: var(--control-min);
    padding: 0 var(--s3);
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: transparent;
    color: var(--c-accent);
    cursor: pointer;
  }
  .link { border-color: transparent; padding: 0; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
</style>
