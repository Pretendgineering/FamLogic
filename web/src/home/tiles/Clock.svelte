<script lang="ts">
  import { onDestroy } from 'svelte';
  let { w, h, hour24 = false }: { w: number; h: number; hour24?: boolean } = $props();
  const fmtTime = (d: Date) => d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit', hour12: !hour24 });
  const fmtDate = (d: Date) => d.toLocaleDateString([], { month: 'long', day: 'numeric' });
  const fmtDay = (d: Date) => d.toLocaleDateString([], { weekday: 'long' });
  let now = $state(new Date());
  // Only the text that changed is replaced, once a minute, so nothing flashes.
  const timer = setInterval(() => {
    const n = new Date();
    if (fmtTime(n) !== fmtTime(now)) now = n;
  }, 5000);
  onDestroy(() => clearInterval(timer));
</script>

<div class="clock">
  <div class="time">{fmtTime(now)}</div>
  {#if w >= 2}<div class="date">{fmtDate(now)}</div>{/if}
  {#if w >= 2 && h >= 2}<div class="day">{fmtDay(now)}</div>{/if}
</div>

<style>
  .clock {
    display: grid;
    align-content: center;
    justify-items: center;
    height: 100%;
    text-align: center;
  }
  .time {
    font-family: 'Liberation Serif', Georgia, serif;
    font-weight: 700;
    font-size: var(--font-card);
  }
  .date,
  .day {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
