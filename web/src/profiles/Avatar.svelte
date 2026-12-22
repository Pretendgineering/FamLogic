<script lang="ts" module>
  // A photo is fetched once with the person's sign-in and kept as a local address
  // until its stored file changes, so a list of cards never fetches twice.
  const cache = new Map<string, Promise<string>>();
</script>

<script lang="ts">
  // A person's or pet's picture: their photo in a circle, or the emoji or first
  // letter on their colour when there is none. Photos and emoji share one frame.
  import { Api, type Profile } from '../api/client';
  import { shownName } from './kinds';

  let { api, groupId, profile, size = 3 }: { api: Api; groupId: string; profile: Pick<Profile, 'photo' | 'color' | 'emoji' | 'name' | 'preferredName'>; size?: number } = $props();

  let url = $state('');
  $effect(() => {
    const id = profile.photo;
    url = '';
    if (!id) return;
    let live = true;
    let p = cache.get(id);
    if (!p) {
      p = api.downloadBlob(groupId, id).then((b) => URL.createObjectURL(b));
      cache.set(id, p);
      p.catch(() => cache.delete(id));
    }
    p.then((u) => { if (live) url = u; }).catch(() => {});
    return () => { live = false; };
  });
</script>

<span class={["icon", { ringed: !!url }]} style:--ring={profile.color || 'var(--c-line)'} style:background={profile.color || 'var(--c-line)'} style:width="{size}rem" style:height="{size}rem" style:font-size="{size / 2}rem" aria-hidden="true">
  {#if url}<img src={url} alt="" />{:else}{profile.emoji || shownName(profile).slice(0, 1).toUpperCase()}{/if}
</span>

<style>
  .icon {
    flex: none;
    border-radius: 50%;
    display: grid;
    place-items: center;
    color: var(--c-text);
    overflow: hidden;
  }
  /* The border of a photo is a ring in the person's own colour, so a photo and the colour tile read as one set. */
  .ringed { box-sizing: border-box; border: 3px solid var(--ring); }
  img { width: 100%; height: 100%; object-fit: cover; display: block; }
</style>
