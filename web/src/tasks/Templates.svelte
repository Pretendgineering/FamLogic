<script lang="ts">
  // Checklist templates (06V): lists the family reuses, such as a swim kit. Starting one makes a
  // fresh copy; the template itself never changes by being used.
  import { onMount } from 'svelte';
  import { Api, ApiError, type ChecklistTemplate, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, groupId, members, onstarted }: { api: Api; groupId: string; members: Member[]; onstarted: () => void } = $props();

  let list = $state<ChecklistTemplate[]>([]);
  let loading = $state(true);
  let error = $state('');
  let editing = $state<ChecklistTemplate | 'new' | null>(null);
  let starting = $state<ChecklistTemplate | null>(null);

  let name = $state('');
  let lines = $state('');
  let categories = $state('');
  let busy = $state(false);
  let forWho = $state('');
  let arrivalPlace = $state('');
  let placeList = $state<{ id: string; name: string }[]>([]);

  async function load() {
    try {
      list = (await api.checklistTemplates(groupId)).templates;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load templates.';
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    void load();
    void api.places(groupId).then((l) => (placeList = l.places.map((p) => ({ id: p.id, name: p.name })))).catch(() => (placeList = []));
  });

  function open(t: ChecklistTemplate | 'new') {
    editing = t;
    error = '';
    name = t === 'new' ? '' : t.name;
    lines = t === 'new' ? '' : t.items.join('\n');
    categories = t === 'new' ? '' : t.links.filter((l) => l.kind === 'event_category').map((l) => l.value).join(', ');
    arrivalPlace = t === 'new' ? '' : (t.links.find((l) => l.kind === 'arrival_place')?.value ?? '');
  }
  async function save() {
    busy = true;
    error = '';
    const keep = editing !== 'new' && editing ? editing.links.filter((l) => l.kind !== 'event_category' && l.kind !== 'arrival_place') : [];
    const cats = categories.split(',').map((c) => c.trim()).filter(Boolean);
    try {
      await api.saveChecklistTemplate(groupId, editing === 'new' || !editing ? null : editing.id, {
        name,
        items: lines.split('\n').map((l) => l.trim()).filter(Boolean),
        links: [
          ...keep,
          ...[...new Set(cats)].map((value) => ({ kind: 'event_category' as const, value })),
          ...(arrivalPlace !== '' ? [{ kind: 'arrival_place' as const, value: arrivalPlace }] : []),
        ],
      });
      editing = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the template.';
    } finally {
      busy = false;
    }
  }
  async function retire(t: ChecklistTemplate) {
    try {
      await api.retireChecklistTemplate(groupId, t.id);
      editing = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not remove the template.';
    }
  }
  async function start() {
    if (!starting) return;
    busy = true;
    error = '';
    try {
      await api.acceptChecklistTemplate(groupId, starting.id, { for: forWho || undefined, changeId: newChangeId() });
      starting = null;
      onstarted();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not start the checklist.';
    } finally {
      busy = false;
    }
  }
</script>

<section class="tpl" aria-label="Checklist templates">
  <h3>Templates</h3>
  {#if error && !editing && !starting}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <p class="quiet">Loading.</p>
  {:else if list.length === 0}
    <EmptyState what="No templates yet. Keep a list you reuse, such as a swim kit." />
  {:else}
    <ul>
      {#each list as t (t.id)}
        <li>
          <span class="n">{t.name}</span>
          <span class="quiet">{t.items.length} {t.items.length === 1 ? 'item' : 'items'}</span>
          <Button variant="secondary" onclick={() => { starting = t; forWho = ''; error = ''; }}>Start a copy</Button>
          <Button variant="secondary" onclick={() => open(t)}>Change {t.name}</Button>
        </li>
      {/each}
    </ul>
  {/if}
  <Button variant="secondary" onclick={() => open('new')}>New template</Button>
</section>

{#if editing}
  <Dialog open={true} title={editing === 'new' ? 'New template' : `Change ${editing.name}`} onclose={() => (editing = null)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f">Name <input bind:value={name} maxlength="100" /></label>
    <label class="f">Items, one per line <textarea bind:value={lines} rows="6"></textarea></label>
    <label class="f">Offer it for events in these categories, separated by commas <input bind:value={categories} /></label>
    {#if placeList.length > 0 || arrivalPlace !== ''}
      <label class="f">Offer it when someone arrives at
        <select bind:value={arrivalPlace}>
          <option value="">No place</option>
          {#each placeList as pl (pl.id)}<option value={pl.id}>{pl.name}</option>{/each}
          {#if arrivalPlace !== '' && !placeList.some((p) => p.id === arrivalPlace)}<option value={arrivalPlace}>A place you cannot see</option>{/if}
        </select>
      </label>
      <p class="quiet">Arriving sends a reminder with the offer. Nothing is made until someone starts it.</p>
    {/if}
    <p class="quiet">Starting a copy never changes the template, and changing the template never changes copies already made.</p>
    {#snippet actions()}
      <Button {busy} disabled={!name.trim() || !lines.trim()} onclick={() => void save()}>Save</Button>
      {#if editing !== 'new' && editing}<Button variant="secondary" onclick={() => void retire(editing as ChecklistTemplate)}>Remove template</Button>{/if}
      <Button variant="secondary" onclick={() => (editing = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if starting}
  <Dialog open={true} title="Start {starting.name}" onclose={() => (starting = null)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f">For
      <select bind:value={forWho}>
        <option value="">Me, only me</option>
        {#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <p class="quiet">It starts with {starting.items.length} {starting.items.length === 1 ? 'item' : 'items'}, none ticked.</p>
    {#snippet actions()}
      <Button {busy} onclick={() => void start()}>Start</Button>
      <Button variant="secondary" onclick={() => (starting = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .tpl { margin: var(--s4) 0; }
  h3 { margin: 0 0 var(--s2); font-size: var(--font-card); }
  ul { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .n { font-weight: 600; }
  .quiet { color: var(--c-muted); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input, textarea, select {
    font: inherit;
    min-height: var(--control-min);
    width: 100%;
    box-sizing: border-box;
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: var(--s2);
  }
</style>
