<script lang="ts">
  // Add an event, or change one. For a repeating event the person first says how
  // much to change: this date, this and the ones after it, or all of them.
  import { untrack } from 'svelte';
  import { Api, ApiError, type Calendar, type CalendarEvent, type CalendarOccurrence, type ChecklistTemplate, type Member } from '../api/client';
  import { fileNameOf, saveText } from '../lib/download';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EventGuests from './EventGuests.svelte';
  import EventInvites from './EventInvites.svelte';
  import EventRides from './EventRides.svelte';
  import EventLeaveBy from './EventLeaveBy.svelte';
  import EventProposals from './EventProposals.svelte';
  import EventChecklistOffers from './EventChecklistOffers.svelte';
  import { offerMatches } from './offers';
  import Polls from '../polls/Polls.svelte';
  import { localZone } from './dates';
  import { fromInput, plusHour, reminderChoices, reminderLabel, repeatIdOf, repeats, ruleOf, toggleReminder, toInput } from './rules';

  let { api, groupId, me, calendars, occurrence, day, onsaved, onclose }: {
    api: Api;
    groupId: string;
    me: string;
    calendars: Calendar[];
    occurrence: CalendarOccurrence | null;
    day: string;
    onsaved: () => void;
    onclose: () => void;
  } = $props();

  const init = untrack(() => occurrence);
  const writable = $derived(calendars.filter((c) => !c.readOnly && (c.can.includes('add_items') || c.id === init?.calendarId || c.id === loaded?.calendarId)));
  let loaded = $state<CalendarEvent | null>(null);
  let offers = $state<{ title: string; templates: ChecklistTemplate[] } | null>(null);
  let pollMembers = $state<Member[]>([]);
  // Names for the poll's voters; a failure only means a voter shows as Someone.
  $effect(() => {
    if (loaded) void api.members(groupId).then((r) => (pollMembers = r.members)).catch(() => (pollMembers = []));
  });
  let reminders = $state<number[]>([]);
  let onlyKinds = $state<string[]>([]);
  let exceptKinds = $state<string[]>([]);
  let dayKinds = $state<{ id: string; name: string }[]>([]);
  let heldDays = $state<string[]>([]);
  const flip = (l: string[], id: string) => (l.includes(id) ? l.filter((x) => x !== id) : [...l, id]);
  // Kinds of day are listed only for people allowed to read them; for others the choice is simply not offered.
  $effect(() => {
    if (loaded) void api.dayKinds(groupId).then((l) => (dayKinds = l.profiles.map((p) => ({ id: p.id, name: p.name })))).catch(() => (dayKinds = []));
  });
  $effect(() => {
    if (loaded && reminders.length) void api.heldReminders(groupId, loaded.id).then((r) => (heldDays = r.days)).catch(() => (heldDays = []));
  });
  let loadError = $state('');
  let title = $state(init?.title ?? '');
  let notes = $state(init?.notes ?? '');
  let location = $state(init?.location ?? '');
  let category = $state('');
  let calendarId = $state(untrack(() => init?.calendarId ?? (writable.length === 1 ? writable[0].id : '')));
  let allDay = $state(init?.allDay ?? false);
  let start = $state('');
  let end = $state('');
  let repeat = $state('none');
  let customRule = $state('');
  let share = $state<'follow' | 'me' | 'everyone'>('follow');
  let scope = $state<'occurrence' | 'following' | 'series'>('occurrence');
  let busy = $state(false);
  let error = $state('');
  let warn = $state('');
  let confirmDelete = $state(false);
  const zone = $derived(loaded?.zone ?? localZone());
  const recurring = $derived(!!loaded && (loaded.rule !== '' || loaded.rDates.length > 0));
  const key = init?.occurrenceKey ?? '';

  // Fill the form: from the stored event when editing, or sensible defaults when adding.
  $effect(() => {
    if (init) {
      untrack(async () => {
        try {
          const e = await api.calendarEvent(groupId, init.eventId);
          loaded = e;
          // Opened from a search result: only the event's id is known, so the form takes its words from the event.
          if (!init.title && !title) {
            title = e.title;
            notes = e.notes;
            location = e.location;
          }
          if (!calendarId) calendarId = e.calendarId;
          category = e.category ?? '';
          allDay = e.allDay;
          repeat = repeatIdOf(e.rule);
          customRule = e.rule;
          reminders = [...e.reminders];
          onlyKinds = [...(e.onlyKinds ?? [])];
          exceptKinds = [...(e.exceptKinds ?? [])];
          scope = (e.rule || e.rDates.length) && key ? 'occurrence' : 'series';
          fillTimes(e);
        } catch (err) {
          loadError = err instanceof ApiError ? err.message : 'Could not open that event.';
        }
      });
    } else {
      const now = new Date();
      const hh = String((now.getHours() + 1) % 24).padStart(2, '0');
      start = `${day}T${hh}:00`;
      end = plusHour(start, false);
    }
  });
  // The form shows the chosen date's own times: the occurrence's wall time for a single
  // date, or the series' first time for the whole series.
  function fillTimes(e: CalendarEvent) {
    const wallStart = scope === 'series' || !key ? e.start : key;
    start = toInput(wallStart, e.allDay);
    const dur = e.end ? wallDiff(e.start, e.end, e.allDay) : e.allDay ? 1 : 0;
    end = e.end || !e.allDay ? shift(wallStart, dur, e.allDay) : '';
    if (init && scope === 'occurrence' && init.moved) {
      start = toInput(wall(init.start, e.zone), e.allDay);
      end = toInput(wall(init.end, e.zone), e.allDay);
    }
  }
  function wall(iso: string, z: string): string {
    const p = new Intl.DateTimeFormat('sv-SE', { timeZone: z, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date(iso));
    return p.replace(' ', 'T');
  }
  const ms = (w: string) => Date.parse(w.length === 10 ? `${w}T00:00:00Z` : `${w}Z`);
  function wallDiff(a: string, b: string, ad: boolean): number {
    return ad ? Math.round((ms(b) - ms(a)) / 86400000) : Math.round((ms(b) - ms(a)) / 60000);
  }
  function shift(w: string, n: number, ad: boolean): string {
    const d = new Date(ms(w));
    if (ad) d.setUTCDate(d.getUTCDate() + n);
    else d.setUTCMinutes(d.getUTCMinutes() + n);
    return ad ? d.toISOString().slice(0, 10) : d.toISOString().slice(0, 16);
  }
  $effect(() => {
    scope;
    if (loaded) untrack(() => fillTimes(loaded!));
  });
  // An all-day end is the day after the last day; the form asks for the last day.
  const endOut = $derived.by(() => {
    if (!end) return '';
    if (!allDay) return fromInput(end, false);
    return shift(end, 1, true);
  });
  const endIn = (e: string) => (allDay && e ? shift(e, -1, true) : e);

  function patchBody(scopeName: 'series' | 'occurrence' | 'following') {
    const body: Record<string, unknown> = { scope: scopeName, baseRevision: loaded!.revision, changeId: newChangeId(), title: title.trim(), notes, location, category, start: fromInput(start, allDay), end: endOut };
    if (scopeName !== 'occurrence') {
      body.reminders = reminders;
      body.onlyKinds = onlyKinds;
      body.exceptKinds = exceptKinds;
      body.rule = ruleOf(repeat, customRule);
      body.calendarId = calendarId;
    }
    if (scopeName !== 'series') body.occurrenceKey = key;
    return body;
  }

  async function save(confirmedDrop = false) {
    error = '';
    if (!title.trim()) return void (error = 'Give it a title.');
    if (!calendarId && !loaded) return void (error = 'Choose a calendar for it.');
    if (!start) return void (error = 'Choose when it starts.');
    busy = true;
    try {
      if (!loaded) {
        const made = await api.createCalendarEvent(groupId, {
          calendarId,
          title: title.trim(),
          notes,
          location,
          category: category.trim() || undefined,
          start: fromInput(start, allDay),
          end: endOut,
          zone,
          rule: ruleOf(repeat, customRule) || undefined,
          reminders: reminders.length ? reminders : undefined,
          onlyKinds: onlyKinds.length ? onlyKinds : undefined,
          exceptKinds: exceptKinds.length ? exceptKinds : undefined,
          audience: share === 'follow' ? undefined : { kind: share === 'me' ? 'private' : 'everyone' },
          changeId: newChangeId(),
        });
        // Checklists the family linked to this kind of event are offered once, before closing.
        try {
          const found = (await api.offerChecklistTemplates(groupId, offerMatches(made))).templates;
          if (found.length > 0) {
            offers = { title: made.title, templates: found };
            return;
          }
        } catch {
          // no offers is the same as none to offer
        }
      } else {
        const body = patchBody(recurring ? scope : 'series') as Parameters<Api['editCalendarEvent']>[2];
        if (recurring && scope === 'series' && !confirmedDrop) {
          const im = await api.previewCalendarEventEdit(groupId, loaded.id, body);
          if (im.dropped.length > 0) {
            warn = `${im.dropped.length} date${im.dropped.length === 1 ? '' : 's'} you changed or cancelled one by one will go back to the series. Save again to go ahead.`;
            busy = false;
            return;
          }
        }
        await api.editCalendarEvent(groupId, loaded.id, body);
      }
      onsaved();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = false;
    }
  }
  async function cancelDate() {
    busy = true;
    try {
      await api.editCalendarEvent(groupId, loaded!.id, { scope: 'occurrence', occurrenceKey: key, cancel: true, baseRevision: loaded!.revision, changeId: newChangeId() });
      onsaved();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not cancel that date.';
    } finally {
      busy = false;
    }
  }
  let guestsOpen = $state(false);
  // Only someone who may change the event can invite guests.
  const canShare = $derived(!!loaded && (loaded.owner === me || (calendars.find((c) => c.id === loaded?.calendarId)?.can.includes('edit_items') ?? false)));

  async function downloadEvent() {
    try {
      saveText(fileNameOf(loaded!.title, 'ics'), await api.eventIcs(groupId, loaded!.id));
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not download that event.';
    }
  }
  async function remove() {
    if (!confirmDelete) return void (confirmDelete = true);
    busy = true;
    try {
      await api.deleteCalendarEvent(groupId, loaded!.id);
      onsaved();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete that.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title={init ? 'Change event' : 'Add event'} {onclose}>
  {#snippet children()}
    {#if loadError}<Banner kind="error">{loadError}</Banner>{/if}
    {#if offers}
      <EventChecklistOffers {api} {groupId} title={offers.title} templates={offers.templates} ondone={onsaved} />
    {:else}
    <form onsubmit={(e) => { e.preventDefault(); void save(); }}>
      {#if recurring}
        <fieldset>
          <legend>This event repeats. Change</legend>
          <label><input type="radio" bind:group={scope} value="occurrence" /> This date only</label>
          <label><input type="radio" bind:group={scope} value="following" /> This and the ones after it</label>
          <label><input type="radio" bind:group={scope} value="series" /> All of them</label>
        </fieldset>
      {/if}
      <label class="f">Title<input bind:value={title} required maxlength="200" /></label>
      {#if !loaded}
        <label class="f">Calendar
          <select bind:value={calendarId} required>
            {#if writable.length !== 1}<option value="">Choose a calendar</option>{/if}
            {#each writable as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select>
        </label>
      {:else if scope !== 'occurrence'}
        <label class="f">Calendar
          <select bind:value={calendarId}>
            {#each writable as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select>
        </label>
      {/if}
      <label class="check"><input type="checkbox" bind:checked={allDay} disabled={!!loaded} /> All day</label>
      <div class="two">
        <label class="f">{allDay ? 'First day' : 'Starts'}<input type={allDay ? 'date' : 'datetime-local'} bind:value={start} required /></label>
        <label class="f">{allDay ? 'Last day' : 'Ends'}<input type={allDay ? 'date' : 'datetime-local'} value={allDay ? endIn(end) : end} oninput={(e) => (end = allDay ? shift(e.currentTarget.value, 0, true) : e.currentTarget.value)} /></label>
      </div>
      {#if !allDay}<p class="hint">Times are in {zone}.</p>{/if}
      {#if !recurring || scope !== 'occurrence'}
        <label class="f">Repeat
          <select bind:value={repeat}>
            {#each repeats as r (r.id)}<option value={r.id}>{r.label}</option>{/each}
            {#if repeat === 'custom'}<option value="custom">A custom repeat ({customRule})</option>{/if}
          </select>
        </label>
      {/if}
      {#if !recurring || scope !== 'occurrence'}
        <fieldset class="rem">
          <legend>Remind</legend>
          {#each [...reminderChoices.map((c) => c.minutes), ...reminders.filter((m) => !reminderChoices.some((c) => c.minutes === m))].sort((a, b) => a - b) as m (m)}
            <label><input class="tick" type="checkbox" checked={reminders.includes(m)} onchange={(e) => (reminders = toggleReminder(reminders, m, e.currentTarget.checked))} /> {reminderLabel(m)}</label>
          {/each}
          <p class="hint">Goes to you and to invited people who have not said no, within five minutes of the time.</p>
          {#if reminders.length && dayKinds.length > 0}
            <p class="hint">Only remind people on these kinds of day (none ticked means every day):</p>
            {#each dayKinds as k (k.id)}
              <label><input class="tick" type="checkbox" checked={onlyKinds.includes(k.id)} onchange={() => (onlyKinds = flip(onlyKinds, k.id))} /> {k.name}</label>
            {/each}
            <p class="hint">Do not remind people on these kinds of day:</p>
            {#each dayKinds as k (k.id)}
              <label><input class="tick" type="checkbox" checked={exceptKinds.includes(k.id)} onchange={() => (exceptKinds = flip(exceptKinds, k.id))} /> {k.name}</label>
            {/each}
            <p class="hint">Someone whose kind of day is not known is still reminded.</p>
          {/if}
          {#if heldDays.length}
            <p class="hint">Held for you because of your kind of day: {heldDays.join(', ')}.</p>
          {/if}
        </fieldset>
      {/if}
      <label class="f">Place<input bind:value={location} maxlength="300" /></label>
      <label class="f">Category (optional)<input bind:value={category} maxlength="40" /></label>
      <label class="f">Notes<textarea bind:value={notes} rows="3"></textarea></label>
      {#if !loaded}
        <label class="f">Share with
          <select bind:value={share}>
            <option value="follow">Whoever sees the calendar</option>
            <option value="me">Just me</option>
            <option value="everyone">Everyone in the group</option>
          </select>
        </label>
      {/if}
      {#if warn}<Banner kind="warn">{warn}</Banner>{/if}
      {#if error}<Banner kind="error">{error}</Banner>{/if}
    </form>
    {/if}
    {#if loaded}
      <EventInvites {api} {groupId} eventId={loaded.id} {me} owner={loaded.owner} canEdit={loaded.owner === me || (calendars.find((c) => c.id === loaded?.calendarId)?.can.includes('edit_items') ?? false)} occurrence={key || null} />
      <EventRides {api} {groupId} eventId={loaded.id} {me} canEdit={loaded.owner === me || (calendars.find((c) => c.id === loaded?.calendarId)?.can.includes('edit_items') ?? false)} occurrence={key || null} />
      <EventProposals {api} {groupId} eventId={loaded.id} {me} canEdit={loaded.owner === me || (calendars.find((c) => c.id === loaded?.calendarId)?.can.includes('edit_items') ?? false)} occurrence={recurring ? key || null : null} allDay={loaded.allDay} start={loaded.start} end={loaded.end ?? ''} revision={loaded.revision} onapplied={onsaved} />
      <EventLeaveBy {api} {groupId} eventId={loaded.id} canEdit={loaded.owner === me || (calendars.find((c) => c.id === loaded?.calendarId)?.can.includes('edit_items') ?? false)} />
      {#key loaded.id}<Polls {api} group={{ groupId }} hostId={loaded.id} members={pollMembers} />{/key}
    {/if}
  {/snippet}
  {#snippet actions()}
    {#if !offers}
    <Button {busy} onclick={() => save(warn !== '')}>{warn ? 'Save anyway' : init ? 'Save' : 'Add event'}</Button>
    {#if loaded && recurring && key}<Button variant="secondary" {busy} onclick={cancelDate}>Cancel this date</Button>{/if}
    {#if loaded}<Button variant="secondary" onclick={downloadEvent}>Download .ics</Button>{/if}
    {#if loaded && canShare}<Button variant="secondary" onclick={() => (guestsOpen = true)}>Guests without an account</Button>{/if}
    {#if loaded}<Button variant="danger" {busy} onclick={remove}>{confirmDelete ? 'Delete all dates. Sure?' : recurring ? 'Delete all' : 'Delete'}</Button>{/if}
    {/if}
    {#if !offers}<Button variant="secondary" onclick={onclose}>Close</Button>{/if}
  {/snippet}
</Dialog>

{#if guestsOpen && loaded}
  <EventGuests {api} {groupId} eventId={loaded.id} onclose={() => (guestsOpen = false)} />
{/if}

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: var(--s3);
  }
  .f {
    display: flex;
    flex-direction: column;
    gap: var(--s1);
  }
  input:not([type='checkbox']):not([type='radio']),
  select,
  textarea {
    font: inherit;
    min-height: var(--control-min);
    padding: var(--s2) var(--s3);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
  }
  input[type='checkbox'],
  input[type='radio'] {
    accent-color: var(--c-accent);
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: var(--s3);
  }
  fieldset {
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    display: flex;
    flex-direction: column;
    gap: var(--s2);
  }
  fieldset label,
  .check {
    display: flex;
    align-items: center;
    gap: var(--s2);
    min-height: var(--control-min);
  }
  .hint {
    margin: 0;
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
