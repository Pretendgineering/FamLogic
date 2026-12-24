<script lang="ts">
  // The settings of one tile on Home: the tile's own options and, for tiles that
  // offer it, which groups it reads (spec 03K). Choosing groups only names them;
  // each group's data still comes through that group's own permissions.
  import { untrack } from 'svelte';
  import { Api, type Board, type GroupMembership } from '../api/client';
  import { usable } from '../lib/groups';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { joinNotice } from './note';
  import { sourceOf, withSource, type SourceMode } from './source';

  type Def = { key: string; label: string; type: string; default?: unknown; options?: { value: string; label: string }[] };
  type Tile = { id: string; label: string; source?: boolean; settings?: Def[] };

  let { api, tile, settings, group, groups, onsave, onclose }: {
    api: Api;
    tile: Tile;
    settings: Record<string, unknown> | undefined;
    group: GroupMembership;
    groups: GroupMembership[];
    onsave: (s: Record<string, unknown> | undefined) => void;
    onclose: () => void;
  } = $props();

  // The dialog is opened fresh for one tile, so its starting values are read once.
  const init = untrack(() => ({ tile, groups, settings, group }));
  const own = (init.tile.settings ?? []).filter((d) => d.key !== 'board' && d.key !== 'list' && d.key !== 'notice' && d.key !== 'camera' && d.key !== 'album');
  const hasBoard = (init.tile.settings ?? []).some((d) => d.key === 'board');
  const hasNotice = (init.tile.settings ?? []).some((d) => d.key === 'notice');
  const hasCamera = (init.tile.settings ?? []).some((d) => d.key === 'camera');
  const hasList = (init.tile.settings ?? []).some((d) => d.key === 'list');
  const live = init.groups.filter(usable);

  const start = sourceOf(init.settings);
  let mode = $state<SourceMode>(start.mode);
  let chosen = $state<string[]>(start.groups ?? [init.group.groupId]);
  let values = $state<Record<string, unknown>>({ ...(init.settings ?? {}) });
  let boards = $state<Board[]>([]);
  let checklists = $state<{ id: string; title: string }[]>([]);
  let notes = $state<{ value: string; label: string }[]>([]);
  let cams = $state<{ id: string; name: string }[]>([]);

  $effect(() => {
    if (hasBoard && mode === 'active') void api.boards(group.groupId).then((r) => (boards = r.boards)).catch(() => (boards = []));
  });

  // Board notes this person can read, to pick one for a Note tile.
  $effect(() => {
    if (!hasNotice) return;
    void (async () => {
      try {
        const bs = (await api.boards(group.groupId)).boards;
        const per = await Promise.all(bs.slice(0, 8).map((b) => api.boardNotices(group.groupId, b.id).then((r) => r.notices.map((n) => ({ value: joinNotice(b.id, n.id), label: `${bs.length > 1 ? b.name + ': ' : ''}${n.title || n.text.slice(0, 40)}` })))));
        notes = per.flat();
      } catch {
        notes = [];
      }
    })();
  });

  // Cameras this person may view, to pick one for a Camera tile.
  $effect(() => {
    if (hasCamera) void api.cameras(group.groupId).then((r) => (cams = r.cameras.filter((c) => c.canView).map((c) => ({ id: c.id, name: c.name })))).catch(() => (cams = []));
  });

  $effect(() => {
    if (hasList) void api.tasks(group.groupId, 'checklists').then((r) => (checklists = r.tasks.filter((t) => t.kind === 'checklist' && t.status === 'open').map((t) => ({ id: t.id, title: t.title })))).catch(() => (checklists = []));
  });

  const valueOf = (d: Def) => (d.key in values ? values[d.key] : d.default);
  function set(key: string, v: unknown) {
    values = { ...values, [key]: v };
  }
  function toggle(id: string, on: boolean) {
    chosen = on ? [...chosen, id] : chosen.filter((x) => x !== id);
  }
  const canSave = $derived(mode !== 'groups' || chosen.length > 0);

  function save() {
    let out: Record<string, unknown> | undefined = {};
    for (const d of own) {
      const v = valueOf(d);
      if (v !== d.default && v !== undefined) out[d.key] = v;
    }
    const b = values.board;
    if (hasBoard && mode === 'active' && typeof b === 'string' && b) out.board = b;
    const nt = values.notice;
    if (hasNotice && typeof nt === 'string' && nt) out.notice = nt;
    const cm = values.camera;
    if (hasCamera && typeof cm === 'string' && cm) out.camera = cm;
    const l = values.list;
    if (hasList && typeof l === 'string' && l) out.list = l;
    out = Object.keys(out).length ? out : undefined;
    if (tile.source) out = withSource(out, mode === 'groups' ? { mode, groups: chosen } : { mode });
    onsave(out);
  }
