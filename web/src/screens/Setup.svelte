<script lang="ts">
  import { Api, ApiError, type SetupResponse } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, device, onDone }: { api: Api; device: string; onDone: (r: SetupResponse) => void | Promise<void> } = $props();
  let setupPassword = $state('');
  let username = $state('');
  let password = $state('');
  let groupName = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await onDone(
        await api.setup({ setupPassword, username: username.trim(), password, groupName: groupName.trim(), deviceName: device, deviceKind: 'web' }),
      );
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
</script>

<Card title="Set up this server">
  <form onsubmit={submit}>
    <p class="quiet">Create the first account and your family's first group. You become its admin.</p>
    <Field label="Setup password (the one the person running the server chose)" type="password" bind:value={setupPassword} autocomplete="off" required />
    <Field label="Your username" bind:value={username} autocomplete="username" required />
    <Field label="Your password (at least 10 characters)" type="password" bind:value={password} autocomplete="new-password" required />
    <Field label="Group name" bind:value={groupName} required />
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <Button type="submit" busy={busy}>Create account</Button>
  </form>
</Card>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  .quiet {
    margin: 0;
  }
</style>
