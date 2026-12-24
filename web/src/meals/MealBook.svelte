<script lang="ts">
  // One page for the kitchen: the week's plan, the recipes and what is on hand.
  import { untrack } from 'svelte';
  import type { Api, GroupMembership } from '../api/client';
  import Tabs from '../ui/Tabs.svelte';
  import Meals from './Meals.svelte';
  import Pantry from '../pantry/Pantry.svelte';
  import Recipes from '../recipes/Recipes.svelte';

  let { api, group, refresh = 0, start = 'week' }: { api: Api; group: GroupMembership; refresh?: number; start?: 'week' | 'recipes' | 'stock' } = $props();

  let tab = $state<string>(untrack(() => start));
  const tabs = [
    { id: 'week', label: 'The week' },
    { id: 'recipes', label: 'Recipes' },
    { id: 'stock', label: 'On hand' },
  ];
</script>

<Tabs {tabs} bind:selected={tab} />
{#if tab === 'recipes'}
  <Recipes {api} {group} {refresh} />
{:else if tab === 'stock'}
  <Pantry {api} {group} {refresh} />
{:else}
  <Meals {api} {group} {refresh} />
{/if}
