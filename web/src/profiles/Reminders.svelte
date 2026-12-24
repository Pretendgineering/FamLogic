<script lang="ts">
  // The reminders a person gets about profiles and their own health: out-of-date sizes, vaccinations
  // that are due and medicine refills. These are the person's own choices; a Group Admin can fix one for
  // the group, and then it shows as set for everyone.
  import { onMount } from 'svelte';
  import { Api, ApiError, type MySetting } from '../api/client';
  import Banner from '../ui/Banner.svelte';

  let { api, groupId }: { api: Api; groupId: string } = $props();

  const keys = ['profiles.size_reminders', 'profiles.vaccine_reminders', 'health.refill_reminders'];
  let items = $state<MySetting[]>([]);
  let error = $state('');
  let busy = $state(false);

  async function load() {
    try {
      const all = (await api.mySettings(groupId)).settings;
      items = keys.map((k) => all.find((s) => s.key === k)).filter((s): s is MySetting => !!s);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your reminders.';
    }
  }
  onMount(() => void load());

  async function change(s: MySetting, on: boolean) {
    busy = true;
    try {
      const next = await api.setMySetting(groupId, s.key, on);
      items = items.map((x) => (x.key === s.key ? next : x));
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this reminder.';
      await load();
    } finally {
      busy = false;
    }
  }
</script>

{#if items.length > 0}
  <section class="reminders" aria-label="Reminders">
    <h3 class="sub">Reminders</h3>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#each items as s (s.key)}
      <label class="check">
        <input type="checkbox" checked={s.value === true} disabled={busy || s.locked} onchange={(e) => void change(s, e.currentTarget.checked)} />
        {s.label}
      </label>
      {#if s.locked}<p class="hint">A Group Admin set this for the group.</p>{/if}
    {/each}
  </section>
{:else if error}
  <Banner kind="error">{error}</Banner>
{/if}

<style>
  .reminders { margin-top: var(--s4); display: grid; gap: var(--s1); }
  .sub { margin: 0; font-size: var(--font-card); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: 1.25rem; height: 1.25rem; min-height: 0; }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
