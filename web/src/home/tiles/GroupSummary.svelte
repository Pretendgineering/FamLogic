<script lang="ts">
  let { w, h, groupName, displayName, unread }: { w: number; h: number; groupName: string; displayName: string; unread: number } = $props();
</script>

<div class="summary">
  <div class="name">{groupName}</div>
  <div class="me">You are {displayName}</div>
  {#if w >= 2 && h >= 2}
    <div class="unread">{unread === 0 ? 'Nothing unread' : `${unread} unread`}</div>
  {/if}
</div>

<style>
  .summary {
    display: grid;
    align-content: center;
    height: 100%;
    gap: var(--s1);
  }
  .name {
    font-family: 'Liberation Serif', Georgia, serif;
    font-weight: 700;
    font-size: var(--font-card);
    overflow-wrap: anywhere;
  }
  .me,
  .unread {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
