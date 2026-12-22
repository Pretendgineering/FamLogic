// A paired screen reads through its own token, never an account's. These
// methods keep the names and answer shapes the Home tiles already use, but call
// the screen routes, which send only what a wall may show (title and time for
// the calendar, no cooks or recipe links for meals). The group id is ignored:
// a screen belongs to one group, and the server knows which.
import { Api, type CalendarOccurrence, type Meal } from '../api/client';

export class ScreenApi extends Api {
  override calendarOccurrences = (_groupId: string, from: string, to: string) =>
    this.call<{ occurrences: CalendarOccurrence[] }>('GET', `/v1/display/calendar/occurrences?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  override meals = (_groupId: string, from: string, days: number) => this.call<{ meals: Meal[] }>('GET', `/v1/display/meals?from=${encodeURIComponent(from)}&days=${days}`);
}
