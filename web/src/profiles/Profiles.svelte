<script lang="ts">
  // Profiles: a card for each person in the family, with or without an account.
  import { onMount, tick, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type Profile, type ProfileDetail, type ProfileSection } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import TwoPane from '../ui/TwoPane.svelte';
  import Avatar from './Avatar.svelte';
  import ProfileEditor from './ProfileEditor.svelte';
  import SectionEditor from './SectionEditor.svelte';
  import CareCards from './CareCards.svelte';
  import PetCare from './PetCare.svelte';
  import Vaccines from './Vaccines.svelte';
  import DietaryTags from './DietaryTags.svelte';
  import { newChangeId } from '../lib/ids';
  import { ageOn, birthdayText, missingKinds, sectionTitle, shownName, updatedAgo, type SectionKind } from './kinds';

  let { api, group, refresh = 0, only = 'all', onloaded }: { api: Api; group: GroupMembership; refresh?: number; only?: 'all' | 'people' | 'pets'; onloaded?: (people: number, pets: number) => void } = $props();

  let list = $state<Profile[]>([]);
  let members = $state<Member[]>([]);
  let open = $state<ProfileDetail | null>(null);
  let loading = $state(true);
  let error = $state('');
  let editingCard = $state<Profile | 'new' | null>(null);
  let editingSection = $state<{ section: ProfileSection | null; kind: SectionKind } | null>(null);
  let adding = $state(false);
  // Print everyone: each person's card without the sealed sections, on one sheet.
  let sheet = $state<ProfileDetail[] | null>(null);
  async function printAll() {
    try {
      sheet = await Promise.all(people.map((x) => api.profile(group.groupId, x.id)));
      await tick();
      window.print();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not print the profiles.';
    }
  }

  const who = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const awayUntil = $derived(new Map(members.filter((m) => m.awayUntil).map((m) => [m.membershipId, m.awayUntil as string])));
  const people = $derived(only === 'pets' ? [] : list.filter((p) => !p.species));
  const pets = $derived(only === 'people' ? [] : list.filter((p) => p.species));
  const taken = $derived(list.map((p) => p.member).filter(Boolean));
  const now = new Date();

  let asked = false;
  async function load() {
    try {
      list = (await api.profiles(group.groupId)).profiles;
      onloaded?.(list.filter((x) => !x.species).length, list.filter((x) => x.species).length);
      if (open) open = await api.profile(group.groupId, open.profile.id).catch(() => null);
      // Two panes side by side: open the first card, so the right pane is not blank. On a phone the list stays first.
      else if (!asked && list.length > 0 && !window.matchMedia('(max-width: 59.99rem)').matches) {
        asked = true;
        const first = people[0] ?? list[0];
        open = await api.profile(group.groupId, first.id).catch(() => null);
      }
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load profiles.';
    } finally {
      loading = false;
    }
  }
  onMount(async () => {
    try {
      members = (await api.members(group.groupId)).members;
    } catch {
      /* naming people is optional; the cards still work */
    }
    await load();
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function show(p: Profile) {
    try {
      open = await api.profile(group.groupId, p.id);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not open this profile.';
    }
  }

  async function removeCard(p: Profile) {
    try {
      await api.deleteProfile(group.groupId, p.id);
      editingCard = null;
      open = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete this profile.';
      editingCard = null;
    }
  }

  async function removeSection(s: ProfileSection) {
    try {
      await api.deleteProfileSection(group.groupId, s.id);
      editingSection = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not delete this section.';
      editingSection = null;
    }
  }

  // Only read inside the branch where a card is open.
  const p = $derived(open?.profile as Profile);
  async function remember(pet: Profile) {
    try {
      await api.setProfileMemorial(group.groupId, pet.id, pet.revision, !pet.memorial, newChangeId());
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change this profile.';
    }
  }
  const age = (p: Profile) => ageOn(p.birthday, now);
</script>

<Card title="Profiles">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={3} />
  {:else if list.length === 0}
    <EmptyState what="No profiles yet. Add one for each person, including anyone who does not use the app.">
      {#snippet add()}<Button onclick={() => (editingCard = 'new')}>New profile</Button>{/snippet}
    </EmptyState>
  {:else}
    <TwoPane showDetail={!!open} empty="Pick someone on the left.">
      {#snippet list()}
    <ul class="people" aria-label="People">
      {#each people as p (p.id)}
        <li>
          <button type="button" class={["person", { selected: open?.profile.id === p.id }]} onclick={() => void show(p)}>
            <Avatar {api} groupId={group.groupId} profile={p} />
            <span class="name">{shownName(p)}</span>
            {#if p.mine}<span class="tag">You</span>{/if}
            {#if !p.member}<span class="tag">No account</span>{/if}
          </button>
        </li>
      {/each}
    </ul>
    {#if pets.length > 0}
      <h3 class="sub section-label">Pets</h3>
      <ul class="people" aria-label="Pets">
        {#each pets as p (p.id)}
          <li>
            <button type="button" class={["person", { selected: open?.profile.id === p.id }]} onclick={() => void show(p)}>
              <Avatar {api} groupId={group.groupId} profile={p} />
              <span class="name">{shownName(p)}</span>
              <span class="tag">{p.species}</span>
              {#if p.memorial}<span class="tag">In memory</span>{/if}
            </button>
          </li>
        {/each}
      </ul>
    {/if}
        <div class="row">
          <Button onclick={() => (editingCard = 'new')}>New profile</Button>
          {#if people.length > 0}<Button variant="secondary" onclick={() => void printAll()}>Print everyone</Button>{/if}
        </div>
        {#if people.length > 0}<p class="hint">Sealed sections stay off the printout.</p>{/if}
      {/snippet}
      {#snippet detail()}
        {#if open}
    <div class="head">
      <Avatar {api} groupId={group.groupId} profile={p} />
      <div class="who">
        <h3>{shownName(p)}{#if p.species} <span class="tag">{p.species}</span>{/if}{#if p.memorial} <span class="tag">In memory</span>{/if}{#if p.mine} <span class="tag">You</span>{/if}{#if p.member && awayUntil.get(p.member)} <span class="tag">Away until {awayUntil.get(p.member)}</span>{/if}</h3>
        <p class="hint">
          {#if p.preferredName}{p.name}{/if}
          {#if p.pronouns}{p.preferredName ? ' · ' : ''}{p.pronouns}{/if}
          {#if p.birthday}{p.preferredName || p.pronouns ? ' · ' : ''}Born {birthdayText(p.birthday)}{#if age(p) !== null}{' '}(age {age(p)}){/if}{/if}
        </p>
        {#if !p.species}<p class="hint">{p.member ? `Signs in as ${who.get(p.member) ?? 'a member'}` : 'No account'}</p>{/if}
      </div>
    </div>
    <div class="row">
      <Button variant="secondary" onclick={() => (editingCard = p)}>Change</Button>
      {#if p.species}<Button variant="secondary" onclick={() => void remember(p)}>{p.memorial ? 'Bring back from memorial' : 'Make a memorial'}</Button>{/if}
      <span class="back"><Button variant="secondary" onclick={() => (open = null)}>All profiles</Button></span>
    </div>

    {#if p.species}{#key p.id}<PetCare {api} groupId={group.groupId} pet={p} {members} {refresh} />{/key}{/if}

    {#each open.sections as s (s.id)}
      <section class="sec">
        <div class="sechead">
          <h4 class="section-label">{sectionTitle(s)}</h4>
          <button type="button" class="link" onclick={() => (editingSection = { section: s, kind: s.kind })}>Change<span class="sr"> {sectionTitle(s)}</span></button>
        </div>
        <p class="hint">
          {s.sensitive ? 'Kept sealed. ' : ''}{s.audience.kind === 'everyone' ? 'Everyone in the group can see this.' : `Seen by ${s.audience.ids?.length ?? 0} ${(s.audience.ids?.length ?? 0) === 1 ? 'person' : 'people'}.`}
        </p>
        {#if s.fields.length === 0}
          <p class="hint">Nothing here yet.</p>
        {:else}
          <dl>
            {#each s.fields as f (f.id)}
              <dt>{f.label}</dt>
              <dd>
                {f.value || '—'}
                {#if s.kind === 'sizes' && f.updatedAt}<span class="hint"> · updated {updatedAgo(f.updatedAt, now)}</span>{/if}
              </dd>
            {/each}
          </dl>
        {/if}
      </section>
    {/each}

    {#key p.id}<Vaccines {api} groupId={group.groupId} person={p} {refresh} />{/key}

    {#if !p.species}{#key p.id}<DietaryTags {api} groupId={group.groupId} person={p} {refresh} />{/key}{/if}

    {#key open.profile.id}<CareCards {api} groupId={group.groupId} detail={open} />{/key}

    {#if adding}
      <div class="kinds" role="group" aria-label="Add a section">
        {#each missingKinds(open.sections.map((s) => s.kind), !!p.species) as k (k.id)}
          <Button variant="secondary" onclick={() => { adding = false; editingSection = { section: null, kind: k.id }; }}>{k.label}</Button>
        {/each}
        <Button variant="secondary" onclick={() => (adding = false)}>Cancel</Button>
      </div>
    {:else}
      <Button onclick={() => (adding = true)}>Add a section</Button>
    {/if}
        {/if}
      {/snippet}
    </TwoPane>
  {/if}
</Card>

{#if sheet}
  <div class="sheet" aria-hidden="true">
    <h1>Family profiles</h1>
    {#each sheet as d (d.profile.id)}
      <section>
        <h2>{shownName(d.profile)}</h2>
        {#if d.profile.birthday}<p>Born {birthdayText(d.profile.birthday)}</p>{/if}
        {#each d.sections.filter((x) => !x.sensitive) as x (x.id)}
          <h3>{sectionTitle(x)}</h3>
          <dl>
            {#each x.fields.filter((f) => f.value) as f (f.id)}<dt>{f.label}</dt><dd>{f.value}</dd>{/each}
          </dl>
        {/each}
      </section>
    {/each}
  </div>
{/if}

{#if editingCard}
  <ProfileEditor
    {api}
    groupId={group.groupId}
    profile={editingCard === 'new' ? null : editingCard}
    {members}
    {taken}
    onsaved={(p) => { editingCard = null; void load().then(() => show(p)); }}
    onphoto={(p) => { editingCard = p; void load(); }}
    ondelete={(p) => void removeCard(p)}
    onclose={() => (editingCard = null)}
  />
{/if}
{#if editingSection && open}
  <SectionEditor
    {api}
    groupId={group.groupId}
    profile={open.profile}
    section={editingSection.section}
    kind={editingSection.kind}
    {members}
    onsaved={() => { editingSection = null; void load(); }}
    ondelete={(s) => void removeSection(s)}
    onclose={() => (editingSection = null)}
  />
{/if}

<style>
  .sheet { display: none; }
  @media print {
    :global(body *) { visibility: hidden; }
    .sheet, .sheet :global(*) { visibility: visible; }
    .sheet { display: block; position: absolute; left: 0; top: 0; width: 100%; color: #000; background: #fff; padding: 1cm; }
    .sheet h1 { font-size: 22pt; margin: 0 0 0.4cm; }
    .sheet h2 { font-size: 15pt; margin: 0.6cm 0 0.1cm; }
    .sheet h3 { font-size: 11pt; margin: 0.3cm 0 0.1cm; }
    .sheet section { break-inside: avoid; }
    .sheet dl { display: grid; grid-template-columns: max-content 1fr; gap: 0.05cm 0.4cm; margin: 0; }
    .sheet dd { margin: 0; white-space: pre-line; }
  }
  h3 { margin: 0; font-size: var(--font-card); }
  h3 .tag { margin-left: var(--s2); font-size: var(--font-hint); }
  h4 { margin: 0; }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .head { display: flex; gap: var(--s3); align-items: center; margin-bottom: var(--s3); }
  .who { min-width: 0; }
  .people { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  .person {
    font: inherit;
    width: 100%;
    min-height: var(--control-min);
    display: flex;
    align-items: center;
    gap: var(--s3);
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
  .sub { margin: var(--s3) 0 var(--s2); }
  .name { font-weight: 700; overflow-wrap: anywhere; }
  .tag {
    font-size: var(--font-hint);
    color: var(--c-muted);
    border: 1px solid var(--c-line);
    border-radius: var(--r-badge);
    padding: 0 var(--s2);
  }
  .row, .kinds { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0 var(--s3); }
  .sec { border-top: 1px solid var(--c-line); padding: var(--s3) 0; }
  .sechead { display: flex; justify-content: space-between; align-items: center; gap: var(--s3); }
  dl { margin: var(--s2) 0 0; display: grid; grid-template-columns: minmax(6rem, max-content) 1fr; gap: var(--s1) var(--s3); }
  dt { color: var(--c-muted); }
  dd { margin: 0; overflow-wrap: anywhere; white-space: pre-line; }
  .link {
    font: inherit;
    min-height: var(--control-min);
    background: transparent;
    border: 0;
    color: var(--c-accent);
    cursor: pointer;
    text-decoration: underline;
  }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
