<script lang="ts">
  // The audit log, for a Server Admin in Server Admin Mode. Reading it is itself recorded.
  import { onMount } from 'svelte';
  import { Api, ApiError, type AuditLog } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { auditLabel, auditStatement, isDeletion } from './words';

  let { api }: { api: Api } = $props();
  let log = $state<AuditLog | null>(null);
  let error = $state('');
  let show = $state<'all' | 'deletions' | 'other'>('all');
  const shown = $derived((log?.entries ?? []).filter((e) => show === 'all' || (show === 'deletions') === isDeletion(e.action)));
  const when = (iso: string) => new Date(iso).toLocaleString([], { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });

  onMount(() => {
    void api
      .serverAudit()
      .then((l) => (log = l))
      .catch((e) => (error = e instanceof ApiError ? e.message : 'Could not open the audit log.'));
  });
</script>

<Card title="Audit log">
  <p class="quiet">{auditStatement}</p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if log}
    {#if log.chain.intact}
      <p class="quiet">The chain is whole ({log.chain.rows} entries).</p>
    {:else}
      <Banner kind="error">The chain breaks at entry {log.chain.brokenAt}. Something in the log was changed or removed.</Banner>
    {/if}
    {#if log.entries.length === 0}
      <EmptyState what="Nothing has been recorded yet." />
    {:else}
      <label class="quiet">Show
        <select bind:value={show}>
          <option value="all">Everything</option>
          <option value="deletions">Deletions only</option>
          <option value="other">Everything except deletions</option>
        </select>
      </label>
      {#if shown.length === 0}<EmptyState what="Nothing here matches." />{/if}
      <ul class="entries">
        {#each shown as e (e.id)}
          <li>
            <strong>{auditLabel(e.action)}</strong>
            <span class="quiet">{when(e.at)}{e.actor ? `, by ${e.actor}` : ''}{e.subject ? `, about ${e.subject}` : ''}{e.late ? ', written afterwards' : ''}</span>
            {#if e.detail}<span class="quiet">{e.detail}</span>{/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</Card>

<style>
  .quiet { color: var(--c-muted); margin: 0 0 var(--s2); }
  .entries { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s3); }
  .entries li { display: grid; gap: var(--s1); }
</style>
