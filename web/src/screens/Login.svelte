<script lang="ts">
  import { Api, ApiError, type LoginResponse } from '../api/client';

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

<form class="card" onsubmit={submit}>
  <h2>Sign in</h2>
  <label>
    Username
    <input bind:value={username} autocomplete="username" required />
  </label>
  <label>
    Password
    <input type="password" bind:value={password} autocomplete="current-password" required />
  </label>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <button type="submit" disabled={busy}>Sign in</button>
</form>

<style>
  form {
    display: grid;
    gap: 0.9rem;
  }
  label {
    display: grid;
    gap: 0.3rem;
    font-weight: 600;
  }
  input {
    font: inherit;
    padding: 0.55rem 0.65rem;
    border: 1px solid var(--line);
    border-radius: 0.5rem;
  }
  .error {
    color: var(--danger);
    margin: 0;
  }
</style>
