// What a profile section is called, in what order, and what a new one starts
// with. The same names and order are used on every client (spec 06AP).
import type { Profile, ProfileSection } from '../api/client';

export type SectionKind = ProfileSection['kind'];

export interface KindInfo {
  id: SectionKind;
  label: string;
  /** Labels offered for a new section, so nobody starts from a blank page. */
  starters: string[];
  /** One line under the title saying who sees it by default. */
  who: string;
}

export const kinds: KindInfo[] = [
  { id: 'contact', label: 'Contact details', starters: ['Phone', 'Email', 'Address'], who: 'Everyone in the group' },
  { id: 'family', label: 'Family and emergency contacts', starters: ['Guardian', 'Emergency contact'], who: 'Everyone in the group' },
  { id: 'health', label: 'Health and care', starters: ['Allergies', 'Conditions', 'Medicines', 'Care instructions'], who: 'The person and those who can change any profile' },
  { id: 'school', label: 'School', starters: ['School', 'Teacher', 'Transport'], who: 'Everyone in the group' },
  { id: 'likes', label: 'Likes and dislikes', starters: ['Favourite foods', 'Interests', 'Dislikes', 'Comfort items'], who: 'Everyone in the group' },
  { id: 'routines', label: 'Routines and instructions', starters: ['Bedtime', 'Diet', 'Special instructions'], who: 'Everyone in the group' },
  { id: 'sizes', label: 'Sizes', starters: ['Shoe size', 'Shirt size', 'Trouser size'], who: 'Everyone in the group' },
  { id: 'gifts', label: 'Gift ideas', starters: ['Idea'], who: 'Everyone except the person it is about' },
  { id: 'identity', label: 'Identifying details', starters: ['Breed', 'Sex', 'Microchip', 'Adopted on', 'Identifying marks'], who: 'Everyone in the group' },
  { id: 'feeding', label: 'Feeding and walks', starters: ['Food and portions', 'Feeding times', 'Walks', 'Special instructions'], who: 'Everyone in the group' },
  { id: 'vet', label: 'Vet and vaccinations', starters: ['Vet', 'Vaccinations due', 'Insurance', 'Medicines'], who: 'Those who can change any profile, and the writer' },
  { id: 'custom', label: 'Other', starters: [], who: 'Everyone in the group' },
];

export const kindInfo = (id: SectionKind): KindInfo => kinds.find((k) => k.id === id) ?? kinds[kinds.length - 1];

/** The heading for a section: a custom one uses its own title. */
export const sectionTitle = (s: Pick<ProfileSection, 'kind' | 'title'>): string => (s.kind === 'custom' && s.title ? s.title : kindInfo(s.kind).label);

/** The name a person goes by: the preferred name when there is one. */
export const shownName = (p: Pick<Profile, 'name' | 'preferredName'>): string => p.preferredName || p.name;

const petOnly: SectionKind[] = ['identity', 'feeding', 'vet'];
const personOnly: SectionKind[] = ['family', 'school', 'sizes', 'gifts'];

/** The kinds a card does not have yet, in order. Custom can be added again and again. A pet is offered pet sections, a person is not. */
export function missingKinds(have: SectionKind[], pet = false): KindInfo[] {
  return kinds.filter((k) => (k.id === 'custom' || !have.includes(k.id)) && !(pet ? personOnly : petOnly).includes(k.id));
}

/** A pet's care buttons: what to log, in the order shown. */
export const careKinds = [
  { id: 'fed', label: 'Fed', done: 'Fed' },
  { id: 'walked', label: 'Walked', done: 'Walked' },
  { id: 'medicine', label: 'Medicine given', done: 'Medicine given' },
] as const;

/** Whole years since a birthday, or null when there is no year to count from. */
export function ageOn(birthday: string, today: Date): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(birthday);
  if (!m) return null;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  let age = today.getFullYear() - y;
  if (today.getMonth() + 1 < mo || (today.getMonth() + 1 === mo && today.getDate() < d)) age--;
  return age >= 0 ? age : null;
}

/** "9 April", with the year when it is known and asked for. */
export function birthdayText(birthday: string, withYear = true): string {
  const m = /^(?:(\d{4})|-)-(\d{2})-(\d{2})$/.exec(birthday);
  if (!m) return '';
  const month = new Date(2000, Number(m[2]) - 1, 1).toLocaleString('en', { month: 'long' });
  const day = `${Number(m[3])} ${month}`;
  return withYear && m[1] ? `${day} ${m[1]}` : day;
}

/** How long ago a detail changed, in plain words ("today", "3 weeks ago"). */
export function updatedAgo(iso: string, now: Date): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const days = Math.floor((now.getTime() - t) / 86_400_000);
  if (days < 1) return 'today';
  if (days === 1) return 'yesterday';
  if (days < 14) return `${days} days ago`;
  if (days < 60) return `${Math.floor(days / 7)} weeks ago`;
  if (days < 700) return `${Math.floor(days / 30)} months ago`;
  return `${Math.floor(days / 365)} years ago`;
}
