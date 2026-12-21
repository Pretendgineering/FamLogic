<script lang="ts">
  // Change what kind of task this is, after seeing exactly what would change.
  import { Api, ApiError, type Task } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';

  type Kind = 'single' | 'checklist' | 'chore' | 'routine';
  let { api, groupId, task, ondone, onclose }: { api: Api; groupId: string; task: Task; ondone: () => void; onclose: () => void } = $props();

  const names: Record<Kind, string> = { single: 'Task', checklist: 'Checklist', chore: 'Chore', routine: 'Routine' };
  const kinds = (Object.keys(names) as Kind[]).filter((k) => k !== task.kind);
  let to = $state<Kind>(kinds[0]);
  let rule = $state('');
  let lines = $state('');
  let plan = $state<{ changes: string[]; loses: string[]; needsConfirmation: boolean } | null>(null);
  let confirmed = $state(false);
  let error = $state('');
  let busy = $state(false);

  const needsRepeat = $derived((to === 'chore' || to === 'routine') && !task.repeat);
  const needsItems = $derived((to === 'checklist' || to === 'routine') && task.items.length === 0);

  function body(extra: { preview?: boolean; confirmed?: boolean }) {
    const addItems = lines.split('\n').map((l) => l.trim()).filter(Boolean);
    return {
      baseRevision: task.revision,
      changeId: newChangeId(),
      to,
      repeat: rule.trim() ? { rule: rule.trim() } : undefined,
      addItems: addItems.length ? addItems : undefined,
      ...extra,
    };
  }
  async function show() {
    error = '';
    busy = true;
    try {
      const r = await api.convertTask(groupId, task.id, body({ preview: true }));
      plan = r.plan;
      confirmed = false;
    } catch (e) {
      plan = null;
      error = e instanceof ApiError ? e.message : 'Could not work that out.';
    } finally {
      busy = false;
    }
  }
  async function apply() {
    error = '';
    busy = true;
    try {
      const r = await api.convertTask(groupId, task.id, body({ confirmed }));
      if (r.applied) ondone();
      else plan = r.plan;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not convert it.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title="Convert {task.title}" {onclose}>
  <p class="quiet">It is a {names[task.kind].toLowerCase()} now. Who it is for, who can see it, its history and its links stay the same.</p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <label class="f">Convert to
    <select bind:value={to} onchange={() => (plan = null)}>{#each kinds as k (k)}<option value={k}>{names[k]}</option>{/each}</select>
  </label>
  {#if needsRepeat}
    <label class="f">How often (a repeat rule, for example FREQ=WEEKLY)
      <input bind:value={rule} />
    </label>
  {/if}
  {#if needsItems}
    <label class="f">Items, one per line
      <textarea bind:value={lines} rows="3"></textarea>
    </label>
  {/if}
  {#if plan}
    <h3>What would change</h3>
    <ul>{#each plan.changes as c (c)}<li>{c}</li>{/each}</ul>
    {#if plan.loses.length}
      <h3>What would be removed</h3>
      <ul>{#each plan.loses as c (c)}<li>{c}</li>{/each}</ul>
      <label class="check"><input type="checkbox" bind:checked={confirmed} /> I understand this will be removed. An earlier version can bring it back.</label>
    {/if}
  {/if}
  {#snippet actions()}
    {#if plan}
      <Button {busy} disabled={plan.needsConfirmation && !confirmed} onclick={() => void apply()}>Convert</Button>
    {:else}
      <Button {busy} onclick={() => void show()}>Show what would change</Button>
    {/if}
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
  {/snippet}
</Dialog>

<style>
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
  input[type='checkbox'] { width: var(--control-min); height: var(--control-min); flex: none; }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  h3 { margin: var(--s3) 0 var(--s1); font-size: var(--font-card); }
  ul { margin: 0; padding-left: var(--s5); }
  .quiet { color: var(--c-muted); }
</style>
