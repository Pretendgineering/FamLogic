<script lang="ts">
  // Food: what a person avoids or prefers, shared on purpose so a planner can use
  // it without seeing any medical detail. The server decides who may see or add a
  // tag; if this person may not see tags the whole section stays out of the way.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type DietaryTag, type Profile } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Field from '../ui/Field.svelte';

  let { api, groupId, person, refresh = 0 }: { api: Api; groupId: string; person: Profile; refresh?: number } = $props();

  const kindLabel: Record<DietaryTag['kind'], string> = { allergy: 'Allergy', intolerance: 'Intolerance', religious: 'Religious', ethical: 'Ethical', dislike: 'Dislike', custom: 'Other' };
  const levelLabel: Record<DietaryTag['level'], string> = { required: 'Must avoid', strong: 'Strongly prefer to avoid', ordinary: 'Prefer to avoid' };

  let tags = $state<DietaryTag[]>([]);
  let visible = $state(true);
  let error = $state('');
  let busy = $state(false);
  let adding = $state(false);
  let kind = $state<DietaryTag['kind']>('allergy');
  let level = $state<DietaryTag['level']>('required');
  let label = $state('');
  let until = $state('');

  async function load() {
    try {
      tags = (await api.dietaryTags(groupId, person.id)).tags;
      visible = true;
      error = '';
    } catch (e) {
      if (e instanceof ApiError && (e.status === 403 || e.status === 404)) visible = false;
      else error = e instanceof Error ? e.message : 'Could not load food tags.';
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

  async function act(fn: () => Promise<unknown>, fallback: string) {
    busy = true;
    try {
      await fn();
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : fallback;
    } finally {
      busy = false;
      await load();
    }
  }
  const add = () =>
    act(async () => {
      await api.addDietaryTag(groupId, { person: person.id, kind, label: label.trim(), level, until: until || undefined, source: person.mine ? 'self' : 'planner', changeId: newChangeId() });
      label = until = '';
      adding = false;
    }, 'Could not add this.');
  const remove = (t: DietaryTag) => act(() => api.removeDietaryTag(groupId, t.id), 'Could not remove this.');
</script>

{#if visible}
  <section class="food" aria-label="Food">
    <h4>Food</h4>
    <p class="hint">Shared with the people who plan meals. It says what to avoid, never why.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if tags.length === 0}
      <p class="hint">Nothing recorded.</p>
    {:else}
      <ul>
        {#each tags as t (t.id)}
          <li>
            <strong>{t.label}</strong>
            <span class="hint">{kindLabel[t.kind]} · {levelLabel[t.level]}{t.until ? ` · until ${t.until}` : ''}</span>
            <button type="button" class="link" disabled={busy} onclick={() => remove(t)}>Remove<span class="sr"> {t.label}</span></button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if adding}
      <Field label="What" bind:value={label} required />
      <label class="f" for="dt-kind">Kind</label>
      <select id="dt-kind" bind:value={kind}>
        {#each Object.entries(kindLabel) as [k, l] (k)}<option value={k}>{l}</option>{/each}
      </select>
      <label class="f" for="dt-level">How firm</label>
      <select id="dt-level" bind:value={level}>
        {#each Object.entries(levelLabel) as [k, l] (k)}<option value={k}>{l}</option>{/each}
      </select>
      <Field label="Only until (optional)" bind:value={until} type="date" />
      <div class="row">
        <Button disabled={busy || !label.trim()} onclick={add}>Add</Button>
        <Button variant="secondary" onclick={() => (adding = false)}>Cancel</Button>
      </div>
    {:else}
      <Button variant="secondary" onclick={() => (adding = true)}>Add a food tag</Button>
    {/if}
  </section>
{/if}

<style>
  .food { margin: var(--s3) 0; }
  h4 { margin: 0 0 var(--s1); }
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  ul { list-style: none; margin: 0 0 var(--s2); padding: 0; display: grid; gap: var(--s1); }
  .row { display: flex; gap: var(--s2); margin-top: var(--s2); }
  .f { display: block; font-weight: 600; margin: var(--s2) 0 var(--s1); }
  select { font: inherit; width: 100%; box-sizing: border-box; min-height: var(--control-min); padding: 0 var(--s3); border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); }
  .link { font: inherit; background: none; border: 0; padding: 0 var(--s1); color: var(--c-accent, inherit); text-decoration: underline; cursor: pointer; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
</style>
