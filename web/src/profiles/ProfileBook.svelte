<script lang="ts">
  // One page for the family's cards: people, pets and contacts, each with its count.
  import { untrack } from 'svelte';
  import type { Api, GroupMembership } from '../api/client';
  import Tabs from '../ui/Tabs.svelte';
  import Contacts from './Contacts.svelte';
  import Profiles from './Profiles.svelte';

  let { api, group, refresh = 0, start = 'people' }: { api: Api; group: GroupMembership; refresh?: number; start?: 'people' | 'pets' | 'contacts' } = $props();

  let tab = $state<string>(untrack(() => start));
  let counts = $state({ people: 0, pets: 0, contacts: 0 });
  const tabs = $derived([
    { id: 'people', label: `People ${counts.people}` },
    { id: 'pets', label: `Pets ${counts.pets}` },
    { id: 'contacts', label: `Contacts ${counts.contacts}` },
  ]);
</script>

<Tabs {tabs} bind:selected={tab} />
{#if tab === 'contacts'}
  <Contacts {api} {group} {refresh} onloaded={(n) => (counts.contacts = n)} />
{:else}
  {#key tab}
    <Profiles {api} {group} {refresh} only={tab === 'pets' ? 'pets' : 'people'} onloaded={(p, q) => { counts.people = p; counts.pets = q; }} />
  {/key}
{/if}
