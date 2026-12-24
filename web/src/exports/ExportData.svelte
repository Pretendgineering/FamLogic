<script lang="ts">
  import { Api, ApiError, type ExportPreview, type ExportRequest, type GroupMembership } from '../api/client';
  import { bytes } from '../server/format';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, group }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  type ModuleId = ExportRequest['modules'][number];
  const choices: { id: ModuleId; label: string; hint: string }[] = [
    { id: 'tasks', label: 'Tasks, checklists, chores and routines', hint: 'CSV and JSON' },
    { id: 'calendars', label: 'Calendars and events', hint: 'iCalendar (.ics), opens in any calendar app' },
    { id: 'contacts', label: 'Contacts', hint: 'vCard (.vcf), opens in any address book' },
    { id: 'albums', label: 'Photo albums', hint: 'The original pictures, in a folder for each album' },
    { id: 'meetings', label: 'Family meetings', hint: 'Topics, notes, jobs and minutes, as Markdown text' },
    { id: 'preferences', label: 'Preferences and Home', hint: 'Your own settings and saved Home layouts, as JSON' },
    { id: 'trips', label: 'Trips', hint: 'Itinerary and the bookings you are allowed to read, as Markdown text' },
    { id: 'recipes', label: 'Recipes', hint: 'Yours and the ones shared with you, as Markdown text' },
  ];
  let picked = $state<Record<string, boolean>>({ tasks: true, calendars: true, contacts: true, albums: true, meetings: true, recipes: true, trips: true, preferences: true });
  let from = $state('');
  let to = $state('');
  let preview = $state<ExportPreview | null>(null);
  let error = $state('');
  let busy = $state<'' | 'preview' | 'make'>('');
  let saved = $state(false);
  let notIncluded = $state(0);

  const request = (): ExportRequest => ({
    modules: choices.filter((c) => picked[c.id]).map((c) => c.id),
    ...(from ? { from } : {}),
    ...(to ? { to } : {}),
  });
  // Any change to what is chosen makes an earlier look or save out of date.
  $effect(() => {
    void [from, to, picked.tasks, picked.calendars, picked.contacts, picked.albums, picked.meetings, picked.recipes, picked.trips, picked.preferences];
    preview = null;
    saved = false;
  });

  async function run(kind: 'preview' | 'make', f: () => Promise<void>) {
    error = '';
    busy = kind;
    try {
      await f();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not make the export.';
    } finally {
      busy = '';
    }
  }

  const look = () => run('preview', async () => { preview = await api.previewExport(group.groupId, request()); saved = false; });

  const download = () => run('make', async () => {
    const made = await api.makeExport(group.groupId, request());
    notIncluded = made.notIncluded;
    const blob = made.blob;
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'famlogic-export.zip';
    document.body.append(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
    saved = true;
  });
</script>

<Card title="Export my data">
  <p class="quiet">
    One download of your own records and the shared records you can read now, in open formats any program can read, with a page that opens offline.
    Other people's private records, passwords, keys and secrets are never in it. It is not a backup of the server.
  </p>
  <fieldset>
    <legend>What to include</legend>
    {#each choices as c (c.id)}
      <label class="pick">
        <input type="checkbox" bind:checked={picked[c.id]} />
        <span>{c.label}<span class="hint">{c.hint}</span></span>
      </label>
    {/each}
  </fieldset>
  <div class="dates">
    <Field label="Tasks made from (optional)" type="date" bind:value={from} />
    <Field label="Tasks made up to (optional)" type="date" bind:value={to} />
  </div>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if preview}
    <h3>What the export holds</h3>
    <ul>
      {#each preview.included as l (l.id)}
        <li>{l.label}: {l.count}{l.bytes ? `, ${bytes(l.bytes)}` : ''}{l.note ? `. ${l.note}` : ''}</li>
      {/each}
    </ul>
    <h3>What it leaves out</h3>
    <ul>
      {#each preview.excluded as x (x)}<li>{x}</li>{/each}
    </ul>
  {/if}
  {#if saved}<Banner kind="info">The export was saved to your downloads.</Banner>{/if}
  {#if saved && notIncluded > 0}<Banner kind="error">{notIncluded === 1 ? '1 file' : `${notIncluded} files`} could not be put in the export, and everything else was. The README in the export lists what is missing.</Banner>{/if}
  <div class="acts">
    <Button variant="secondary" busy={busy === 'preview'} disabled={!choices.some((c) => picked[c.id])} onclick={() => void look()}>See what it holds</Button>
    <Button busy={busy === 'make'} disabled={!choices.some((c) => picked[c.id])} onclick={() => void download()}>Download</Button>
  </div>
</Card>

<style>
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); display: grid; gap: var(--s2); }
  legend { font-weight: 600; margin-bottom: var(--s1); }
  .pick { display: flex; gap: var(--s2); align-items: flex-start; min-height: var(--control-min); }
  .pick input { width: 1.5rem; height: 1.5rem; flex: none; margin-top: 0.1rem; }
  .hint { display: block; color: var(--c-muted); font-size: var(--font-hint); }
  .dates { display: grid; gap: var(--s2); grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr)); margin-bottom: var(--s3); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s3); }
  h3 { margin: var(--s3) 0 var(--s1); }
  ul { margin: 0; padding-left: var(--s4); overflow-wrap: anywhere; }
  .quiet { color: var(--c-muted); }
</style>
