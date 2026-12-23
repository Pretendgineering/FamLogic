<script lang="ts">
  // Trips: plan a trip before it happens. The list shows trips I may see; a trip opens on its
  // itinerary. A new trip is visible only to me and the travelers I pick; sharing it with the
  // whole group is a separate, deliberate step. A stop moves by pressing, holding and dragging it
  // (touch: a short hold first), or with Alt and the up and down arrows.
  import { onMount, untrack } from 'svelte';
  import { allowed } from '../chores/stars';
  import { Api, ApiError, type GroupMembership, type Member, type Calendar, type ChecklistTemplate, type Trip, type TripBooking, type TripPacking, type TripStop, type PermissionEntry } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import Polls from '../polls/Polls.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { newChangeId } from '../lib/ids';
  import { groupByDay, moveStop, nudgeStop, tripDays, type Placed } from './itinerary';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const kinds: { id: TripStop['kind']; label: string }[] = [
    { id: 'transport', label: 'Getting there' },
    { id: 'lodging', label: 'Place to stay' },
    { id: 'activity', label: 'Activity' },
    { id: 'meal', label: 'Meal' },
    { id: 'note', label: 'Note' },
  ];
  const kindLabel = (k: string) => kinds.find((x) => x.id === k)?.label ?? k;

  // Planning needs the group's Trips rule. Until it is known the button shows; the server decides either way.
  let perms = $state<PermissionEntry[] | null>(null);
  onMount(() => {
    void api.permissions(group.groupId, group.membershipId).then((p) => (perms = p.entries)).catch(() => (perms = null));
  });
  const canPlan = $derived(perms === null || allowed(perms, 'trips', 'create_shared'));
  let trips = $state<Trip[]>([]);
  let members = $state<Member[]>([]);
  let open = $state<Trip | null>(null);
  let stops = $state<TripStop[]>([]);
  let bookings = $state<TripBooking[]>([]);
  let packing = $state<TripPacking[]>([]);
  let templates = $state<ChecklistTemplate[]>([]);
  let calendars = $state<Calendar[]>([]);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);

  const named = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const fmt = (d: string) => (d ? new Date(d + 'T00:00:00').toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' }) : 'Not planned for a day yet');
  const span = (t: Trip) => (t.start ? `${fmt(t.start)} to ${fmt(t.end)}` : 'No dates yet');
  const who = (t: Trip) => (t.audience.kind === 'everyone' ? 'Everyone in the group can see this trip' : `Only ${[t.owner, ...t.travelers.filter((x) => x !== t.owner)].map(named).join(', ')} can see this trip`);

  async function load() {
    try {
      const r = await api.trips(group.groupId);
      trips = r.trips;
      error = '';
      if (open) {
        const again = trips.find((t) => t.id === open!.id);
        if (again) {
          open = again;
          stops = (await api.tripStops(group.groupId, again.id)).stops;
          bookings = (await api.tripBookings(group.groupId, again.id)).bookings;
          packing = (await api.tripPacking(group.groupId, again.id)).lists;
        } else open = null;
      }
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load trips.';
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    api.members(group.groupId).then((r) => (members = r.members)).catch(() => {});
    api.checklistTemplates(group.groupId).then((r) => (templates = r.templates)).catch(() => {});
    api.calendars(group.groupId).then((r) => (calendars = r.calendars)).catch(() => {});
  });
  // Load now, and again whenever the group's change feed says something moved.
  $effect(() => {
    void refresh;
    untrack(() => void load());
  });

  async function act(fn: () => Promise<unknown>, fail: string) {
    busy = true;
    try {
      await fn();
      error = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : fail;
    } finally {
      busy = false;
    }
  }

  async function show(t: Trip) {
    open = t;
    stops = [];
    bookings = [];
    packing = [];
    try {
      stops = (await api.tripStops(group.groupId, t.id)).stops;
      bookings = (await api.tripBookings(group.groupId, t.id)).bookings;
      packing = (await api.tripPacking(group.groupId, t.id)).lists;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load this itinerary.';
    }
  }

  // New and changed trips
  let editing = $state<Trip | 'new' | null>(null);
  let fName = $state('');
  let fPlace = $state('');
  let fStart = $state('');
  let fEnd = $state('');
  let fNotes = $state('');
  let fGuests = $state('');
  let fTravelers = $state<string[]>([]);
  // Planning a new trip from an earlier one brings its place, notes and itinerary, never its bookings or people.
  let copyFrom = $state<Trip | null>(null);
  function startCopy(t: Trip) {
    startTrip('new');
    copyFrom = t;
    fName = `${t.name} again`;
  }
  function startTrip(t: Trip | 'new') {
    copyFrom = null;
    editing = t;
    const x = t === 'new' ? null : t;
    fName = x?.name ?? '';
    fPlace = x?.destination ?? '';
    fStart = x?.start ?? '';
    fEnd = x?.end ?? '';
    fNotes = x?.notes ?? '';
    fGuests = (x?.guests ?? []).join(', ');
    fTravelers = [...(x?.travelers ?? [])];
  }
  async function saveTrip() {
    const e = editing;
    editing = null;
    if (!e) return;
    const guests = fGuests.split(',').map((g) => g.trim()).filter(Boolean);
    const from = copyFrom;
    copyFrom = null;
    if (e === 'new' && from) {
      await act(async () => {
        const t = await api.copyTrip(group.groupId, from.id, { name: fName.trim(), start: fStart, end: fEnd, travelers: fTravelers, guests, changeId: newChangeId() });
        await show(t);
      }, 'Could not plan this trip.');
    } else if (e === 'new') {
      await act(async () => {
        const t = await api.createTrip(group.groupId, { name: fName.trim(), destination: fPlace, start: fStart, end: fEnd, notes: fNotes, travelers: fTravelers, guests, changeId: newChangeId() });
        await show(t);
      }, 'Could not save this trip.');
    } else {
      await act(() => api.editTrip(group.groupId, e.id, { baseRevision: e.revision, changeId: newChangeId(), name: fName.trim(), destination: fPlace, start: fStart, end: fEnd, notes: fNotes, travelers: fTravelers, guests }), 'Could not save this trip.');
    }
  }
  function toggleTraveler(id: string) {
    fTravelers = fTravelers.includes(id) ? fTravelers.filter((x) => x !== id) : [...fTravelers, id];
  }
  let confirmShare = $state(false);
  let confirmRemove = $state(false);
  async function share(kind: 'everyone' | 'selected') {
    const t = open;
    confirmShare = false;
    if (!t) return;
    await act(() => api.setTripAudience(group.groupId, t.id, kind === 'everyone' ? { kind } : { kind, ids: [t.owner, ...t.travelers] }), 'Could not change who can see this trip.');
  }
  // An archived trip is kept with everything on it but leaves the list, the countdown and the reminders.
  let showArchived = $state(false);
  const live = $derived(trips.filter((t) => !t.archived));
  const kept = $derived(trips.filter((t) => t.archived));
  async function setArchived(value: boolean) {
    const t = open;
    if (!t) return;
    await act(() => api.editTrip(group.groupId, t.id, { baseRevision: t.revision, changeId: newChangeId(), archived: value }), value ? 'Could not archive this trip.' : 'Could not bring this trip back.');
  }
  async function removeTrip() {
    const t = open;
    confirmRemove = false;
    if (!t) return;
    open = null;
    await act(() => api.removeTrip(group.groupId, t.id), 'Could not remove this trip.');
  }

  // Stops
  let stopForm = $state<{ stop: TripStop | null } | null>(null);
  let sKind = $state<TripStop['kind']>('activity');
  let sTitle = $state('');
  let sDay = $state('');
  let sPlace = $state('');
  let sStart = $state('');
  let sEnd = $state('');
  let sNotes = $state('');
  function startStop(stop: TripStop | null, day = '') {
    stopForm = { stop };
    sKind = stop?.kind ?? 'activity';
    sTitle = stop?.title ?? '';
    sDay = stop ? stop.day : day;
    sPlace = stop?.place ?? '';
    sStart = stop?.start ?? '';
    sEnd = stop?.end ?? '';
    sNotes = stop?.notes ?? '';
  }
  async function saveStop() {
    const f = stopForm;
    const t = open;
    stopForm = null;
    if (!f || !t) return;
    const body = { kind: sKind, title: sTitle.trim(), day: sDay, place: sPlace, start: sDay ? sStart : '', end: sDay ? sEnd : '', notes: sNotes };
    if (f.stop) {
      const s = f.stop;
      await act(() => api.editTripStop(group.groupId, t.id, s.id, { baseRevision: s.revision, changeId: newChangeId(), ...body }), 'Could not save this stop.');
    } else {
      await act(() => api.addTripStop(group.groupId, t.id, { ...body, changeId: newChangeId() }), 'Could not save this stop.');
    }
  }
  async function removeStop(s: TripStop) {
    const t = open;
    stopForm = null;
    if (t) await act(() => api.removeTripStop(group.groupId, t.id, s.id), 'Could not remove this stop.');
  }
  async function place(order: Placed[]) {
    const t = open;
    if (!t) return;
    await act(async () => {
      stops = (await api.reorderTripStops(group.groupId, t.id, order)).stops;
    }, 'Could not move this stop.');
  }

  // Bookings: confirmation numbers. Sealed; only the trip's maker, whoever added one and the
  // readers the maker picked see them, whatever the trip is shared with.
  let bookingForm = $state<{ booking: TripBooking | null } | null>(null);
  let bKind = $state<TripBooking['kind']>('lodging');
  let bTitle = $state('');
  let bProvider = $state('');
  let bRef = $state('');
  let bStop = $state('');
  let bNotes = $state('');
  let bExpires = $state('');
  const bookingKinds: { id: TripBooking['kind']; label: string }[] = [
    { id: 'transport', label: 'Getting there' },
    { id: 'lodging', label: 'Place to stay' },
    { id: 'activity', label: 'Activity' },
    { id: 'other', label: 'Other' },
  ];
  function startBooking(b: TripBooking | null) {
    bookingForm = { booking: b };
    bKind = b?.kind ?? 'lodging';
    bTitle = b?.title ?? '';
    bProvider = b?.provider ?? '';
    bRef = b?.reference ?? '';
    bStop = b?.stop ?? '';
    bNotes = b?.notes ?? '';
    bExpires = b?.expires ?? '';
  }
  async function saveBooking() {
    const f = bookingForm;
    const t = open;
    bookingForm = null;
    if (!f || !t) return;
    const body = { kind: bKind, title: bTitle.trim(), stop: bStop, provider: bProvider, reference: bRef, notes: bNotes, expires: bExpires };
    if (f.booking) {
      const b = f.booking;
      await act(() => api.editTripBooking(group.groupId, t.id, b.id, { baseRevision: b.revision, changeId: newChangeId(), ...body }), 'Could not save this booking.');
    } else {
      await act(() => api.addTripBooking(group.groupId, t.id, { ...body, changeId: newChangeId() }), 'Could not save this booking.');
    }
  }
  async function removeBooking(b: TripBooking) {
    const t = open;
    bookingForm = null;
    if (t) await act(() => api.removeTripBooking(group.groupId, t.id, b.id), 'Could not remove this booking.');
  }
  const mine = $derived(open?.owner === group.membershipId);
  async function toggleReader(id: string) {
    const t = open;
    if (!t) return;
    const now = t.bookingReaders ?? [];
    const next = now.includes(id) ? now.filter((x) => x !== id) : [...now, id];
    await act(() => api.setTripBookingReaders(group.groupId, t.id, next), 'Could not change who can read the bookings.');
  }

  // Packing lists are ordinary checklists in Tasks, copied from a template; the trip only links them.
  let packTemplate = $state('');
  let packFor = $state<string[]>([]);
  async function startPacking() {
    const t = open;
    if (!t || !packTemplate) return;
    const body = { templateId: packTemplate, for: packFor, changeId: newChangeId() };
    packTemplate = '';
    packFor = [];
    await act(() => api.startTripPacking(group.groupId, t.id, body), 'Could not make this packing list.');
  }
  function togglePack(id: string) {
    packFor = packFor.includes(id) ? packFor.filter((x) => x !== id) : [...packFor, id];
  }
  // The calendar shows the trip's name and dates only, never the places or bookings.
  let calChoice = $state('');
  async function putOnCalendar() {
    const t = open;
    if (!t || !calChoice) return;
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    await act(() => api.addTripToCalendar(group.groupId, t.id, calChoice, zone), 'Could not put this trip on the calendar.');
  }
  async function offCalendar() {
    const t = open;
    if (t) await act(() => api.removeTripFromCalendar(group.groupId, t.id), 'Could not take this trip off the calendar.');
  }

  // Days shown: every day of a dated trip (so a stop can land on an empty day), plus any other with stops.
  const shown = $derived.by(() => {
    const groups = groupByDay(stops);
    const have = new Map(groups.map((g) => [g.day, g.stops]));
    const days = new Set([...tripDays(open?.start ?? '', open?.end ?? ''), ...groups.filter((g) => g.day).map((g) => g.day)]);
    const out = [...days].sort().map((d) => ({ day: d, stops: have.get(d) ?? [] }));
    out.push({ day: '', stops: have.get('') ?? [] });
    return out;
  });

  // Press, hold and drag. A mouse starts after a few pixels; a finger after a short hold, so a quick swipe still scrolls.
  let dragging = $state('');
  let over = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  let origin: { id: string; x: number; y: number; touch: boolean; el: HTMLElement; pid: number } | null = null;
  let moved = false;
  function begin(el: HTMLElement) {
    if (!origin) return;
    dragging = origin.id;
    el.setPointerCapture(origin.pid);
  }
  function down(e: PointerEvent, s: TripStop) {
    if (e.button > 0) return;
    const el = e.currentTarget as HTMLElement;
    origin = { id: s.id, x: e.clientX, y: e.clientY, touch: e.pointerType !== 'mouse', el, pid: e.pointerId };
    moved = false;
    if (origin.touch) timer = setTimeout(() => begin(el), 280);
  }
  function target(x: number, y: number): string {
    const el = (document.elementFromPoint(x, y) as HTMLElement | null)?.closest('[data-stop],[data-day]') as HTMLElement | null;
    if (!el) return '';
    return el.dataset.stop ? `stop|${el.dataset.stop}` : `day|${el.dataset.day ?? ''}`;
  }
  function move(e: PointerEvent) {
    if (!origin) return;
    if (!dragging) {
      const far = Math.hypot(e.clientX - origin.x, e.clientY - origin.y) > 6;
      if (origin.touch && far) {
        clearTimeout(timer);
        origin = null;
        return;
      }
      if (!origin.touch && far) begin(origin.el);
      return;
    }
    moved = true;
    e.preventDefault();
    over = target(e.clientX, e.clientY);
  }
  async function up() {
    clearTimeout(timer);
    const id = dragging;
    const to = over;
    dragging = '';
    over = '';
    origin = null;
    if (!id || !to) return;
    const [kind, v] = [to.split('|')[0], to.slice(to.indexOf('|') + 1)];
    if (kind === 'stop') {
      const t = stops.find((x) => x.id === v);
      if (t && t.id !== id) await place(moveStop(stops, id, t.day, t.id));
    } else await place(moveStop(stops, id, v, ''));
  }
  function keys(e: KeyboardEvent, s: TripStop) {
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault();
      const order = nudgeStop(stops, s.id, e.key === 'ArrowUp' ? 'up' : 'down');
      if (order) void place(order);
    }
  }
  function click(s: TripStop) {
    if (moved) {
      moved = false;
      return;
    }
    startStop(s);
  }
  const times = (s: TripStop) => (s.start ? (s.end ? `${s.start} to ${s.end}` : s.start) : '');
