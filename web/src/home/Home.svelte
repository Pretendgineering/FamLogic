<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HomePageRule, type HomeStarters } from '../api/client';
  import { usable } from '../lib/groups';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import catalogFile from './catalog.gen.json';
  import { add, compact, move, remove, type Item, type Layout } from './grid';
  import { defaultLayout } from './defaults';
  import { placeStarter } from './starters';
  import TileGallery from './TileGallery.svelte';
  import LayoutFiles from './LayoutFiles.svelte';
  import QuickAdd from '../quickadd/QuickAdd.svelte';
  import { pageLabel, withPageName, MAX_PAGE_NAME } from './pages';
  import { DAYS, describeRule, localDate, MAX_RULES, newRule, pickPage, ruleIsComplete, usesKind, withRules } from './pagerules';
  import { cellAt, describeMove, gridFor, keyStep, pageCount, placement, surfaceFor, type Surface } from './geometry';
  import Clock from './tiles/Clock.svelte';
  import GroupSummary from './tiles/GroupSummary.svelte';
  import Empty from './tiles/Empty.svelte';
  import TasksMine from './tiles/TasksMine.svelte';
  import ServerHealth from './tiles/ServerHealth.svelte';
  import FeedTile from './tiles/FeedTile.svelte';
  import BoardTile from './tiles/BoardTile.svelte';
  import NoteTile from './tiles/NoteTile.svelte';
  import CameraTile from './tiles/CameraTile.svelte';
  import BudgetTile from './tiles/BudgetTile.svelte';
  import SearchTile from './tiles/SearchTile.svelte';
  import UpcomingEvents from './tiles/UpcomingEvents.svelte';
  import ChoresMine from './tiles/ChoresMine.svelte';
  import MapTile from './tiles/MapTile.svelte';
  import Locations from './tiles/Locations.svelte';
  import Today from './tiles/Today.svelte';
  import StarsMine from './tiles/StarsMine.svelte';
  import MealsToday from './tiles/MealsToday.svelte';
  import RoutinesMine from './tiles/RoutinesMine.svelte';
  import ChecklistsOpen from './tiles/ChecklistsOpen.svelte';
  import ShoppingList from './tiles/ShoppingList.svelte';
  import MaintenanceDue from './tiles/MaintenanceDue.svelte';
  import Countdown from './tiles/Countdown.svelte';
  import NextMeeting from './tiles/NextMeeting.svelte';
  import FamilyMembers from './tiles/FamilyMembers.svelte';
  import WakeClock from './tiles/WakeClock.svelte';
  import TileSettings from './TileSettings.svelte';
  import { sourceGroups, sourceOf } from './source';

  let { api, group, groups = [], unread, refresh = 0, serverAdmin = false }: { api: Api; group: GroupMembership; groups?: GroupMembership[]; unread: number; refresh?: number; serverAdmin?: boolean } = $props();

  type CatalogTile = { id: string; label: string; sizes: string[]; empty: string; denied: string; source?: boolean; settings?: { key: string; label: string; type: string; default?: unknown; options?: { value: string; label: string }[] }[] };
  const catalog = catalogFile.tiles as CatalogTile[];
  // The server health tile is offered to Server Admins only; the server refuses everyone else's request for it.
  const addable = $derived(catalog.filter((t) => t.id === 'clock' || t.id === 'note' || t.id === 'calendar' || t.id === 'countdown' || t.id === 'next_meeting' || t.id === 'chores' || t.id === 'rewards' || t.id === 'meals' || t.id === 'routines' || t.id === 'checklists' || t.id === 'shopping' || t.id === 'maintenance' || t.id === 'family_members' || t.id === 'wake_up_clock' || t.id === 'group.summary' || t.id === 'tasks.mine' || t.id === 'feed' || t.id === 'board' || t.id === 'search' || t.id === 'camera.mine' || t.id === 'budget.bills' || t.id === 'budget.month' || t.id === 'budget.balances' || (t.id === 'server.health' && serverAdmin)));
  const label = (tile: string) => catalog.find((t) => t.id === tile)?.label ?? tile;

  const mode = () => (document.documentElement.dataset.mode === 'easy' ? 'easy' : 'standard');
  let surface = $state<Surface>(surfaceFor(window.innerWidth));
  let viewMode = $state<'standard' | 'easy'>(mode());

  let layout = $state<Layout>({ columns: 4, pageRows: 6, items: [] });
  let version = 0;
  let loading = $state(true);
  let managed = $state(false);
  let hasSaved = $state(true);
  let starters = $state<HomeStarters | null>(null);
  let quickOpen = $state(false);
  let bump = $state(0);
  let choice = $state('');
  let choosing = $state(false);
  let arranging = $state(false);
  let undoStack = $state<Layout[]>([]);
  let notice = $state<{ kind: 'info' | 'error'; text: string } | null>(null);
  let announce = $state('');
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  let dirty = false;

  const total = $derived(pageCount(layout, arranging));
  let gridEl: HTMLDivElement | undefined = $state();
  // The action buttons sit in the page header beside the group name, as one compact row.
  let barEl: HTMLDivElement | undefined = $state();
  // Which page is showing, for the dots: the last page whose top has scrolled past the header.
  let currentPage = $state(0);
  function trackPage() {
    if (!gridEl) return;
    const anchors = [...gridEl.querySelectorAll<HTMLElement>('.anchor')];
    let cur = 0;
    anchors.forEach((a, i) => { if (a.getBoundingClientRect().top <= 140) cur = i; });
    currentPage = cur;
  }
  $effect(() => {
    const target = document.getElementById('home-actions');
    const el = barEl;
    if (target && el) target.appendChild(el);
    // The bar now lives in the page header, outside this component, so it is taken out when Home goes.
    return () => el?.remove();
  });
  let cellH = $state(112);

  async function load() {
    loading = true;
    notice = null;
    const g = gridFor(surface);
    try {
      const saved = await api.getHome(group.groupId, surface, viewMode);
      if (saved) {
        layout = { columns: saved.columns, pageRows: saved.pageRows, items: saved.items.map((i) => ({ ...i })), ...(saved.pageNames?.length ? { pageNames: [...saved.pageNames] } : {}), ...(saved.pageRules ? { pageRules: { mode: saved.pageRules.mode, rules: saved.pageRules.rules.map((r) => ({ ...r })) } } : {}) };
        version = saved.version;
        managed = saved.managed;
        hasSaved = true;
        choosing = false;
      } else {
        layout = defaultLayout(g.columns, g.pageRows);
        version = 0;
        managed = false;
        hasSaved = false;
        starters = await api.homeStarters(group.groupId).catch(() => null);
        choice = starters?.suggested ?? '';
        choosing = !!starters;
      }
    } catch (e) {
      layout = defaultLayout(g.columns, g.pageRows);
      version = 0;
      notice = { kind: 'error', text: e instanceof ApiError ? e.message : 'Could not load your Home.' };
    }
    undoStack = [];
    loading = false;
    void applyRules();
  }

  // ---- pages by time of day (IDEA-022) ------------------------------------
  // The rules only choose a page, and only when Home opens or the person comes back to it: they never
  // move a tile and never interrupt something open. Suggest offers the page; Automatic goes to it.
  let suggestion = $state<number | null>(null);
  let kinds = $state<{ id: string; name: string }[]>([]);
  async function dayKind(): Promise<string | undefined> {
    try {
      const k = await api.dayKinds(group.groupId);
      kinds = k.profiles.map((p) => ({ id: p.id, name: p.name }));
      const r = await api.dayProfileDays(group.groupId, k.me, localDate(new Date()), 1);
      return r.days[0]?.profileId;
    } catch {
      return undefined; // without the day's kind, only rules that need it stay quiet
    }
  }
  async function applyRules() {
    suggestion = null;
    const rules = layout.pageRules;
    if (!rules || rules.mode === 'off' || arranging || loading || choosing || total < 2) return;
    const kind = usesKind(rules) ? await dayKind() : undefined;
    const page = pickPage(rules, new Date(), kind, total);
    if (page === null) return;
    if (rules.mode === 'automatic') {
      await tick();
      goPage(page);
    } else {
      suggestion = page;
    }
  }
  function onVisible() {
    if (document.visibilityState === 'visible') void applyRules();
  }
  let rulesOpen = $state(false);
  async function openRules() {
    rulesOpen = !rulesOpen;
    if (rulesOpen && kinds.length === 0) await dayKind();
  }
  function setRules(next: { mode: 'off' | 'suggest' | 'automatic'; rules: HomePageRule[] }) {
    commit(withRules(layout, next), 'Page rules changed.');
  }
  const rulesNow = $derived(layout.pageRules ?? { mode: 'off' as const, rules: [] as HomePageRule[] });
  function editRule(i: number, change: Partial<HomePageRule>) {
    const list = rulesNow.rules.map((r, j) => (j === i ? { ...r, ...change } : r));
    setRules({ mode: rulesNow.mode, rules: list });
  }
  function toggleDay(i: number, day: NonNullable<HomePageRule['days']>[number], on: boolean) {
    const cur = rulesNow.rules[i].days ?? [];
    const days = DAYS.map((d) => d.id).filter((d) => (d === day ? on : cur.includes(d)));
    editRule(i, { days });
  }

  $effect(() => {
    void group.groupId;
    void surface;
    void viewMode;
    void load();
  });

  function measure() {
    if (!gridEl) return;
    const w = gridEl.getBoundingClientRect().width;
    cellH = Math.max(112, Math.min(136, Math.round(w / layout.columns)));
  }
  $effect(() => {
    void layout.columns;
    void gridEl;
    measure();
  });

  // ---- saving -------------------------------------------------------------
  function scheduleSave() {
    dirty = true;
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => void save(), 500);
  }
  async function save() {
    if (!dirty) return;
    dirty = false;
    try {
      const r = await api.putHome(group.groupId, surface, viewMode, {
        baseVersion: version,
        columns: layout.columns,
        pageRows: layout.pageRows,
        items: layout.items,
        pageNames: layout.pageNames ?? [],
        // A rule with nothing to hold on is kept on screen to finish, but is not sent.
        pageRules: { mode: rulesNow.mode, rules: rulesNow.rules.filter(ruleIsComplete) },
      });
      version = r.version;
      if (notice?.kind === 'error') notice = null;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        await load();
        notice = { kind: 'error', text: 'Your Home was changed somewhere else, so it was reloaded. Your last change was not kept.' };
      } else if (e instanceof ApiError && e.status === 0) {
        dirty = true;
        notice = { kind: 'info', text: 'You are offline. Your change is on this screen only until the connection returns.' };
      } else {
        const text = e instanceof ApiError ? e.message : 'Could not save your Home.';
        await load();
        notice = { kind: 'error', text };
      }
    }
  }
  const retry = () => dirty && void save();

  function commit(next: Layout, said?: string) {
    undoStack = [...undoStack, layout];
    layout = next;
    if (said) announce = said;
    scheduleSave();
  }
  function renamePage(p: number, name: string) {
    const next = withPageName(layout, p, name);
    if (next !== layout) commit(next, `${pageLabel(next.pageNames, p)} named.`);
  }
  // Jump to a page. The page tops are plain anchors in the grid, so this works the same by touch, mouse and keyboard.
  function goPage(p: number) {
    gridEl?.querySelector(`[data-page="${p}"]`)?.scrollIntoView({ block: 'start' });
  }
  function useStarter() {
    const chosen = starterLayout;
    if (!chosen) return;
    choosing = false;
    hasSaved = true;
    const said = `${starters?.templates.find((x) => x.id === choice)?.label ?? 'Starter'} layout chosen.`;
    commit(chosen, said);
    undoStack = [];
  }
  function undo() {
    const prev = undoStack[undoStack.length - 1];
    if (!prev) return;
    undoStack = undoStack.slice(0, -1);
    layout = prev;
    announce = 'Undone.';
    scheduleSave();
  }

  // ---- arranging: press, hold and drag ------------------------------------
  type Drag = {
    id: string;
    pointerId: number;
    startX: number;
    startY: number;
    grab: { dx: number; dy: number };
    size: { w: number; h: number };
    active: boolean;
    touch: boolean;
    timer?: ReturnType<typeof setTimeout>;
  };
  let drag = $state<Drag | null>(null);
  let ghost = $state<{ x: number; y: number; w: number; h: number; label: string } | null>(null);
  let preview = $state<Layout | null>(null);
  let lastCell = '';
  const starterLayout = $derived.by(() => {
    const t = starters?.templates.find((x) => x.id === choice);
    return choosing && t ? placeStarter(layout.columns, layout.pageRows, t.tiles) : null;
  });
  const shown = $derived(preview ?? starterLayout ?? layout);

  function begin(e: PointerEvent, item: Item) {
    if (!arranging || e.button !== 0 || (e.target as HTMLElement).closest('button')) return;
    const el = e.currentTarget as HTMLElement;
    const r = el.getBoundingClientRect();
    drag = {
      id: item.id,
      pointerId: e.pointerId,
      startX: e.clientX,
      startY: e.clientY,
      grab: { dx: e.clientX - r.left, dy: e.clientY - r.top },
      size: { w: r.width, h: r.height },
      active: false,
      touch: e.pointerType === 'touch',
    };
    // On touch a short hold starts the drag, so a quick swipe still scrolls.
    if (drag.touch) drag.timer = setTimeout(() => activate(el), 350);
  }
  function activate(el: HTMLElement) {
    if (!drag || drag.active) return;
    drag.active = true;
    try { el.setPointerCapture(drag.pointerId); } catch { /* the pointer already ended */ }
    window.addEventListener('touchmove', stopScroll, { passive: false });
    ghost = { x: drag.startX - drag.grab.dx, y: drag.startY - drag.grab.dy, ...drag.size, label: label(layout.items.find((i) => i.id === drag!.id)?.tile ?? '') };
  }
  const stopScroll = (e: TouchEvent) => e.preventDefault();
  function moving(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.pointerId) return;
    if (!drag.active) {
      const far = Math.hypot(e.clientX - drag.startX, e.clientY - drag.startY) > (drag.touch ? 10 : 4);
      if (!far) return;
      if (drag.touch) { cancelDrag(); return; } // it was a scroll, not a drag
      activate(e.currentTarget as HTMLElement);
    }
    if (!drag?.active || !gridEl) return;
    ghost = ghost && { ...ghost, x: e.clientX - drag.grab.dx, y: e.clientY - drag.grab.dy };
    const box = gridEl.getBoundingClientRect();
    const item = layout.items.find((i) => i.id === drag!.id)!;
    const c = cellAt({ left: box.left, top: box.top, width: box.width, cellH }, layout.columns, { x: e.clientX, y: e.clientY }, drag.grab, item);
    const key = `${c.col},${c.row}`;
    if (key !== lastCell) {
      lastCell = key;
      preview = move(layout, drag.id, c.col, c.row).layout;
    }
  }
  function ended(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.pointerId) return;
    const wasActive = drag.active;
    const id = drag.id;
    const result = preview;
    cancelDrag();
    if (wasActive && result) {
      const moved = result.items.find((i) => i.id === id)!;
      commit(result, describeMove(label(moved.tile), moved, result.pageRows));
    }
  }
  function cancelDrag() {
    if (drag?.timer) clearTimeout(drag.timer);
    window.removeEventListener('touchmove', stopScroll);
    drag = null;
    ghost = null;
    preview = null;
    lastCell = '';
  }

  // ---- arranging: keyboard and screen reader ------------------------------
  function key(e: KeyboardEvent, item: Item) {
    if (!arranging) return;
    const step = e.altKey ? keyStep(e.key) : null;
    if (step) {
      e.preventDefault();
      const r = move(layout, item.id, item.col + step.dc, item.row + step.dr);
      if (r.mode === 'unchanged') return;
      const moved = r.layout.items.find((i) => i.id === item.id)!;
      commit(r.layout, describeMove(label(item.tile), moved, r.layout.pageRows));
    }
  }
  // ---- tile settings ------------------------------------------------------
  let editing = $state<string | null>(null);
  const editingItem = $derived(layout.items.find((i) => i.id === editing) ?? null);
  const editingTile = $derived(editingItem ? catalog.find((t) => t.id === editingItem.tile) ?? null : null);
  const hasSettings = (tile: string) => {
    const t = catalog.find((x) => x.id === tile);
    return !!t && ((t.settings?.length ?? 0) > 0 || (!!t.source && groups.filter(usable).length > 1));
  };
  function saveSettings(s: Record<string, unknown> | undefined) {
    const id = editing;
    editing = null;
    if (!id) return;
    const items = layout.items.map((i) => {
      if (i.id !== id) return i;
      const { settings: _old, ...rest } = i;
      return s ? { ...rest, settings: s } : rest;
    });
    const tile = layout.items.find((i) => i.id === id)?.tile ?? '';
    commit({ ...layout, items }, `${label(tile)} settings saved.`);
  }
  const sourcesOf = (item: Item) => sourceGroups(sourceOf(item.settings), group, groups.length ? groups : [group]);

  function removeTile(item: Item) {
    commit(remove(layout, item.id).layout, `${label(item.tile)} removed.`);
  }
  function doCompact() {
    const r = compact(layout);
    if (r.mode === 'unchanged') { announce = 'Already packed.'; return; }
    commit(r.layout, 'Tiles packed upward.');
  }

  let galleryOpen = $state(false);
  function addIt(tile: string, size: string) {
    const [w, h] = size.split('x').map(Number);
    const n = layout.items.filter((i) => i.tile === tile).length + 1;
    const r = add(layout, { id: `${tile}-${Date.now().toString(36)}${n}`, tile, w, h });
    if (r.mode === 'refused') { notice = { kind: 'error', text: 'There is no room for that tile.' }; return; }
    commit(r.layout, `${label(tile)} added.`);
  }

  function onPrefs() {
    viewMode = mode();
  }
  function onResize() {
    surface = surfaceFor(window.innerWidth);
    measure();
  }
  onMount(() => {
    window.addEventListener('famlogic:prefs', onPrefs);
    window.addEventListener('resize', onResize);
    window.addEventListener('scroll', trackPage, { passive: true });
    window.addEventListener('online', retry);
    document.addEventListener('visibilitychange', onVisible);
  });
  onDestroy(() => {
    clearTimeout(saveTimer);
    if (dirty) void save();
    cancelDrag();
    window.removeEventListener('famlogic:prefs', onPrefs);
    window.removeEventListener('resize', onResize);
    window.removeEventListener('scroll', trackPage);
    window.removeEventListener('online', retry);
    document.removeEventListener('visibilitychange', onVisible);
  });