</script>

<Dialog open={true} title={`${tile.label} settings`} {onclose}>
  <form onsubmit={(e) => { e.preventDefault(); if (canSave) save(); }} id="tile-settings">
    {#each own.filter((d) => !(hasNotice && d.key === 'text' && values.notice)) as d (d.key)}
      {#if d.type === 'boolean'}
        <label class="check"><input type="checkbox" checked={valueOf(d) === true} onchange={(e) => set(d.key, e.currentTarget.checked)} /> {d.label}</label>
      {:else if d.type === 'choice'}
        <label>{d.label}
          <select value={String(valueOf(d))} onchange={(e) => set(d.key, e.currentTarget.value)}>
            {#each d.options ?? [] as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
          </select>
        </label>
      {:else if d.type === 'integer'}
        <label>{d.label}
          <input type="number" step="1" value={Number(valueOf(d) ?? 0)} onchange={(e) => set(d.key, Math.trunc(Number(e.currentTarget.value)))} />
        </label>
      {:else}
        <label>{d.label}
          <textarea rows="4" maxlength="2000" value={String(valueOf(d) ?? '')} oninput={(e) => set(d.key, e.currentTarget.value)}></textarea>
        </label>
      {/if}
    {/each}

    {#if hasCamera}
      {#if cams.length > 0}
        <label>Camera
          <select value={String(values.camera ?? '')} onchange={(e) => set('camera', e.currentTarget.value)}>
            <option value="">Choose a camera</option>
            {#each cams as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select>
        </label>
        <p class="hint">A picture is read from the camera only when you tap, and is not kept. Only cameras you may view are listed.</p>
      {:else}
        <p class="hint">No cameras are shared with you yet. A Group Admin can share one on the Cameras screen.</p>
      {/if}
    {/if}

    {#if hasNotice && notes.length > 0}
      <label>Show a Board note
        <select value={String(values.notice ?? '')} onchange={(e) => set('notice', e.currentTarget.value)}>
          <option value="">Write my own (only on my Home)</option>
          {#each notes as n (n.value)}<option value={n.value}>{n.label}</option>{/each}
        </select>
      </label>
      <p class="hint">A Board note shows live and follows its permissions. Edit it on the Bulletin Board.</p>
    {/if}

    {#if tile.source && live.length > 1}
      <fieldset>
        <legend>Data source</legend>
        <label class="check"><input type="radio" name="source" checked={mode === 'active'} onchange={() => (mode = 'active')} /> This group only ({group.groupName})</label>
        <label class="check"><input type="radio" name="source" checked={mode === 'groups'} onchange={() => (mode = 'groups')} /> Chosen groups</label>
        {#if mode === 'groups'}
          <div class="groups">
            {#each live as g (g.groupId)}
              <label class="check"><input type="checkbox" checked={chosen.includes(g.groupId)} onchange={(e) => toggle(g.groupId, e.currentTarget.checked)} /> {g.groupName}</label>
            {/each}
          </div>
        {/if}
        <label class="check"><input type="radio" name="source" checked={mode === 'all'} onchange={() => (mode = 'all')} /> All my groups</label>
        <p class="hint">Each item shows which group it comes from. A group you lose access to drops out at once.</p>
      </fieldset>
    {/if}

    {#if hasList && checklists.length > 1}
      <label>Checklist
        <select value={String(values.list ?? '')} onchange={(e) => set('list', e.currentTarget.value)}>
          <option value="">The first one that looks like shopping</option>
          {#each checklists as c (c.id)}<option value={c.id}>{c.title}</option>{/each}
        </select>
      </label>
    {/if}

    {#if hasBoard && mode === 'active' && boards.length > 1}
      <label>Board
        <select value={String(values.board ?? '')} onchange={(e) => set('board', e.currentTarget.value)}>
          <option value="">All boards</option>
          {#each boards as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
        </select>
      </label>
    {/if}
  </form>
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    <Button onclick={save} disabled={!canSave}>Save</Button>
  {/snippet}
</Dialog>

<style>
  form { display: grid; gap: var(--s3); }
  label { display: grid; gap: var(--s1); }
  .check { display: flex; gap: var(--s2); align-items: center; font-weight: 400; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); display: grid; gap: var(--s2); padding: var(--s3); }
  .groups { display: grid; gap: var(--s1); padding-left: var(--s4); }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  select, input[type='number'], textarea { font: inherit; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: var(--s1) var(--s2); }
</style>
