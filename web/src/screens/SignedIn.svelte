<script lang="ts">
  import type { Me } from '../api/client';

  let { me, onSignOut }: { me: Me; onSignOut: () => void } = $props();
</script>

<section class="card">
  <h2>Hello, {me.username}</h2>
  <p class="quiet">You are signed in on this device. Your groups appear here next.</p>
  <button type="button" onclick={onSignOut}>Sign out</button>
</section>

<style>
  .quiet {
    color: var(--quiet);
  }
</style>
