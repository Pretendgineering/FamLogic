// A paired screen reads through its own token, never an account's. These
// methods keep the names and answer shapes the Home tiles already use, but call
// the screen routes, which send only what a wall may show (title and time for
// the calendar, no cooks or recipe links for meals). The group id is ignored:
// a screen belongs to one group, and the server knows which.
import type { components } from '../api/schema.gen';
import { Api, ApiError, type Album, type FeedPost, type AlbumPhoto, type Board, type BoardNotice, type CalendarOccurrence, type MaintenanceDueItem, type Meal, type Task, type TaskTab, type Timeline, type Profile, type WakeSchedule, type WakeState } from '../api/client';

export type ScreenIdentity = components['schemas']['ScreenIdentity'];
export type ScreenNotice = components['schemas']['ScreenNotice'];

export class ScreenApi extends Api {
  override calendarOccurrences = (_groupId: string, from: string, to: string) =>
    this.call<{ occurrences: CalendarOccurrence[] }>('GET', `/v1/display/calendar/occurrences?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  override meals = (_groupId: string, from: string, days: number) => this.call<{ meals: Meal[] }>('GET', `/v1/display/meals?from=${encodeURIComponent(from)}&days=${days}`);
  override boards = (_groupId: string) =>
    this.call<{ boards: Board[]; canMakeShared: boolean; canMakePrivate: boolean }>('GET', '/v1/display/boards');
  override boardNotices = (_groupId: string, boardId: string) =>
    this.call<{ notices: BoardNotice[]; canInteract: boolean }>('GET', `/v1/display/boards/${encodeURIComponent(boardId)}/notices`);
  override profiles = (_groupId: string) => this.call<{ profiles: Profile[] }>('GET', '/v1/display/profiles');
  override wakeSchedules = (_groupId: string) => this.call<{ schedules: WakeSchedule[] }>('GET', '/v1/display/wake-schedules');
  override wakeNow = (_groupId: string, scheduleId: string) => this.call<WakeState>('GET', `/v1/display/wake-schedules/${encodeURIComponent(scheduleId)}/now`);
  // Only checklists exist on a wall; a screen never reads other kinds of task.
  override tasks = (_groupId: string, _tab: TaskTab) => this.call<{ tasks: Task[] }>('GET', '/v1/display/checklists');
  override feedPosts = (_groupId: string) => this.call<{ posts: FeedPost[]; canPost: boolean; canInteract: boolean }>('GET', '/v1/display/feed/posts');
  override maintenanceDue = (_groupId: string) => this.call<{ items: MaintenanceDueItem[] }>('GET', '/v1/display/maintenance/due');
  // The albums this screen was given, and their pictures. A picture is fetched with the
  // screen's own token; if it was taken off the screen the server answers not found.
  displayAlbums = () => this.call<{ albums: Album[] }>('GET', '/v1/display/albums');
  displayPhotos = (album = '') => this.call<{ photos: AlbumPhoto[] }>('GET', '/v1/display/photos' + (album ? `?album=${encodeURIComponent(album)}` : ''));
  async pictureFile(fileId: string): Promise<Blob> {
    const t = this.token();
    const res = await this.fetcher(`/v1/display/photos/${encodeURIComponent(fileId)}/file`, { headers: t ? { Authorization: `Bearer ${t}` } : {} });
    if (!res.ok) throw new ApiError('Could not open the picture.', res.status);
    return res.blob();
  }
  // The cameras an admin granted to this one screen, and a picture from one. A picture is never kept.
  displayCameras = () => this.call<{ cameras: { id: string; name: string }[] }>('GET', '/v1/display/cameras');
  async cameraSnapshot(cameraId: string): Promise<Blob> {
    const t = this.token();
    const res = await this.fetcher(`/v1/display/cameras/${encodeURIComponent(cameraId)}/snapshot`, { headers: t ? { Authorization: `Bearer ${t}` } : {}, cache: 'no-store' });
    if (!res.ok) throw new ApiError('Could not read the camera.', res.status);
    return res.blob();
  }
  // The Timeline the screen's own profile names for its day bar; not found when there is none.
  displayTimeline = () => this.call<Timeline>('GET', '/v1/display/timeline');
  // Urgent or required-reading notices on shared boards. Seeing one here never acknowledges it.
  displayAnnouncements = () => this.call<{ notices: BoardNotice[]; canInteract: boolean }>('GET', '/v1/display/announcements');
  displayPeople = () => this.call<{ people: { membershipId: string; firstName: string; style?: 'digits' | 'pictures' }[] }>('GET', '/v1/display/people');
  identifyAtScreen = (membershipId: string, pin: string) => this.call<ScreenIdentity>('POST', '/v1/display/identify', { membershipId, pin });
  screenNotices = () => this.call<{ notices: ScreenNotice[] }>('GET', '/v1/display/notices');
  completeScreenTask = (id: string) => this.call<ScreenIdentity>('POST', `/v1/display/me/tasks/${encodeURIComponent(id)}/complete`);
  screenIdentity = (active: boolean) => this.call<ScreenIdentity>('GET', `/v1/display/me${active ? '?active=true' : ''}`);
  leaveScreen = () => this.call<void>('DELETE', '/v1/display/identify');
}
