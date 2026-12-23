<script lang="ts">
  // My own PIN for shared screens. It lets me see my own tasks at a screen for a short time; it is
  // never shown again after it is set, and removing it signs me out of every screen at once.
  import { onMount } from 'svelte';
  import { ApiError, type Api, type GroupMembership } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';

  let { api, group }: { api: Api; group: GroupMembership } = $props();
  let set = $state<boolean | null>(null);
  let pin = $state('');
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    try {
      set = (await api.screenPin(group.groupId)).set;
    } catch {
      set = null;
    }
  });

  async function save() {
    busy = true;
    try {
      set = (await api.setScreenPin(group.groupId, pin)).set;
      pin = '';
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the PIN.';
    } finally {
      busy = false;
    }
  }

  async function remove() {
    busy = true;
    try {
      set = (await api.clearScreenPin(group.groupId)).set;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not remove the PIN.';
    } finally {
      busy = false;
    }
  }
</script>

{#if set !== null}
  <section class="pin" aria-label="My PIN for shared screens">
    <h2>My PIN for shared screens</h2>
    <p class="quiet">A screen that allows it can show your own tasks for a short time after you enter this PIN, then goes back to the shared view. {set ? 'You have a PIN.' : 'You have not set one.'}</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <form onsubmit={(e) => { e.preventDefault(); void save(); }}>
      <label class="f">{set ? 'New PIN' : 'PIN'} (4 to 8 digits)
        <input type="password" inputmode="numeric" autocomplete="off" maxlength="8" bind:value={pin} />
      </label>
      <div class="acts">
        <Button type="submit" disabled={pin.length < 4} {busy}>{set ? 'Change my PIN' : 'Set my PIN'}</Button>
        {#if set}<Button variant="secondary" {busy} onclick={() => void remove()}>Remove my PIN</Button>{/if}
      </div>
    </form>
  </section>
{/if}

<style>
  .pin { display: grid; gap: var(--s3); min-width: 0; }
  h2 { margin: 0; font-size: var(--font-title); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; margin-top: var(--s2); }
  form { display: grid; gap: var(--s2); }
  input { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
