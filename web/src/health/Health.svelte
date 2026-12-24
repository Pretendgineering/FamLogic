<script lang="ts">
  // Health: a person's own records. Only the person who kept a record can read it; no role,
  // grant or Group Admin status changes that, and the server decides.
  import type { Api, GroupMembership } from '../api/client';
  import Tabs from '../ui/Tabs.svelte';
  import Entries from './Entries.svelte';
  import Conditions from './Conditions.svelte';
  import Medicines from './Medicines.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();
  let tab = $state('log');
</script>

<Tabs
  tabs={[
    { id: 'log', label: 'Measurements, water and sleep' },
    { id: 'medicines', label: 'Medicines' },
    { id: 'conditions', label: 'Allergies and conditions' },
  ]}
  bind:selected={tab}
/>
{#if tab === 'medicines'}
  <Medicines {api} {group} {refresh} />
{:else if tab === 'conditions'}
  <Conditions {api} {group} {refresh} />
{:else}
  <Entries {api} {group} {refresh} />
{/if}
