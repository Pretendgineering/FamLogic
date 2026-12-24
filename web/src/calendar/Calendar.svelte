<script lang="ts">
  // The calendar: month, week, day and agenda views over the same occurrences, with
  // a switch for each calendar layer. Hiding a layer is remembered for this member on
  // every device and never changes who may see an event.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type Calendar, type CalendarInvitation, type CalendarColor, type CalendarOccurrence, type GroupMembership, type Member, type RoutineScheduleEntry, type CalendarHint, type PermissionEntry } from '../api/client';
  import { allowed } from '../chores/stars';
  import { fileNameOf, saveText } from '../lib/download';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import Tabs from '../ui/Tabs.svelte';
  import CalendarApps from './CalendarApps.svelte';
  import CalendarFeeds from './CalendarFeeds.svelte';
  import CalendarSource from './CalendarSource.svelte';
  import FollowCalendar from './FollowCalendar.svelte';
  import CalendarSharing from './CalendarSharing.svelte';
  import EventEditor from './EventEditor.svelte';
  import { wantedRecord } from '../search/plan';
  import { hintText, hintsOn } from './hints';
  import { addDays, byDay, dayLabel, listDays, localFirstDay, localMidnight, monthGrid, monthLabel, moveAnchor, range, timeLabel, todayKey, weekDays, type View } from './dates';

  let { api, group, refresh }: { api: Api; group: GroupMembership; refresh: number } = $props();

  const viewTabs = [
    { id: 'month', label: 'Month' },
    { id: 'threeday', label: '3 days' },
    { id: 'workweek', label: 'Work week' },
    { id: 'week', label: 'Week' },
    { id: 'day', label: 'Day' },
    { id: 'agenda', label: 'Agenda' },
  ];
  const palette: CalendarColor[] = ['blue', 'red', 'orange', 'yellow', 'green', 'teal', 'indigo', 'purple', 'pink', 'brown', 'gray'];
  const firstDay = localFirstDay();
  const saved = localStorage.getItem('famlogic.calendar.view');

  let view = $state<View>(saved === 'week' || saved === 'workweek' || saved === 'threeday' || saved === 'day' || saved === 'agenda' || saved === 'month' ? saved : 'month');
  let anchor = $state(todayKey());
  let calendars = $state<Calendar[]>([]);
  let hidden = $state<string[]>([]);
  let occurrences = $state<CalendarOccurrence[]>([]);
  let loading = $state(true);
  let error = $state('');
  let editing = $state<{ occurrence: CalendarOccurrence | null; day: string } | null>(null);
  let addingCalendar = $state(false);
  let sharing = $state<Calendar | null>(null);
  let feedsOpen = $state(false);
  let appsOpen = $state(false);
  let following = $state(false);
  let sourceOf = $state<Calendar | null>(null);
  let invitations = $state<CalendarInvitation[]>([]);
  // The Routines overlay shows when routines are due on the one day in front of you. It only reads.
  let showRoutines = $state(localStorage.getItem('famlogic.calendar.routines') === 'on');
  let routineSlots = $state<RoutineScheduleEntry[]>([]);
  let people = $state<Member[]>([]);
  // Advice about clashes. It never blocks or changes anything; this switch is kept on the device.
  let showHints = $state(localStorage.getItem('famlogic.calendar.hints') !== 'off');
  let hints = $state<CalendarHint[]>([]);
  const nameOf = (id: string) => people.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  let calShared = $state(false);
  let calName = $state('');
  let calColor = $state<CalendarColor>('blue');
  let busy = $state(false);

  // Making or following a calendar needs the group's Calendar rule. Until it is known the buttons show; the server decides either way.
  let perms = $state<PermissionEntry[] | null>(null);
  onMount(() => {
    void api.permissions(group.groupId, group.membershipId).then((p) => (perms = p.entries)).catch(() => (perms = null));
  });
  const canMakeCalendar = $derived(perms === null || allowed(perms, 'calendar', 'create_personal'));
  const canShareNewCalendar = $derived(perms === null || allowed(perms, 'calendar', 'create_shared'));
  const addable = $derived(calendars.some((c) => !c.readOnly && c.can.includes('add_items')));
  const colorOf = $derived(new Map(calendars.map((c) => [c.id, c.color])));
  const visible = $derived(occurrences.filter((o) => !hidden.includes(o.calendarId)));
  const days = $derived(byDay(visible));
  const today = todayKey();
  const dayList = (k: string) => days.get(k) ?? [];
  const shownDays = $derived(listDays(view, anchor, firstDay));
  const withEvents = $derived(shownDays.filter((d) => view !== 'agenda' || dayList(d).length > 0));

  const title = $derived.by(() => {
    if (view === 'month') return monthLabel(anchor);
    if (view === 'day') return dayLabel(anchor);
    const r = range(view, anchor, firstDay);
    const last = addDays(r.after, -1);
    return `${dayLabel(r.first, { day: 'numeric', month: 'short' })} to ${dayLabel(last, { day: 'numeric', month: 'short', year: 'numeric' })}`;
  });

  async function load() {
    const r = range(view, anchor, firstDay);
    try {
      const [cals, lay, occ, inv] = await Promise.all([
        api.calendars(group.groupId),
        api.calendarLayers(group.groupId),
        api.calendarOccurrences(group.groupId, localMidnight(r.first), localMidnight(r.after)),
        api.calendarInvitations(group.groupId),
      ]);
      invitations = inv.invitations.filter((i) => i.response === 'awaiting');
      hints = [];
      if (showHints && view !== 'month') {
        try {
          hints = (await api.calendarHints(group.groupId, localMidnight(r.first), localMidnight(r.after))).hints;
          if (hints.length > 0 && people.length === 0) people = (await api.members(group.groupId)).members;
        } catch {
          hints = [];
        }
      }
      routineSlots = [];
      if (view === 'day' && showRoutines) {
        // A group that does not let this person see routines simply has none to show.
        try {
          routineSlots = (await api.routineSchedule(group.groupId, localMidnight(r.first), localMidnight(r.after))).entries;
          if (routineSlots.length > 0 && people.length === 0) people = (await api.members(group.groupId)).members;
        } catch {
          routineSlots = [];
        }
      }
      calendars = cals.calendars;
      hidden = lay.hidden;
      occurrences = occ.occurrences;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the calendar.';
    } finally {
      loading = false;
    }
  }
  onMount(load);
  // A search result opens its event straight away (#/calendar?event=...), once.
  onMount(() => {
    const id = wantedRecord(location.hash, 'event');
    if (!id) return;
    history.replaceState(null, '', '#/calendar');
    editing = { occurrence: { eventId: id, calendarId: '', occurrenceKey: '', title: '', notes: '', location: '', zone: '', start: '', end: '', allDay: false, recurring: false, moved: false } as CalendarOccurrence, day: todayKey() };
  });
  // Moving the window, or a change elsewhere, reloads what is shown.
  let seen = untrack(() => refresh);
  $effect(() => {
    view;
    anchor;
    untrack(() => void load());
  });
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      untrack(() => void load());
    }
  });

  function toggleHints() {
    showHints = !showHints;
    localStorage.setItem('famlogic.calendar.hints', showHints ? 'on' : 'off');
    void load();
  }
  function toggleRoutines() {
    showRoutines = !showRoutines;
    localStorage.setItem('famlogic.calendar.routines', showRoutines ? 'on' : 'off');
    void load();
  }
  function chooseView(id: string) {
    view = id as View;
    localStorage.setItem('famlogic.calendar.view', id);
  }
  async function toggleLayer(id: string) {
    const next = hidden.includes(id) ? hidden.filter((x) => x !== id) : [...hidden, id];
    const before = hidden;
    hidden = next;
    try {
      hidden = (await api.setCalendarLayers(group.groupId, next)).hidden;
    } catch (e) {
      hidden = before;
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    }
  }
  async function addCalendar(e: SubmitEvent) {
    e.preventDefault();
    if (!calName.trim()) return;
    busy = true;
    try {
      await api.createCalendar(group.groupId, {
        name: calName.trim(),
        color: calColor,
        ...(calShared ? { audience: { kind: 'everyone' as const } } : {}),
        changeId: newChangeId(),
      });
      calName = '';
      calShared = false;
      addingCalendar = false;
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not add that calendar.';
    } finally {
      busy = false;
    }
  }
  async function answerInvitation(id: string, response: 'attending' | 'maybe' | 'not_attending') {
    try {
      await api.answerInvite(group.groupId, id, { response });
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save your answer.';
    }
  }
  async function downloadCalendar(c: Calendar) {
    try {
      saveText(fileNameOf(c.name, 'ics'), await api.calendarIcs(group.groupId, c.id));
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not download that calendar.';
    }
  }
  // Birthdays are not a stored calendar: a derived layer with its own colour and on/off switch.
  const BIRTHDAYS = 'layer:birthdays';
  const DAYS = 'layer:days';
  const colorVar = (calendarId: string) => `var(--ev-${calendarId === BIRTHDAYS ? 'pink' : calendarId === DAYS ? 'teal' : (colorOf.get(calendarId) ?? 'gray')})`;
  const when = (o: CalendarOccurrence) => (o.allDay ? 'All day' : timeLabel(o.start));
  function pick(o: CalendarOccurrence) {
    if (o.derived) return; // a birthday is not an event: nothing to open or change here
    editing = { occurrence: o, day: anchor };
  }
  function saved_() {
    editing = null;
    void load();
  }
