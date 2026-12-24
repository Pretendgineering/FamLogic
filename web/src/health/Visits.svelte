<script lang="ts">
  // Notes to get ready for a visit: what it is, the day, the questions to ask. Private to the
  // person, and to any carer they have let read them. Nothing here is put on the calendar. A note a carer added
  // says who added it and can be taken back, not changed.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type HealthAppointment, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let items = $state<HealthAppointment[]>([]);
  let loaded = $state(false);
  let members = $state<Member[]>([]);
  const named = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'a carer';
  let error = $state('');
  let busy = $state('');
  let open = $state(false);
  let editing = $state<HealthAppointment | null>(null);
  let title = $state('');
  let day = $state('');
  let notes = $state('');
  let questions = $state<string[]>(['']);

  async function load() {
    try {
      items = (await api.healthAppointments(group.groupId)).appointments;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your visit notes.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => {
    void load();
    api.members(group.groupId).then((r) => (members = r.members)).catch(() => {});
  });
  $effect(() => {
    void refresh;
    void load();
  });

  function start(a: HealthAppointment | null) {
    editing = a;
    open = true;
    error = '';
    title = a?.title ?? '';
    day = a?.day ?? '';
    notes = a?.notes ?? '';
    questions = a && a.questions.length > 0 ? [...a.questions] : [''];
  }
  async function save() {
    busy = 'save';
    const qs = questions.map((q) => q.trim()).filter(Boolean);
    try {
      if (editing) await api.editHealthAppointment(group.groupId, editing.id, { title: title.trim(), day, notes: notes.trim(), questions: qs, baseRevision: editing.revision, changeId: newChangeId() });
      else await api.addHealthAppointment(group.groupId, { title: title.trim(), day, notes: notes.trim(), questions: qs, changeId: newChangeId() });
      open = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = '';
    }
  }
  async function tick(a: HealthAppointment) {
    busy = 't' + a.id;
    try {
      await api.editHealthAppointment(group.groupId, a.id, { done: !a.done, baseRevision: a.revision, changeId: newChangeId() });
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change that.';
    } finally {
      busy = '';
    }
  }
  async function remove(a: HealthAppointment) {
    busy = 'd' + a.id;
    try {
      await api.deleteHealthAppointment(group.groupId, a.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete that.';
    } finally {
      busy = '';
    }
  }
</script>

<section class="visits" aria-label="Visit notes">
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  <Banner kind="warn">These notes are private to you, and to any carer you have let read them. They are not put on the calendar. If you want the visit on the calendar, add it there with just its name and day.</Banner>
  <div class="acts"><Button onclick={() => start(null)}>Add a visit note</Button></div>
  {#if loaded && items.length === 0}
    <EmptyState what="No visit notes yet." />
  {:else}
    <ul class="plain">
      {#each items as a (a.id)}
        <li class="row-card">
          <div class="head"><strong>{a.title}</strong><span class="quiet">{a.day || 'No day yet'}{a.done ? ', done' : ''}</span></div>
          {#if a.questions.length}
            <ul class="qs">{#each a.questions as q, i (i)}<li>{q}</li>{/each}</ul>
          {/if}
          {#if a.notes}<p class="note">{a.notes}</p>{/if}
          {#if a.by}<p class="quiet">Added by {named(a.by)}</p>{/if}
          <div class="acts">
            {#if !a.by}
              <Button variant="secondary" onclick={() => start(a)}>Change {a.title}</Button>
              <Button variant="secondary" disabled={busy === 't' + a.id} onclick={() => void tick(a)}>{a.done ? `Reopen ${a.title}` : `Mark ${a.title} done`}</Button>
            {/if}
            <Button variant="secondary" disabled={busy === 'd' + a.id} onclick={() => void remove(a)}>Delete {a.title}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

{#if open}
  <Dialog open={true} title={editing ? `Change ${editing.title}` : 'Add a visit note'} onclose={() => (open = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f">What the visit is <input bind:value={title} maxlength="100" /></label>
    <label class="f">The day, if you know it <input type="date" bind:value={day} /></label>
    <div class="f">
      <span>Questions to ask</span>
      {#each questions as _q, i (i)}
        <div class="qrow">
          <input bind:value={questions[i]} maxlength="300" aria-label={`Question ${i + 1}`} />
          <Button variant="link" onclick={() => (questions = questions.filter((_, k) => k !== i).length ? questions.filter((_, k) => k !== i) : [''])}>Remove question {i + 1}</Button>
        </div>
      {/each}
      <div><Button variant="secondary" onclick={() => (questions = [...questions, ''])}>+ Add a question</Button></div>
    </div>
    <label class="f">Notes, such as what to bring <textarea bind:value={notes} rows="3" maxlength="2000"></textarea></label>
    {#snippet actions()}
      <Button disabled={!title.trim() || busy === 'save'} onclick={() => void save()}>Save</Button>
      <Button variant="secondary" onclick={() => (open = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .visits { display: grid; gap: var(--s3); min-width: 0; margin-top: var(--s3); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s2); }
  .head { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: space-between; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
  .qs { margin: var(--s1) 0 0; padding-left: var(--s4); }
  .note { margin: var(--s1) 0 0; white-space: pre-line; overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s2); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .qrow { display: flex; gap: var(--s2); align-items: center; }
  .qrow input { flex: 1; min-width: 0; }
  input, textarea { width: 100%; box-sizing: border-box; font: inherit; }
</style>
