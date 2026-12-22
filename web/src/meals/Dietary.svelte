<script lang="ts">
  // Dietary flags for one planned meal: the recipe's ingredients matched against the food tags of the
  // people with a card here. Matching is by name only, so nothing shown here ever says a meal is safe.
  import { Api, ApiError, type DietaryCheckResult, type GroupMembership, type Profile } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';

  let { api, group, ingredients }: { api: Api; group: GroupMembership; ingredients: string[] } = $props();

  let result = $state<DietaryCheckResult | null>(null);
  let people = $state<Profile[]>([]);
  let said = $state('');
  let busy = $state(false);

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
          <li><strong>{nameOf(c.person)}</strong>: {levelWord[c.level] ?? c.level} {c.label}, in {c.ingredient}</li>
        {/each}
      </ul>
    {/if}
    {#if result.unchecked.length > 0}<p class="quiet">Not checked, so not clear: {result.unchecked.join(', ')}.</p>{/if}
    <p class="quiet">{result.note}</p>
  {/if}
</section>

<style>
  .diet { display: grid; gap: var(--s2); min-width: 0; overflow-wrap: anywhere; }
  .plain { margin: 0; padding-left: var(--s4); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
