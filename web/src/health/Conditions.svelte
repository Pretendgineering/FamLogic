<script lang="ts">
  // Allergies and conditions a person keeps for themselves. These are private to the person.
  // They are not on the emergency card, a Care Card or a profile; those are edited elsewhere.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthCondition } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let items = $state<HealthCondition[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  let open = $state(false);
  let editing = $state<HealthCondition | null>(null);
  let kind = $state<'condition' | 'allergy'>('allergy');
  let name = $state('');
  let detail = $state('');
  let since = $state('');
  let endedOn = $state('');

  async function load() {
    try {
      items = (await api.healthConditions(group.groupId)).conditions;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your allergies and conditions.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void load();
  });

  function start(c: HealthCondition | null) {
    editing = c;
    open = true;
    error = '';
    kind = c?.kind ?? 'allergy';
    name = c?.name ?? '';
    detail = c?.detail ?? '';
    since = c?.since ?? '';
    endedOn = c?.endedOn ?? '';
  }
  async function save() {
    busy = 'save';
    try {
      if (editing) await api.editHealthCondition(group.groupId, editing.id, { name: name.trim(), detail: detail.trim(), since, endedOn, baseRevision: editing.revision, changeId: newChangeId() });
      else await api.addHealthCondition(group.groupId, { kind, name: name.trim(), detail: detail.trim(), since, endedOn, changeId: newChangeId() });
      open = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = '';
    }
  }
  async function remove(c: HealthCondition) {
    busy = 'd' + c.id;
    try {
      await api.deleteHealthCondition(group.groupId, c.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete that.';
    } finally {
      busy = '';
    }
  }
</script>

<section class="conds" aria-label="Allergies and conditions">
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  <Banner kind="warn">
    These notes are private to you. They do not appear on the emergency card, on a Care Card or on a profile, so nobody who looks there will see them.
    Change what those show in <a href="#/groups/safety">Safety</a> (emergency card) and <a href="#/groups/profiles">Profiles</a> (profile and Care Card). Vaccinations are kept on a profile, in <a href="#/groups/profiles">Profiles</a>.
  </Banner>
  <div class="acts"><Button onclick={() => start(null)}>Add an allergy or condition</Button></div>
  {#if loaded && items.length === 0}
    <EmptyState what="No allergies or conditions yet." />
  {:else}
    <ul class="plain">
      {#each items as c (c.id)}
        <li class="card">
          <div class="head"><strong>{c.name}</strong><span class="quiet">{c.kind === 'allergy' ? 'Allergy' : 'Condition'}{c.endedOn ? ', no longer applies' : ''}</span></div>
          {#if c.detail}<p class="note">{c.detail}</p>{/if}
          {#if c.since}<p class="quiet">Since {c.since}</p>{/if}
          {#if c.endedOn}<p class="quiet">Ended {c.endedOn}</p>{/if}
          <div class="acts">
            <Button variant="secondary" onclick={() => start(c)}>Change {c.name}</Button>
            <Button variant="secondary" disabled={busy === 'd' + c.id} onclick={() => void remove(c)}>Delete {c.name}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if open}
  <Dialog open={true} title={editing ? `Change ${editing.name}` : 'Add an allergy or condition'} onclose={() => (open = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if !editing}
      <label class="f">What it is
        <select bind:value={kind}>
          <option value="allergy">An allergy</option>
          <option value="condition">A condition</option>
        </select>
      </label>
    {/if}
    <label class="f">Name <input bind:value={name} maxlength="80" /></label>
    <label class="f">Details, such as the reaction <input bind:value={detail} maxlength="500" /></label>
    <label class="f">Since, if you know <input type="date" bind:value={since} /></label>
    <label class="f">No longer applies from, if it ended <input type="date" bind:value={endedOn} /></label>
    {#snippet actions()}
      <Button disabled={!name.trim() || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .conds { display: grid; gap: var(--s3); min-width: 0; margin-top: var(--s3); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .card { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .note { margin: 0; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input:not([type='checkbox']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
