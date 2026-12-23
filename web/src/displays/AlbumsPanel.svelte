<script lang="ts">
  // Albums for the picture frame: make an album, add pictures to it, take pictures out. A screen plays only
  // the albums it is given in its own settings, and only albums shared with the whole group.
  import { ApiError, type Album, type AlbumPhoto, type Api, type GroupMembership, type ImmichSource } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';

  let { api, group, albums, sources = [], canMake, onchange }: { api: Api; group: GroupMembership; albums: Album[]; sources?: ImmichSource[]; canMake: boolean; onchange: () => void } = $props();

  const cid = () => crypto.randomUUID();
  let error = $state('');
  let busy = $state('');
  let name = $state('');
  let open = $state<Album | null>(null);
  let photos = $state<AlbumPhoto[]>([]);
  let thumbs = $state<Record<string, string>>({});
  let files: FileList | null = $state(null);
  let progress = $state('');

  const message = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback);

  async function make() {
    const n = name.trim();
    if (!n) return;
    busy = 'make';
    try {
      await api.createAlbum(group.groupId, n, true, cid());
      name = '';
      error = '';
      onchange();
    } catch (e) {
      error = message(e, 'Could not make the album.');
    } finally {
      busy = '';
    }
  }

  let immichName = $state('');
  let immichLink = $state('');
  let immichError = $state('');

  async function addSource() {
    busy = 'immich';
    try {
      await api.addImmichSource(group.groupId, immichName.trim(), immichLink.trim());
      immichName = '';
      immichLink = '';
      immichError = '';
      onchange();
    } catch (e) {
      immichError = message(e, 'Could not add the Immich link.');
    } finally {
      busy = '';
    }
  }

  async function removeSource(x: ImmichSource) {
    busy = 'rs' + x.id;
    try {
      await api.deleteImmichSource(group.groupId, x.id);
      immichError = '';
      onchange();
    } catch (e) {
      immichError = message(e, 'Could not remove the Immich link.');
    } finally {
      busy = '';
    }
  }

  async function removeAlbum(a: Album) {
    busy = 'rm' + a.id;
    try {
      await api.deleteAlbum(group.groupId, a.id);
      error = '';
      onchange();
    } catch (e) {
      error = message(e, 'Could not remove the album.');
    } finally {
      busy = '';
    }
  }

  function dropThumbs() {
    for (const u of Object.values(thumbs)) URL.revokeObjectURL(u);
    thumbs = {};
  }

  async function show(a: Album) {
    dropThumbs();
    open = a;
    files = null;
    progress = '';
    await reload();
  }

  async function reload() {
    if (!open) return;
    try {
      photos = (await api.albumPhotos(group.groupId, open.id)).photos;
      error = '';
      for (const p of photos) {
        if (thumbs[p.fileId]) continue;
        void api
          .downloadBlob(group.groupId, p.fileId)
          .then((b) => {
            thumbs = { ...thumbs, [p.fileId]: URL.createObjectURL(b) };
          })
          .catch(() => {});
      }
    } catch (e) {
      error = message(e, 'Could not load the pictures.');
    }
  }

  function close() {
    dropThumbs();
    open = null;
    photos = [];
    onchange();
  }

  async function addPictures() {
    const a = open;
    const list = files ? Array.from(files) : [];
    if (!a || list.length === 0) return;
    busy = 'add';
    let done = 0;
    try {
      for (const f of list) {
        progress = `Adding picture ${done + 1} of ${list.length}`;
        const up = await api.uploadBlob(group.groupId, 'album_photo', f);
        await api.addAlbumPhoto(group.groupId, a.id, up.id, '', cid());
        done += 1;
      }
      error = '';
    } catch (e) {
      error = message(e, 'Could not add that picture.');
    } finally {
      progress = done ? `Added ${done} of ${list.length}.` : '';
      files = null;
      busy = '';
      await reload();
    }
  }

  async function removePhoto(p: AlbumPhoto) {
    busy = 'rp' + p.id;
    try {
      await api.deleteAlbumPhoto(group.groupId, p.id);
      error = '';
      await reload();
    } catch (e) {
      error = message(e, 'Could not remove the picture.');
    } finally {
      busy = '';
    }
  }
</script>

