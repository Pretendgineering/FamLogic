<script lang="ts">
  let { pending }: { pending: number } = $props();
  let open = $state(false);
</script>

<aside class="banner" role="status">
  <button type="button" class="head" aria-expanded={open} onclick={() => (open = !open)}>
    <span>Offline</span>
    <span class="count">{pending === 0 ? 'nothing waiting' : `${pending} waiting to send`}</span>
  </button>
  {#if open}
    <ul>
      <li>Changes you make are kept on this device and sent when the connection returns.</li>
      <li>Things that need a connection, such as permission changes, say so before you try them.</li>
      <li>Messages you write stay marked pending until the server confirms them.</li>
      <li>Locations are the last ones received, with their time, not live positions.</li>
      <li>Emergency alerts cannot be confirmed as delivered while you are offline.</li>
    </ul>
  {/if}
</aside>

<style>
  .banner {
    background: var(--c-surface-2);
    border: 2px solid var(--c-secondary);
    border-radius: var(--r-field);
    margin: 0 0 var(--s4);
    color: var(--c-text);
  }
  .head {
    all: unset;
    box-sizing: border-box;
    width: 100%;
    min-height: var(--control-min);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s4);
    padding: 0 var(--s4);
    cursor: pointer;
    font-weight: 600;
  }
  .head:focus-visible {
    outline: 3px solid var(--c-accent);
  }
  .count {
    font-weight: 400;
    color: var(--c-muted);
  }
  ul {
    margin: 0;
    padding: 0 var(--s4) var(--s3) var(--s5);
    font-size: var(--font-hint);
  }
</style>
