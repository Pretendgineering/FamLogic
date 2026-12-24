<script lang="ts">
  // Health: a person's own records. Only the person who kept a record can read it; no role,
  // Group Admin status changes that, and the server decides. A person may name carers, who read chosen
  // sections and nothing more; the Who can read tab says exactly who can read what.
  import type { Api, GroupMembership } from '../api/client';
  import Tabs from '../ui/Tabs.svelte';
  import Entries from './Entries.svelte';
  import Conditions from './Conditions.svelte';
  import Medicines from './Medicines.svelte';
  import Visits from './Visits.svelte';
  import Episodes from './Episodes.svelte';
  import Care from './Care.svelte';
  import Trends from './Trends.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();
  let tab = $state('log');
</script>

<Tabs
  tabs={[
    { id: 'log', label: 'Measurements, water and sleep' },
    { id: 'trends', label: 'Trends' },
    { id: 'medicines', label: 'Medicines' },
    { id: 'conditions', label: 'Allergies and conditions' },
    { id: 'visits', label: 'Visit notes' },
    { id: 'illness', label: 'Illness' },
    { id: 'care', label: 'Who can read' },
  ]}
  bind:selected={tab}
/>
{#if tab === 'trends'}
  <Trends {api} {group} {refresh} />
{:else if tab === 'medicines'}
  <Medicines {api} {group} {refresh} />
{:else if tab === 'care'}
  <Care {api} {group} {refresh} />
{:else if tab === 'visits'}
  <Visits {api} {group} {refresh} />
{:else if tab === 'illness'}
  <Episodes {api} {group} {refresh} />
{:else if tab === 'conditions'}
  <Conditions {api} {group} {refresh} />
{:else}
  <Entries {api} {group} {refresh} />
{/if}
