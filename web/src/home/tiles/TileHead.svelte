<script lang="ts">
  // A tile's header: its icon in a small round chip, then its name in the serif.
  // The icon is the one its module uses in the navigation, so a tile and the
  // place it opens look related.
  let { id, title }: { id: string; title: string } = $props();
  const icons: Record<string, string> = {
    calendar: 'M3 5h18v16H3zM3 10h18M8 3v4M16 3v4',
    meals: 'M7 3v8M5 3v5a2 2 0 0 0 4 0V3M7 11v10M17 3c-2 2-3 5-3 8h3v10M17 3v8',
    maintenance: 'M14.7 6.3a4 4 0 0 0-5 5L3 18l3 3 6.7-6.7a4 4 0 0 0 5-5l-2.4 2.4-2.6-.6-.6-2.6 2.6-2.2z',
    tasks: 'M5 13l4 4L19 7',
    note: 'M5 4h14v12l-4 4H5zM15 20v-4h4M8 9h8M8 13h4',
    feed: 'M4 5h16v11H9l-5 4V5z',
    board: 'M5 4h14v16H5zM8 9h8M8 13h5',
    budget: 'M3 7h18v12H3zM3 11h18M16 15h2',
    map: 'M12 21s-7-6-7-11a7 7 0 0 1 14 0c0 5-7 11-7 11zM12 12.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5',
    locations: 'M3 11l18-8-8 18-2-8-8-2z',
    today: 'M4 5h16v15H4zM4 10h16M8 3v4M16 3v4M8 14h3',
    chores: 'M6 4h10a2 2 0 0 1 2 2v12a2 2 0 0 0 2 2H8a2 2 0 0 1-2-2V4zM9 9h6M9 13h6',
    rewards: 'M12 3l2.6 5.5 6 .8-4.4 4.2 1.1 6L12 16.5 6.7 19.5l1.1-6L3.4 9.3l6-.8L12 3z',
    countdown: 'M12 21a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM12 8v5l3 2M9 2h6',
    next_meeting: 'M16 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M2 20c0-3 3-5 6-5s6 2 6 5M14 15c3 0 8 1 8 5',
    routines: 'M4 12a8 8 0 0 1 14-5l2-2v6h-6l2.3-2.3A5 5 0 1 0 17 14',
    checklists: 'M9 6h11M9 12h11M9 18h11M3.5 6l1 1 2-2M3.5 12l1 1 2-2M3.5 18l1 1 2-2',
    shopping: 'M3 4h2l2.5 11h10L20 7H6M9 20h.01M17 20h.01',
    family_members: 'M16 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M2 20c0-3 3-5 6-5s6 2 6 5M14 15c3 0 8 1 8 5',
    wake_up_clock: 'M12 21a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM12 8v5l3 2M4 5l3-2M20 5l-3-2',
  };
  const path = $derived(icons[id] ?? 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z');
</script>

<strong class="head">
  <span class="chip"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={path} /></svg></span>
  <span class="name">{title}</span>
</strong>

<style>
  .head {
    display: flex;
    align-items: center;
    gap: var(--s2);
    margin-bottom: var(--s2);
    min-width: 0;
  }
  .chip {
    flex: none;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--c-accent-soft);
  }
  svg {
    width: 16px;
    height: 16px;
    fill: none;
    stroke: var(--c-secondary);
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .name {
    font-family: var(--serif);
    font-weight: 700;
    font-size: var(--font-body);
    color: var(--c-text);
    overflow-wrap: anywhere;
  }
</style>
