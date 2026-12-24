<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { ApiError, type BoardNotice, type DisplayScreen, type GroupMembership, type Timeline } from '../api/client';
  import { activeBlock, minuteIn, segments } from './daybar';
  import { ScreenApi } from './screenApi';
  import { clearToken, clearWaiting, pageIndex, readToken, readWaiting, saveToken, saveWaiting, type Waiting } from '../lib/screen';
  import { isNight, pinnedIndex, schemeNow } from './schedule';
  import Clock from '../home/tiles/Clock.svelte';
  import UpcomingEvents from '../home/tiles/UpcomingEvents.svelte';
  import MealsToday from '../home/tiles/MealsToday.svelte';
  import BoardTile from '../home/tiles/BoardTile.svelte';
  import WhoIsHere from './WhoIsHere.svelte';
  import FeedTile from '../home/tiles/FeedTile.svelte';
  import FamilyMembers from '../home/tiles/FamilyMembers.svelte';
  import WakeClock from '../home/tiles/WakeClock.svelte';
  import ChecklistsOpen from '../home/tiles/ChecklistsOpen.svelte';
  import ShoppingList from '../home/tiles/ShoppingList.svelte';
  import MaintenanceDue from '../home/tiles/MaintenanceDue.svelte';
  import PictureFrame from './PictureFrame.svelte';
  import CameraTile from './CameraTile.svelte';
  import catalogFile from '../home/catalog.gen.json';

  // A shared screen: TV, wall tablet or counter display. It signs in as itself,
  // with a code a group admin enters, and shows only what its own permissions
  // allow. It never holds anyone's account.
  let token = $state<string | null>(readToken(localStorage));
  const api = new ScreenApi(undefined, () => token);
  // A screen belongs to one group and the server knows which, so the tiles are given one stand-in source.
  const sources = [{ groupId: 'screen', groupName: '' } as GroupMembership];
  let refreshNo = $state(0);

  let waiting = $state<Waiting | null>(null);
  let screen = $state<DisplayScreen | null>(null);
  let message = $state('');
  let now = $state(new Date());
  let startedAt = Date.now();
  let paused = $state(false);
  let manual = $state<number | null>(null);
  let idleSince = Date.now();
  let idle = $state(false);
  const timers: ReturnType<typeof setInterval>[] = [];

  const tileLabel = (id: string) => (catalogFile.tiles as { id: string; label: string }[]).find((t) => t.id === id)?.label ?? id;
  const tileEmpty = (id: string) => (catalogFile.tiles as { id: string; empty?: string }[]).find((t) => t.id === id)?.empty ?? '';

  async function wait() {
    const w = readWaiting(localStorage, new Date());
    if (w) {
      waiting = w;
      return;
    }
    try {
      const p = await api.startDisplayPairing();
      waiting = { id: p.id, code: p.code, secret: p.secret, expiresAt: p.expiresAt };
      saveWaiting(localStorage, waiting);
      message = '';
    } catch (e) {
      waiting = null;
      message = e instanceof ApiError && e.status === 0 ? 'Cannot reach the server. Check the connection and try again.' : 'Cannot get a code just now. Trying again.';
    }
  }

  async function poll() {
    if (token) return;
    if (!waiting || new Date(waiting.expiresAt) <= new Date()) {
      clearWaiting(localStorage);
      await wait();
      return;
    }
    try {
      const r = await api.claimDisplayPairing(waiting.id, waiting.secret);
      if (r.status === 'paired' && r.token) {
        token = r.token;
        saveToken(localStorage, r.token);
        clearWaiting(localStorage);
        waiting = null;
        await refresh();
      }
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        clearWaiting(localStorage);
        waiting = null;
        await wait();
      }
    }
  }

  // Messages and quiet time sent to this screen from someone's phone. Checked often, since they last only minutes.
  let notices = $state<{ id: string; kind: string; text?: string; endsAt: string }[]>([]);
  async function loadNotices() {
    if (!token) return;
    try {
      notices = (await api.screenNotices()).notices;
    } catch {
      // Keep what is showing; the expiry time still ends it.
    }
  }
  const live = $derived(notices.filter((n) => new Date(n.endsAt) > now));
  const messages = $derived(live.filter((n) => n.kind === 'message'));
  const quiet = $derived(live.some((n) => n.kind === 'quiet'));

  let announcements = $state<BoardNotice[]>([]);
  let announceAt = $state(0);
  async function loadAnnouncements(sc: DisplayScreen) {
    if (!sc.viewer.modules.includes('board')) {
      announcements = [];
      return;
    }
    try {
      announcements = (await api.displayAnnouncements()).notices;
    } catch {
      announcements = [];
    }
  }
  const announcement = $derived(announcements.length ? announcements[announceAt % announcements.length] : null);
  let dayBar = $state<Timeline | null>(null);
  async function loadDayBar(sc: DisplayScreen) {
    if (!sc.profile?.timeline.enabled || !sc.profile.timeline.timelineId) {
      dayBar = null;
      return;
    }
    try {
      dayBar = await api.displayTimeline();
    } catch {
      dayBar = null;
    }
  }

  async function refresh() {
    if (!token) return;
    try {
      screen = await api.displayScreen();
      await loadDayBar(screen);
      await loadAnnouncements(screen);
      await loadNotices();
      refreshNo += 1;
      message = '';
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        // Unpaired, retired or locked: clear everything private and ask for a new code.
        clearToken(localStorage);
        token = null;
        screen = null;
        await wait();
      } else {
        message = 'Cannot reach the server. Showing the last settings.';
      }
    }
  }

  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const profile = $derived(screen?.profile ?? null);
  const pinned = $derived(profile ? pinnedIndex(profile.pages, profile.schedule, now, zone) : -1);
  const index = $derived(
    manual !== null && profile ? Math.min(manual, profile.pages.length - 1) : profile ? pageIndex(profile.pages.length, pinned, profile.rotation.enabled && !paused, profile.rotation.seconds, (now.getTime() - startedAt) / 1000) : 0,
  );
  const page = $derived(profile?.pages[index]);
  const night = $derived(profile ? isNight(profile.dimming, now, zone) : false);
  const nightMode = $derived(quiet ? 'clock' : night ? (profile?.dimming.nightMode ?? 'dim') : '');
  // The profile may fix light or dark, or make the screen light by day; the screen follows it on its own page only.
  const scheme = $derived(profile ? schemeNow(profile.appearance, now, zone) : '');
  $effect(() => {
    const root = document.documentElement;
    const own = root.dataset.scheme;
    if (scheme) root.dataset.scheme = scheme;
    return () => {
      if (own === undefined) delete root.dataset.scheme;
      else root.dataset.scheme = own;
    };
  });
  // The profile may name a colour theme. It is how this screen looks and nothing else, and it is gone when the page is.
  const themeId = $derived(profile?.theme ?? '');
  $effect(() => {
    const root = document.documentElement;
    const own = root.dataset.theme;
    if (themeId) root.dataset.theme = themeId;
    return () => {
      if (own === undefined) delete root.dataset.theme;
      else root.dataset.theme = own;
    };
  });
  const dim = $derived(nightMode === 'dim' || (idle && !night));

  function touch() {
    idleSince = Date.now();
    idle = false;
  }
  function key(e: KeyboardEvent) {
    touch();
    if (!profile || profile.pages.length < 2) return;
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      const step = e.key === 'ArrowRight' ? 1 : -1;
      manual = (index + step + profile.pages.length) % profile.pages.length;
      paused = true;
      e.preventDefault();
    } else if (e.key === 'Enter' || e.key === ' ') {
      paused = !paused;
      manual = paused ? index : null;
      e.preventDefault();
    }
  }

  onMount(() => {
    if (token) void refresh();
    else void wait();
    timers.push(setInterval(() => (now = new Date()), 1000));
    timers.push(setInterval(() => void poll(), 3000));
    timers.push(setInterval(() => void refresh(), 60_000));
    timers.push(setInterval(() => void loadNotices(), 10_000));
    timers.push(setInterval(() => (announceAt += 1), 12_000));
    timers.push(
      setInterval(() => {
        const m = profile?.dimming.dimAfterMinutes ?? 0;
        idle = m > 0 && Date.now() - idleSince > m * 60_000;
      }, 5000),
    );
  });
  onDestroy(() => timers.forEach(clearInterval));

  const minuteOfDay = $derived(dayBar ? minuteIn(dayBar.zone, now) : now.getHours() * 60 + now.getMinutes());
  const pieces = $derived(dayBar ? segments(dayBar.blocks) : []);
  const current = $derived(dayBar ? activeBlock(dayBar.blocks, minuteOfDay) : null);
