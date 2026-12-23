<script lang="ts">
  // After an event is saved: checklists the family has linked to this kind of event. Nothing is
  // added until the person says yes; each one becomes a fresh, unticked checklist for them.
  import { ApiError, type Api, type ChecklistTemplate } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { itemsText } from './offers';

  let { api, groupId, title, templates, ondone }: {
    api: Api;
    groupId: string;
    title: string;
    templates: ChecklistTemplate[];
    ondone: () => void;
  } = $props();

  let added = $state<string[]>([]);
  let skipped = $state<string[]>([]);
  let busy = $state(false);
  let error = $state('');

  const open = $derived(templates.filter((t) => !added.includes(t.id) && !skipped.includes(t.id)));

  async function add(t: ChecklistTemplate) {
    busy = true;
    error = '';
    try {
      await api.acceptChecklistTemplate(groupId, t.id, { changeId: newChangeId(), title: `${t.name}: ${title}` });
      added = [...added, t.id];
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not add that checklist.';
    } finally {
      busy = false;
    }
  }
</script>

<section class="offers" aria-label="Checklists for this event">
  <h3>Add a checklist for {title}?</h3>
  {#each templates as t (t.id)}
    <div class="one">
      <span><strong>{t.name}</strong> <span class="quiet">{itemsText(t.items.length)}</span></span>
      {#if added.includes(t.id)}
        <span class="quiet">Added to your tasks.</span>
      {:else if skipped.includes(t.id)}
        <span class="quiet">Skipped.</span>
      {:else}
        <Button {busy} onclick={() => add(t)}>Add it</Button>
        <Button variant="secondary" {busy} onclick={() => (skipped = [...skipped, t.id])}>Not now</Button>
      {/if}
    </div>
  {/each}
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <Button variant={open.length === 0 ? 'primary' : 'secondary'} onclick={ondone}>Done</Button>
</section>

<style>
  .offers { display: grid; gap: var(--s3); }
  h3 { margin: 0; }
  .one { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s3); }
  .quiet { color: var(--c-muted); }
</style>
