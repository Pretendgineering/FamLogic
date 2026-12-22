<script lang="ts">
  // How an outside calendar is doing: where it comes from, when it was last
  // checked, and a way to check now or stop following.
  import { onMount } from 'svelte';
  import { Api, ApiError, type Calendar, type CalendarSource } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, groupId, calendar, onclose, onchanged }: { api: Api; groupId: string; calendar: Calendar; onclose: () => void; onchanged: () => void } = $props();

  let info = $state<CalendarSource | null>(null);
  let error = $state('');
  let busy = $state(false);
  const manage = $derived(calendar.can.includes('change_sharing'));

  const when = (s?: string) => (s ? new Date(s).toLocaleString() : 'not yet');

  onMount(async () => {
    try {
      info = await api.calendarSource(groupId, calendar.id);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the details.';
    }
  });

  async function refresh() {
    busy = true;
    error = '';
    try {
      info = await api.refreshCalendarSource(groupId, calendar.id);
      onchanged();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not check it.';
    } finally {
      busy = false;
    }
  }
  async function stop() {
    busy = true;
    error = '';
    try {
      await api.deleteCalendar(groupId, calendar.id);
      onchanged();
      onclose();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not stop following it.';
      busy = false;
    }
  }
</script>

<Dialog open={true} title={calendar.name} {onclose}>
  {#snippet children()}
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if !info}
      {#if !error}<Skeleton lines={3} />{/if}
    {:else}
      <dl>
        <dt>From</dt>
        <dd>{info.host}</dd>
        {#if info.url}
          <dt>Link</dt>
          <dd class="url">{info.url}</dd>
        {/if}
        <dt>Last checked</dt>
        <dd>{when(info.lastCheckedAt)}</dd>
        <dt>Last worked</dt>
        <dd>{when(info.lastOkAt)}</dd>
        <dt>Events</dt>
        <dd>{info.events}{info.skipped > 0 ? `, and ${info.skipped} the file has that could not be carried over` : ''}</dd>
      </dl>
      {#if info.lastError}<Banner kind="error">The last check failed: {info.lastError}. The earlier copy is still shown.</Banner>{/if}
    {/if}
  {/snippet}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
    {#if manage}
      <Button variant="danger" onclick={stop} {busy}>Stop following</Button>
      <Button onclick={refresh} {busy}>Check now</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: var(--s2) var(--s3);
    margin: 0 0 var(--s3);
  }
  dt {
    color: var(--c-muted);
  }
  dd {
    margin: 0;
  }
  .url {
    overflow-wrap: anywhere;
  }
</style>
