<script lang="ts">
  import { onDestroy, onMount, setContext } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Me } from '../api/client';
  import { chooseActive, loadActive, saveActive, usable, whyUnavailable } from '../lib/groups';
  import { Feed } from '../lib/feed';
  import { Live, type LiveState } from '../lib/live';
  import { offlineChanges } from '../lib/offlineChanges';
  import OfflineBanner from './OfflineBanner.svelte';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import Home from '../home/Home.svelte';
  import Simulator from '../home/Simulator.svelte';
  import Tasks from '../tasks/Tasks.svelte';
  import Calendar from '../calendar/Calendar.svelte';
  import Nav from '../shell/Nav.svelte';
  import FamilyFeed from '../feedscreen/FamilyFeed.svelte';
  import Search from '../search/Search.svelte';
  import { isSearchHash, isShortcut, queryFromHash, routeFor, type Hit } from '../search/plan';
  import BulletinBoard from '../boardscreen/BulletinBoard.svelte';
  import { fromHash, type Section } from '../shell/sections';
  import { currentPlace, placesFor } from '../shell/places';
  import { RAIL_EVENT, readRail, withRailOrder } from '../shell/railOrder';
  import People from '../people/People.svelte';
  import ExportData from '../exports/ExportData.svelte';
  import DayProfiles from '../dayprofiles/DayProfiles.svelte';
  import Notifications from '../notifications/Notifications.svelte';
  import AgentAccess from '../agents/AgentAccess.svelte';
  import ServerConsole from '../server/ServerConsole.svelte';
  import Tools from '../tools/Tools.svelte';
  import MapScreen from '../map/Map.svelte';
  import SafetyScreen from '../safety/Safety.svelte';
  import ChatScreen from '../chat/Chat.svelte';
  import Maintenance from '../maintenance/Maintenance.svelte';
  import Trips from '../trips/Trips.svelte';
  import Health from '../health/Health.svelte';
  import Ledger from '../ledger/Ledger.svelte';
  import MealBook from '../meals/MealBook.svelte';
  import ProfileBook from '../profiles/ProfileBook.svelte';
  import Vault from '../profiles/Vault.svelte';
  import Appearance from './Appearance.svelte';
  import Displays from '../displays/Displays.svelte';
  import Cameras from '../cameras/Cameras.svelte';
  import ScreenTime from '../launcher/ScreenTime.svelte';
  import { assetFromHash, featureFromHash, featureHash, features, groupedFeatures, visibleFeatures, type FeatureId } from '../shell/features';

  let { api, me, onSignOut, demo = false }: { api: Api; me: Me; onSignOut: () => void; demo?: boolean } = $props();

  let groups = $state<GroupMembership[]>([]);
  let unread = $state<Record<string, number>>({});
  let activeId = $state<string | null>(null);
  let loading = $state(true);
  let error = $state('');
  let creating = $state(false);
  let newName = $state('');
  let newDisplay = $state('');
  let busy = $state(false);
  let managing = $state(false);
  let myTaskChanges = $state(0);
  let liveState = $state<LiveState>('connecting');
  let changesSeen = $state(0);
  let browserOnline = $state(navigator.onLine);
  let pending = $state(0);
  const cleanups: (() => void)[] = [];
  const offline = $derived(!browserOnline || liveState === 'offline');

  let feed: Feed | null = null;
  let live: Live | null = null;

  // Where in the app the person is: the location hash names it, so the back button,
  // a bookmark and a shared link all work. With no usable group the only place is Groups.
  let section = $state<Section>(fromHash(location.hash));
  // The Family Feed opens from its Home tile at #/feed; it is not a bottom-bar place.
  const isFeed = (h: string) => /^#\/feed(\/|\?|$)/.test(h);
  const isBoard = (h: string) => /^#\/board(\/|\?|$)/.test(h);
  let feedOpen = $state(isFeed(location.hash));
  let boardOpen = $state(isBoard(location.hash));
  // Universal Search opens at #/search?q=...; it also opens with the slash key.
  let searchOpen = $state(isSearchHash(location.hash));
  let hashNow = $state(location.hash);
  let feature = $state<FeatureId | null>(featureFromHash(location.hash));
  let viewable = $state<Set<string>>(new Set());
  let hasCameras = $state(false);
  const onHash = () => {
    section = fromHash(location.hash);
    feature = featureFromHash(location.hash);
    feedOpen = isFeed(location.hash);
    boardOpen = isBoard(location.hash);
    searchOpen = isSearchHash(location.hash);
    hashNow = location.hash;
  };
  const onKey = (e: KeyboardEvent) => {
    if (isShortcut(e)) {
      e.preventDefault();
      location.hash = '#/search';
    }
  };
  // A result opens in its own group, on its module's screen.
  async function openHit(h: Hit) {
    if (h.groupId !== activeId) await open(h.groupId);
    location.hash = routeFor(h);
  }

  const active = $derived(groups.find((g) => g.groupId === activeId) ?? null);

  const shown = $derived<Section>(active ? section : 'groups');

  // What this person may view here decides which Groups features are listed.
  $effect(() => {
    const g = active;
    if (!g) return;
    api
      .permissions(g.groupId, g.membershipId)
      .then((r) => (viewable = new Set(r.entries.filter((e) => e.action === 'view' && e.allowed).map((e) => e.area))))
      .catch(() => (viewable = new Set()));
  });
  // Cameras are granted one at a time, so the list asks the server whether this person may see any.
  $effect(() => {
    const g = active;
    void changesSeen;
    if (!g) return;
    api
      .cameras(g.groupId)
      .then((r) => (hasCameras = r.cameras.length > 0))
      .catch(() => (hasCameras = false));
  });
  const listed = $derived(active ? visibleFeatures({ isGroupAdmin: active.isGroupAdmin, serverAdmin: me.serverAdmin === true, viewable, hasCameras }) : []);
  const openFeature = $derived(feature && listed.some((f) => f.id === feature) ? feature : null);
  const featureLabel = $derived(features.find((f) => f.id === openFeature)?.label ?? '');
  // The rail and the bar list the places this person may use; the current one is marked.
  // The left bar's order is a choice made in this browser (Settings, Appearance).
  let railSaved = $state(readRail(localStorage));
  $effect(() => {
    const on = () => (railSaved = readRail(localStorage));
    window.addEventListener(RAIL_EVENT, on);
    return () => window.removeEventListener(RAIL_EVENT, on);
  });
  const navPlaces = $derived(withRailOrder(placesFor(listed), railSaved));
  const currentId = $derived(currentPlace(shown, openFeature, navPlaces));
  const navBadges = $derived<Record<string, number>>(active && unread[active.groupId] ? { chat: unread[active.groupId] } : {});
  // The page header: Home is headed by the group's own name, every other page by its own.
  const heading = $derived.by(() => {
    if (searchOpen) return { title: 'Search', hint: '' };
    if (shown === 'home' && boardOpen) return { title: 'Bulletin Board', hint: '' };
    if (shown === 'home' && feedOpen) return { title: 'Family Feed', hint: '' };
    if (shown === 'home' && active) return { title: active.groupName, hint: `You are ${active.displayName}` };
    if (shown === 'calendar') return { title: 'Calendar', hint: "The family's shared calendar, with outside calendars too" };
    if (shown === 'tasks') return { title: 'Tasks', hint: 'To-dos and checklists, chores with stars, and routines that come round at their times' };
    if (openFeature) return { title: featureLabel, hint: features.find((f) => f.id === openFeature)?.hint ?? '' };
    return { title: 'Groups', hint: active ? `Everything in ${active.groupName}, and your groups` : '' };
  });
  setContext('pageTitle', { get title() { return heading.title; } });
  const railFeature = $derived(openFeature !== null && navPlaces.some((p) => p.feature === openFeature));

  function startLive() {
    feed = new Feed(api, localStorage, (_g, c) => (changesSeen += c.length));
    live = new Live(
      () => localStorage.getItem('famlogic.session') && JSON.parse(localStorage.getItem('famlogic.session')!).token,
      (h) => {
        // Something moved in a group: catch up the one in view, and refresh the counters.
        if (h.group === activeId) void feed?.catchUp(h.group).catch(() => {});
        void api.unread().then((u) => (unread = { ...u.counts, ...(activeId ? { [activeId]: 0 } : {}) })).catch(() => {});
      },
      (s) => (liveState = s),
    );
    live.start();
  }

  async function refresh() {
    try {
      const [gs, un] = await Promise.all([api.groups(), api.unread()]);
      groups = gs.groups;
      unread = un.counts;
      // An asset link names its group; use it when this person belongs to it.
      const link = assetFromHash(location.hash);
      const linked = link ? groups.find((g) => g.groupId === link.groupId) : undefined;
      activeId = (linked ?? chooseActive(groups, loadActive(localStorage)))?.groupId ?? null;
      if (activeId) await open(activeId, false);
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      loading = false;
    }
  }

  // The asset an asset link names, for the group it names only.
  const linkedAsset = (groupId: string) => {
    const l = assetFromHash(location.hash);
    return l && l.groupId === groupId ? l.assetId : null;
  };

  async function open(groupId: string, remember = true) {
    activeId = groupId;
    if (remember) saveActive(localStorage, groupId);
    try {
      await api.openGroup(groupId);
      unread = { ...unread, [groupId]: 0 };
    } catch {
      /* the count clears next time */
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const made = await api.createGroup(newName.trim(), newDisplay.trim() || me.username);
      groups = [...groups, made];
      await open(made.groupId);
      creating = false;
      newName = '';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function countPending() {
    try {
      pending = await offlineChanges.pendingCount();
    } catch {
      /* the outbox is unavailable in this browser; the count stays at zero */
    }
  }
  // Send what waited while there was no connection, then show the result.
  async function sendWaiting() {
    try {
      const r = await offlineChanges.flush(api);
      if (r.sent) myTaskChanges++;
    } finally {
      await countPending();
    }
  }

  const goOnline = () => {
    browserOnline = true;
    void sendWaiting();
  };
  const goOffline = () => (browserOnline = false);

  onMount(() => {
    window.addEventListener('hashchange', onHash);
    window.addEventListener('keydown', onKey);
    window.addEventListener('online', goOnline);
    window.addEventListener('offline', goOffline);
    void sendWaiting();
    const stopQueue = offlineChanges.subscribe(() => void countPending());
    cleanups.push(stopQueue);
    void refresh().then(() => {
      startLive();
      if (activeId) void feed?.catchUp(activeId).catch(() => {});
    });
  });
  onDestroy(() => {
    for (const f of cleanups) f();
    live?.stop();
    window.removeEventListener('hashchange', onHash);
    window.removeEventListener('keydown', onKey);
    window.removeEventListener('online', goOnline);
    window.removeEventListener('offline', goOffline);
  });
</script>

{#if offline}<OfflineBanner {pending} />{/if}

<div class="frame">
{#if !loading && active}<Nav places={navPlaces} current={currentId} badges={navBadges} />{/if}
<main class="content">
{#if demo}
  <Banner kind="info">Demo: a made-up family. It starts fresh when the server restarts and sends nothing to anyone.</Banner>
{/if}
{#if loading}
  <Skeleton lines={3} />
{:else if !active}
  <header class="head"><h1>FamLogic</h1></header>
  {#if groups.length > 0}
    {#each groups as g (g.groupId)}
      {#if whyUnavailable(g)}<p><strong>{g.groupName}</strong>: {whyUnavailable(g)}</p>{/if}
    {/each}
  {:else}
    <p class="quiet">You are not in a group yet. Create one below, or ask a group admin for an invitation.</p>
  {/if}
{:else}
  <header class="head">
    <div class="titles">
      <h1 class:family={shown === 'home' && !feedOpen && !boardOpen && !searchOpen}>{heading.title}</h1>
      <p class="quiet hint" aria-live="polite">
        {heading.hint ? heading.hint + ' · ' : ''}{offline ? 'Offline' : 'Live updates ' + (liveState === 'live' ? 'on' : liveState === 'connecting' ? 'connecting' : 'reconnecting')}
      </p>
    </div>
    <div class="actions" id="home-actions"></div>
    {#if groups.filter(usable).length > 1}
      <label class="switch"><span class="sr">Group</span>
        <select value={active.groupId} onchange={(e) => open((e.currentTarget as HTMLSelectElement).value)}>
          {#each groups.filter(usable) as g (g.groupId)}<option value={g.groupId}>{g.groupName}</option>{/each}
        </select>
      </label>
    {/if}
  </header>
{/if}

{#if !loading && active}
  <!-- Home and the calendar use the full width; lists and forms stay a readable width. -->
  <div class={shown === 'home' || shown === 'calendar' ? undefined : 'measure'}>
  {#if searchOpen}
    <p><a class="back" href="#/home">Back to Home</a></p>
    {#key hashNow}<Search {api} groups={groups.filter(usable)} initialQuery={queryFromHash(hashNow)} onopen={openHit} />{/key}
  {:else if shown === 'home' && boardOpen}
    {#key active.groupId}<BulletinBoard {api} group={active} refresh={changesSeen} />{/key}
  {:else if shown === 'home' && feedOpen}
    {#key active.groupId}<FamilyFeed {api} group={active} refresh={changesSeen} />{/key}
  {:else if shown === 'home'}
    <Home {api} group={active} {groups} unread={unread[active.groupId] ?? 0} refresh={changesSeen + myTaskChanges} serverAdmin={me.serverAdmin === true} />
    {#if active.isGroupAdmin}
      <Button variant="secondary" onclick={() => (managing = !managing)}>{managing ? 'Close member Homes' : 'Manage member Homes'}</Button>
      {#if managing}<Simulator {api} group={active} />{/if}
    {/if}
  {:else if shown === 'calendar'}
    {#key active.groupId}<Calendar {api} group={active} refresh={changesSeen} />{/key}
  {:else if shown === 'tasks'}
    {#key active.groupId}<Tasks {api} group={active} refresh={changesSeen} onchanged={() => myTaskChanges++} />{/key}
  {:else if openFeature}
    {#if !railFeature}<p><a class="back" href="#/groups">Back to Groups</a></p>{/if}
    {#key active.groupId}
      {#if openFeature === 'people'}<People {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'tools'}<Tools {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'meals'}<MealBook {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'map'}<MapScreen {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'chat'}<ChatScreen {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'safety'}<SafetyScreen {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'pantry'}<MealBook {api} group={active} refresh={changesSeen} start="stock" />
      {:else if openFeature === 'recipes'}<MealBook {api} group={active} refresh={changesSeen} start="recipes" />
      {:else if openFeature === 'profiles'}<ProfileBook {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'contacts'}<ProfileBook {api} group={active} refresh={changesSeen} start="contacts" />
      {:else if openFeature === 'health'}<Health {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'trips'}<Trips {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'ledger'}<Ledger {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'maintenance'}<Maintenance {api} group={active} refresh={changesSeen} linkedAsset={linkedAsset(active.groupId)} />
      {:else if openFeature === 'displays'}<Displays {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'cameras'}<Cameras {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'screentime'}<ScreenTime {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'vault'}<Vault {api} group={active} refresh={changesSeen} />
      {:else if openFeature === 'server'}<ServerConsole {api} group={active} />
      {:else if openFeature === 'notifications'}<Notifications {api} group={active} />
      {:else if openFeature === 'agents'}<AgentAccess {api} group={active} />
      {:else if openFeature === 'dayprofiles'}<DayProfiles {api} group={active} />
      {:else if openFeature === 'export'}<ExportData {api} group={active} />
      {:else}<Card title="Appearance"><Appearance /></Card>
      {/if}
    {/key}
  {:else}
    <Card>
      {#each groupedFeatures(listed) as h (h.id)}
        <h2 class="fhead">{h.label}</h2>
        <ul class="features">
          {#each h.items as f (f.id)}
            <li><a class="feature" href={featureHash(f.id)}><span class="fname">{f.label}</span><span class="fhint">{f.hint}</span></a></li>
          {/each}
        </ul>
      {/each}
    </Card>
  {/if}
  </div>
{/if}

{#if !loading && shown === 'groups' && !openFeature && groups.length > 0}
  <h2 class="your">Your groups</h2>
  <ul class="groups">
    {#each groups as g (g.groupId)}
      <li class={g.groupId === activeId ? 'active' : ''}>
        <button type="button" class="group" disabled={!usable(g)} onclick={() => open(g.groupId)} aria-current={g.groupId === activeId ? 'true' : undefined}>
          <span class="name">{g.groupName}</span>
          <span class="meta">
            {g.isGroupAdmin ? 'Group admin' : 'Member'} as {g.displayName}
          </span>
          {#if unread[g.groupId]}
            <span class="badge" aria-label="{unread[g.groupId]} unread">{unread[g.groupId]}</span>
          {/if}
        </button>
        {#if whyUnavailable(g)}<p class="why">{whyUnavailable(g)}</p>{/if}
      </li>
    {/each}
  </ul>
{/if}

{#if error}<Banner kind="error">{error}</Banner>{/if}

{#if !loading && shown === 'groups' && !openFeature}
  {#if creating}
    <Card title="New group">
      <form onsubmit={create}>
        <Field label="Group name" bind:value={newName} required />
        <Field label="Your name in this group" bind:value={newDisplay} />
        <div class="row">
          <Button type="submit" busy={busy}>Create group</Button>
          <Button variant="secondary" onclick={() => (creating = false)}>Cancel</Button>
        </div>
      </form>
    </Card>
  {:else}
    <div class="row">
      <Button onclick={() => (creating = true)}>New group</Button>
      <Button variant="secondary" onclick={onSignOut}>Sign out</Button>
    </div>
  {/if}
{/if}
</main>
</div>

<style>
  .frame { display: block; }
  .content { min-width: 0; padding: var(--s4) var(--s4) 6rem; }
  .head { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--s3); flex-wrap: wrap; margin: 0 0 var(--s4); }
  .titles { min-width: 0; }
  .head h1 { margin: 0; font-size: var(--font-title); overflow-wrap: anywhere; }
  .head h1.family { color: var(--c-secondary); }
  .hint { margin: var(--s1) 0 0; font-size: var(--font-hint); }
  .titles { flex: 1 1 auto; }
  .actions { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: flex-end; margin-left: auto; }
  .actions:empty { display: none; }
  @media (max-width: 599px) {
    .head { flex-wrap: nowrap; align-items: center; }
    .titles { min-width: 0; }
    .actions { flex-wrap: nowrap; gap: var(--s1); flex: none; }
    .head h1 { font-size: 1.4rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .head .hint { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  }
  .head { margin-bottom: var(--s3); }
  .switch select { font: inherit; min-height: var(--control-min); border-radius: var(--r-field); background: var(--c-surface-2); color: var(--c-text); border: 2px solid transparent; padding: 0 var(--s3); }
  .switch select:focus-visible { border-color: var(--c-accent); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  @media (min-width: 600px) {
    .frame { display: flex; align-items: flex-start; }
    .content { flex: 1 1 0; padding: var(--s5) var(--s5) var(--s5) var(--s2); }
  }
  .measure { max-width: 80rem; }
  .back { display: inline-flex; align-items: center; min-height: var(--control-min); color: var(--c-text); text-decoration: underline; }
  .features { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); grid-template-columns: repeat(auto-fill, minmax(min(18rem, 100%), 1fr)); }
  .feature { display: grid; gap: var(--s1); min-height: var(--control-min); padding: var(--s3) var(--s4); background: var(--c-surface-2); border-radius: var(--r-field); text-decoration: none; color: inherit; min-width: 0; overflow-wrap: anywhere; }
  .fhead { margin: var(--s4) 0 var(--s2); font-family: inherit; font-size: var(--font-hint); color: var(--c-muted); font-weight: 700; letter-spacing: 0.07em; text-transform: uppercase; }
  .feature:hover { background: var(--c-accent-soft); }
  .fname { font-weight: 600; }
  .fhint { color: var(--c-muted); font-size: var(--font-hint); }
  .your {
    margin: var(--s5) 0 var(--s3);
    font-size: var(--font-body);
    color: var(--c-muted);
  }
  .groups {
    list-style: none;
    margin: 0 0 var(--s5);
    padding: 0;
    display: grid;
    gap: var(--s3);
  }
  .group {
    font: inherit;
    width: 100%;
    min-height: var(--control-min);
    display: grid;
    grid-template-columns: 1fr auto;
    gap: var(--s1) var(--s3);
    text-align: left;
    background: var(--c-surface);
    color: var(--c-text);
    border: 2px solid var(--c-line);
    border-radius: var(--r-tile);
    padding: var(--s3) var(--s4);
    cursor: pointer;
  }
  li.active .group {
    border-color: var(--c-accent);
    background: var(--c-accent-soft);
  }
  li.active .name::before {
    content: '\2713  ';
  }
  .group:disabled {
    opacity: 0.6;
    cursor: default;
    border-style: dashed;
  }
  .name {
    font-weight: 700;
  }
  .meta {
    grid-column: 1;
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .badge {
    grid-row: 1 / span 2;
    grid-column: 2;
    align-self: center;
    min-width: 1.5rem;
    text-align: center;
    background: var(--c-accent);
    color: var(--c-on-accent);
    border-radius: var(--r-button);
    padding: 0 var(--s2);
    font-weight: 700;
  }
  .why {
    margin: var(--s1) var(--s1) 0;
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .row {
    display: flex;
    gap: var(--s3);
    flex-wrap: wrap;
  }
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
</style>
