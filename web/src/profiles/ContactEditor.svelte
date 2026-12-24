<script lang="ts">
  // Add or change a contact. Notes are private to whoever writes them.
  import { untrack } from 'svelte';
  import { Api, ApiError, type Contact, type ContactRequest, type Profile } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Avatar from './Avatar.svelte';
  import PhotoCropper from './PhotoCropper.svelte';

  let { api, groupId, me, contact, cards, onsaved, ondelete, onphoto, onclose }: {
    api: Api;
    groupId: string;
    /** My membership id: notes are shown and saved only on contacts I wrote. */
    me: string;
    contact: Contact | null;
    /** Profiles this contact can be linked to, such as a pet's vet. */
    cards: Profile[];
    onsaved: (c: Contact) => void;
    ondelete: (c: Contact) => void;
    /** A photo is kept at once, apart from Save; the list refreshes. */
    onphoto: (c: Contact) => void;
    onclose: () => void;
  } = $props();

  const init = untrack(() => contact);
  // The contact as last stored: a new photo raises its revision before Save.
  let cur = $state<Contact | null>(init);
  type Row = { kind: 'phone' | 'email' | 'address' | 'other'; label: string; value: string };
  let name = $state(init?.name ?? '');
  let organization = $state(init?.organization ?? '');
  let relationship = $state(init?.relationship ?? '');
  let emoji = $state(init?.emoji ?? '');
  let emergency = $state(init?.emergency ?? false);
  let shared = $state(init?.shared ?? false);
  let notes = $state(init?.notes ?? '');
  let links = $state<string[]>(init ? [...init.links] : []);
  let rows = $state<Row[]>(init ? init.details.map((d) => ({ kind: d.kind, label: d.label ?? '', value: d.value })) : [{ kind: 'phone', label: '', value: '' }]);
  let busy = $state(false);
  let error = $state('');
  let similar = $state<Contact[]>([]);
  // The writer can see notes; a reader of someone else's contact cannot, and cannot change them.
  const mine = untrack(() => !init || init.owner === me);
  const changeId = newChangeId();

  function body(confirm: boolean): ContactRequest {
    return {
      name: name.trim(), organization, relationship, emergency, notes: mine ? notes : undefined,
      links, shared, confirm, changeId,
      // Left out when it has not changed, so saving never touches a picture someone else set.
      emoji: emoji.trim() === (init?.emoji ?? '') ? undefined : emoji.trim(),
      details: rows.filter((r) => r.value.trim()).map((r) => ({ kind: r.kind, label: r.label, value: r.value.trim() })),
    };
  }

  async function save(confirm = false) {
    error = '';
    if (!name.trim()) {
      error = 'Give them a name.';
      return;
    }
    busy = true;
    try {
      const saved = contact ? await api.editContact(groupId, cur!.id, cur!.revision, body(confirm)) : await api.createContact(groupId, body(confirm));
      onsaved(saved);
    } catch (e) {
      if (e instanceof ApiError && e.status === 409 && (e.body as { similar?: Contact[] } | undefined)?.similar) {
        similar = (e.body as { similar: Contact[] }).similar;
      } else {
        error = e instanceof ApiError ? e.message : 'Could not save this contact.';
      }
    } finally {
      busy = false;
    }
  }
  // A photo is cropped, kept and attached at once; the rest of the contact waits for Save.
  let cropping = $state<File | null>(null);
  async function keepPhoto(photo: Blob | null) {
    if (!cur) return;
    busy = true;
    error = '';
    try {
      const stored = photo ? await api.uploadBlob(groupId, 'profile_photo', new File([photo], 'photo.jpg', { type: 'image/jpeg' })) : { id: '' };
      cur = await api.setContactPhoto(groupId, cur.id, cur.revision, stored.id, newChangeId());
      onphoto(cur);
      cropping = null;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not keep this photo.';
    } finally {
      busy = false;
    }
  }
  function toggle(id: string) {
    links = links.includes(id) ? links.filter((x) => x !== id) : [...links, id];
  }
</script>

