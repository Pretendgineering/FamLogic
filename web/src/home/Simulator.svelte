<script lang="ts">
  // A Group Admin's view of one member's Home: the member's grid at the member's
  // surface and viewing mode, with sample content, and a save that can lock it.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import catalogFile from './catalog.gen.json';
  import { add, compact, remove, type Layout } from './grid';
  import { defaultLayout } from './defaults';
  import { gridFor, pageCount, placement, type Surface } from './geometry';

  let { api, group }: { api: Api; group: GroupMembership } = $props();

  type CatalogTile = { id: string; label: string; sizes: string[]; empty: string };
  const catalog = catalogFile.tiles as CatalogTile[];
  const addable = catalog.filter((t) => t.id === 'clock' || t.id === 'group.summary' || t.id === 'tasks.mine');
  const label = (tile: string) => catalog.find((t) => t.id === tile)?.label ?? tile;
  const sample: Record<string, string> = { clock: '9:41', 'group.summary': 'Sample group summary', 'tasks.mine': 'Sample open tasks' };

  let members = $state<Member[]>([]);
  let who = $state('');
  let surface = $state<Surface>('phone');
  let viewMode = $state<'standard' | 'easy'>('standard');
  let layout = $state<Layout>({ columns: 4, pageRows: 6, items: [] });
  let version = 0;
  let locked = $state(false);
  let saved = $state(false);
  let loading = $state(true);
  let notice = $state<{ kind: 'info' | 'error'; text: string } | null>(null);
  let addTile = $state('clock');
  let addSize = $state('1x1');
  const sizes = $derived(catalog.find((t) => t.id === addTile)?.sizes ?? []);
  const total = $derived(pageCount(layout, false));
  const cellH = $derived(viewMode === 'easy' ? 168 : 144);

  async function load() {
    if (!who) return;
    loading = true;
    notice = null;
    const g = gridFor(surface);
    try {
      const l = await api.getMemberHome(group.groupId, who, surface, viewMode);
      if (l) {
        layout = { columns: l.columns, pageRows: l.pageRows, items: l.items.map((i) => ({ ...i })) };
        version = l.version;
        locked = l.managed;
        saved = true;
      } else {
        layout = defaultLayout(g.columns, g.pageRows);
        version = 0;
        locked = false;
        saved = false;
      }
    } catch (e) {
      notice = { kind: 'error', text: e instanceof ApiError ? e.message : 'Could not load this Home.' };
    }
    loading = false;
  }

  onMount(async () => {
    try {
      members = (await api.members(group.groupId)).members;
      who = members[0]?.membershipId ?? '';
    } catch (e) {
      notice = { kind: 'error', text: e instanceof ApiError ? e.message : 'Could not load the members.' };
    }
    await load();
  });

  function apply(r: { layout: Layout }) {
    layout = r.layout;
  }
  function addOne() {
    const [w, h] = addSize.split('x').map(Number);
    apply(add(layout, { id: `${addTile}-${Date.now().toString(36)}`, tile: addTile, w, h }));
  }
  async function save() {
    notice = null;
    try {
      const r = await api.putMemberHome(group.groupId, who, surface, viewMode, { baseVersion: version, columns: layout.columns, pageRows: layout.pageRows, items: layout.items, locked });
      version = r.version;
      saved = true;
      notice = { kind: 'info', text: locked ? 'Saved and locked. The member cannot rearrange this Home.' : 'Saved. The member can still rearrange it.' };
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        await load();
        notice = { kind: 'error', text: 'This Home was changed somewhere else, so it was reloaded. Your change was not kept.' };
      } else notice = { kind: 'error', text: e instanceof ApiError ? e.message : 'Could not save.' };
    }
  }
</script>

<section class="sim" aria-label="Manage a member's Home">
  <h2>Manage a member's Home</h2>
  <div class="bar">
    <label>Member
      <select bind:value={who} onchange={load}>{#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select>
    </label>
    <label>Screen
      <select bind:value={surface} onchange={load}><option value="phone">Phone</option><option value="tablet">Tablet</option><option value="desktop">Desktop</option></select>
    </label>
    <label>Viewing
      <select bind:value={viewMode} onchange={load}><option value="standard">Standard</option><option value="easy">Easy Viewing</option></select>
    </label>
  </div>
  {#if notice}<Banner kind={notice.kind}>{notice.text}</Banner>{/if}
  {#if !loading}
    {#if !saved}<p class="quiet">This person has not arranged this Home yet. You are looking at the default.</p>{/if}
    <div class="bar">
      <label>Add<select bind:value={addTile} onchange={() => (addSize = sizes[0] ?? '1x1')}>{#each addable as t (t.id)}<option value={t.id}>{t.label}</option>{/each}</select></label>
      <label>Size<select bind:value={addSize}>{#each sizes as s (s)}<option value={s}>{s.replace('x', ' by ')}</option>{/each}</select></label>
      <Button variant="secondary" onclick={addOne}>Add tile</Button>
      <Button variant="secondary" onclick={() => apply(compact(layout))}>Compact</Button>
    </div>
    <div class="frame" data-surface={surface} style:--cols={layout.columns}>
      <div class="grid" style:grid-template-columns="repeat({layout.columns}, minmax(0, 1fr))" style:grid-template-rows="repeat({total * layout.pageRows}, {cellH}px)">
        {#each layout.items as item (item.id)}
          <div class="tile" style:grid-column={placement(item).column} style:grid-row={placement(item).row} data-col={item.col} data-row={item.row} data-w={item.w}>
            <div class="label">{label(item.tile)}</div>
            <div class="sample">{sample[item.tile] ?? catalog.find((t) => t.id === item.tile)?.empty ?? ''}</div>
            <Button variant="secondary" onclick={() => apply(remove(layout, item.id))}>Remove<span class="sr"> {label(item.tile)}</span></Button>
          </div>
        {/each}
      </div>
    </div>
    <label class="lock"><input type="checkbox" bind:checked={locked} /> Lock this Home so the member cannot rearrange it</label>
    <Button onclick={save}>Save this Home</Button>
    <p class="quiet">What this person can see is still decided by their permissions. Sample content stands in for real records, and per-tile locks are not available.</p>
  {/if}
</section>

<style>
  .sim { margin: var(--s4) 0; }
  .bar { display: flex; flex-wrap: wrap; gap: var(--s3); align-items: end; margin-bottom: var(--s3); }
  label { display: grid; gap: var(--s1); min-width: 0; }
  select {
    font: inherit;
    min-height: var(--control-min);
    max-width: 100%;
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
  input[type='checkbox'] { width: var(--control-min); height: var(--control-min); flex: none; }
  .lock { display: flex; gap: var(--s2); align-items: center; margin: var(--s3) 0; min-height: var(--control-min); }
  .frame { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s3); margin-bottom: var(--s3); width: 100%; max-width: 960px; box-sizing: border-box; min-width: 0; }
  .frame[data-surface='phone'] { max-width: 390px; }
  .frame[data-surface='tablet'] { max-width: 720px; }
  .grid { display: grid; gap: var(--s2); }
  .tile { border: 1px solid var(--c-line); border-radius: var(--r-tile); background: var(--c-surface); padding: var(--s2); display: grid; align-content: start; gap: var(--s1); min-width: 0; overflow: hidden; }
  .label { font-weight: 600; overflow-wrap: anywhere; }
  .sample { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
</style>