</script>

{#if open}
  <Card title={open.name}>
    <section class="trip" aria-label="Trip itinerary">
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      {#if open.archived}<p class="quiet" data-testid="archived-note">This trip is archived. It stays here with everything on it, and no reminders are sent.</p>{/if}
      <p class="quiet">{open.destination ? `${open.destination}. ` : ''}{span(open)}</p>
      <p class="quiet" data-testid="who-sees">{who(open)}{open.guests.length ? `. Also going: ${open.guests.join(', ')}` : ''}</p>
      {#if open.notes}<p>{open.notes}</p>{/if}
      <div class="row">
        <Button variant="secondary" onclick={() => { open = null; }}>All trips</Button>
        <Button onclick={() => startStop(null)}>Add a stop</Button>
        <Button variant="secondary" onclick={() => startTrip(open!)}>Change trip details</Button>
        {#if canPlan}<Button variant="secondary" onclick={() => startCopy(open!)}>Plan a trip like this</Button>{/if}
        {#if open.archived}
          <Button variant="secondary" onclick={() => void setArchived(false)}>Bring this trip back</Button>
        {:else}
          <Button variant="secondary" onclick={() => void setArchived(true)}>Archive this trip</Button>
        {/if}
        {#if open.audience.kind === 'everyone'}
          <Button variant="secondary" onclick={() => void share('selected')}>Limit to the travelers</Button>
        {:else}
          <Button variant="secondary" onclick={() => (confirmShare = true)}>Share with everyone</Button>
        {/if}
        <Button variant="secondary" onclick={() => (confirmRemove = true)}>Remove trip</Button>
      </div>
      <div class="day" data-testid="packing">
        <h3 class="dayname">Packing lists</h3>
        {#each packing as p (p.id)}<p class="quiet">{p.title}. Find it under Tasks, then Checklists.</p>{:else}<p class="quiet">No packing lists yet.</p>{/each}
        {#if templates.length}
          <label class="f">Start from a template
            <select bind:value={packTemplate}>
              <option value="">Choose one</option>
              {#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
            </select>
          </label>
          <fieldset class="who">
            <legend>Who is it for (none means just you)</legend>
            {#each [open.owner, ...open.travelers.filter((x) => x !== open!.owner)] as id (id)}
              <label class="check"><input type="checkbox" checked={packFor.includes(id)} onchange={() => togglePack(id)} /> {named(id)}</label>
            {/each}
          </fieldset>
          <Button disabled={!packTemplate} onclick={() => void startPacking()}>Make the list</Button>
        {:else}
          <p class="quiet">Save a packing template under Tasks to start lists from it.</p>
        {/if}
      </div>
      <div class="day" data-testid="calendar">
        <h3 class="dayname">Calendar</h3>
        {#if open.calendar}
          <p class="quiet">On the calendar as one entry from the first day to the last. It shows only the name and the dates.</p>
          <Button variant="secondary" onclick={() => void offCalendar()}>Take off the calendar</Button>
        {:else if !open.start}
          <p class="quiet">Give the trip its dates to put it on the calendar.</p>
        {:else}
          <label class="f">Calendar
            <select bind:value={calChoice}>
              <option value="">Choose one</option>
              {#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
            </select>
          </label>
          <p class="quiet">The entry shows only the name and the dates, never the places or bookings.</p>
          <Button disabled={!calChoice} onclick={() => void putOnCalendar()}>Put on the calendar</Button>
        {/if}
      </div>
      <div class="day" data-testid="votes">
        <h3 class="dayname">Votes</h3>
        <p class="quiet">Ask the {open.audience.kind === 'everyone' ? 'group' : 'travelers'} to choose, for example where to go. Only the people who can see the trip can see or answer a vote.</p>
        <Polls {api} {group} hostId={open.id} {members} />
      </div>
      <div class="day" data-testid="bookings">
        <h3 class="dayname">Bookings</h3>
        <p class="quiet">Confirmation numbers are sealed. Only {mine ? 'you' : named(open.owner)}, the person who added each one and the people picked below can see them, even when the trip is shared with everyone.</p>
        {#each bookings as b (b.id)}
          <button type="button" class="stop" onclick={() => startBooking(b)}>
            <span class="kind">{bookingKinds.find((k) => k.id === b.kind)?.label}</span>
            <strong>{b.title}</strong>
            {#if b.provider}<span class="quiet">{b.provider}</span>{/if}
            {#if b.reference}<span class="quiet">Reference {b.reference}</span>{/if}
            {#if b.expires}<span class="quiet">Runs out {b.expires}</span>{/if}
          </button>
        {:else}
          <p class="quiet">No bookings you can see.</p>
        {/each}
        <Button variant="secondary" onclick={() => startBooking(null)}>Add a booking</Button>
        {#if mine}
          <fieldset class="who">
            <legend>Who else can read the bookings</legend>
            {#each open.travelers.filter((x) => x !== open!.owner) as id (id)}
              <label class="check"><input type="checkbox" checked={(open.bookingReaders ?? []).includes(id)} onchange={() => void toggleReader(id)} /> {named(id)}</label>
            {:else}
              <p class="quiet">Add travelers to the trip to choose readers.</p>
            {/each}
          </fieldset>
        {/if}
      </div>
      {#each shown as g (g.day)}
        <div class={over === `day|${g.day}` ? 'day over' : 'day'} data-day={g.day}>
          <h3 class="dayname">{fmt(g.day)}</h3>
          {#each g.stops as s (s.id)}
            <button
              type="button"
              class={dragging === s.id ? 'stop lifted' : over === `stop|${s.id}` ? 'stop over' : 'stop'}
              data-stop={s.id}
              onpointerdown={(e) => down(e, s)}
              onpointermove={move}
              onpointerup={() => void up()}
              onpointercancel={() => { clearTimeout(timer); dragging = ''; over = ''; origin = null; }}
              onkeydown={(e) => keys(e, s)}
              onclick={() => click(s)}
              aria-label="{s.title}, {kindLabel(s.kind)}{times(s) ? ', ' + times(s) : ''}. Alt and the up or down arrow moves it."
            >
              <span class="kind">{kindLabel(s.kind)}</span>
              <strong>{s.title}</strong>
              {#if times(s)}<span class="quiet">{times(s)}</span>{/if}
              {#if s.place}<span class="quiet">{s.place}</span>{/if}
            </button>
          {:else}
            <p class="quiet">Nothing planned.</p>
          {/each}
          <Button variant="secondary" onclick={() => startStop(null, g.day)}>Add a stop{g.day ? ' on this day' : ''}</Button>
        </div>
      {/each}
    </section>
  </Card>
{:else}
  {#snippet planButton()}<Button onclick={() => startTrip('new')}>Plan a trip</Button>{/snippet}
  <Card title="Trips">
    <section class="trip" aria-label="Trips">
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      {#if loading}
        <Skeleton />
      {:else if !trips.length}
        <EmptyState what={canPlan ? 'No trips yet. Plan one and add the stops along the way.' : 'No trips yet.'} add={canPlan ? planButton : undefined} />
      {:else}
        {#if canPlan}<div class="row"><Button onclick={() => startTrip('new')}>Plan a trip</Button></div>{/if}
        {#if !live.length}<p class="quiet">No current trips.</p>{/if}
        <ul class="list">
          {#each live as t (t.id)}
            <li>
              <button type="button" class="tripbtn" onclick={() => void show(t)}>
                <strong>{t.name}</strong>
                <span class="quiet">{t.destination ? `${t.destination}. ` : ''}{span(t)}</span>
                <span class="quiet">{t.audience.kind === 'everyone' ? 'Whole group' : 'Only the people on it'}</span>
              </button>
            </li>
          {/each}
        </ul>
        {#if kept.length}
          <div class="row"><Button variant="secondary" onclick={() => (showArchived = !showArchived)}>{showArchived ? 'Hide archived trips' : `Archived trips (${kept.length})`}</Button></div>
          {#if showArchived}
            <ul class="list" data-testid="archived-trips">
              {#each kept as t (t.id)}
                <li>
                  <button type="button" class="tripbtn" onclick={() => void show(t)}>
                    <strong>{t.name}</strong>
                    <span class="quiet">{t.destination ? `${t.destination}. ` : ''}{span(t)}</span>
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
        {/if}
      {/if}
    </section>
  </Card>
{/if}

{#if editing}
  <Dialog open={true} title={copyFrom ? 'Plan a trip like this one' : editing === 'new' ? 'Plan a trip' : 'Trip details'} onclose={() => (editing = null)}>
    <Field label="Name" bind:value={fName} required />
    {#if copyFrom}
      <p class="quiet" data-testid="copy-note">Brings the place, the notes and the stops from {copyFrom.name}, moved to the first day you pick. It does not bring bookings, confirmation numbers, votes, packing lists or the people going.</p>
    {:else}
      <Field label="Where to" bind:value={fPlace} />
    {/if}
    <Field label="First day" type="date" bind:value={fStart} />
    <Field label="Last day" type="date" bind:value={fEnd} />
    {#if !copyFrom}
      <label class="f">Notes
        <textarea bind:value={fNotes} maxlength="4000" rows="3"></textarea>
      </label>
    {/if}
    <fieldset class="who">
      <legend>Who is going from this group</legend>
      {#each members.filter((m) => !m.suspended) as m (m.membershipId)}
        <label class="check"><input type="checkbox" checked={fTravelers.includes(m.membershipId)} onchange={() => toggleTraveler(m.membershipId)} /> {m.displayName}</label>
      {/each}
      <p class="quiet">Only you and the people you tick can see a new trip.</p>
    </fieldset>
    <Field label="Others going (names, separated by commas)" bind:value={fGuests} />
    {#snippet actions()}
      <Button disabled={!fName.trim()} onclick={() => void saveTrip()}>Save</Button>
      <Button variant="secondary" onclick={() => (editing = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if stopForm}
  <Dialog open={true} title={stopForm.stop ? 'Change this stop' : 'Add a stop'} onclose={() => (stopForm = null)}>
    <label class="f">What kind
      <select bind:value={sKind}>
        {#each kinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
      </select>
    </label>
    <Field label="Title" bind:value={sTitle} required />
    <label class="f">Day
      <select bind:value={sDay}>
        <option value="">Not planned for a day yet</option>
        {#each tripDays(open?.start ?? '', open?.end ?? '') as d (d)}<option value={d}>{fmt(d)}</option>{/each}
      </select>
    </label>
    {#if sDay}
      <Field label="From" type="time" bind:value={sStart} />
      <Field label="Until" type="time" bind:value={sEnd} />
    {/if}
    <Field label="Place" bind:value={sPlace} />
    <label class="f">Notes
      <textarea bind:value={sNotes} maxlength="2000" rows="3"></textarea>
    </label>
    {#snippet actions()}
      <Button disabled={!sTitle.trim()} onclick={() => void saveStop()}>Save</Button>
      {#if stopForm?.stop}<Button variant="secondary" onclick={() => void removeStop(stopForm!.stop!)}>Remove</Button>{/if}
      <Button variant="secondary" onclick={() => (stopForm = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if bookingForm}
  <Dialog open={true} title={bookingForm.booking ? 'Change this booking' : 'Add a booking'} onclose={() => (bookingForm = null)}>
    <label class="f">What kind
      <select bind:value={bKind}>
        {#each bookingKinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
      </select>
    </label>
    <Field label="Title" bind:value={bTitle} required />
    <Field label="Company" bind:value={bProvider} />
    <Field label="Confirmation number" bind:value={bRef} />
    <Field label="Document runs out" type="date" bind:value={bExpires} />
    <p class="quiet">For a passport or other travel document. Close to the trip, the people who can read this booking are reminded to check it, without its details.</p>
    <label class="f">Goes with this stop
      <select bind:value={bStop}>
        <option value="">None</option>
        {#each stops as s (s.id)}<option value={s.id}>{s.title}</option>{/each}
      </select>
    </label>
    <label class="f">Notes
      <textarea bind:value={bNotes} maxlength="2000" rows="3"></textarea>
    </label>
    {#snippet actions()}
      <Button disabled={!bTitle.trim()} onclick={() => void saveBooking()}>Save</Button>
      {#if bookingForm?.booking}<Button variant="secondary" onclick={() => void removeBooking(bookingForm!.booking!)}>Remove</Button>{/if}
      <Button variant="secondary" onclick={() => (bookingForm = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if confirmShare}
  <Dialog open={true} title="Share with everyone" onclose={() => (confirmShare = false)}>
    <p>Everyone in this group will be able to see this trip and every stop on it. You can limit it to the travelers again later.</p>
    {#snippet actions()}
      <Button onclick={() => void share('everyone')}>Share with everyone</Button>
      <Button variant="secondary" onclick={() => (confirmShare = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if confirmRemove}
  <Dialog open={true} title="Remove this trip" onclose={() => (confirmRemove = false)}>
    <p>The trip and all its stops go to the recycle bin.</p>
    {#snippet actions()}
      <Button onclick={() => void removeTrip()}>Remove trip</Button>
      <Button variant="secondary" onclick={() => (confirmRemove = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .trip { display: grid; gap: var(--s3); min-width: 0; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .quiet { color: var(--c-muted); margin: 0; font-size: var(--font-hint); overflow-wrap: anywhere; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .tripbtn { display: grid; gap: var(--s1); width: 100%; text-align: left; font: inherit; min-height: var(--control-min); padding: var(--s3); border: 2px solid var(--c-line); border-radius: var(--r-tile); background: var(--c-surface); color: var(--c-text); cursor: pointer; overflow-wrap: anywhere; }
  .day { display: grid; gap: var(--s2); padding: var(--s3); border: 2px solid var(--c-line); border-radius: var(--r-tile); min-width: 0; }
  .day.over { border-color: var(--c-accent); }
  .dayname { margin: 0; font-size: var(--font-card); }
  .stop { display: grid; gap: var(--s1); width: 100%; text-align: left; font: inherit; min-height: var(--control-min); padding: var(--s2) var(--s3); border: 2px solid var(--c-text); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); touch-action: pan-y; user-select: none; cursor: grab; overflow-wrap: anywhere; }
  .stop.over { border-color: var(--c-accent); }
  .stop.lifted { opacity: 0.7; cursor: grabbing; }
  .kind { color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); }
  .f textarea, .f select { font: inherit; padding: var(--s2); border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); min-width: 0; }
  .who { border: 2px solid var(--c-line); border-radius: var(--r-field); padding: var(--s3); display: grid; gap: var(--s2); }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
</style>
