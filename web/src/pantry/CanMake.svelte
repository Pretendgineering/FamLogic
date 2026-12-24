<script lang="ts">
  // What can I make: every recipe against what the pantry holds. Nothing is converted between units
  // by guesswork, so stock held in another unit is shown as unsure and never counted as covered.
  import { Api, type GroupMembership, type MealCookable } from '../api/client';
  import { amount } from '../recipes/words';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, group, onclose }: { api: Api; group: GroupMembership; onclose: () => void } = $props();

  let list = $state<MealCookable[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let servings = $state('');

  async function load() {
    const n = servings.trim() === '' ? 0 : Number(servings);
    if (!Number.isInteger(n) || n < 0 || n > 200) {
      error = 'Enter servings as a whole number from 1 to 200, or leave it empty.';
      return;
    }
    error = '';
    try {
      list = (await api.whatCanIMake(group.groupId, n)).recipes;
    } catch {
      error = 'Could not work out what you can make.';
    }
    loaded = true;
  }
  $effect(() => {
    void load();
  });

  const need = (m: MealCookable['missing'][number]) =>
    m.toTaste || m.quantity === undefined ? m.name : `${amount(m.quantity)}${m.unit ? ` ${m.unit}` : ''} ${m.name}`;
</script>

<Dialog open={true} title="What can I make" {onclose}>
  <label class="f">Servings, if different from each recipe <input inputmode="numeric" bind:value={servings} onchange={() => void load()} /></label>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && list.length === 0}
    <EmptyState what="No recipes yet." />
  {:else}
    <ul class="plain">
      {#each list as c (c.recipeId)}
        <li>
          <strong>{c.title}</strong>
          {#if c.missing.length === 0}
            <span class="quiet"> You have everything.</span>
          {:else}
            <span class="quiet"> Missing {c.missing.length} of {c.total}: {c.missing.map(need).join(', ')}.</span>
            {#if c.unsure > 0}<span class="quiet"> Some stock is held in a different unit, so it is not counted.</span>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s3); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f input { min-height: var(--control-min); min-width: 0; }
</style>
