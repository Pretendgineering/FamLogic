<script lang="ts">
  import { Api, ApiError, type LoginResponse } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, device, onDone }: { api: Api; device: string; onDone: (r: LoginResponse) => void | Promise<void> } = $props();
  let username = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await onDone(await api.login({ username: username.trim(), password, deviceName: device, deviceKind: 'web' }));
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
</script>

<Card title="Sign in">
  <form onsubmit={submit}>
    <Field label="Username" bind:value={username} autocomplete="username" required />
    <Field label="Password" type="password" bind:value={password} autocomplete="current-password" required />
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <Button type="submit" busy={busy}>Sign in</Button>
  </form>
</Card>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
</style>
