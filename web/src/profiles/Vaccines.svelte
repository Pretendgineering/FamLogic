<script lang="ts">
  // Vaccinations on a card: what, when it was given and when the next is due. A
  // reminder goes to the people who can read the record, two weeks before and
  // when it is overdue.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type Profile, type ProfileVaccine } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';

  let { api, groupId, person, refresh = 0 }: { api: Api; groupId: string; person: Profile; refresh?: number } = $props();

  let vaccines = $state<ProfileVaccine[]>([]);
  let error = $state('');
  let busy = $state(false);
  let editing = $state<ProfileVaccine | 'new' | null>(null);
  let name = $state('');
  let givenOn = $state('');
  let dueOn = $state('');
  let notes = $state('');

  const today = () => new Date().toISOString().slice(0, 10);
  const status = (v: ProfileVaccine) => {
    if (!v.dueOn) return '';
    if (v.dueOn < today()) return 'overdue';
    const soon = new Date(Date.now() + 14 * 86400000).toISOString().slice(0, 10);
    return v.dueOn <= soon ? 'due soon' : '';
  };

  async function load() {
    try {
      vaccines = (await api.profileVaccines(groupId, person.id)).vaccines;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the vaccinations.';
    }
  }
  onMount(load);
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  function open(v: ProfileVaccine | 'new') {
    editing = v;
    name = v === 'new' ? '' : v.name;
    givenOn = v === 'new' ? '' : v.givenOn;
    dueOn = v === 'new' ? '' : v.dueOn;
    notes = v === 'new' ? '' : v.notes;
  }
  async function save() {
    busy = true;
    try {
      if (editing === 'new') {
        await api.addProfileVaccine(groupId, person.id, { name: name.trim(), givenOn, dueOn, notes, changeId: newChangeId() });
      } else if (editing) {
        await api.editProfileVaccine(groupId, editing.id, { baseRevision: editing.revision, name: name.trim(), givenOn, dueOn, notes, changeId: newChangeId() });
      }
      editing = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not keep this vaccination.';
    } finally {
      busy = false;
    }
  }
  async function remove(v: ProfileVaccine) {
    try {
      await api.removeProfileVaccine(groupId, v.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not remove this vaccination.';
    }
  }
</script>

<section class="vac">
  <h4 class="section-label">Vaccinations</h4>
  <p class="hint">Kept sealed. The people who can read these are reminded two weeks before a dose is due, and again if it is overdue.</p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if vaccines.length === 0}
    <p class="hint">Nothing recorded yet.</p>
  {:else}
    <ul>
      {#each vaccines as v (v.id)}
        <li>
          <strong>{v.name}</strong>
          <span class="hint">{v.givenOn ? ` · given ${v.givenOn}` : ''}{v.dueOn ? ` · next due ${v.dueOn}` : ''}</span>
          {#if status(v)}<span class={status(v) === 'overdue' ? 'tag late' : 'tag'}>{status(v)}</span>{/if}
          {#if v.notes}<br /><span class="hint">{v.notes}</span>{/if}
          <button type="button" class="link" onclick={() => open(v)}>Change<span class="sr"> {v.name}</span></button>
          <button type="button" class="link" onclick={() => void remove(v)}>Remove<span class="sr"> {v.name}</span></button>
        </li>
      {/each}
    </ul>
  {/if}
  <Button variant="secondary" onclick={() => open('new')}>Add a vaccination</Button>
</section>

{#if editing}
  <Dialog open title={editing === 'new' ? 'Add a vaccination' : 'Change this vaccination'} onclose={() => (editing = null)}>
    <Field label="Vaccine" bind:value={name} required />
    <Field label="Given on" bind:value={givenOn} type="date" />
    <Field label="Next due" bind:value={dueOn} type="date" />
    <Field label="Note" bind:value={notes} />
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (editing = null)}>Cancel</Button>
      <Button disabled={busy || !name.trim()} onclick={save}>Keep</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .vac { margin-top: var(--s4); }
  ul { list-style: none; padding: 0; margin: 0 0 var(--s3); display: grid; gap: var(--s2); }
  .tag { font-size: var(--font-hint); color: var(--c-muted); border: 1px solid var(--c-line); border-radius: var(--r-badge); padding: 0 var(--s2); }
  .tag.late { color: var(--c-danger); border-color: var(--c-danger); }
  .link { font: inherit; min-height: var(--control-min); background: transparent; border: 0; color: var(--c-accent); cursor: pointer; text-decoration: underline; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .hint { color: var(--c-muted); }
</style>
