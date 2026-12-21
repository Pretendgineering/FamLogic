<script lang="ts">
  import { Api, ApiError, type SetupResponse } from '../api/client';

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

<form class="card" onsubmit={submit}>
  <h2>Set up this server</h2>
  <p class="quiet">Create the first account and your family's first group. You become its admin.</p>
  <label>
    Setup password
    <input type="password" bind:value={setupPassword} autocomplete="off" required />
    <small>The one the person running the server chose.</small>
  </label>
  <label>
    Your username
    <input bind:value={username} autocomplete="username" required />
  </label>
  <label>
    Your password
    <input type="password" bind:value={password} autocomplete="new-password" minlength="12" required />
    <small>At least 12 characters.</small>
  </label>
  <label>
    Group name
    <input bind:value={groupName} placeholder="Our family" required />
  </label>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <button type="submit" disabled={busy}>Create account</button>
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
  small {
    font-weight: 400;
    color: var(--quiet);
  }
  .quiet {
    color: var(--quiet);
    margin: 0;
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
