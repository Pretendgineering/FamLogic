// Who is driving (06Q, IDEA-081), kept apart from the screen so it can be tested.
import type { CalendarRide } from '../api/client';

export type Leg = 'dropoff' | 'pickup';
export const legs: { id: Leg; label: string }[] = [
  { id: 'dropoff', label: 'Drop-off' },
  { id: 'pickup', label: 'Pickup' },
];

/** The ride that applies to a date: that date's own ride when there is one, otherwise the one for every date. */
export function rideFor(rides: CalendarRide[], leg: Leg, occurrence: string | null): CalendarRide | undefined {
  return (occurrence ? rides.find((r) => r.leg === leg && r.occurrence === occurrence) : undefined) ?? rides.find((r) => r.leg === leg && r.occurrence === '');
}

/** What is going on with a ride, in plain words. */
export function rideText(r: CalendarRide | undefined, nameOf: (id: string) => string, me: string): string {
  const who = (id: string) => (id === me ? 'You' : nameOf(id));
  if (!r || (!r.driver && !r.asked)) return 'Nobody is driving yet';
  if (r.driver && r.asked) return `${who(r.driver)} ${r.driver === me ? 'are' : 'is'} driving; ${nameOf(r.asked)} has been asked to take over`;
  if (r.asked) return r.asked === me ? 'You have been asked to drive' : `${nameOf(r.asked)} has been asked to drive`;
  return `${who(r.driver)} ${r.driver === me ? 'are' : 'is'} driving`;
}

/** The actions open to a person on a ride, before the server decides: it still checks each one. */
export function ridePrompts(r: CalendarRide | undefined, me: string, canEdit: boolean): { offer: boolean; ask: boolean; swap: boolean; answer: boolean; stepDown: boolean } {
  const driver = r?.driver ?? '';
  const asked = r?.asked ?? '';
  return {
    offer: !driver && !asked,
    ask: canEdit && !asked,
    swap: driver === me && !asked,
    answer: asked === me,
    stepDown: driver === me,
  };
}
