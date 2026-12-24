<script lang="ts">
  import { ApiError, type Api, type Calendar, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { draftFrom, eventBody, missing, taskBody, type Draft, type Preview } from './plan';

  let { api, groupId, open, onclose, onsaved, initial = '', title = 'Quick add' }: { api: Api; groupId: string; open: boolean; onclose: () => void; onsaved: (text: string) => void; initial?: string; title?: string } = $props();

  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  let text = $state('');
  let preview = $state<Preview | null>(null);
  let draft = $state<Draft | null>(null);
  let members = $state<Member[]>([]);
  let calendars = $state<Calendar[]>([]);
  let calendarId = $state('');
  let busy = $state(false);
  let error = $state('');

  const writable = $derived(calendars.filter((c) => !c.readOnly && c.can.includes('add_items')));
  const todo = $derived(preview && draft ? missing(preview, draft) : []);
  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? id;

  $effect(() => {
    if (!open) return;
    text = initial.slice(0, 300);
    preview = null;
    draft = null;
    error = '';
    void Promise.all([api.members(groupId), api.calendars(groupId)])
      .then(([m, c]) => {
        members = m.members;
        calendars = c.calendars;
        calendarId = c.calendars.find((x) => !x.readOnly && x.can.includes('add_items'))?.id ?? '';
      })
      .catch(() => {});
  });

  async function read(e: Event) {
    e.preventDefault();
    if (!text.trim()) return;
    busy = true;
    error = '';
    try {
      preview = await api.previewQuickAdd(groupId, text.trim(), zone);
      draft = draftFrom(preview);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not read that line.';
    } finally {
      busy = false;
    }
  }

  async function save() {
    if (!draft || !preview || todo.length) return;
    busy = true;
    error = '';
    try {
      if (draft.destination === 'task') {
        await api.createTask(groupId, taskBody(draft, newChangeId()));
        onsaved(`Added the task "${draft.title.trim()}".`);
      } else {
        if (!calendarId) throw new Error('no calendar');
        const ev = await api.createCalendarEvent(groupId, eventBody(draft, calendarId, zone, newChangeId()));
        if (draft.people.length) await api.setEventInvites(groupId, ev.id, draft.people.map((member) => ({ member, required: false })));
        onsaved(`Added the event "${draft.title.trim()}".`);
      }
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not save that.';
    } finally {
      busy = false;
    }
  }

  function togglePerson(id: string, on: boolean) {
    if (!draft) return;
    draft.people = on ? [...new Set([...draft.people, id])] : draft.people.filter((p) => p !== id);
  }
</script>

<Dialog {open} {title} {onclose}>
  {#snippet children()}
    <form class="line" onsubmit={read}>
      <label>Say it in your own words
        <input bind:value={text} placeholder="Dentist Friday at 3pm" maxlength="300" autocomplete="off" />
      </label>
      <Button type="submit" variant="secondary" {busy}>Preview</Button>
    </form>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if preview && draft}
      <div class="preview" aria-live="polite">
        <label>Add as
          <select bind:value={draft.destination}>
            <option value="task">A task</option>
            <option value="event">An event</option>
          </select>
        </label>
        <label>Title <input bind:value={draft.title} maxlength="200" /></label>
        <label>Day <input type="date" bind:value={draft.date} /></label>
        <label>Time <input type="time" bind:value={draft.time} /></label>
        {#if draft.repeat}<p class="quiet">Repeats ({draft.repeat.toLowerCase().replaceAll('freq=', '').replaceAll(';', ', ')}). <button class="link" type="button" onclick={() => draft && (draft.repeat = '')}>Do not repeat</button></p>{/if}
        {#if draft.destination === 'event'}
          <label>Calendar
            <select bind:value={calendarId}>{#each writable as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select>
          </label>
        {/if}
        {#if (preview.questions ?? []).some((q) => q.field === 'person') || draft.people.length}
          <fieldset>
            <legend>{draft.destination === 'event' ? 'Invite' : 'For'}</legend>
            {#each members as m (m.membershipId)}
              <label class="check"><input type="checkbox" checked={draft.people.includes(m.membershipId)} onchange={(e) => togglePerson(m.membershipId, e.currentTarget.checked)} />{m.displayName}</label>
            {/each}
          </fieldset>
        {/if}
        {#each preview.questions ?? [] as q (q.field + q.message)}
          <p class="ask">{q.message}</p>
        {/each}
        {#if draft.people.length}<p class="quiet">For {draft.people.map(nameOf).join(', ')}.</p>{/if}
        {#if todo.length}<p class="quiet">Still needed: {todo.join(', ')}.</p>{/if}
        {#if draft.destination === 'event' && !calendarId}<Banner kind="error">There is no calendar here you can add events to.</Banner>{/if}
      </div>
    {/if}
  {/snippet}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    {#if preview && draft}
      <Button {busy} disabled={todo.length > 0 || (draft.destination === 'event' && !calendarId)} onclick={save}>Save</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .line, .preview { display: grid; gap: var(--s3); }
  .preview { margin-top: var(--s4); }
  label { display: grid; gap: var(--s1); }
  input:not([type='checkbox']), select { min-height: var(--control-min); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s3); background: var(--c-surface); color: var(--c-text); font: inherit; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); display: grid; gap: var(--s1); padding: var(--s3); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .ask { margin: 0; font-weight: 600; }
  .quiet { margin: 0; color: var(--c-muted); }
  .link { background: none; border: 0; padding: 0; color: inherit; text-decoration: underline; min-height: var(--control-min); font: inherit; cursor: pointer; }
</style>