</script>

<Card title="Calendar">
  <div class="bar">
    <div class="nav" role="group" aria-label="Move through time">
      <Button variant="secondary" onclick={() => (anchor = moveAnchor(view, anchor, -1))}>Previous</Button>
      <Button variant="secondary" onclick={() => (anchor = todayKey())}>Today</Button>
      <Button variant="secondary" onclick={() => (anchor = moveAnchor(view, anchor, 1))}>Next</Button>
    </div>
    <h3 class="when" aria-live="polite">{title}</h3>
  </div>
  <Tabs tabs={viewTabs} selected={view} onselect={chooseView} />

  {#if invitations.length > 0}
    <section class="invites" aria-label="Invitations">
      <h3>Invitations</h3>
      <ul>
        {#each invitations as i (i.eventId)}
          <li>
            <span><strong>{i.title}</strong> <span class="quiet">{i.allDay ? i.start.slice(0, 10) : `${i.start.slice(0, 10)} ${i.start.slice(11, 16)}`}{i.required ? ' · needed' : ''}</span></span>
            <span class="row">
              <Button onclick={() => answerInvitation(i.eventId, 'attending')}>Attending</Button>
              <Button variant="secondary" onclick={() => answerInvitation(i.eventId, 'maybe')}>Maybe</Button>
              <Button variant="secondary" onclick={() => answerInvitation(i.eventId, 'not_attending')}>Not attending</Button>
            </span>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  {#if calendars.length > 0 || occurrences.some((o) => o.derived) || hidden.includes(BIRTHDAYS) || hidden.includes(DAYS)}
    <ul class="layers" aria-label="Calendars">
      {#each calendars as c (c.id)}
        <li>
          <label class="check">
            <input type="checkbox" checked={!hidden.includes(c.id)} onchange={() => toggleLayer(c.id)} />
            <span class="dot" style:background={`var(--ev-${c.color})`} aria-hidden="true"></span>
            {c.name}{#if c.private}<span class="quiet"> (only me)</span>{/if}{#if c.source === 'ics'}<span class="quiet"> (outside)</span>{/if}
          </label>
          {#if c.source === 'ics'}<button class="link" type="button" onclick={() => (sourceOf = c)} aria-label={`Details for ${c.name}`}>Details</button>{/if}
          <button class="link" type="button" onclick={() => downloadCalendar(c)} aria-label={`Download ${c.name} as an .ics file`}>Download</button>
          {#if c.can.includes('change_sharing') && (!c.readOnly || c.source === 'ics')}<button class="link" type="button" onclick={() => (sharing = c)} aria-label={`Sharing for ${c.name}`}>Sharing</button>{/if}
        </li>
      {/each}
      {#if occurrences.some((o) => o.calendarId === DAYS) || hidden.includes(DAYS)}
        <li>
          <label class="check">
            <input type="checkbox" checked={!hidden.includes(DAYS)} onchange={() => toggleLayer(DAYS)} />
            <span class="dot" style:background={colorVar(DAYS)} aria-hidden="true"></span>
            Days off and changes
          </label>
        </li>
      {/if}
      {#if occurrences.some((o) => o.derived && o.calendarId !== DAYS) || hidden.includes(BIRTHDAYS)}
        <li>
          <label class="check">
            <input type="checkbox" checked={!hidden.includes(BIRTHDAYS)} onchange={() => toggleLayer(BIRTHDAYS)} />
            <span class="dot" style:background={colorVar(BIRTHDAYS)} aria-hidden="true"></span>
            Birthdays
          </label>
        </li>
      {/if}
    </ul>
  {/if}
  <div class="row">
    {#if addable}<Button onclick={() => (editing = { occurrence: null, day: view === 'month' || view === 'agenda' ? todayKey() : anchor })}>Add event</Button>{/if}
    {#if canMakeCalendar}
      <Button variant="secondary" onclick={() => (addingCalendar = !addingCalendar)}>{addingCalendar ? 'Cancel' : 'New calendar'}</Button>
      <Button variant="secondary" onclick={() => (following = true)}>Follow a calendar</Button>
    {/if}
    {#if view !== 'month'}<Button variant="secondary" onclick={toggleHints}>{showHints ? 'Hide heads-ups' : 'Show heads-ups'}</Button>{/if}
    {#if view === 'day'}<Button variant="secondary" onclick={toggleRoutines}>{showRoutines ? 'Hide routines' : 'Show routines'}</Button>{/if}
    <Button variant="secondary" onclick={() => (feedsOpen = true)}>Feeds</Button>
    <Button variant="secondary" onclick={() => (appsOpen = true)}>Calendar apps</Button>
  </div>
  {#if addingCalendar}
    <form class="newcal" onsubmit={addCalendar}>
      <Field label="Calendar name" bind:value={calName} required />
      <fieldset class="colors">
        <legend>Colour</legend>
        {#each palette as c}
          <label class="swatch">
            <input type="radio" name="color" value={c} bind:group={calColor} />
            <span class="dot big" style:background={`var(--ev-${c})`}></span>
            <span class="sr">{c}</span>
          </label>
        {/each}
      </fieldset>
      {#if canShareNewCalendar}<label class="check"><input type="checkbox" bind:checked={calShared} /> Share with everyone in the group</label>{/if}
      <p class="quiet">{calShared ? 'Everyone can see it and add events. Change this per person under Sharing.' : 'Only you can see it. Share one event from it, or the whole calendar under Sharing.'}</p>
      <Button type="submit" {busy}>Create calendar</Button>
    </form>
  {/if}

  {#if error}<Banner kind="error">{error}</Banner>{/if}

  {#if loading}
    <Skeleton lines={4} />
  {:else if calendars.length === 0}
    <EmptyState what="No calendars yet. Make one first: events belong to a calendar, and its colour tells them apart." />
  {:else if view === 'month'}
    <div class="month" role="grid" aria-label={title}>
      <div class="head" role="row">
        {#each weekDays(anchor, firstDay) as d}<span role="columnheader">{dayLabel(d, { weekday: 'short' })}</span>{/each}
      </div>
      {#each monthGrid(anchor, firstDay) as cell (cell.key)}
        <div class={['cell', !cell.inMonth && 'out', cell.key === today && 'today']} role="gridcell" aria-label={dayLabel(cell.key)}>
          <button type="button" class="num" onclick={() => { anchor = cell.key; chooseView('day'); }} aria-label="Open {dayLabel(cell.key)}">{Number(cell.key.slice(8))}</button>
          {#each dayList(cell.key).slice(0, 3) as o (o.eventId + o.calendarId + o.occurrenceKey + o.title)}
            <button type="button" class="chip" onclick={() => pick(o)} title="{when(o)} {o.title}">
              <span class="dot" style:background={colorVar(o.calendarId)} aria-hidden="true"></span><span class="t">{o.title}</span>
            </button>
          {/each}
          {#if dayList(cell.key).length > 3}<button type="button" class="more" onclick={() => { anchor = cell.key; chooseView('day'); }}>+{dayList(cell.key).length - 3} more</button>{/if}
        </div>
      {/each}
    </div>
  {:else}
    {#if withEvents.length === 0}
      <EmptyState what="Nothing coming up in the next month." />
    {/if}
    <ol class="days">
      {#each withEvents as d (d)}
        <li class={d === today ? 'today' : ''}>
          <h4>{dayLabel(d)}{#if d === today}<span class="quiet"> · today</span>{/if}</h4>
          {#if (days.get(d) ?? []).length === 0}
            <p class="quiet">Nothing planned.</p>
          {:else}
            <ul class="events">
              {#each days.get(d) ?? [] as o (o.eventId + o.calendarId + o.occurrenceKey + o.title)}
                <li>
                  <button type="button" class="event" onclick={() => pick(o)}>
                    <span class="bar" style:background={colorVar(o.calendarId)} aria-hidden="true"></span>
                    <span class="time">{when(o)}</span>
                    <span class="what">
                      <strong>{o.title}</strong>
                      {#if o.location}<span class="quiet">{o.location}</span>{/if}
                      {#if o.recurring}<span class="quiet">Repeats{o.moved ? ' · this date changed' : ''}</span>{/if}
                    </span>
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
          {#if showHints && hintsOn(hints, d).length > 0}
            <section class="hints" aria-label="Heads-ups for this day">
              <h5>Heads-up</h5>
              <ul>{#each hintsOn(hints, d) as h (h.kind + h.eventId + h.occurrence + (h.leg ?? '') + (h.member ?? '') + (h.other ?? ''))}<li><span class="mark" aria-hidden="true">!</span> {hintText(h, nameOf, group.membershipId)}</li>{/each}</ul>
            </section>
          {/if}
          {#if view === 'day' && showRoutines}
            <section class="routines" aria-label="Routines on this day">
              <h5>Routines</h5>
              {#if routineSlots.length === 0}
                <p class="quiet">No routines are due on this day.</p>
              {:else}
                <ul class="events">
                  {#each routineSlots as r (r.routineId + r.key)}
                    <li class="routine"><span class="time">{timeLabel(r.start)}</span><span class="what"><strong>{r.emoji ? r.emoji + ' ' : ''}{r.title}</strong>{#if r.members.length > 0}<span class="quiet">{r.members.map(nameOf).join(', ')}</span>{/if}</span></li>
                  {/each}
                </ul>
              {/if}
            </section>
          {/if}
        </li>
      {/each}
    </ol>
  {/if}
</Card>

{#if following}
  <FollowCalendar {api} groupId={group.groupId} onclose={() => (following = false)} onfollowed={() => { following = false; void load(); }} />
{/if}

{#if sourceOf}
  <CalendarSource {api} groupId={group.groupId} calendar={sourceOf} onclose={() => (sourceOf = null)} onchanged={() => void load()} />
{/if}

{#if appsOpen}
  <CalendarApps {api} onclose={() => (appsOpen = false)} />
{/if}

{#if feedsOpen}
  <CalendarFeeds {api} groupId={group.groupId} {calendars} onclose={() => (feedsOpen = false)} />
{/if}

{#if sharing}
  <CalendarSharing {api} groupId={group.groupId} calendar={sharing} onsaved={() => { sharing = null; void load(); }} onclose={() => (sharing = null)} />
{/if}

{#if editing}
  <EventEditor {api} groupId={group.groupId} me={group.membershipId} {calendars} occurrence={editing.occurrence} day={editing.day} onsaved={saved_} onclose={() => (editing = null)} />
{/if}

<style>
  .hints { margin-top: var(--s3); border-top: 1px solid var(--c-line); padding-top: var(--s2); }
  .hints h5 { margin: 0 0 var(--s1); font-size: var(--font-hint); color: var(--c-muted); }
  .hints ul { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s1); }
  .hints .mark { display: inline-grid; place-items: center; inline-size: 1.1em; block-size: 1.1em; border: 2px solid var(--c-danger); border-radius: 50%; font-size: 0.8em; font-weight: 700; }
  .routines { margin-top: var(--s3); border-top: 1px solid var(--c-line); padding-top: var(--s2); }
  .routines h5 { margin: 0 0 var(--s1); font-size: var(--font-hint); color: var(--c-muted); }
  .routine { display: flex; gap: var(--s3); align-items: baseline; padding: var(--s1) 0; }
  .routine .time { min-width: 5.5rem; color: var(--c-muted); font-size: var(--font-hint); }
  .routine .what { display: grid; gap: 2px; overflow-wrap: anywhere; }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s3);
    margin-bottom: var(--s3);
  }
  .nav {
    display: grid;
    grid-template-columns: repeat(3, auto);
    gap: var(--s2);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
  }
  input[type='checkbox'],
  input[type='radio'] {
    accent-color: var(--c-accent);
  }
  .row {
    margin: var(--s3) 0;
  }
  .when {
    margin: 0;
    font-size: var(--font-card);
  }
  .layers {
    list-style: none;
    padding: 0;
    margin: var(--s3) 0 0;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2) var(--s4);
  }
  .layers label {
    display: inline-flex;
    align-items: center;
    gap: var(--s2);
    min-height: var(--control-min);
  }
  .dot {
    display: inline-block;
    width: 0.75rem;
    height: 0.75rem;
    border-radius: 50%;
    flex: none;
  }
  .dot.big {
    width: 1.75rem;
    height: 1.75rem;
  }
  .invites {
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    padding: var(--s3);
    margin: var(--s3) 0;
  }
  .invites h3 {
    margin: 0 0 var(--s2);
    font-size: var(--font-card);
  }
  .invites ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: var(--s3);
  }
  .invites li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s2) var(--s3);
  }
  .layers li {
    display: inline-flex;
    align-items: center;
    gap: var(--s2);
  }
  .link {
    background: none;
    border: 0;
    padding: 0 var(--s1);
    min-height: var(--control-min);
    color: var(--c-accent);
    font: inherit;
    font-size: var(--font-hint);
    text-decoration: underline;
    cursor: pointer;
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: var(--s2);
    min-height: var(--control-min);
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .colors {
    border: 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
  }
  .colors legend {
    font-size: var(--font-hint);
    padding: 0;
    margin-bottom: var(--s2);
  }
  .swatch {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: var(--control-min);
    min-height: var(--control-min);
    border-radius: var(--r-field);
  }
  .swatch input {
    position: absolute;
    inset: 0;
    opacity: 0;
    margin: 0;
    cursor: pointer;
  }
  .swatch:has(input:checked) {
    outline: 3px solid var(--c-text);
    outline-offset: -3px;
  }
  .swatch:has(input:focus-visible) {
    outline: 3px solid var(--c-accent);
    outline-offset: 2px;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .month {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    border: 1px solid var(--c-line);
    border-radius: var(--r-card);
    overflow: hidden;
    margin-top: var(--s3);
  }
  .head {
    display: contents;
  }
  .head span {
    padding: var(--s1) var(--s2);
    text-align: center;
    font-size: var(--font-hint);
    color: var(--c-muted);
    background: var(--c-surface-2);
  }
  .cell {
    min-height: 5.5rem;
    border-top: 1px solid var(--c-line);
    border-left: 1px solid var(--c-line);
    padding: var(--s1);
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .cell:nth-child(7n + 8) {
    border-left: 0;
  }
  .cell.out {
    background: var(--c-surface-2);
    color: var(--c-muted);
  }
  .cell.today .num {
    background: var(--c-accent);
    color: var(--c-on-accent);
  }
  .num {
    align-self: flex-start;
    min-width: 1.75rem;
    min-height: 1.75rem;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: inherit;
    font: inherit;
    font-size: var(--font-hint);
    cursor: pointer;
  }
  .chip,
  .more {
    display: flex;
    align-items: center;
    gap: var(--s1);
    border: 0;
    background: transparent;
    color: var(--c-text);
    font: inherit;
    font-size: var(--font-hint);
    text-align: left;
    padding: 2px var(--s1);
    border-radius: var(--r-badge);
    min-width: 0;
    cursor: pointer;
  }
  .chip:hover,
  .more:hover {
    background: var(--c-accent-soft);
  }
  .chip .t {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .more {
    color: var(--c-muted);
  }
  .days,
  .events {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .days > li {
    margin-top: var(--s4);
  }
  .days h4 {
    margin: 0 0 var(--s2);
  }
  .days li.today h4 {
    color: var(--c-accent);
  }
  .events {
    display: flex;
    flex-direction: column;
    gap: var(--s2);
  }
  .event {
    width: 100%;
    display: flex;
    align-items: stretch;
    gap: var(--s3);
    text-align: left;
    background: var(--c-surface);
    color: var(--c-text);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    padding: var(--s2) var(--s3);
    min-height: var(--control-min);
    font: inherit;
    cursor: pointer;
  }
  .event .bar {
    width: 0.3rem;
    border-radius: 999px;
    flex: none;
    margin: 0;
  }
  .event .time {
    flex: none;
    min-width: 4.5rem;
    color: var(--c-muted);
    font-size: var(--font-hint);
    align-self: center;
  }
  .event .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  @media (max-width: 599px) {
    .cell {
      min-height: 4rem;
    }
    .chip .t {
      display: none;
    }
    .chip {
      display: inline-flex;
    }
  }
</style>