</script>

<section class="home" aria-label="Home">
  <div class="bar" bind:this={barEl}>
    {#if managed}
      <span class="quiet">Managed by a group admin</span>
    {:else if choosing}
      <!-- the starter picker below has the actions -->
    {:else if arranging}
      <Button variant="secondary" onclick={doCompact}>Compact</Button>
      {#if undoStack.length > 0}<Button variant="secondary" onclick={undo}>Undo</Button>{/if}
      <Button onclick={() => { arranging = false; if (dirty) void save(); }}>Done</Button>
    {:else}
      <button type="button" class="iconbtn" onclick={() => { location.hash = '#/search'; }}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="m16 16 4.5 4.5" /></svg><span class="lbl">Search</span>
      </button>
      <button type="button" class="iconbtn" onclick={() => (quickOpen = true)}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg><span class="lbl">Quick add</span>
      </button>
      <Button variant="secondary" onclick={() => (arranging = true)}>Arrange</Button>
    {/if}
  </div>
  <QuickAdd {api} groupId={group.groupId} open={quickOpen} onclose={() => (quickOpen = false)} onsaved={(text) => { quickOpen = false; notice = { kind: 'info', text }; bump++; }} />

  {#if notice}<Banner kind={notice.kind}>{notice.text}</Banner>{/if}

  {#if choosing && starters}
    <div class="starter">
      <label>Start from
        <select bind:value={choice}>{#each starters.templates as t (t.id)}<option value={t.id}>{t.label}</option>{/each}</select>
      </label>
      <Button onclick={useStarter}>Use this layout</Button>
      <Button variant="secondary" onclick={() => (choosing = false)}>Not now</Button>
    </div>
    <p class="quiet hint">This is a preview. Any starter can be changed afterwards, and Blank keeps your Home empty.</p>
  {/if}

  {#if arranging}
    <div class="adder">
      <Button variant="secondary" onclick={() => (galleryOpen = true)}>Add a tile</Button>
    </div>
    {#if galleryOpen}
      <TileGallery tiles={addable} columns={layout.columns} onadd={(t, s) => { galleryOpen = false; addIt(t, s); }} onclose={() => (galleryOpen = false)} />
    {/if}
  {/if}

  {#if arranging && !loading}
    <fieldset class="pagenames">
      <legend>Page names</legend>
      {#each Array(Math.min(total, 20)) as _, p (p)}
        <label>Page {p + 1}
          <input maxlength={MAX_PAGE_NAME} aria-label={`Name for page ${p + 1}`} value={layout.pageNames?.[p] ?? ''} placeholder={`Page ${p + 1}`} onchange={(e) => renamePage(p, e.currentTarget.value)} />
        </label>
      {/each}
    </fieldset>
    <LayoutFiles {api} groupId={group.groupId} me={group.membershipId} {layout} pages={total} catalog={catalog.map((t) => ({ id: t.id, sizes: t.sizes }))} onadd={(next, said) => commit(next, said)} />
  {/if}

  {#if arranging && !loading}
    <div class="pagerules">
      <Button variant="secondary" onclick={() => void openRules()}>{rulesOpen ? 'Hide pages by time of day' : 'Pages by time of day'}</Button>
      {#if rulesOpen}
        <p class="hint">Choose which of your pages opens first by day, time or kind of day. This only picks a page when Home opens or you come back to it. It never moves a tile, and you can always switch page yourself.</p>
        <label class="rulemode">When it applies
          <select aria-label="Pages by time of day" value={rulesNow.mode} onchange={(e) => setRules({ mode: e.currentTarget.value as 'off' | 'suggest' | 'automatic', rules: rulesNow.rules })}>
            <option value="off">Off</option>
            <option value="suggest">Suggest the page</option>
            <option value="automatic">Open the page</option>
          </select>
        </label>
        {#each rulesNow.rules as r, i (i)}
          <fieldset class="rule">
            <legend>Rule {i + 1}</legend>
            <label>Open
              <select aria-label={`Rule ${i + 1} page`} value={r.page} onchange={(e) => editRule(i, { page: Number(e.currentTarget.value) })}>
                {#each Array(Math.max(Math.min(total, 20), r.page + 1)) as _, p (p)}<option value={p}>{pageLabel(layout.pageNames, p)}</option>{/each}
              </select>
            </label>
            <div class="days" role="group" aria-label={`Rule ${i + 1} days`}>
              {#each DAYS as d (d.id)}
                <label class="day"><input type="checkbox" checked={r.days?.includes(d.id) ?? false} onchange={(e) => toggleDay(i, d.id, e.currentTarget.checked)} />{d.label}</label>
              {/each}
            </div>
            <div class="times">
              <label>From <input type="time" aria-label={`Rule ${i + 1} from`} value={r.from ?? ''} onchange={(e) => { const v = e.currentTarget.value; editRule(i, v ? { from: v, to: r.to || v } : { from: undefined, to: undefined }); }} /></label>
              <label>To <input type="time" aria-label={`Rule ${i + 1} to`} value={r.to ?? ''} onchange={(e) => { const v = e.currentTarget.value; editRule(i, v ? { to: v, from: r.from || v } : { from: undefined, to: undefined }); }} /></label>
            </div>
            {#if kinds.length}
              <label>Kind of day
                <select aria-label={`Rule ${i + 1} kind of day`} value={r.kind ?? ''} onchange={(e) => editRule(i, { kind: e.currentTarget.value || undefined })}>
                  <option value="">Any</option>
                  {#each kinds as k (k.id)}<option value={k.id}>{k.name}</option>{/each}
                </select>
              </label>
            {/if}
            <p class="hint">{describeRule(r, kinds.find((k) => k.id === r.kind)?.name)}</p>
            <Button variant="secondary" onclick={() => setRules({ mode: rulesNow.mode, rules: rulesNow.rules.filter((_, j) => j !== i) })}>Remove rule {i + 1}</Button>
          </fieldset>
        {/each}
        {#if rulesNow.rules.length < MAX_RULES}
          <Button variant="secondary" onclick={() => setRules({ mode: rulesNow.mode === 'off' ? 'suggest' : rulesNow.mode, rules: [...rulesNow.rules, newRule(Math.min(1, Math.max(total - 1, 0)))] })}>Add a rule</Button>
        {/if}
      {/if}
    </div>
  {/if}

  {#if suggestion !== null && !arranging}
    <div class="suggest" role="status">
      <span>Open {pageLabel(layout.pageNames, suggestion)}?</span>
      <Button variant="secondary" onclick={() => { const p = suggestion; suggestion = null; if (p !== null) goPage(p); }}>Go to {pageLabel(layout.pageNames, suggestion)}</Button>
      <Button variant="secondary" onclick={() => (suggestion = null)}>Not now</Button>
    </div>
  {/if}

  {#if !loading && !choosing && total > 1}
    <nav class="pages" aria-label="Home pages">
      {#each Array(total) as _, p (p)}
        <button type="button" class="pagebtn" aria-label={pageLabel(shown.pageNames, p)} aria-current={p === currentPage ? 'true' : undefined} onclick={() => goPage(p)}><span class={['dot', p === currentPage && 'on']} aria-hidden="true"></span></button>
      {/each}
    </nav>
  {/if}

  {#if loading}
    <Skeleton lines={4} />
  {:else if shown.items.length === 0 && !arranging && !choosing}
    <p class="quiet empty-home">Your Home is empty on purpose. Choose Arrange to add tiles.</p>
  {:else}
    <div
      class={['grid', arranging && 'arranging']}
      bind:this={gridEl}
      style:grid-template-columns="repeat({shown.columns}, minmax(0, 1fr))"
      style:grid-template-rows="repeat({total * shown.pageRows}, {cellH}px)"
    >
      {#each Array(total) as _, p (p)}
        <div class="anchor" data-page={p} style:top="{p * shown.pageRows * cellH}px" aria-hidden="true"></div>
      {/each}
      {#each Array(total - 1) as _, p (p)}
        <div class="pagebreak" style:top="{(p + 1) * shown.pageRows * cellH}px" aria-hidden="true"><span>{pageLabel(shown.pageNames, p + 1)}</span></div>
      {/each}
      {#each shown.items as item (item.id)}
        <!-- A focusable group: in Arrange mode a tile takes focus so Alt plus an arrow key can move it. -->
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div
          class={['tile', drag?.active && drag.id === item.id && 'dragging']}
          role={arranging ? 'group' : undefined}
          tabindex={arranging ? 0 : undefined}
          aria-label={arranging ? `${label(item.tile)}, column ${item.col + 1}, row ${(item.row % shown.pageRows) + 1}, page ${Math.floor(item.row / shown.pageRows) + 1}. Hold Alt and press an arrow key to move it.` : undefined}
          style:grid-column={placement(item).column}
          style:grid-row={placement(item).row}
          onpointerdown={(e) => begin(e, item)}
          onpointermove={moving}
          onpointerup={ended}
          onpointercancel={ended}
          onkeydown={(e) => key(e, item)}
        >
          <div class="face">
            {#if arranging}
              <div class="label">{label(item.tile)}</div>
              {#if hasSettings(item.tile)}<Button variant="secondary" onclick={() => (editing = item.id)}>Settings<span class="sr"> for {label(item.tile)}</span></Button>{/if}
              <Button variant="secondary" onclick={() => removeTile(item)}>Remove<span class="sr"> {label(item.tile)}</span></Button>
            {:else if item.tile === 'clock'}
              <Clock w={item.w} h={item.h} hour24={item.settings?.hour24 === true} />
            {:else if item.tile === 'group.summary'}
              <GroupSummary w={item.w} h={item.h} groupName={group.groupName} displayName={group.displayName} {unread} />
            {:else if item.tile === 'tasks.mine'}
              <TasksMine {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'tasks.mine')?.empty ?? ''} title={label('tasks.mine')} />
            {:else if item.tile === 'server.health'}
              <ServerHealth {api} w={item.w} h={item.h} empty={catalog.find((t) => t.id === 'server.health')?.empty ?? ''} denied={catalog.find((t) => t.id === 'server.health')?.denied ?? ''} />
            {:else if item.tile === 'board'}
              <BoardTile {api} sources={sourcesOf(item)} boardId={typeof item.settings?.board === 'string' ? item.settings.board : ''} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'board')?.empty ?? ''} title={label('board')} />
            {:else if item.tile === 'feed'}
              <FeedTile {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'feed')?.empty ?? ''} title={label('feed')} />
            {:else if item.tile === 'calendar'}
              <UpcomingEvents {api} sources={sourcesOf(item)} w={item.w} h={item.h} days={Number(item.settings?.days) || 14} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'calendar')?.empty ?? ''} title={label('calendar')} />
            {:else if item.tile === 'chores'}
              <ChoresMine {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'chores')?.empty ?? ''} title={label('chores')} />
            {:else if item.tile === 'map'}
              <MapTile {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'map')?.empty ?? ''} title={label('map')} />
            {:else if item.tile === 'locations'}
              <Locations {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'locations')?.empty ?? ''} title={label('locations')} />
            {:else if item.tile === 'today'}
              <Today {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'today')?.empty ?? ''} title={label('today')} />
            {:else if item.tile === 'rewards'}
              <StarsMine {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'rewards')?.empty ?? ''} title={label('rewards')} />
            {:else if item.tile === 'countdown'}
              <Countdown {api} sources={sourcesOf(item)} w={item.w} h={item.h} unit={item.settings?.unit === 'sleeps' ? 'sleeps' : 'days'} trips={item.settings?.include === 'events_trips'} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'countdown')?.empty ?? ''} title={label('countdown')} />
            {:else if item.tile === 'next_meeting'}
              <NextMeeting {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'next_meeting')?.empty ?? ''} title={label('next_meeting')} />
            {:else if item.tile === 'meals'}
              <MealsToday {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'meals')?.empty ?? ''} title={label('meals')} />
            {:else if item.tile === 'routines'}
              <RoutinesMine {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'routines')?.empty ?? ''} title={label('routines')} />
            {:else if item.tile === 'checklists'}
              <ChecklistsOpen {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'checklists')?.empty ?? ''} title={label('checklists')} />
            {:else if item.tile === 'shopping'}
              <ShoppingList {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'shopping')?.empty ?? ''} title={label('shopping')} list={typeof item.settings?.list === 'string' ? item.settings.list : ''} />
            {:else if item.tile === 'maintenance'}
              <MaintenanceDue {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'maintenance')?.empty ?? ''} title={label('maintenance')} />
            {:else if item.tile === 'family_members'}
              <FamilyMembers {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'family_members')?.empty ?? ''} title={label('family_members')} />
            {:else if item.tile === 'wake_up_clock'}
              <WakeClock {api} sources={sourcesOf(item)} w={item.w} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === 'wake_up_clock')?.empty ?? ''} title={label('wake_up_clock')} />
            {:else if item.tile === 'search'}
              <SearchTile {api} h={item.h} empty={catalog.find((t) => t.id === 'search')?.empty ?? ''} />
            {:else if item.tile === 'budget.bills' || item.tile === 'budget.month' || item.tile === 'budget.balances'}
              <BudgetTile {api} groupId={group.groupId} kind={item.tile === 'budget.bills' ? 'bills' : item.tile === 'budget.month' ? 'month' : 'balances'} h={item.h} refresh={refresh + bump} empty={catalog.find((t) => t.id === item.tile)?.empty ?? ''} denied={catalog.find((t) => t.id === item.tile)?.denied ?? ''} title={label(item.tile)} />
            {:else if item.tile === 'camera.mine'}
              <CameraTile {api} groupId={group.groupId} camera={typeof item.settings?.camera === 'string' ? item.settings.camera : ''} every={typeof item.settings?.refresh === 'string' ? item.settings.refresh : ''} empty={catalog.find((t) => t.id === 'camera.mine')?.empty ?? ''} denied={catalog.find((t) => t.id === 'camera.mine')?.denied ?? ''} refresh={refresh + bump} />
            {:else if item.tile === 'note'}
              <NoteTile title={label('note')} {api} groupId={group.groupId} text={typeof item.settings?.text === 'string' ? item.settings.text : ''} notice={typeof item.settings?.notice === 'string' ? item.settings.notice : ''} empty={catalog.find((t) => t.id === 'note')?.empty ?? ''} denied={catalog.find((t) => t.id === 'note')?.denied ?? ''} refresh={refresh + bump} />
            {:else}
              <Empty text={catalog.find((t) => t.id === item.tile)?.empty ?? ''} />
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#if editingItem && editingTile}
    <TileSettings {api} tile={editingTile} settings={editingItem.settings} {group} {groups} onsave={saveSettings} onclose={() => (editing = null)} />
  {/if}

  {#if ghost}
    <div class="ghost" style:left="{ghost.x}px" style:top="{ghost.y}px" style:width="{ghost.w}px" style:height="{ghost.h}px" aria-hidden="true">{ghost.label}</div>
  {/if}
  <p class="sr" aria-live="polite">{announce}</p>
</section>

<style>
  .home {
    margin: var(--s4) 0;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: var(--s2);
  }
  .bar h2 {
    margin: 0 auto 0 0;
    font-size: var(--font-card);
  }
  .starter {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: var(--s3);
    margin-bottom: var(--s2);
  }
  .starter label {
    display: grid;
    gap: var(--s1);
  }
  .hint {
    margin: 0 0 var(--s3);
    font-size: var(--font-hint);
  }
  .adder {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: var(--s3);
    margin-bottom: var(--s3);
    font-size: var(--font-hint);
  }
  select {
    font: inherit;
    min-height: var(--control-min);
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
  .grid {
    position: relative;
    display: grid;
  }
  .tile {
    box-sizing: border-box;
    padding: var(--s1);
    min-width: 0;
    touch-action: pan-y;
  }
  .face {
    height: 100%;
    box-sizing: border-box;
    overflow: hidden;
    /* A long name or an unbroken web address wraps inside the tile instead of running out of it. */
    overflow-wrap: anywhere;
    background: var(--c-surface);
    border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent);
    border-radius: var(--r-tile);
    box-shadow: var(--shadow);
    padding: var(--s3);
  }
  .arranging .face {
    border-style: dashed;
    border-width: 2px;
    cursor: grab;
    display: grid;
    align-content: space-between;
    gap: var(--s2);
  }
  .label {
    font-weight: 700;
  }
  .dragging .face {
    opacity: 0.35;
  }
  .anchor {
    position: absolute;
    left: 0;
    width: 1px;
    height: 1px;
    pointer-events: none;
  }
  /* The buttons keep a full-size touch target, but the row only takes the room the dots need: the target overlaps the space around it. */
  .pages {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s1);
    margin-block: calc((var(--control-min) - 0.7rem) / -2);
  }
  .pagebtn {
    font: inherit;
    min-width: var(--control-min);
    min-height: var(--control-min);
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
    display: inline-grid;
    place-items: center;
  }
  .pagebtn:focus-visible { outline: 3px solid var(--c-accent); outline-offset: -4px; border-radius: 999px; }
  .dot { width: 0.7rem; height: 0.7rem; border-radius: 50%; background: var(--c-line); }
  .dot.on { background: var(--c-accent); }
  .iconbtn { font: inherit; font-weight: 600; display: inline-flex; align-items: center; justify-content: center; gap: var(--s1); min-height: var(--control-min); min-width: var(--control-min); padding: 0 var(--s3); border: 2px solid var(--c-line); border-radius: 999px; background: none; color: var(--c-text); cursor: pointer; }
  .iconbtn svg { width: 1.3rem; height: 1.3rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; flex: none; }
  @media (max-width: 599px) { .bar > :global(button:not(.iconbtn)) { padding-inline: var(--s2); } .iconbtn { padding: 0; } .iconbtn .lbl { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); } }
  .pagenames {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    padding: var(--s2);
  }
  .pagenames label {
    display: grid;
    gap: var(--s1);
    font-size: var(--font-hint);
    color: var(--c-muted);
  }
  .pagenames input {
    font: inherit;
    min-height: var(--control-min);
    padding: 0 var(--s2);
    min-width: 0;
  }
  .pagerules, .rule { display: grid; gap: var(--s2); }
  .rule { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2); margin: 0; }
  .rule label, .rulemode { display: grid; gap: var(--s1); font-size: var(--font-hint); color: var(--c-muted); }
  .rule select, .rule input[type='time'], .rulemode select { font: inherit; min-height: var(--control-min); padding: 0 var(--s2); min-width: 0; }
  .days { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .day { display: flex !important; align-items: center; gap: var(--s1); min-height: var(--control-min); }
  .times { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .pagerules .hint { margin: 0; font-size: var(--font-hint); color: var(--c-muted); }
  .suggest { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2); }
  .pagebreak {
    position: absolute;
    left: 0;
    right: 0;
    border-top: 2px dotted var(--c-line);
    pointer-events: none;
    z-index: 1;
  }
  .pagebreak span {
    position: absolute;
    right: 0;
    top: 0;
    background: var(--c-bg);
    padding: 0 var(--s2);
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .ghost {
    position: fixed;
    z-index: 10;
    box-sizing: border-box;
    display: grid;
    place-items: center;
    background: var(--c-accent-soft);
    border: 2px solid var(--c-accent);
    border-radius: var(--r-tile);
    font-weight: 700;
    pointer-events: none;
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.25);
  }
  .empty-home {
    padding: var(--s4) 0;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
</style>