</script>

<svelte:window onkeydown={key} onpointerdown={touch} />

<div class="screen" style:font-size="{(profile?.textScale ?? 100) * 1.25}%" style:--foot={screen?.viewer.identify ? '64px' : '0px'} style:--who-bottom={profile?.timeline.enabled && profile.timeline.edge === 'bottom' ? 'calc(var(--s3) + 76px)' : 'var(--s3)'} data-testid="screen">
  {#if !token}
    <div class="pair">
      <h1>Pair this screen</h1>
      {#if waiting}
        <p class="code" aria-label="Code {waiting.code.replace(' ', ', ')}">{waiting.code}</p>
        <p>A group admin opens Family Display in FamLogic, chooses this screen and enters the code. It works once and for 15 minutes.</p>
      {:else}
        <p>{message || 'Getting a code.'}</p>
      {/if}
    </div>
  {:else if !profile || !page}
    <div class="neutral">
      <div class="big"><Clock w={4} h={4} /></div>
      {#if screen}<p>{screen.display.name} has no pages to show yet.</p>{/if}
    </div>
  {:else if nightMode === 'off'}
    <div class="off" aria-hidden="true"></div>
  {:else if nightMode === 'clock'}
    <div class="neutral"><div class="big"><Clock w={4} h={4} /></div></div>
  {:else}
    <div class="frame" data-edge={profile.timeline.enabled ? profile.timeline.edge : 'none'} data-size={profile.timeline.size}>
      <div class="stage" style:grid-template-columns="repeat({page.columns}, 1fr)" style:grid-template-rows="repeat({page.pageRows}, 1fr)" aria-label={page.name}>
        {#each page.items as it (it.id)}
          <section class="tile" style:grid-column="{it.col + 1} / span {it.w}" style:grid-row="{(it.row % page.pageRows) + 1} / span {it.h}">
            {#if it.tile === 'clock'}
              <Clock w={it.w} h={it.h} />
            {:else if it.tile === 'calendar'}
              <UpcomingEvents readOnly {api} {sources} w={it.w} h={it.h} days={Number(it.settings?.days) || 14} refresh={refreshNo} empty={tileEmpty('calendar')} title={tileLabel('calendar')} />
            {:else if it.tile === 'meals'}
              <MealsToday readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('meals')} title={tileLabel('meals')} />
            {:else if it.tile === 'board'}
              <BoardTile readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('board')} title={tileLabel('board')} />
            {:else if it.tile === 'feed'}
              <FeedTile readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('feed')} title={tileLabel('feed')} />
            {:else if it.tile === 'family_members'}
              <FamilyMembers readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('family_members')} title={tileLabel('family_members')} />
            {:else if it.tile === 'wake_up_clock'}
              <WakeClock {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('wake_up_clock')} title={tileLabel('wake_up_clock')} />
            {:else if it.tile === 'checklists'}
              <ChecklistsOpen readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('checklists')} title={tileLabel('checklists')} />
            {:else if it.tile === 'shopping'}
              <ShoppingList readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('shopping')} title={tileLabel('shopping')} list={typeof it.settings?.list === 'string' ? it.settings.list : ''} />
            {:else if it.tile === 'maintenance'}
              <MaintenanceDue readOnly {api} {sources} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('maintenance')} title={tileLabel('maintenance')} />
            {:else if it.tile === 'picture_frame'}
              <PictureFrame {api} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('picture_frame')} title={tileLabel('picture_frame')} seconds={Number(it.settings?.seconds) || 15} fit={typeof it.settings?.fit === 'string' ? it.settings.fit : 'cover'} order={typeof it.settings?.order === 'string' ? it.settings.order : 'sequential'} album={typeof it.settings?.album === 'string' ? it.settings.album : ''} />
            {:else if it.tile === 'cameras'}
              <CameraTile {api} w={it.w} h={it.h} refresh={refreshNo} empty={tileEmpty('cameras')} title={tileLabel('cameras')} seconds={Number(it.settings?.seconds) || 10} />
            {:else}
              <h2>{tileLabel(it.tile)}</h2>
              <p>Still being built for screens.</p>
            {/if}
          </section>
        {/each}
      </div>
      {#if profile.timeline.enabled}
        <div class="barwrap" data-edge={profile.timeline.edge}>
          {#if dayBar}
            <span class="travel" style:left="{Math.min(92, Math.max(8, (minuteOfDay / 1440) * 100))}%">{current ? `${current.emoji ?? ''} ${current.label}`.trim() : 'Free time'}</span>
          {/if}
          <div class="bar" role="img" aria-label={dayBar ? `${dayBar.name}: ${current ? current.label : 'free time'} now` : 'The day so far'}>
            {#if dayBar}
              {#each pieces as p, i (i)}
                <span class="block" style:left="{p.left}%" style:width="{p.width}%" style:background={p.color} style:color={p.ink}>
                  {#if p.width > 7}{p.emoji} {profile.timeline.size === 'small' ? '' : p.label}{/if}
                </span>
              {/each}
              <span class="now" style:left="{(minuteOfDay / 1440) * 100}%"></span>
            {:else}
              <div class="fill" style:width="{(minuteOfDay / 1440) * 100}%"></div>
            {/if}
            {#if profile.timeline.ticks}{#each [0, 6, 12, 18, 24] as h (h)}<span class="tick" style:left="{(h / 24) * 100}%"></span>{/each}{/if}
          </div>
        </div>
      {/if}
      {#if announcement}
        <aside class="announce" data-urgent={announcement.priority === 'urgent'} aria-live="polite">
          <strong>{announcement.priority === 'urgent' ? 'Urgent' : 'To read'}{announcement.title ? `: ${announcement.title}` : ''}</strong>
          <span>{announcement.text}</span>
          {#if announcements.length > 1}<small>{(announceAt % announcements.length) + 1} of {announcements.length}</small>{/if}
        </aside>
      {/if}
      {#if profile.pages.length > 1}
        <p class="where">{page.name}{paused ? ', paused' : ''}</p>
      {/if}
    </div>
  {/if}
  {#if token && messages.length > 0}
    <aside class="message" role="alert" aria-live="assertive">
      {#each messages as m (m.id)}<p>{m.text}</p>{/each}
    </aside>
  {/if}
  {#if token && screen?.viewer.identify && profile}<WhoIsHere {api} canComplete={screen.viewer.identifyComplete === true} />{/if}
  {#if dim && profile && nightMode !== 'off'}<div class="dim" aria-hidden="true"></div>{/if}
  {#if message && token}<p class="note" role="status">{message}</p>{/if}
</div>

<style>
  :global(body) { margin: 0; }
  .screen { --foot: 0px; --who-bottom: var(--s3); --font-title: 40px; --font-card: 30px; --font-body: 22px; --font-hint: 19px; position: fixed; inset: 0; background: var(--c-bg); color: var(--c-text); overflow: hidden; }
  .pair, .neutral { height: 100%; display: grid; place-content: center; justify-items: center; gap: var(--s3); text-align: center; padding: var(--s4); }
  h1 { margin: 0; font-size: 3em; }
  .code { font-size: 6em; font-weight: 700; letter-spacing: 0.08em; margin: 0; font-variant-numeric: tabular-nums; }
  .big { width: 60vw; height: 40vh; }
  .tile :global(.time) { font-size: min(8vw, 12vh); }
  .frame { position: absolute; inset: 0; display: grid; grid-template-columns: 1fr; grid-template-rows: 1fr; }
  .frame[data-edge='bottom'] { grid-template-rows: 1fr auto; }
  .frame[data-edge='top'] { grid-template-rows: auto 1fr; }
  .stage { display: grid; gap: var(--s2); padding: var(--s3); padding-bottom: calc(var(--s3) + var(--foot, 0px)); min-height: 0; min-width: 0; }
  .frame[data-edge='top'] .stage { grid-row: 2; }
  .frame[data-edge='top'] .barwrap { grid-row: 1; }
  .tile { background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); box-shadow: var(--shadow); padding: var(--s3); min-width: 0; min-height: 0; overflow: hidden; }
  .tile h2 { margin: 0; font-size: 2em; }
  .tile p { margin: var(--s1) 0 0; color: var(--c-muted); }
  .barwrap { position: relative; margin: 0 var(--s3) var(--s2); padding-top: 1.4em; }
  .barwrap[data-edge='top'] { padding-top: 0; padding-bottom: 1.4em; }
  .travel { position: absolute; top: 0; transform: translateX(-50%); white-space: nowrap; font-size: 0.9em; background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s2); }
  .barwrap[data-edge='top'] .travel { top: auto; bottom: 0; }
  .bar { position: relative; height: 0.9em; background: var(--c-surface-2); border-radius: var(--r-tile); overflow: hidden; }
  .frame[data-size='medium'] .bar { height: 1.8em; }
  .block { position: absolute; top: 0; bottom: 0; display: grid; place-items: center; font-size: 0.8em; overflow: hidden; white-space: nowrap; }
  .now { position: absolute; top: 0; bottom: 0; width: 4px; margin-left: -2px; background: var(--c-text); box-shadow: 0 0 0 1px var(--c-surface); }
  .frame[data-size='small'] .bar { height: 0.5em; }
  .frame[data-size='large'] .bar { height: 1.4em; }
  .fill { position: absolute; inset: 0 auto 0 0; background: var(--c-accent, var(--c-text)); }
  .tick { position: absolute; top: 0; bottom: 0; width: 2px; background: var(--c-line); }
  .message { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); z-index: 8; width: min(80vw, 1100px); display: grid; gap: var(--s3); text-align: center; background: var(--c-surface); border: 3px solid var(--c-accent); border-radius: var(--r-tile); box-shadow: var(--shadow-lg); padding: var(--s5); overflow-wrap: anywhere; }
  .message p { margin: 0; font-family: var(--serif); font-weight: 700; font-size: 2.4em; line-height: 1.2; }
  .announce { z-index: 6; position: absolute; left: var(--s3); right: var(--s3); top: var(--s3); display: grid; gap: var(--s1); background: var(--c-surface); border: 3px solid var(--c-text); border-radius: var(--r-tile); padding: var(--s3); font-size: 1.6em; box-shadow: var(--shadow-lg); overflow-wrap: anywhere; }
  .announce[data-urgent='true'] { border-width: 6px; }
  .announce small { color: var(--c-muted); font-size: 0.6em; }
  .where { position: absolute; left: var(--s3); bottom: var(--who-bottom, var(--s3)); margin: 0; color: var(--c-muted); font-size: 0.7em; }
  .dim { position: absolute; inset: 0; background: #000; opacity: 0.6; pointer-events: none; }
  .off { position: absolute; inset: 0; background: #000; }
  .note { position: absolute; left: var(--s3); bottom: var(--s3); margin: 0; color: var(--c-muted); }
</style>
