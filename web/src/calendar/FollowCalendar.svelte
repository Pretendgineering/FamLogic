<script lang="ts">
  // Follow an outside calendar by link (a club, a school, a public holiday
  // list). It stays up to date and cannot be edited here.
  import { Api, ApiError } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';

  let { api, groupId, onclose, onfollowed }: { api: Api; groupId: string; onclose: () => void; onfollowed: () => void } = $props();

  let name = $state('');
  let url = $state('');
  let zone = $state('');
  let busy = $state(false);
  let error = $state('');
  // One change id per attempt, so a retry after a dropped connection never makes two.
  let changeId = newChangeId();

  async function follow(e?: Event) {
    e?.preventDefault();
    busy = true;
    error = '';
    try {
      await api.followCalendar(groupId, { name: name.trim(), url: url.trim(), zone: zone.trim() || undefined, changeId });
      onfollowed();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not follow that calendar.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title="Follow a calendar" {onclose}>
  {#snippet children()}
    <p class="quiet">Paste the link to a calendar file (an https:// or webcal:// address). FamLogic checks it about every three hours and keeps the last good copy if it goes away. You can show it to other people under Sharing, to look at only.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <form id="follow" onsubmit={follow}>
      <Field label="Name" bind:value={name} required />
      <Field label="Link (https:// or webcal://)" bind:value={url} required />
      <Field label="Time zone, only if the file gives none (such as Europe/London)" bind:value={zone} />
    </form>
  {/snippet}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    <Button onclick={() => follow()} {busy}>Follow calendar</Button>
  {/snippet}
</Dialog>

<style>
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
