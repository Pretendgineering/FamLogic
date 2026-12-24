<script lang="ts">
  // Family Display: the pages a shared screen shows, and what each screen may
  // show to someone who has not signed in. The server decides every save and
  // every preview; this screen only lays them out.
  import { onMount } from 'svelte';
  import { Api, ApiError, type Album, type ImmichSource, type DisplayPage, type DisplayPreview, type DisplayProfile, type GroupMembership, type Member, type SharedScreen, type Timeline } from '../api/client';
  import catalogFile from '../home/catalog.gen.json';
  import { add, remove, type Layout } from '../home/grid';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import AlbumsPanel from './AlbumsPanel.svelte';
  import NoticesPanel from './NoticesPanel.svelte';
  import { themeLabels } from '../ui/themes.gen';
  import PinCard from './PinCard.svelte';
  import { hhmm, minutes, weekdayNames } from '../timelines/words';
  import { moduleWords, parseSize, placeable, ruleWords, viewerModules, type Offered } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  const offered = (catalogFile.tiles as Offered[]).filter(placeable);
  const tileLabel = (id: string) => (catalogFile.tiles as Offered[]).find((t) => t.id === id)?.label ?? id;

  let profiles = $state<DisplayProfile[]>([]);
  let screens = $state<SharedScreen[]>([]);
  let members = $state<Member[]>([]);
  let timelines = $state<Timeline[]>([]);
  let albums = $state<Album[]>([]);
  let sources = $state<ImmichSource[]>([]);
  let canMakeAlbum = $state(false);
  let error = $state('');
  let busy = $state('');
  let loaded = $state(false);
  const canMake = $derived(profiles.length === 0 ? true : profiles.some((p) => p.canEdit));
  const canManage = $derived(screens.some((s) => s.canEdit) || group.isGroupAdmin);

  async function load() {
    try {
      const [p, s, t, al, im, mb] = await Promise.all([api.displayProfiles(group.groupId), api.sharedScreens(group.groupId), api.timelines(group.groupId).catch(() => ({ timelines: [] as Timeline[] })), api.albums(group.groupId).catch(() => ({ albums: [] as Album[], canMakeShared: false, canMakePrivate: false })), api.immichSources(group.groupId).catch(() => ({ sources: [] as ImmichSource[] })), api.members(group.groupId).catch(() => ({ members: [] as Member[] }))]);
      members = mb.members;
      albums = al.albums;
      sources = im.sources;
      canMakeAlbum = al.canMakeShared;
      profiles = p.profiles;
      screens = s.displays;
      timelines = t.timelines.filter((x) => x.audience === 'group');
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the displays.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>): Promise<boolean> {
    busy = key;
    try {
      await fn();
      error = '';
      await load();
      return true;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
      return false;
    } finally {
      busy = '';
    }
  }

  // ---- Profile editor ----
  const rid = () => Math.random().toString(36).slice(2, 8);
  type Draft = {
    id: string | null;
    version: number;
    name: string;
    orientation: string;
    textScale: number;
    pages: DisplayPage[];
    rotation: { enabled: boolean; seconds: number };
    schedule: { id: string; days: number[]; start: string; end: string; pageId: string }[];
    dimAfter: number;
    night: boolean;
    nightStart: string;
    nightEnd: string;
    nightMode: string;
    scheme: string;
    theme: string;
    lightFrom: string;
    lightUntil: string;
    bar: { enabled: boolean; timelineId: string; edge: string; size: string; ticks: boolean };
  };
  let draft = $state<Draft | null>(null);
  let pageNo = $state(0);
  let addTile = $state('clock');
  let addSize = $state('2x2');
  const page = $derived(draft?.pages[pageNo]);
  const sizes = $derived(offered.find((t) => t.id === addTile)?.sizes ?? []);
  $effect(() => {
    if (sizes.length && !sizes.includes(addSize)) addSize = sizes[0];
  });

  function blank(): Draft {
    return {
      id: null, version: 0, name: '', orientation: 'landscape', textScale: 120,
      pages: [{ id: 'p-' + rid(), name: 'Today', columns: 6, pageRows: 4, items: [] }],
      rotation: { enabled: false, seconds: 30 }, schedule: [],
      dimAfter: 0, night: false, nightStart: '22:00', nightEnd: '06:00', nightMode: 'dim',
      theme: '', scheme: 'own', lightFrom: '07:00', lightUntil: '19:00',
      bar: { enabled: false, timelineId: '', edge: 'bottom', size: 'medium', ticks: true },
    };
  }
  function fromProfile(p: DisplayProfile): Draft {
    return {
      id: p.id, version: p.version, name: p.name, orientation: p.orientation, textScale: p.textScale,
      pages: p.pages.map((x) => ({ ...x, items: x.items.map((i) => ({ ...i })) })),
      rotation: { ...p.rotation, seconds: p.rotation.seconds || 30 },
      schedule: p.schedule.map((r) => ({ id: r.id, days: [...r.days], start: hhmm(r.start), end: hhmm(r.end), pageId: r.pageId })),
      dimAfter: p.dimming.dimAfterMinutes, night: p.dimming.nightStart !== -1,
      nightStart: p.dimming.nightStart === -1 ? '22:00' : hhmm(p.dimming.nightStart),
      nightEnd: p.dimming.nightEnd === -1 ? '06:00' : hhmm(p.dimming.nightEnd),
      nightMode: p.dimming.nightMode,
      theme: p.theme ?? '',
      scheme: p.appearance?.scheme ?? 'own',
      lightFrom: hhmm(p.appearance?.lightFrom ?? 7 * 60),
      lightUntil: hhmm(p.appearance?.lightUntil ?? 19 * 60),
      bar: { enabled: p.timeline.enabled, timelineId: p.timeline.timelineId ?? '', edge: p.timeline.edge, size: p.timeline.size, ticks: p.timeline.ticks },
    };
  }
  function startNew() {
    draft = blank();
    pageNo = 0;
  }
  function startEdit(p: DisplayProfile) {
    draft = fromProfile(p);
    pageNo = 0;
  }
  function layoutOf(p: DisplayPage): Layout {
    return { columns: p.columns, pageRows: p.pageRows, items: p.items.map((i) => ({ ...i })) };
  }
  function addOne() {
    if (!draft || !page) return;
    const { w, h } = parseSize(addSize);
    const r = add(layoutOf(page), { id: `${addTile}-${rid()}`, tile: addTile, w, h });
    if (r.mode === 'refused') {
      error = 'That page has no room for another tile of this size. Add a page or choose a smaller size.';
      return;
    }
    error = '';
    page.items = r.layout.items;
  }
  function removeOne(id: string) {
    if (page) page.items = remove(layoutOf(page), id).layout.items;
  }
  function chooseAlbum(it: DisplayPage['items'][number], id: string) {
    const rest = { ...(it.settings ?? {}) };
    delete rest.album;
    it.settings = id ? { ...rest, album: id } : Object.keys(rest).length > 0 ? rest : undefined;
  }
  function addPage() {
    if (!draft) return;
    draft.pages = [...draft.pages, { id: 'p-' + rid(), name: `Page ${draft.pages.length + 1}`, columns: 6, pageRows: 4, items: [] }];
    pageNo = draft.pages.length - 1;
  }
  function removePage() {
    if (!draft || draft.pages.length < 2 || !page) return;
    const gone = page.id;
    draft.pages = draft.pages.filter((p) => p.id !== gone);
    draft.schedule = draft.schedule.filter((r) => r.pageId !== gone);
    pageNo = Math.max(0, pageNo - 1);
  }
  function addRule() {
    if (!draft || !page) return;
    draft.schedule = [...draft.schedule, { id: 'r-' + rid(), days: [0, 1, 2, 3, 4], start: '17:00', end: '21:00', pageId: page.id }];
  }
  function toggleDay(r: Draft['schedule'][number], d: number) {
    r.days = r.days.includes(d) ? r.days.filter((x) => x !== d) : [...r.days, d];
  }
  const draftReady = $derived(
    !!draft &&
      draft.name.trim() !== '' &&
      draft.pages.every((p) => p.name.trim() !== '') &&
      draft.schedule.every((r) => r.days.length > 0 && minutes(r.start) >= 0 && minutes(r.end) >= 0 && r.start !== r.end) &&
      (!draft.night || (minutes(draft.nightStart) >= 0 && minutes(draft.nightEnd) >= 0 && draft.nightStart !== draft.nightEnd)),
  );
  async function saveDraft() {
    const d = draft;
    if (!d) return;
    const body = {
      name: d.name.trim(), version: d.version || undefined, orientation: d.orientation, textScale: d.textScale,
      pages: d.pages.map((p) => ({ ...p, name: p.name.trim() })),
      rotation: { enabled: d.rotation.enabled, seconds: d.rotation.enabled ? d.rotation.seconds : 0 },
      schedule: d.schedule.map((r) => ({ id: r.id, days: r.days, start: minutes(r.start), end: minutes(r.end), pageId: r.pageId })),
      dimming: { dimAfterMinutes: d.dimAfter, nightStart: d.night ? minutes(d.nightStart) : -1, nightEnd: d.night ? minutes(d.nightEnd) : -1, nightMode: d.nightMode },
      theme: d.theme || undefined,
      appearance: d.scheme === 'own' ? undefined : d.scheme === 'day' ? { scheme: 'day', lightFrom: minutes(d.lightFrom), lightUntil: minutes(d.lightUntil) } : { scheme: d.scheme },
      timeline: { enabled: d.bar.enabled, timelineId: d.bar.timelineId || undefined, edge: d.bar.edge, size: d.bar.size, ticks: d.bar.ticks },
    };
    if (await act('save', () => api.saveDisplayProfile(group.groupId, d.id, body))) draft = null;
  }

  // ---- Screens ----
  type ScreenDraft = { id: string | null; name: string; room: string; profileId: string; modules: string[]; albums: string[]; addGroceries: boolean; timers: boolean; identify: boolean; identifySeconds: number; identifyComplete: boolean; people: string[] };
  let screen = $state<ScreenDraft | null>(null);
  function newScreen() {
    screen = { id: null, name: '', room: '', profileId: profiles[0]?.id ?? '', modules: ['calendar', 'meals', 'weather', 'timers'], albums: [], addGroceries: false, timers: true, identify: false, identifySeconds: 60, identifyComplete: false, people: [] };
  }
  function editScreen(s: SharedScreen) {
    screen = { id: s.id, name: s.name, room: s.room, profileId: s.profileId ?? '', modules: [...s.viewer.modules], albums: [...(s.viewer.albums ?? [])], addGroceries: s.viewer.addGroceries, timers: s.viewer.timers, identify: s.viewer.identify ?? false, identifySeconds: s.viewer.identifySeconds ?? 60, identifyComplete: s.viewer.identifyComplete ?? false, people: [...(s.viewer.identifyPeople ?? [])] };
  }
  function toggleModule(m: string) {
    if (!screen) return;
    screen.modules = screen.modules.includes(m) ? screen.modules.filter((x) => x !== m) : [...screen.modules, m];
  }
  function togglePerson(id: string) {
    if (!screen) return;
    screen.people = screen.people.includes(id) ? screen.people.filter((x) => x !== id) : [...screen.people, id];
  }
  function toggleAlbum(id: string) {
    if (!screen) return;
    screen.albums = screen.albums.includes(id) ? screen.albums.filter((x) => x !== id) : [...screen.albums, id];
  }
  async function saveScreen() {
    const s = screen;
    if (!s) return;
    const body = { name: s.name.trim(), room: s.room.trim() || undefined, profileId: s.profileId || undefined, viewer: { modules: s.modules, albums: s.modules.includes('photos') ? s.albums : [], addGroceries: s.addGroceries, timers: s.timers, identify: s.identify, identifySeconds: s.identifySeconds, identifyComplete: s.identify && s.identifyComplete, identifyPeople: s.identify ? s.people : [] } };
    if (await act('screen', () => api.saveSharedScreen(group.groupId, s.id, body))) screen = null;
  }

  // ---- Pairing a screen ----
  let pairing = $state<SharedScreen | null>(null);
  let code = $state('');
  let pairError = $state('');
  async function pairNow() {
    if (!pairing) return;
    busy = 'pair';
    pairError = '';
    try {
      await api.pairDisplay(group.groupId, pairing.id, code);
      pairing = null;
      await load();
    } catch (e) {
      pairError = e instanceof ApiError && e.status === 400 ? 'That code does not work. Check the screen for a fresh one.' : e instanceof ApiError ? e.message : 'Could not pair the screen.';
    } finally {
      busy = '';
    }
  }

  // ---- Preview as an unidentified viewer ----
  let previewing = $state<DisplayProfile | null>(null);
  let previewScreen = $state('');
  let view = $state<DisplayPreview | null>(null);
  let previewNo = $state(0);
  async function openPreview(p: DisplayProfile) {
    previewing = p;
    previewScreen = screens.find((s) => s.profileId === p.id)?.id ?? '';
    previewNo = 0;
    await loadPreview();
  }
  async function loadPreview() {
    if (!previewing) return;
    try {
      view = await api.previewDisplayProfile(group.groupId, previewing.id, previewScreen || undefined);
      error = '';
    } catch (e) {
      view = null;
      error = e instanceof ApiError ? e.message : 'Could not build the preview.';
    }
  }
  const shown = $derived(view?.pages[previewNo]);
  const profileName = (id?: string) => profiles.find((p) => p.id === id)?.name;
</script>

<section class="displays" aria-label="Family Display">
  {#if error}<Banner kind="error">{error}</Banner>{/if}

  <h2>Shared screens</h2>
  {#if !loaded}
    <p class="quiet">Loading.</p>
  {:else if screens.length === 0}
    <EmptyState what="No shared screens yet. Add the TV, counter or wall screen, choose what it shows and what anyone standing at it may see." />
  {:else}
    <ul class="list">
      {#each screens as s (s.id)}
        <li class="card">
          <div class="title">{s.name}{#if s.room} <span class="meta">in {s.room}</span>{/if}</div>
          <div class="meta">Shows {profileName(s.profileId) ? `the ${profileName(s.profileId)} profile` : 'a clock until a profile is chosen'}.</div>
          <div class="meta">Anyone at it can see: {moduleWords(s.viewer.modules)}.{s.viewer.addGroceries ? ' They can add groceries.' : ''}{s.viewer.timers ? ' They can start timers.' : ''}</div>
          <div class="meta">{s.paired ? `A screen is paired${s.lastSeenAt ? `, last seen ${new Date(s.lastSeenAt).toLocaleString()}` : ''}.` : 'No screen is paired yet. Open this server\'s address followed by #/screen on the TV to get a code.'}</div>
          {#if s.canEdit}
            <div class="acts">
              <Button variant="secondary" onclick={() => ((pairing = s), (code = ''), (pairError = ''))}>{s.paired ? 'Pair a different screen to' : 'Pair a screen to'} {s.name}</Button>
              {#if s.paired}<Button variant="secondary" busy={busy === 'up' + s.id} onclick={() => act('up' + s.id, () => api.unpairDisplay(group.groupId, s.id))}>Lock and unpair {s.name}</Button>{/if}
              <Button variant="secondary" onclick={() => editScreen(s)}>Edit {s.name}</Button>
              <Button variant="secondary" busy={busy === 'rs' + s.id} onclick={() => act('rs' + s.id, () => api.retireSharedScreen(group.groupId, s.id))}>Remove {s.name}</Button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if canManage}<div class="top"><Button onclick={newScreen}>Add a screen</Button></div>{/if}

  {#if screens.length > 0 && canMake}<NoticesPanel {api} {group} {screens} />{/if}

  <PinCard {api} {group} />
  <AlbumsPanel {api} {group} {albums} {sources} canMake={canMakeAlbum} onchange={() => void load()} />

  <h2>Display profiles</h2>
  {#if loaded && profiles.length === 0}
    <EmptyState what="No profiles yet. A profile is the pages a screen turns through, with a schedule, dimming and the day bar." />
  {:else}
    <ul class="list">
      {#each profiles as p (p.id)}
        <li class="card">
          <div class="title">{p.name}</div>
          <div class="meta">
            {p.pages.length} {p.pages.length === 1 ? 'page' : 'pages'} · {p.orientation} · text {p.textScale}%
            {#if p.rotation.enabled} · turns every {p.rotation.seconds} seconds{/if}
            {#if p.timeline.enabled} · day bar on the {p.timeline.edge}{/if}
          </div>
          <div class="acts">
            <Button variant="secondary" onclick={() => void openPreview(p)}>Preview {p.name} as someone not signed in</Button>
            {#if p.canEdit}
              <Button variant="secondary" onclick={() => startEdit(p)}>Edit {p.name}</Button>
              <Button variant="secondary" busy={busy === 'd' + p.id} onclick={() => act('d' + p.id, () => api.duplicateDisplayProfile(group.groupId, p.id, `${p.name} copy`))}>Copy {p.name}</Button>
              <Button variant="secondary" busy={busy === 'rp' + p.id} onclick={() => act('rp' + p.id, () => api.retireDisplayProfile(group.groupId, p.id))}>Remove {p.name}</Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
  {#if canMake}<div class="top"><Button onclick={startNew}>New profile</Button></div>{/if}
</section>

{#if draft}
  <Dialog open={true} title={draft.id ? `Edit ${draft.name}` : 'New display profile'} onclose={() => (draft = null)}>
    <label class="f">Name
      <input bind:value={draft.name} maxlength="60" />
    </label>
    <label class="f">Shape
      <select bind:value={draft.orientation}><option value="landscape">Wide (landscape)</option><option value="portrait">Tall (portrait)</option></select>
    </label>
    <label class="f">Text size: {draft.textScale}%
      <input type="range" min="80" max="250" step="10" bind:value={draft.textScale} />
    </label>

    <fieldset class="row">
      <legend>Pages</legend>
      <label class="f">Page
        <select bind:value={pageNo}>{#each draft.pages as p, i (p.id)}<option value={i}>{p.name || `Page ${i + 1}`}</option>{/each}</select>
      </label>
      {#if page}
        <label class="f">Page name
          <input bind:value={page.name} maxlength="40" />
        </label>
        <div class="pair">
          <label class="f">Columns
            <select bind:value={page.columns}>{#each [2, 3, 4, 5, 6, 8] as n (n)}<option value={n}>{n}</option>{/each}</select>
          </label>
          <label class="f">Rows
            <select bind:value={page.pageRows}>{#each [2, 3, 4, 5, 6, 8] as n (n)}<option value={n}>{n}</option>{/each}</select>
          </label>
        </div>
        {#if page.items.length === 0}<p class="quiet">This page is empty.</p>{/if}
        <ul class="tiles">
          {#each page.items as it (it.id)}
            <li>{tileLabel(it.tile)} <span class="meta">{it.w} by {it.h}</span> <Button variant="secondary" onclick={() => removeOne(it.id)}>Remove {tileLabel(it.tile)} from {page.name}</Button>
              {#if it.tile === 'picture_frame' && albums.length > 0}
                <label class="f">Album for this picture frame
                  <select value={typeof it.settings?.album === 'string' ? it.settings.album : ''} onchange={(e) => chooseAlbum(it, e.currentTarget.value)}>
                    <option value="">Every album this screen is given</option>
                    {#each albums as a (a.id)}<option value={a.id}>{a.name}</option>{/each}
                  </select>
                </label>
              {/if}
            </li>
          {/each}
        </ul>
        <div class="pair">
          <label class="f">Tile
            <select bind:value={addTile}>{#each offered as t (t.id)}<option value={t.id}>{t.label}</option>{/each}</select>
          </label>
          <label class="f">Size
            <select bind:value={addSize}>{#each sizes as s (s)}<option value={s}>{s.replace('x', ' by ')}</option>{/each}</select>
          </label>
        </div>
        <div class="acts">
          <Button variant="secondary" onclick={addOne}>Add tile</Button>
          <Button variant="secondary" onclick={addPage}>Add a page</Button>
          <Button variant="secondary" disabled={draft.pages.length < 2} onclick={removePage}>Remove this page</Button>
        </div>
        <p class="quiet">Personal tiles and server details can never go on a shared screen.</p>
      {/if}
    </fieldset>

    <fieldset class="row">
      <legend>Turning pages</legend>
      <label class="check"><input type="checkbox" bind:checked={draft.rotation.enabled} /> Turn through the pages on its own</label>
      {#if draft.rotation.enabled}
        <label class="f">Seconds on each page
          <input type="number" min="5" max="600" bind:value={draft.rotation.seconds} />
        </label>
      {/if}
    </fieldset>

    <fieldset class="row">
      <legend>Page by time of day</legend>
      {#each draft.schedule as r, i (r.id)}
        <div class="rule">
          <div class="meta">{ruleWords(r.days, minutes(r.start), minutes(r.end), hhmm)}</div>
          <div class="dayset">{#each weekdayNames as d, k (k)}<label class="check"><input type="checkbox" checked={r.days.includes(k)} onchange={() => toggleDay(r, k)} /> {d.slice(0, 3)}</label>{/each}</div>
          <div class="pair">
            <label class="f">From<input type="time" bind:value={r.start} /></label>
            <label class="f">To (earlier than From runs overnight)<input type="time" bind:value={r.end} /></label>
          </div>
          <label class="f">Show page
            <select bind:value={r.pageId}>{#each draft.pages as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
          </label>
          <Button variant="secondary" onclick={() => draft && (draft.schedule = draft.schedule.filter((_, n) => n !== i))}>Remove rule {i + 1}</Button>
        </div>
      {/each}
      <Button variant="secondary" onclick={addRule}>Add a time rule</Button>
      <p class="quiet">The first rule that fits wins. Outside every rule the first page shows.</p>
    </fieldset>

    <fieldset class="row">
      <legend>Look</legend>
      <label class="f">Colour theme
        <select bind:value={draft.theme}><option value="">Default</option>{#each Object.entries(themeLabels).filter(([k]) => k !== 'dracula') as [k, v] (k)}<option value={k}>{v}</option>{/each}</select>
      </label>
      <label class="f">This screen is
        <select bind:value={draft.scheme}><option value="own">As the screen is set</option><option value="light">Always light</option><option value="dark">Always dark</option><option value="day">Light by day, dark at night</option></select>
      </label>
      {#if draft.scheme === 'day'}
        <div class="pair">
          <label class="f">Light from<input type="time" bind:value={draft.lightFrom} /></label>
          <label class="f">Dark from<input type="time" bind:value={draft.lightUntil} /></label>
        </div>
      {/if}
    </fieldset>

    <fieldset class="row">
      <legend>Dimming and night</legend>
      <label class="f">Dim after this many idle minutes (0 is never)
        <input type="number" min="0" max="240" bind:value={draft.dimAfter} />
      </label>
      <label class="check"><input type="checkbox" bind:checked={draft.night} /> Night mode</label>
      {#if draft.night}
        <div class="pair">
          <label class="f">From<input type="time" bind:value={draft.nightStart} /></label>
          <label class="f">To<input type="time" bind:value={draft.nightEnd} /></label>
        </div>
        <label class="f">At night the screen
          <select bind:value={draft.nightMode}><option value="dim">Dims</option><option value="clock">Shows only a clock</option><option value="off">Turns off</option></select>
        </label>
      {/if}
    </fieldset>

    <fieldset class="row">
      <legend>Day bar</legend>
      <label class="check"><input type="checkbox" bind:checked={draft.bar.enabled} /> Keep the day bar on every page</label>
      {#if draft.bar.enabled}
        <label class="f">Timeline
          <select bind:value={draft.bar.timelineId}><option value="">The one assigned to this screen</option>{#each timelines as t (t.id)}<option value={t.id}>{t.name}</option>{/each}</select>
        </label>
        <div class="pair">
          <label class="f">Edge
            <select bind:value={draft.bar.edge}><option value="bottom">Bottom</option><option value="top">Top</option><option value="left">Left</option><option value="right">Right</option></select>
          </label>
          <label class="f">Size
            <select bind:value={draft.bar.size}><option value="small">Small</option><option value="medium">Medium</option><option value="large">Large</option></select>
          </label>
        </div>
        <label class="check"><input type="checkbox" bind:checked={draft.bar.ticks} /> Show time ticks</label>
        <p class="quiet">The bar shows time passing. It does not count what has been done. Only a Timeline shared with the group can be shown.</p>
      {/if}
    </fieldset>

    {#snippet actions()}
      <Button disabled={!draftReady} busy={busy === 'save'} onclick={() => void saveDraft()}>Save profile</Button>
      <Button variant="secondary" onclick={() => (draft = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if screen}
  <Dialog open={true} title={screen.id ? `Edit ${screen.name}` : 'Add a shared screen'} onclose={() => (screen = null)}>
    <label class="f">Name
      <input bind:value={screen.name} maxlength="60" />
    </label>
    <label class="f">Room
      <input bind:value={screen.room} maxlength="60" />
    </label>
    <label class="f">Profile
      <select bind:value={screen.profileId}><option value="">None yet (shows a clock)</option>{#each profiles as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
    </label>
    <fieldset class="row">
      <legend>Anyone at this screen can see</legend>
      {#each viewerModules as m (m.id)}
        <label class="check"><input type="checkbox" checked={screen.modules.includes(m.id)} onchange={() => toggleModule(m.id)} /> {m.label}</label>
      {/each}
      {#if screen.modules.includes('photos')}
        <p class="quiet">Albums this screen may play, in the order you choose them. Only albums shared with the whole group can be shown.</p>
        {#each albums.filter((a) => !a.private) as a (a.id)}
          <label class="check"><input type="checkbox" checked={screen.albums.includes(a.id)} onchange={() => toggleAlbum(a.id)} /> {a.name}</label>
        {/each}
        {#each sources as x (x.id)}
          <label class="check"><input type="checkbox" checked={screen.albums.includes(x.id)} onchange={() => toggleAlbum(x.id)} /> {x.name} (Immich)</label>
        {/each}
        {#if albums.filter((a) => !a.private).length === 0 && sources.length === 0}
          <p class="quiet">No shared albums yet. Make one under Picture frame albums.</p>
        {/if}
      {/if}
      {#if screen.modules.includes('cameras')}
        <p class="quiet">A screen shows only the cameras an admin has allowed for this screen, under Cameras, Who can view.</p>
      {/if}
      <label class="check"><input type="checkbox" bind:checked={screen.addGroceries} /> They can add groceries to the household list</label>
      <label class="check"><input type="checkbox" bind:checked={screen.timers} /> They can start and stop timers</label>
      <label class="check"><input type="checkbox" bind:checked={screen.identify} /> People can enter their own PIN to see their own tasks for a short time</label>
      {#if screen.identify}
        <label class="f">Back to the shared view after (seconds, 15 to 300)
          <input type="number" min="15" max="300" bind:value={screen.identifySeconds} />
        </label>
        <label class="check"><input type="checkbox" bind:checked={screen.identifyComplete} /> They can mark their own tasks done here, as themselves</label>
        {#if members.length > 0}
          <fieldset class="row">
            <legend>Who is offered here</legend>
            <p class="quiet">Tick the people this screen offers, such as the children who share a kids' tablet. Leave all unticked to offer everyone who has a PIN. Anyone not ticked cannot identify at this screen.</p>
            {#each members as m (m.membershipId)}
              <label class="check"><input type="checkbox" checked={screen.people.includes(m.membershipId)} onchange={() => togglePerson(m.membershipId)} /> {m.displayName}</label>
            {/each}
          </fieldset>
        {/if}
      {/if}
      <p class="quiet">Private details, chores for one person, stars, messages and settings stay off every shared screen.</p>
    </fieldset>
    {#snippet actions()}
      <Button disabled={(screen?.name ?? '').trim() === ''} busy={busy === 'screen'} onclick={() => void saveScreen()}>Save screen</Button>
      <Button variant="secondary" onclick={() => (screen = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if pairing}
  <Dialog open={true} title="Pair a screen to {pairing.name}" onclose={() => (pairing = null)}>
    <p class="quiet">The screen shows a code of eight digits. Enter it here within 15 minutes. A screen that is already paired to {pairing.name} stops at once.</p>
    <label class="f">Code on the screen
      <input bind:value={code} inputmode="numeric" autocomplete="off" placeholder="1234 5678" />
    </label>
    {#if pairError}<Banner kind="error">{pairError}</Banner>{/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (pairing = null)}>Cancel</Button>
      <Button disabled={code.replace(/\D/g, '').length !== 8} busy={busy === 'pair'} onclick={() => void pairNow()}>Pair screen</Button>
    {/snippet}
  </Dialog>
{/if}

{#if previewing}
  <Dialog open={true} title="{previewing.name} as someone not signed in" onclose={() => ((previewing = null), (view = null))}>
    <label class="f">As seen on
      <select bind:value={previewScreen} onchange={() => ((previewNo = 0), void loadPreview())}>
        <option value="">A new screen with the usual limits</option>
        {#each screens as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
      </select>
    </label>
    {#if view}
      <p class="quiet">This is what the screen itself would show: {moduleWords(view.viewer.modules)}. It does not use your own access.</p>
      <label class="f">Page
        <select bind:value={previewNo}>{#each view.pages as p, i (p.id)}<option value={i}>{p.name}</option>{/each}</select>
      </label>
      {#if shown}
        <div class="stage" style:grid-template-columns="repeat({shown.columns}, 1fr)" role="img" aria-label="{shown.name}: {shown.items.map((i) => tileLabel(i.tile)).join(', ') || 'nothing to show'}">
          {#each shown.items as it (it.id)}
            <div class="pv" style:grid-column="{it.col + 1} / span {it.w}" style:grid-row="{(it.row % shown.pageRows) + 1} / span {it.h}">{tileLabel(it.tile)}</div>
          {/each}
        </div>
        {#if shown.items.length === 0}<p class="quiet">Nothing on this page can be shown here.</p>{/if}
        {#if shown.hidden.length > 0}
          <h3>Left out</h3>
          <ul class="tiles">{#each shown.hidden as h (h.itemId)}<li>{tileLabel(h.tile)}: {h.reason}</li>{/each}</ul>
        {/if}
      {/if}
    {/if}
    {#snippet actions()}
      <Button onclick={() => ((previewing = null), (view = null))}>Close preview</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  legend { padding: 0 var(--s1); color: var(--c-muted); font-size: var(--font-hint); font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; }
  .displays { display: grid; gap: var(--s3); min-width: 0; }
  h2 { margin: 0; font-size: var(--font-title); }
  h3 { margin: var(--s2) 0 0; font-size: var(--font-body); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .list > li { min-width: 0; }
  .card { display: grid; gap: var(--s2); background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); overflow-wrap: anywhere; }
  .title { font-weight: 600; display: flex; flex-wrap: wrap; gap: var(--s1) var(--s2); align-items: baseline; }
  .meta, .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; min-width: 0; }
  .acts :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr)); gap: var(--s2); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  .row { border: 1px solid var(--c-line); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2); min-width: 0; }
  .rule { display: grid; gap: var(--s1); border-bottom: 1px solid var(--c-line); padding-bottom: var(--s2); margin-bottom: var(--s2); }
  .dayset { display: flex; flex-wrap: wrap; gap: 0 var(--s2); }
  .tiles { margin: 0 0 var(--s2); padding-left: var(--s4); display: grid; gap: var(--s1); overflow-wrap: anywhere; }
  .stage { display: grid; grid-auto-rows: 3.5rem; gap: var(--s1); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s1); }
  .pv { display: grid; place-items: center; text-align: center; background: var(--c-surface); border: 2px solid var(--c-line); border-radius: var(--r-field); padding: var(--s1); overflow: hidden; overflow-wrap: anywhere; }
  input:not([type='checkbox']):not([type='range']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
