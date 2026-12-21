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
    background: #efe7cf;
    border: 1px solid #d8c88f;
    border-radius: 0.7rem;
    margin: 0 0 1rem;
    color: var(--ink);
  }
  .head {
    all: unset;
    box-sizing: border-box;
    width: 100%;
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.6rem 0.9rem;
    cursor: pointer;
    font-weight: 600;
  }
  .count {
    font-weight: 400;
    color: var(--quiet);
  }
  ul {
    margin: 0;
    padding: 0 1rem 0.8rem 2rem;
    font-size: 0.9rem;
  }
</style>