<Dialog open={true} title={contact ? 'Change contact' : 'New contact'} {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if cropping}
    <PhotoCropper file={cropping} onuse={(b) => void keepPhoto(b)} oncancel={() => (cropping = null)} />
  {/if}
  {#if similar.length > 0}
    <Banner kind="info">
      This looks like {similar.length === 1 ? 'a contact' : 'contacts'} you can already see: {similar.map((c) => c.name).join(', ')}.
      Add it anyway only if it is a different person. Notes are never combined.
    </Banner>
    <div class="row">
      <Button busy={busy} onclick={() => void save(true)}>Add anyway</Button>
      <Button variant="secondary" onclick={() => (similar = [])}>Go back</Button>
    </div>
  {/if}
  <form hidden={!!cropping} onsubmit={(e) => { e.preventDefault(); void save(); }}>
    {#if cur}
      <div class="photo">
        <Avatar {api} {groupId} profile={{ photo: cur.photo ?? '', color: '', emoji: emoji.trim(), name: cur.name, preferredName: cur.nickname }} size={5} />
        <div class="photoActions">
          <label class="pick">{cur.photo ? 'Change photo' : 'Add a photo'}
            <input type="file" accept="image/*" onchange={(e) => { cropping = e.currentTarget.files?.[0] ?? null; e.currentTarget.value = ''; }} />
          </label>
          {#if cur.photo}<Button variant="secondary" busy={busy} onclick={() => void keepPhoto(null)}>Remove photo</Button>{/if}
        </div>
      </div>
    {/if}
    <label class="f">Name
      <input bind:value={name} required maxlength="100" />
    </label>
    <label class="f">Icon, shown when there is no photo (one emoji)
      <input bind:value={emoji} maxlength="16" />
    </label>
    <div class="row">
      <label class="f">Organisation
        <input bind:value={organization} maxlength="100" />
      </label>
      <label class="f">What they are to us
        <input bind:value={relationship} maxlength="60" placeholder="Vet, plumber, neighbour" />
      </label>
    </div>
    <fieldset>
      <legend>Ways to reach them</legend>
      {#each rows as r, i (i)}
        <div class="row detail">
          <select bind:value={r.kind} aria-label="Kind">
            <option value="phone">Phone</option>
            <option value="email">Email</option>
            <option value="address">Address</option>
            <option value="other">Other</option>
          </select>
          <input bind:value={r.label} maxlength="40" placeholder="Label" aria-label="Label" />
          <input bind:value={r.value} maxlength="500" aria-label="Value" />
          <Button variant="secondary" onclick={() => (rows = rows.filter((_, j) => j !== i))}>Remove</Button>
        </div>
      {/each}
      <Button variant="secondary" onclick={() => (rows = [...rows, { kind: 'phone', label: '', value: '' }])}>Add another</Button>
    </fieldset>
    <label class="check"><input type="checkbox" bind:checked={emergency} /> Emergency contact</label>
    {#if cards.length > 0}
      <fieldset>
        <legend>Looks after</legend>
        {#each cards as c (c.id)}
          <label class="check"><input type="checkbox" checked={links.includes(c.id)} onchange={() => toggle(c.id)} /> {c.preferredName || c.name}</label>
        {/each}
      </fieldset>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={shared} /> Share with everyone in the group</label>
    {#if mine}
      <label class="f">My notes
        <textarea bind:value={notes} rows="3" maxlength="2000"></textarea>
      </label>
      <p class="hint">Only you can read your notes, even when the contact is shared.</p>
    {/if}
  </form>
  {#snippet actions()}
    <Button busy={busy} onclick={() => void save()}>Save</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    {#if contact}<Button variant="danger" onclick={() => ondelete(contact)}>Delete</Button>{/if}
  {/snippet}
</Dialog>

<style>
  .photo { display: flex; align-items: center; gap: var(--s3); flex-wrap: wrap; }
  .photoActions { display: grid; gap: var(--s2); }
  .pick { display: inline-flex; align-items: center; min-height: var(--control-min); padding: 0 var(--s3); border: 2px solid var(--c-line); border-radius: var(--r-field); cursor: pointer; }
  .pick input { position: absolute; width: 1px; height: 1px; opacity: 0; }
  form { display: grid; gap: var(--s3); }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); display: grid; gap: var(--s2); padding: var(--s2) var(--s3); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .row .f { flex: 1 1 10rem; }
  .detail input, .detail select { flex: 1 1 8rem; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  input, select, textarea {
    font: inherit;
    min-height: var(--control-min);
    box-sizing: border-box;
  }
  textarea { padding: var(--s2); width: 100%; }
  .f input { width: 100%; }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: 1.25rem; height: 1.25rem; min-height: 0; }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
