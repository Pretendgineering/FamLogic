<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, type Api, type GroupMembership } from '../api/client';
  import type { components } from '../api/schema.gen';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { kindLabel, sections, type Filters, type Hit } from './plan';

  type Saved = components['schemas']['SavedSearch'];
  let { api, groups, initialQuery = '', onopen }: { api: Api; groups: GroupMembership[]; initialQuery?: string; onopen: (h: Hit) => void } = $props();

  let text = $state('');
  let module = $state('');
  let group = $state('');
  let modules = $state<{ module: string; label: string }[]>([]);
  let hits = $state<Hit[]>([]);
  let counts = $state<Record<string, number>>({});
  let partial = $state(false);
  let ran = $state('');
  let busy = $state(false);
  let error = $state('');
  let recent = $state<Saved[]>([]);
  let saved = $state<Saved[]>([]);
  let suggestions = $state<string[]>([]);
  let saveName = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;

  const labels = $derived(Object.fromEntries(modules.map((m) => [m.module, m.label])));
  const parts = $derived(sections(hits, labels));
  const filters = $derived<Filters>({ modules: module ? [module] : undefined, groups: group ? [group] : undefined });

  async function loadLists() {
    try {
      [recent, saved] = await Promise.all([api.recentSearches().then((r) => r.searches), api.savedSearches().then((r) => r.searches)]);
    } catch {
      /* the lists come back next time */
    }
  }

  onMount(() => {
    void api.searchModules().then((r) => (modules = r.modules)).catch(() => {});
    void loadLists();
    if (initialQuery.trim()) {
      text = initialQuery;
      void run(initialQuery);
    }
  });

  async function run(q = text, f: Filters = filters) {
    q = q.trim();
    if (!q) return;
    text = q;
    busy = true;
    error = '';
    try {
      const r = await api.search(q, { modules: f.modules, kinds: f.kinds, groups: f.groups, from: f.from, to: f.to });
      hits = r.hits;
      counts = r.counts;
      partial = r.partial;
      ran = q;
      saveName = '';
      void loadLists();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not search.';
    } finally {
      busy = false;
    }
  }

  function typed() {
    clearTimeout(timer);
    suggestions = [];
    if (text.trim().length < 2) return;
    timer = setTimeout(() => void api.suggestSearch(text.trim()).then((r) => (suggestions = r.suggestions)).catch(() => {}), 250);
  }

  function rerun(s: Saved) {
    module = s.filters.modules?.[0] ?? '';
    group = s.filters.groups?.[0] ?? '';
    void run(s.text, s.filters);
  }

  async function save() {
    if (!saveName.trim() || !ran) return;
    try {
      await api.saveSearch(saveName.trim(), ran, filters);
      saveName = '';
      await loadLists();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this search.';
    }
  }
  async function forget(id: string) {
    try {
      await api.forgetSearch(id);
      await loadLists();
    } catch {
      error = 'Could not remove this search.';
    }
  }
  async function clearRecent() {
    try {
      await api.clearRecentSearches();
      recent = [];
    } catch {
      error = 'Could not clear recent searches.';
    }
  }
  const when = (iso: string | undefined) => (iso ? new Date(iso).toLocaleDateString([], { day: 'numeric', month: 'short', year: 'numeric' }) : '');
</script>

<section class="search" aria-label="Search">
  <h2 class="sr">Search</h2>
  <form onsubmit={(e) => { e.preventDefault(); void run(); }}>
    <label>Look for
      <input type="search" bind:value={text} oninput={typed} list="search-suggest" maxlength="200" autocomplete="off" />
      <datalist id="search-suggest">{#each suggestions as s (s)}<option value={s}></option>{/each}</datalist>
    </label>
    <div class="row">
      <label>In
        <select bind:value={module}>
          <option value="">Everything</option>
          {#each modules as m (m.module)}<option value={m.module}>{m.label}</option>{/each}
        </select>
      </label>
      {#if groups.length > 1}
        <label>Group
          <select bind:value={group}>
            <option value="">All my groups</option>
            {#each groups as g (g.groupId)}<option value={g.groupId}>{g.groupName}</option>{/each}
          </select>
        </label>
      {/if}
    </div>
    <Button type="submit" {busy}>Search</Button>
  </form>

  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if partial}<Banner kind="info">Some places could not be searched this time.</Banner>{/if}

  {#if ran}
    <div class="results" aria-live="polite">
      {#if hits.length === 0}
        <p class="quiet">Nothing found for "{ran}".</p>
      {:else}
        {#each parts as s (s.module)}
          <h3>{s.label} <span class="count">({counts[s.module] ?? s.hits.length})</span></h3>
          <ul>
            {#each s.hits as h (h.module + h.groupId + h.id)}
              <li>
                <button type="button" onclick={() => onopen(h)}>
                  <span class="t">{h.title}</span>
                  {#if h.snippet && h.snippet !== h.title}<span class="s">{h.snippet}</span>{/if}
                  <span class="m">{kindLabel(h.kind)}{groups.length > 1 ? `, ${h.groupName}` : ''}{h.when ? `, ${when(h.when)}` : ''}</span>
                </button>
              </li>
            {/each}
          </ul>
        {/each}
        <div class="save">
          <label>Save this search as <input bind:value={saveName} maxlength="80" /></label>
          <Button variant="secondary" disabled={!saveName.trim()} onclick={save}>Save</Button>
        </div>
      {/if}
    </div>
  {:else}
    {#if saved.length > 0}
      <h3>Saved searches</h3>
      <ul>
        {#each saved as s (s.id)}
          <li class="pair">
            <button type="button" onclick={() => rerun(s)}><span class="t">{s.name}</span><span class="m">{s.text}</span></button>
            <button type="button" class="x" aria-label={`Remove ${s.name}`} onclick={() => forget(s.id)}>Remove</button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if recent.length > 0}
      <h3>Recent</h3>
      <ul>
        {#each recent as s (s.id)}
          <li><button type="button" onclick={() => rerun(s)}><span class="t">{s.text}</span></button></li>
        {/each}
      </ul>
      <Button variant="secondary" onclick={clearRecent}>Clear recent searches</Button>
    {/if}
    {#if saved.length === 0 && recent.length === 0}
      <p class="quiet">Type a word or two to find tasks, events, recipes, contacts, people, notices and posts you can open.</p>
    {/if}
  {/if}
</section>

<style>
  .search { display: grid; gap: var(--s3); }
  form { display: grid; gap: var(--s3); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s3); }
  label { display: grid; gap: var(--s1); }
  input, select { min-height: var(--control-min); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s3); background: var(--c-surface); color: var(--c-text); font: inherit; }
  h2, h3 { margin: 0; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li button { width: 100%; text-align: left; display: grid; gap: 2px; min-height: var(--control-min); padding: var(--s2) var(--s3); background: var(--c-surface); color: var(--c-text); border: 1px solid var(--c-line); border-radius: var(--r-field); font: inherit; cursor: pointer; }
  .pair { display: flex; gap: var(--s2); }
  .pair .x { width: auto; }
  .t { font-weight: 600; }
  .s, .m, .count, .quiet { color: var(--c-muted); }
  .save { display: flex; flex-wrap: wrap; align-items: end; gap: var(--s3); }
  .quiet { margin: 0; }
</style>
