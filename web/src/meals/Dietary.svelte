<script lang="ts">
  // Dietary flags for one planned meal: the recipe's ingredients matched against the food tags of the
  // people with a card here. Matching is by name only, so nothing shown here ever says a meal is safe.
  import { Api, ApiError, type DietaryCheckResult, type DietarySwap, type GroupMembership, type Profile } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';

  let { api, group, ingredients, onuse }: { api: Api; group: GroupMembership; ingredients: string[]; onuse?: (insteadOf: string, use: string) => void } = $props();

  let result = $state<DietaryCheckResult | null>(null);
  let people = $state<Profile[]>([]);
  let said = $state('');
  let busy = $state(false);
  let managing = $state(false);
  let swaps = $state<DietarySwap[]>([]);
  let swapNote = $state('');
  let sFrom = $state('');
  let sUse = $state('');
  let sNote = $state('');
  let sError = $state('');

  async function loadSwaps() {
    try {
      const r = await api.dietarySwaps(group.groupId);
      swaps = r.swaps;
      swapNote = r.note;
      sError = '';
    } catch (e) {
      sError = e instanceof ApiError && e.status === 403 ? 'You do not have access to the swap list here.' : 'Could not load the swap list.';
    }
  }
  async function openSwaps() {
    managing = true;
    await loadSwaps();
  }
  async function addSwap() {
    if (!sFrom.trim() || !sUse.trim()) return;
    busy = true;
    try {
      await api.addDietarySwap(group.groupId, sFrom.trim(), sUse.trim(), sNote.trim());
      sFrom = sUse = sNote = '';
      await loadSwaps();
    } catch (e) {
      sError = e instanceof ApiError && e.status === 400 ? 'That swap is already on the list, or is not valid.' : e instanceof ApiError && e.status === 403 ? 'You may not change the swap list.' : 'Could not add the swap.';
    } finally {
      busy = false;
    }
  }
  async function removeSwap(w: DietarySwap) {
    busy = true;
    try {
      await api.deleteDietarySwap(group.groupId, w.id);
      await loadSwaps();
    } catch {
      sError = 'Could not remove the swap.';
    } finally {
      busy = false;
    }
  }

  const nameOf = (id: string) => people.find((p) => p.id === id)?.preferredName || people.find((p) => p.id === id)?.name || 'Someone';
  const levelWord: Record<string, string> = { required: 'Must avoid', strong: 'Strongly prefers to avoid', ordinary: 'Prefers to avoid' };

  async function check() {
    busy = true;
    said = '';
    try {
      people = (await api.profiles(group.groupId)).profiles.filter((p) => !p.species && !p.memorial);
      result = await api.dietaryCheck(group.groupId, people.map((p) => p.id), ingredients);
    } catch (e) {
      result = null;
      said = e instanceof ApiError && e.status === 403 ? 'Not checked: you do not have access to food tags here.' : 'Not checked: could not reach the food tags.';
    } finally {
      busy = false;
    }
  }
</script>

<section class="diet" aria-label="Food tags check">
  {#if ingredients.length === 0}
    <p class="quiet">Add a recipe to this meal to check it against food tags.</p>
  {:else}
    <Button variant="secondary" disabled={busy} onclick={() => void check()}>Check this meal against food tags</Button>
  {/if}
  {#if said}<Banner kind="info">{said}</Banner>{/if}
  {#if result}
    <p class="quiet" role="status">Checked for {result.diners} {result.diners === 1 ? 'person' : 'people'} with a card.</p>
    {#if result.conflicts.length === 0}
      <p>No tag matched these ingredients by name.</p>
    {:else}
      <ul class="plain">
        {#each result.conflicts as c, i (i)}
          <li>
            <strong>{nameOf(c.person)}</strong>: {levelWord[c.level] ?? c.level} {c.label}, in {c.ingredient}
            {#each c.swaps ?? [] as w (w.id)}
              <span class="swap">From your list: use {w.use}{w.note ? `. ${w.note}` : ''}.
                {#if onuse}<Button variant="secondary" onclick={() => onuse(c.ingredient, w.use)}>Use {w.use} for this meal only<span class="sr">, instead of {c.ingredient}</span></Button>{/if}
              </span>
            {/each}
          </li>
        {/each}
      </ul>
    {/if}
    {#if result.unchecked.length > 0}<p class="quiet">Not checked, so not clear: {result.unchecked.join(', ')}.</p>{/if}
    {#if result.swapNote}<p class="quiet">{result.swapNote}</p>{/if}
    <p class="quiet">{result.note}</p>
  {/if}
  <Button variant="secondary" onclick={() => void openSwaps()}>Food swaps</Button>
</section>

{#if managing}
  <Dialog open={true} title="Food swaps" onclose={() => (managing = false)}>
    <p class="quiet">Your group's own list of what to use instead. It starts empty. A swap shows beside a flagged ingredient and never clears it.</p>
    {#if sError}<Banner kind="info">{sError}</Banner>{/if}
    {#if swaps.length === 0}
      <p class="quiet">No swaps yet.</p>
    {:else}
      <ul class="plain">
        {#each swaps as w (w.id)}
          <li class="row">
            <span>Instead of {w.insteadOf}, use {w.use}{w.note ? `. ${w.note}` : ''}</span>
            <Button variant="secondary" disabled={busy} onclick={() => void removeSwap(w)}>Remove<span class="sr"> the swap for {w.insteadOf}</span></Button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if swapNote}<p class="quiet">{swapNote}</p>{/if}
    <label class="f">Instead of <input bind:value={sFrom} /></label>
    <label class="f">Use <input bind:value={sUse} /></label>
    <label class="f">A note, if useful <input bind:value={sNote} /></label>
    {#snippet actions()}
      <Button disabled={!sFrom.trim() || !sUse.trim() || busy} onclick={() => void addSwap()}>Add the swap</Button>
      <Button variant="secondary" onclick={() => (managing = false)}>Close</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .diet { display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .plain { margin: 0; padding-left: var(--s4); }
  .swap { display: block; color: var(--c-muted); font-size: var(--font-hint); }
  .row { display: flex; gap: var(--s2); align-items: center; justify-content: space-between; }
  .f { display: grid; gap: var(--s1); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