<section class="albums" aria-label="Picture frame albums">
  <h2>Picture frame albums</h2>
  {#if error && !open}<Banner kind="error">{error}</Banner>{/if}
  {#if albums.length === 0}
    <EmptyState what="No albums yet. Make an album, add pictures to it, then choose it in a screen's settings." />
  {:else}
    <ul class="list">
      {#each albums as a (a.id)}
        <li class="card">
          <div class="title">{a.name}</div>
          <div class="meta">{a.photos} {a.photos === 1 ? 'picture' : 'pictures'}. {a.private ? 'Only you can see it, so no screen can show it.' : 'Shared with the whole group.'}</div>
          <div class="acts">
            <Button variant="secondary" onclick={() => void show(a)}>Pictures in {a.name}</Button>
            {#if a.canRemove}<Button variant="secondary" busy={busy === 'rm' + a.id} onclick={() => void removeAlbum(a)}>Remove {a.name}</Button>{/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
  {#if canMake}
    <form class="make" onsubmit={(e) => { e.preventDefault(); void make(); }}>
      <label class="f">New album name
        <input bind:value={name} maxlength="80" />
      </label>
      <Button type="submit" disabled={name.trim() === ''} busy={busy === 'make'}>Make an album</Button>
    </form>
  {/if}
</section>

{#if canMake || sources.length > 0}
  <section class="albums" aria-label="Immich pictures">
    <h2>Immich pictures</h2>
    <p class="quiet">Show pictures from an Immich shared link. They stay in Immich: the server fetches them and a screen never sees the link or its key. The server admin has to allow the address first, under Server.</p>
    {#if immichError}<Banner kind="error">{immichError}</Banner>{/if}
    <ul class="list">
      {#each sources as x (x.id)}
        <li class="card">
          <div class="title">{x.name}</div>
          <div class="meta">On {x.host}. Choose it in a screen's settings.</div>
          {#if canMake}<div class="acts"><Button variant="secondary" busy={busy === 'rs' + x.id} onclick={() => void removeSource(x)}>Remove {x.name}</Button></div>{/if}
        </li>
      {/each}
    </ul>
    {#if canMake}
      <form class="make" onsubmit={(e) => { e.preventDefault(); void addSource(); }}>
        <label class="f">Name
          <input bind:value={immichName} maxlength="80" />
        </label>
        <label class="f">Shared link from Immich
          <input bind:value={immichLink} autocomplete="off" spellcheck="false" />
        </label>
        <Button type="submit" disabled={immichName.trim() === '' || immichLink.trim() === ''} busy={busy === 'immich'}>Add the link</Button>
      </form>
    {/if}
  </section>
{/if}

{#if open}
  <Dialog open={true} title={open.name} onclose={close}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if open.canAdd}
      <label class="f">Pictures to add
        <input type="file" accept="image/jpeg,image/png,image/webp,image/gif" multiple onchange={(e) => (files = (e.currentTarget as HTMLInputElement).files)} />
      </label>
      <div class="acts">
        <Button disabled={!files || files.length === 0} busy={busy === 'add'} onclick={() => void addPictures()}>Add pictures</Button>
      </div>
      {#if progress}<p class="quiet" aria-live="polite">{progress}</p>{/if}
    {/if}
    {#if photos.length === 0}
      <p class="quiet">No pictures yet.</p>
    {:else}
      <ul class="grid">
        {#each photos as p (p.id)}
          <li>
            {#if thumbs[p.fileId]}<img src={thumbs[p.fileId]} alt={p.caption || 'A picture in this album'} />{:else}<div class="ph"></div>{/if}
            {#if p.canRemove}<Button variant="secondary" busy={busy === 'rp' + p.id} onclick={() => void removePhoto(p)}>Remove this picture</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={close}>Done</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .albums { display: grid; gap: var(--s3); min-width: 0; }
  h2 { margin: 0; font-size: var(--font-title); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .card { display: grid; gap: var(--s2); background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); overflow-wrap: anywhere; }
  .title { font-weight: 600; }
  .meta, .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; min-width: 0; }
  .acts :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .make { display: grid; gap: var(--s2); }
  .grid { list-style: none; margin: var(--s3) 0 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr)); gap: var(--s2); }
  .grid li { display: grid; gap: var(--s1); min-width: 0; }
  img, .ph { width: 100%; aspect-ratio: 4 / 3; object-fit: cover; border-radius: var(--r-field); background: var(--c-surface); border: 1px solid var(--c-line); }
  input:not([type='checkbox']) { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
