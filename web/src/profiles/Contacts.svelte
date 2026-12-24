<script lang="ts">
  // Contacts: the vet, the plumber, the neighbour. Personal unless shared.
  import { onMount, untrack } from 'svelte';
  import { wantedRecord } from '../search/plan';
  import { Api, ApiError, type Contact, type ContactImportItem, type GroupMembership, type Profile } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import TwoPane from '../ui/TwoPane.svelte';
  import ContactEditor from './ContactEditor.svelte';
  import Avatar from './Avatar.svelte';
  import { newChangeId } from '../lib/ids';

  let { api, group, refresh = 0, onloaded }: { api: Api; group: GroupMembership; refresh?: number; onloaded?: (count: number) => void } = $props();

  let list = $state<Contact[]>([]);
  let cards = $state<Profile[]>([]);
  let open = $state<Contact | null>(null);
  let editing = $state<Contact | 'new' | null>(null);
  let loading = $state(true);
  let error = $state('');
  let importing = $state(false);
  let query = $state('');

  const shown = $derived(list.filter((c) => !query.trim() || [c.name, c.organization, c.relationship].some((t) => t.toLowerCase().includes(query.trim().toLowerCase()))));
  const c = $derived(open as Contact);
  const names = $derived(new Map(cards.map((p) => [p.id, p.preferredName || p.name])));

  async function load() {
    try {
      list = (await api.contacts(group.groupId)).contacts;
      onloaded?.(list.length);
      if (open) open = list.find((c) => c.id === open?.id) ?? null;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load contacts.';
    } finally {
      loading = false;
    }
  }
  onMount(async () => {
    try {
      cards = (await api.profiles(group.groupId)).profiles;
    } catch {
      /* linking to a profile is optional */
    }
    await load();
    // A search result opens its contact straight away (#/groups/contacts?contact=...), once.
    const want = wantedRecord(location.hash, 'contact');
    if (want) {
      history.replaceState(null, '', '#/groups/contacts');
      open = list.find((c) => c.id === want) ?? null;
    }
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function remove(c: Contact) {
    try {
      await api.deleteContact(group.groupId, c.id);
      editing = null;
      open = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete this contact.';
      editing = null;
    }
  }

  async function share(c: Contact) {
    try {
      await api.setContactAudience(group.groupId, c.id, { kind: c.shared ? 'private' : 'everyone' });
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change who sees this.';
    }
  }

  async function save(c: Contact, notes: boolean) {
    try {
      const text = await api.contactVcard(group.groupId, c.id, notes);
      const url = URL.createObjectURL(new Blob([text], { type: 'text/vcard' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = `${c.name.replace(/[^\w -]+/g, '') || 'contact'}.vcf`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not export this contact.';
    }
  }

  // Import: read the file, show what is in it, add only the ones picked.
  let vcard = $state('');
  let items = $state<ContactImportItem[]>([]);
  let picks = $state<number[]>([]);
  let addDup = $state(false);
  let importShared = $state(false);
  let importError = $state('');
  let importBusy = $state(false);
  let importDone = $state('');
  const importId = newChangeId();

  async function chosen(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    importError = '';
    importDone = '';
    try {
      vcard = await f.text();
      items = (await api.previewContactImport(group.groupId, vcard)).items;
      picks = items.map((it, i) => (it.similar.length === 0 ? i : -1)).filter((i) => i >= 0);
      if (items.length === 0) importError = 'No contacts were found in that file.';
    } catch (err) {
      importError = err instanceof ApiError ? err.message : 'Could not read that file.';
    }
  }
  async function runImport() {
    importBusy = true;
    try {
      const r = await api.importContacts(group.groupId, { vcard, picks, shared: importShared, addDuplicates: addDup, changeId: importId });
      importDone = `Added ${r.added.length}${r.skipped.length ? `; left out ${r.skipped.join(', ')} because they look like contacts you can already see` : ''}.`;
      items = [];
      vcard = '';
      await load();
    } catch (err) {
      importError = err instanceof ApiError ? err.message : 'Could not add these contacts.';
    } finally {
      importBusy = false;
    }
  }
  const phoneHref = (v: string) => `tel:${v.replace(/[^\d+]/g, '')}`;
</script>

<Card title="Contacts">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={3} />  {:else if list.length === 0}
    <EmptyState what="No contacts yet. Add the vet, the plumber, the neighbour, or bring them in from a phone contacts file.">
      {#snippet add()}
        <Button onclick={() => (editing = 'new')}>New contact</Button>
        <Button variant="secondary" onclick={() => (importing = true)}>Import vCard</Button>
      {/snippet}
    </EmptyState>
  {:else}
    <TwoPane showDetail={!!open} empty="Pick a contact on the left.">
      {#snippet list()}
    <label class="f">Find a contact
      <input type="search" bind:value={query} maxlength="100" />
    </label>
    <ul class="people" aria-label="Contacts">
      {#each shown as c (c.id)}
        <li>
          <button type="button" class={["person", { selected: open?.id === c.id }]} onclick={() => (open = c)}>
            <Avatar {api} groupId={group.groupId} profile={{ photo: c.photo ?? '', color: '', emoji: c.emoji ?? '', name: c.name, preferredName: c.nickname }} size={2.25} />
            <span class="name">{c.name}</span>
            {#if c.relationship}<span class="hint">{c.relationship}</span>{/if}
            {#if c.emergency}<span class="tag">Emergency</span>{/if}
            {#if !c.shared}<span class="tag">Only you</span>{/if}
          </button>
        </li>
      {/each}
    </ul>
    <div class="row">
      <Button onclick={() => (editing = 'new')}>New contact</Button>
      <Button variant="secondary" onclick={() => (importing = true)}>Import vCard</Button>
    </div>
      {/snippet}
      {#snippet detail()}
        {#if open}
    <h3>{c.name}{#if c.emergency} <span class="tag">Emergency</span>{/if}{#if !c.shared} <span class="tag">Only you</span>{/if}</h3>
    <p class="hint">{[c.relationship, c.organization].filter(Boolean).join(' · ')}</p>
    <dl>
      {#each c.details as d (d.id)}
        <dt>{d.label || d.kind.charAt(0).toUpperCase() + d.kind.slice(1)}</dt>
        <dd>
          {#if d.kind === 'phone'}<a href={phoneHref(d.value)}>{d.value}</a>
          {:else if d.kind === 'email'}<a href={`mailto:${d.value}`}>{d.value}</a>
          {:else}{d.value}{/if}
        </dd>
      {/each}
      {#if c.links.length}
        <dt>Looks after</dt>
        <dd>{c.links.map((id) => names.get(id) ?? 'A profile').join(', ')}</dd>
      {/if}
      {#if c.notes}
        <dt>My notes</dt>
        <dd>{c.notes}</dd>
      {/if}
    </dl>
    <div class="row">
      <Button variant="secondary" onclick={() => (editing = c)}>Change</Button>
      <Button variant="secondary" onclick={() => void share(c)}>{c.shared ? 'Make personal' : 'Share with the group'}</Button>
      <Button variant="secondary" onclick={() => void save(c, false)}>Save as vCard</Button>
      {#if c.notes}<Button variant="secondary" onclick={() => void save(c, true)}>Save with my notes</Button>{/if}
      <span class="back"><Button variant="secondary" onclick={() => (open = null)}>All contacts</Button></span>
    </div>
        {/if}
      {/snippet}
    </TwoPane>
  {/if}
</Card>

{#if editing}
  <ContactEditor
    {api}
    groupId={group.groupId}
    me={group.membershipId}
    contact={editing === 'new' ? null : editing}
    {cards}
    onsaved={(c) => { editing = null; open = c; void load(); }}
    ondelete={(c) => void remove(c)}
    onphoto={() => void load()}
    onclose={() => (editing = null)}
  />
{/if}

{#if importing}
<Dialog open={true} title="Import contacts" onclose={() => { importing = false; items = []; importError = ''; importDone = ''; }}>
  {#if importError}<Banner kind="error">{importError}</Banner>{/if}
  {#if importDone}<Banner kind="success">{importDone}</Banner>{/if}
  <label class="f">vCard file (.vcf)
    <input type="file" accept=".vcf,text/vcard" onchange={chosen} />
  </label>
  {#if items.length > 0}
    <p class="hint">Nothing is added until you press Add. Contacts that look like ones you can already see are left unticked.</p>
    <ul class="people" aria-label="Contacts in the file">
      {#each items as it, i (i)}
        <li>
          <label class="check">
            <input class="tick" type="checkbox" checked={picks.includes(i)} onchange={() => (picks = picks.includes(i) ? picks.filter((x) => x !== i) : [...picks, i])} />
            <span>{it.contact.name}{#if it.similar.length} <span class="tag">Looks like {it.similar[0].name}</span>{/if}</span>
          </label>
        </li>
      {/each}
    </ul>
    <label class="check"><input type="checkbox" bind:checked={importShared} /> Share them with the group</label>
    <label class="check"><input type="checkbox" bind:checked={addDup} /> Add the ones that look like duplicates too</label>
  {/if}
  {#snippet actions()}
    {#if items.length > 0}<Button busy={importBusy} onclick={() => void runImport()}>Add {picks.length}</Button>{/if}
    <Button variant="secondary" onclick={() => { importing = false; items = []; importError = ''; importDone = ''; }}>Close</Button>
  {/snippet}
</Dialog>
{/if}

<style>
  h3 { margin: 0; font-size: var(--font-card); }
  h3 .tag, .check .tag { margin-left: var(--s2); }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .people { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  .person {
    font: inherit;
    width: 100%;
    min-height: var(--control-min);
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s3);
    text-align: left;
    background: var(--c-surface);
    color: var(--c-text);
    border: 1px solid var(--c-line);
    box-shadow: var(--shadow);
    border-radius: var(--r-field);
    padding: var(--s2) var(--s3);
    cursor: pointer;
  }
  .person.selected { background: var(--c-accent-soft); }
  .name { font-weight: 700; overflow-wrap: anywhere; }
  .tag { font-size: var(--font-hint); color: var(--c-muted); border: 1px solid var(--c-line); border-radius: var(--r-badge); padding: 0 var(--s2); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0 var(--s3); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); }
  input[type='search'], input[type='file'] {
    font: inherit;
    min-height: var(--control-min);
  }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: 1.25rem; height: 1.25rem; }
  dl { margin: var(--s2) 0; display: grid; grid-template-columns: minmax(6rem, max-content) 1fr; gap: var(--s1) var(--s3); }
  dt { color: var(--c-muted); }
  dd { margin: 0; overflow-wrap: anywhere; white-space: pre-line; }
</style>
