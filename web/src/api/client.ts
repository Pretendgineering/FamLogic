// A thin client over the generated types in schema.gen.ts. Every call returns
// the typed body, or throws an ApiError whose message is safe to show.
import { newChangeId } from '../lib/ids';
import type { components } from './schema.gen';

export type SetupStatus = components['schemas']['SetupStatus'];
export type SetupRequest = components['schemas']['SetupRequest'];
export type SetupResponse = components['schemas']['SetupResponse'];
export type LoginRequest = components['schemas']['LoginRequest'];
export type LoginResponse = components['schemas']['LoginResponse'];
export type RecoveryKitStatus = components['schemas']['RecoveryKitStatus'];
export type Elevation = components['schemas']['Elevation'];
export type ServerStatus = components['schemas']['ServerStatus'];
export type ServerHealth = components['schemas']['ServerHealth'];
export type ExportRequest = components['schemas']['ExportRequest'];
export type ExportPreview = components['schemas']['ExportPreview'];
export type BackupDestination = components['schemas']['BackupDestination'];
export type BackupDestinationInput = components['schemas']['BackupDestinationInput'];
export type Me = components['schemas']['Me'];
export type HomeBadges = components['schemas']['HomeBadges'];
export type DayProfileList = components['schemas']['DayProfileList'];
export type HomePageRules = components['schemas']['HomePageRules'];
export type HomePageRule = components['schemas']['HomePageRule'];
export type DayAssignments = components['schemas']['DayAssignments'];
export type DayResolution = components['schemas']['DayResolution'];
export type DayPreview = components['schemas']['DayPreview'];
export type DayRuleRequest = components['schemas']['DayRuleRequest'];
export type DayOverrideRequest = components['schemas']['DayOverrideRequest'];
export type GroupMembership = components['schemas']['GroupMembership'];
export type GroupList = components['schemas']['GroupList'];
export type UnreadCounts = components['schemas']['UnreadCounts'];
export type ChangeList = components['schemas']['ChangeList'];
export type HomeLayout = components['schemas']['HomeLayout'];
export type HomeItem = components['schemas']['HomeItem'];
export type InvitationPreview = components['schemas']['InvitationPreview'];
export type InvitationStatus = components['schemas']['InvitationStatus'];
export type Invitation = components['schemas']['Invitation'];
export type JoinResponse = components['schemas']['JoinWithInvitationResponse'];
export type GroupPreset = components['schemas']['GroupPreset'];
export type RoutineScheduleEntry = components['schemas']['RoutineScheduleEntry'];
export type CalendarHint = components['schemas']['CalendarHint'];
export type Member = components['schemas']['Member'];
export type DietaryTag = components['schemas']['DietaryTag'];
export type Meeting = components['schemas']['Meeting'];
export type MeetingItem = components['schemas']['MeetingItem'];
export type MeetingItemInput = components['schemas']['MeetingItemInput'];
export type MeetingPreview = components['schemas']['MeetingPreview'];
export type NextMeeting = components['schemas']['NextMeeting'];
export type MeetingSettings = components['schemas']['MeetingSettings'];
export type MeetingStanding = components['schemas']['MeetingStanding'];
export type Task = components['schemas']['Task'];
export type ChecklistTemplate = components['schemas']['ChecklistTemplate'];
export type ChecklistTemplateLink = components['schemas']['ChecklistTemplateLink'];
export type Profile = components['schemas']['Profile'];
export type WakeSchedule = components['schemas']['WakeSchedule'];
export type WakeState = components['schemas']['WakeState'];
export type ProfileVaccine = components['schemas']['ProfileVaccine'];
export type AgentCredential = components['schemas']['AgentCredential'];
export type AgentScope = components['schemas']['AgentScope'];
export type Webhook = components['schemas']['Webhook'];
export type MySetting = components['schemas']['MySetting'];
export type ProfileSection = components['schemas']['ProfileSection'];
export type ProfileField = components['schemas']['ProfileField'];
export type Trip = components['schemas']['Trip'];
export type TripBooking = components['schemas']['TripBooking'];
export type TripPacking = components['schemas']['TripPacking'];
export type TripStop = components['schemas']['TripStop'];
export type MaintenanceAsset = components['schemas']['MaintenanceAsset'];
export type MaintenanceDueItem = components['schemas']['MaintenanceDueItem'];
export type MaintenanceAssetDetail = components['schemas']['MaintenanceAssetDetail'];
export type CreateMaintenanceAssetRequest = components['schemas']['CreateMaintenanceAssetRequest'];
export type ChangeMaintenanceRuleRequest = components['schemas']['ChangeMaintenanceRuleRequest'];
export type CreateMaintenanceRuleRequest = components['schemas']['CreateMaintenanceRuleRequest'];
export type LogMaintenanceServiceRequest = components['schemas']['LogMaintenanceServiceRequest'];
export type AddMaintenanceReadingRequest = components['schemas']['AddMaintenanceReadingRequest'];
export type HomeFeatureList = components['schemas']['HomeFeatureList'];
export type MaintenanceRenewal = components['schemas']['MaintenanceRenewal'];
export type MaintenanceDocument = components['schemas']['MaintenanceDocument'];
export type EditMaintenanceAssetRequest = components['schemas']['EditMaintenanceAssetRequest'];
export type AddMaintenanceDocumentRequest = components['schemas']['AddMaintenanceDocumentRequest'];
export type VehicleCard = components['schemas']['VehicleCard'];
export type VehicleCardField = components['schemas']['VehicleCardField'];
export type FuelLog = components['schemas']['FuelLog'];
export type LogFillUpRequest = components['schemas']['LogFillUpRequest'];
export type BinDay = components['schemas']['BinDay'];
export type VaultStatus = components['schemas']['VaultStatus'];
export type VaultReview = components['schemas']['VaultReview'];
export type Contact = components['schemas']['Contact'];
export type ContactRequest = components['schemas']['ContactRequest'];
export type ContactImportItem = components['schemas']['ContactImportItem'];
export type PetCareEntry = components['schemas']['PetCareEntry'];
export type CareCard = components['schemas']['CareCard'];
export type CareCardView = components['schemas']['CareCardView'];
export type CareCardPick = components['schemas']['CareCardPick'];
export type ProfileDetail = components['schemas']['ProfileDetail'];
export type ProfileFieldInput = components['schemas']['ProfileFieldInput'];
export type ChoreOccurrence = components['schemas']['ChoreOccurrence'];
export type AuditLog = components['schemas']['AuditLog'];
export type ReminderSnooze = components['schemas']['ReminderSnooze'];
export type ChoreSettings = components['schemas']['ChoreSettings'];
export type ChoreTrade = components['schemas']['ChoreTrade'];
export type PendingChoreCredit = components['schemas']['PendingChoreCredit'];
export type RewardItem = components['schemas']['RewardItem'];
export type RewardEntry = components['schemas']['RewardEntry'];
export type RewardRequest = components['schemas']['RewardRequest'];
export type PermissionEntry = components['schemas']['PermissionEntry'];
export type Habit = components['schemas']['Habit'];
export type HabitSettings = components['schemas']['HabitSettings'];
export type ChoreFairness = components['schemas']['ChoreFairness'];
export type ChoreShare = components['schemas']['ChoreShare'];
export type FairnessMeasure = components['schemas']['FairnessMeasure']['measure'];
export type Routine = components['schemas']['Routine'];
export type RoutineInput = components['schemas']['RoutineInput'];
export type RoutineStep = components['schemas']['RoutineStep'];
export type RoutineRun = components['schemas']['RoutineRun'];
export type RoutineRunStep = components['schemas']['RoutineRunStep'];
export type RoutineHelp = components['schemas']['RoutineHelp'];
export type Tool = components['schemas']['Tool'];
export type Timer = components['schemas']['Timer'];
export type Meal = components['schemas']['Meal'];
export type Tracker = components['schemas']['Tracker'];
export type HealthEntry = components['schemas']['HealthEntry'];
export type AddHealthEntryRequest = components['schemas']['AddHealthEntryRequest'];
export type EditHealthEntryRequest = components['schemas']['EditHealthEntryRequest'];
export type HealthMedicine = components['schemas']['HealthMedicine'];
export type HealthDose = components['schemas']['HealthDose'];
export type HealthCondition = components['schemas']['HealthCondition'];
export type HealthAppointment = components['schemas']['HealthAppointment'];
export type HealthIllness = components['schemas']['HealthIllness'];
export type HealthIllnessLine = components['schemas']['HealthIllnessLine'];
export type HealthCareGrant = components['schemas']['HealthCareGrant'];
export type HealthCareRecords = components['schemas']['HealthCareRecords'];
export type NameHealthCarerRequest = components['schemas']['NameHealthCarerRequest'];
export type AddHealthConditionRequest = components['schemas']['AddHealthConditionRequest'];
export type EditHealthConditionRequest = components['schemas']['EditHealthConditionRequest'];
export type AddHealthMedicineRequest = components['schemas']['AddHealthMedicineRequest'];
export type EditHealthMedicineRequest = components['schemas']['EditHealthMedicineRequest'];
export type AddHealthDoseRequest = components['schemas']['AddHealthDoseRequest'];
export type HealthDoseAdded = components['schemas']['HealthDoseAdded'];
export type LedgerAccount = components['schemas']['LedgerAccount'];
export type LedgerAccountList = components['schemas']['LedgerAccountList'];
export type LedgerCategory = components['schemas']['LedgerCategory'];
export type LedgerTransaction = components['schemas']['LedgerTransaction'];
export type LedgerBudget = components['schemas']['LedgerBudget'];
export type LedgerBudgetLine = components['schemas']['LedgerBudgetLine'];
export type LedgerBudgetReport = components['schemas']['LedgerBudgetReport'];
export type LedgerGoal = components['schemas']['LedgerGoal'];
export type LedgerContribution = components['schemas']['LedgerContribution'];
export type LedgerBudgetRequest = components['schemas']['LedgerBudgetRequest'];
export type LedgerGoalRequest = components['schemas']['LedgerGoalRequest'];
export type LedgerBill = components['schemas']['LedgerBill'];
export type LedgerSubscription = components['schemas']['LedgerSubscription'];
export type LedgerSubscriptionTotal = components['schemas']['LedgerSubscriptionTotal'];
export type LedgerSubscriptionRequest = components['schemas']['LedgerSubscriptionRequest'];
export type LedgerBillRequest = components['schemas']['LedgerBillRequest'];
export type LedgerBillOccurrence = components['schemas']['LedgerBillOccurrence'];
export type LedgerForecast = components['schemas']['LedgerForecast'];
export type LedgerPay = components['schemas']['LedgerPay'];
export type LedgerPayRequest = components['schemas']['LedgerPayRequest'];
export type LedgerBillPaymentRequest = components['schemas']['LedgerBillPaymentRequest'];
export type LedgerBillMarkRequest = components['schemas']['LedgerBillMarkRequest'];
export type LedgerImportPreview = components['schemas']['LedgerImportPreview'];
export type LedgerPreviewRow = components['schemas']['LedgerPreviewRow'];
export type LedgerCsvMapping = components['schemas']['LedgerCsvMapping'];
export type LedgerSplit = components['schemas']['LedgerSplit'];
export type LedgerTransactionRequest = components['schemas']['LedgerTransactionRequest'];
export type TrackerRequest = components['schemas']['TrackerRequest'];
export type Place = components['schemas']['Place'];
export type MapServices = components['schemas']['MapServices'];
export type AppUpdatesAdmin = components['schemas']['AppUpdatesAdmin'];
export type MapSearchResult = components['schemas']['MapSearchResult'];
export type Journey = components['schemas']['Journey'];
export type SafetyContact = components['schemas']['SafetyContact'];
export type SafetyNudge = components['schemas']['SafetyNudge'];
export type SafetyRide = components['schemas']['SafetyRide'];
export type SafetySosRecipient = components['schemas']['SafetySosRecipient'];
export type SafetySos = components['schemas']['SafetySos'];
export type ChatConversation = components['schemas']['ChatConversation'];
export type ChatMessage = components['schemas']['ChatMessage'];
export type ChatSupervision = components['schemas']['ChatSupervision'];
export type SafeJourney = components['schemas']['SafeJourney'];
export type ChatReport = components['schemas']['ChatReport'];
export type ChatPin = components['schemas']['ChatPin'];
export type ChatScheduled = components['schemas']['ChatScheduled'];
export type ChatReview = components['schemas']['ChatReview'];
export type SafetyFix = components['schemas']['SafetyFix'];
export type SafetyPosition = components['schemas']['SafetyPosition'];
export type SafetyPositionReport = components['schemas']['SafetyPositionReport'];
export type EmergencyCard = components['schemas']['EmergencyCard'];
export type EmergencyCardInput = components['schemas']['EmergencyCardInput'];
export type SafetyPerson = components['schemas']['SafetyPerson'];
export type SafetyRideAnswer = components['schemas']['SafetyRideAnswer'];
export type SafetyAlert = components['schemas']['SafetyAlert'];
export type SafetyPlan = components['schemas']['SafetyPlan'];
export type SafetyPlanRequest = components['schemas']['SafetyPlanRequest'];
export type SafetyCheckInRequest = components['schemas']['SafetyCheckInRequest'];
export type SafetyContactsRequest = components['schemas']['SafetyContactsRequest'];
export type PrivacyZone = components['schemas']['PrivacyZone'];
export type PrivacyZoneInput = components['schemas']['PrivacyZoneInput'];
export type IncomingJourney = components['schemas']['IncomingJourney'];
export type SavedJourney = components['schemas']['SavedJourney'];
export type StartJourneyRequest = components['schemas']['StartJourneyRequest'];
export type SaveJourneyRequest = components['schemas']['SaveJourneyRequest'];
export type PlaceRequest = components['schemas']['PlaceRequest'];
export type LocationSettings = components['schemas']['LocationSettings'];
export type LocationPerson = components['schemas']['LocationPerson'];
export type LocationViewer = components['schemas']['LocationViewer'];
export type MealCookable = components['schemas']['MealCookable'];
export type DietaryCheckResult = components['schemas']['DietaryCheckResult'];
export type DietarySwap = components['schemas']['DietarySwap'];
export type MealUseSoon = components['schemas']['MealUseSoon'];
export type MealSuggestion = components['schemas']['MealSuggestion'];
export type MealPreviewLine = components['schemas']['MealPreviewLine'];
export type PantryItem = components['schemas']['PantryItem'];
export type PantryLot = components['schemas']['PantryLot'];
export type AddPantryLotRequest = components['schemas']['AddPantryLotRequest'];
export type ShopStore = components['schemas']['ShopStore'];
export type AisleGrouping = components['schemas']['AisleGrouping'];
export type PantryAdjustment = components['schemas']['PantryAdjustment'];
export type PantryReason = components['schemas']['AdjustPantryRequest']['reason'];
export type PurchaseLine = components['schemas']['PurchaseLine'];
export type Recipe = components['schemas']['Recipe'];
export type RecipeIngredient = components['schemas']['RecipeIngredient'];
export type TimerPreset = components['schemas']['TimerPreset'];
export type DisplayProfile = components['schemas']['DisplayProfile'];
export type Album = components['schemas']['Album'];
export type AlbumPhoto = components['schemas']['AlbumPhoto'];
export type ImmichSource = components['schemas']['ImmichSource'];
export type Camera = components['schemas']['Camera'];
export type FeedMemories = components['schemas']['FeedMemories'];
export type FeedMemorySettings = components['schemas']['FeedMemorySettings'];
export type CameraViewer = components['schemas']['CameraViewer'];
export type CameraFrigate = components['schemas']['CameraFrigate'];
export type CameraAlertPrefs = components['schemas']['CameraAlertPrefs'];
export type SetFrigateRequest = components['schemas']['SetFrigateRequest'];
export type AddCameraRequest = components['schemas']['AddCameraRequest'];
export type DisplayPage = components['schemas']['DisplayPage'];
export type DisplayRule = components['schemas']['DisplayRule'];
export type DisplayPreview = components['schemas']['DisplayPreview'];
export type SaveDisplayProfileRequest = components['schemas']['SaveDisplayProfileRequest'];
export type SharedScreen = components['schemas']['Display'];
export type DisplayNotice = components['schemas']['DisplayNotice'];
export type SendDisplayNoticeRequest = components['schemas']['SendDisplayNoticeRequest'];
export type DisplayPairing = components['schemas']['DisplayPairing'];
export type DisplayClaim = components['schemas']['DisplayClaim'];
export type DisplayScreen = components['schemas']['DisplayScreen'];
export type LauncherDevice = components['schemas']['LauncherDevice'];
export type LauncherCarProfile = components['schemas']['LauncherCarProfile'];
export type SaveLauncherCarProfileRequest = components['schemas']['SaveLauncherCarProfileRequest'];
export type SaveLauncherDeviceRequest = components['schemas']['SaveLauncherDeviceRequest'];
export type LauncherPolicy = components['schemas']['LauncherPolicy'];
export type LauncherPolicyView = components['schemas']['LauncherPolicyView'];
export type LauncherAppRule = components['schemas']['LauncherAppRule'];
export type LauncherRequest = components['schemas']['LauncherRequest'];
export type LauncherGrantRequest = components['schemas']['LauncherGrantRequest'];
export type SaveSharedScreenRequest = components['schemas']['SaveDisplayRequest'];
export type Timeline = components['schemas']['Timeline'];
export type TimelineBlock = components['schemas']['TimelineBlock'];
export type TimelineNow = components['schemas']['TimelineNow'];
export type TimerResult = components['schemas']['TimerResult'];
export type TaskTab = 'tasks' | 'checklists' | 'chores' | 'routines';
export type Calendar = components['schemas']['Calendar'];
export type CalendarRide = components['schemas']['CalendarRide'];
export type CalendarRides = components['schemas']['CalendarRides'];
export type CalendarInvite = components['schemas']['CalendarInvite'];
export type CalendarProposal = components['schemas']['CalendarProposal'];
export type CalendarInvitation = components['schemas']['CalendarInvitation'];
export type AppPassword = components['schemas']['AppPassword'];
export type GuestLink = components['schemas']['GuestLink'];
export type GuestPage = components['schemas']['GuestPage'];
export type CalendarSource = components['schemas']['CalendarSource'];
export type CalendarFeed = components['schemas']['CalendarFeed'];
export type CalendarShareRule = components['schemas']['CalendarShareRule'];
export type CalendarColor = Calendar['color'];
export type CalendarEvent = components['schemas']['CalendarEvent'];
export type CalendarOccurrence = components['schemas']['CalendarOccurrence'];
export type FeedPost = components['schemas']['FeedPost'];
export type FeedActivity = components['schemas']['FeedActivity'];
export type Kudos = components['schemas']['Kudos'];
export type FeedComment = components['schemas']['FeedComment'];
export type FeedReactionKind = components['schemas']['FeedReaction']['kind'];
export type Board = components['schemas']['Board'];
export type Poll = components['schemas']['Poll'];
export type PollOption = components['schemas']['PollOption'];
export type BoardNotice = components['schemas']['BoardNotice'];
export type CalendarEventEdit = components['schemas']['CalendarEventEdit'];
export type CreateCalendarEventRequest = components['schemas']['CreateCalendarEventRequest'];
export type EditCalendarEventRequest = components['schemas']['EditCalendarEventRequest'];
export type HomeStarters = components['schemas']['HomeStarters'];

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    /** The decoded error body, for the few errors that carry more than a message. */
    readonly body?: unknown,
  ) {
    super(message);
  }
}

export type Fetch = typeof fetch;

export class Api {
  constructor(
    protected readonly fetcher: Fetch = (...a) => fetch(...a),
    protected readonly token: () => string | null = () => null,
  ) {}

  protected async call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const t = this.token();
    if (t) headers['Authorization'] = `Bearer ${t}`;
    let res: Response;
    try {
      res = await this.fetcher(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    } catch {
      throw new ApiError('Cannot reach the server. Check the connection and try again.', 0);
    }
    if (res.status === 204) return undefined as T;
    let data: unknown = null;
    try {
      data = await res.json();
    } catch {
      /* no body */
    }
    if (!res.ok) {
      const msg = (data as { error?: string } | null)?.error;
      throw new ApiError(msg ?? 'Something went wrong.', res.status, data);
    }
    return data as T;
  }

  private async fetchText(path: string): Promise<string> {
    const headers: Record<string, string> = {};
    const t = this.token();
    if (t) headers['Authorization'] = `Bearer ${t}`;
    let res: Response;
    try {
      res = await this.fetcher(path, { method: 'GET', headers });
    } catch {
      throw new ApiError('Cannot reach the server. Check the connection and try again.', 0);
    }
    if (!res.ok) {
      let msg = 'Something went wrong.';
      try {
        msg = ((await res.json()) as { error?: string }).error ?? msg;
      } catch {
        /* no body */
      }
      throw new ApiError(msg, res.status);
    }
    return res.text();
  }

  setupStatus = () => this.call<SetupStatus>('GET', '/v1/setup');
  setup = (r: SetupRequest) => this.call<SetupResponse>('POST', '/v1/setup', r);
  elevate = (password: string, groupId: string) => this.call<Elevation>('POST', '/v1/session/elevate', { password, groupId });
  recoveryKitStatus = () => this.call<RecoveryKitStatus>('GET', '/v1/recovery-kit');
  exportRecoveryKit = (passphrase: string) => this.call<{ file: string }>('POST', '/v1/recovery-kit', { passphrase });
  confirmRecoveryKit = (file: string, passphrase: string) => this.call<RecoveryKitStatus>('POST', '/v1/recovery-kit/confirm', { file, passphrase });
  serverHealth = () => this.call<ServerHealth>('GET', '/v1/server/health');
  serverStatus = () => this.call<ServerStatus>('GET', '/v1/server/status');
  checkNewestBackup = () => this.call<ServerStatus>('POST', '/v1/server/backups/check');
  releaseOutbound = () => this.call<ServerStatus>('POST', '/v1/server/outbound/release');
  backupDestinations = () => this.call<{ destinations: BackupDestination[] }>('GET', '/v1/server/backup-destinations');
  addBackupDestination = (r: BackupDestinationInput) => this.call<BackupDestination>('POST', '/v1/server/backup-destinations', r);
  changeBackupDestination = (id: string, r: BackupDestinationInput) => this.call<BackupDestination>('PATCH', `/v1/server/backup-destinations/${encodeURIComponent(id)}`, r);
  deleteBackupDestination = (id: string) => this.call<void>('DELETE', `/v1/server/backup-destinations/${encodeURIComponent(id)}`);
  runBackupDestination = (id: string) => this.call<BackupDestination>('POST', `/v1/server/backup-destinations/${encodeURIComponent(id)}/run`);
  login = (r: LoginRequest) => this.call<LoginResponse>('POST', '/v1/session', r);
  me = () => this.call<Me>('GET', '/v1/me');
  groups = () => this.call<GroupList>('GET', '/v1/groups');
  createGroup = (name: string, displayName: string) => this.call<GroupMembership>('POST', '/v1/groups', { name, displayName });
  unread = () => this.call<UnreadCounts>('GET', '/v1/unread');
  openGroup = (groupId: string) => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/open`);
  groupChanges = (groupId: string, after: number) => this.call<ChangeList>('GET', `/v1/groups/${encodeURIComponent(groupId)}/changes?after=${after}`);
  /** My saved Home for one surface and mode, or null when none was ever saved. */
  async getHome(groupId: string, surface: string, mode: string): Promise<HomeLayout | null> {
    try {
      return await this.call<HomeLayout>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home?surface=${surface}&mode=${mode}`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  }
  homeBadges = (groupId: string) => this.call<HomeBadges>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home/badges`);
  homeTemplates = (groupId: string) => this.call<components['schemas']['HomeShareList']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home/templates`);
  saveHomeTemplate = (groupId: string, name: string, pkg: components['schemas']['HomeLayoutPackage']) => this.call<components['schemas']['HomeShareSummary']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/home/templates`, { name, package: pkg });
  homeTemplate = (groupId: string, id: string) => this.call<components['schemas']['HomeSharePackage']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home/templates/${encodeURIComponent(id)}`);
  deleteHomeTemplate = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/home/templates/${encodeURIComponent(id)}`);
  homeOffers = (groupId: string, box: 'in' | 'out') => this.call<components['schemas']['HomeShareList']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home/offers?box=${box}`);
  offerHomeLayout = (groupId: string, to: string, name: string, pkg: components['schemas']['HomeLayoutPackage']) => this.call<components['schemas']['HomeShareSummary']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/home/offers`, { to, name, package: pkg });
  homeOffer = (groupId: string, id: string) => this.call<components['schemas']['HomeSharePackage']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home/offers/${encodeURIComponent(id)}`);
  answerHomeOffer = (groupId: string, id: string, action: 'accept' | 'decline' | 'withdraw') => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/home/offers/${encodeURIComponent(id)}/answer`, { action });
  homeStarters = (groupId: string) => this.call<HomeStarters>('GET', `/v1/groups/${encodeURIComponent(groupId)}/home/starters`);
  putHome = (groupId: string, surface: string, mode: string, body: { baseVersion: number; columns: number; pageRows: number; items: HomeItem[]; pageNames?: string[]; pageRules?: HomePageRules }) =>
    this.call<HomeLayout>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/home?surface=${surface}&mode=${mode}`, body);
  calendars = (groupId: string) => this.call<{ calendars: Calendar[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendars`);
  createCalendar = (groupId: string, body: components['schemas']['CreateCalendarRequest']) => this.call<Calendar>('POST', `/v1/groups/${encodeURIComponent(groupId)}/calendars`, body);
  calendarOccurrences = (groupId: string, from: string, to: string) =>
    this.call<{ occurrences: CalendarOccurrence[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendar/occurrences?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  calendarSharing = (groupId: string, calendarId: string) => this.call<{ rules: CalendarShareRule[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendars/${encodeURIComponent(calendarId)}/sharing`);
  setCalendarSharing = (groupId: string, calendarId: string, rules: CalendarShareRule[], changeId: string) =>
    this.call<Calendar>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/calendars/${encodeURIComponent(calendarId)}/sharing`, { rules, changeId });
  eventRides = (groupId: string, eventId: string) => this.call<CalendarRides>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/rides`);
  changeRide = (groupId: string, eventId: string, body: { leg: 'dropoff' | 'pickup'; action: 'offer' | 'ask' | 'swap' | 'accept' | 'decline' | 'step_down'; occurrence?: string; member?: string }) =>
    this.call<CalendarRide>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/rides`, body);
  eventProposals = (groupId: string, eventId: string) => this.call<components['schemas']['CalendarProposalList']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/proposals`);
  proposeEventTime = (groupId: string, eventId: string, body: components['schemas']['CreateCalendarProposalRequest']) =>
    this.call<components['schemas']['CalendarProposal']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/proposals`, body);
  voteOnProposal = (groupId: string, proposalId: string, vote: 'yes' | 'no') =>
    this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/proposals/${encodeURIComponent(proposalId)}/vote`, { vote });
  withdrawProposal = (groupId: string, proposalId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/proposals/${encodeURIComponent(proposalId)}`);
  applyProposal = (groupId: string, proposalId: string, body: components['schemas']['ApplyCalendarProposalRequest']) =>
    this.call<components['schemas']['CalendarEvent']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/proposals/${encodeURIComponent(proposalId)}/apply`, body);
  eventLeaveBy = (groupId: string, eventId: string) => this.call<components['schemas']['CalendarLeaveBy']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/leave-by`);
  setEventLeaveBy = (groupId: string, eventId: string, body: components['schemas']['SetCalendarLeaveByRequest']) =>
    this.call<components['schemas']['CalendarLeaveBy']>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/leave-by`, body);
  clearEventLeaveBy = (groupId: string, eventId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/leave-by`);
  eventRsvpBy = (groupId: string, eventId: string) => this.call<{ dueAt?: string }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/rsvp-by`);
  setEventRsvpBy = (groupId: string, eventId: string, dueAt: string | null) =>
    this.call<{ dueAt?: string }>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/rsvp-by`, dueAt ? { dueAt } : {});
  eventInvites = (groupId: string, eventId: string) => this.call<{ invites: CalendarInvite[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/invites`);
  setEventInvites = (groupId: string, eventId: string, invites: { member: string; required: boolean }[]) =>
    this.call<{ invites: CalendarInvite[] }>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/invites`, { invites });
  answerInvite = (groupId: string, eventId: string, body: { response: CalendarInvite['response']; guests?: number; occurrence?: string }) =>
    this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/rsvp`, body);
  calendarInvitations = (groupId: string) => this.call<{ invitations: CalendarInvitation[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendar/invitations`);
  eventIcs = (groupId: string, eventId: string) => this.fetchText(`/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/ics`);
  calendarIcs = (groupId: string, calendarId: string) => this.fetchText(`/v1/groups/${encodeURIComponent(groupId)}/calendars/${encodeURIComponent(calendarId)}/ics`);
  deleteCalendar = (groupId: string, calendarId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/calendars/${encodeURIComponent(calendarId)}`);
  heldReminders = (groupId: string, eventId: string) => this.call<{ days: string[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/held-reminders`);
  guestLinks = (groupId: string, eventId: string) => this.call<{ links: GuestLink[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/guests`);
  createGuestLink = (groupId: string, eventId: string, body: { label: string; days: number; showNotes?: boolean; showPlace?: boolean; extraMax?: number; ask?: string }) =>
    this.call<{ link: GuestLink; path: string }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/guests`, body);
  revokeGuestLink = (groupId: string, eventId: string, linkId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/guests/${encodeURIComponent(linkId)}`);
  guestPage = (secret: string) => this.call<GuestPage>('GET', `/v1/guest/${encodeURIComponent(secret)}`);
  answerGuest = (secret: string, body: { response: 'attending' | 'not_attending' | 'maybe'; extra?: number; answer?: string }) =>
    this.call<GuestPage>('PUT', `/v1/guest/${encodeURIComponent(secret)}/rsvp`, body);
  appPasswords = () => this.call<{ appPasswords: AppPassword[] }>('GET', '/v1/app-passwords');
  createAppPassword = (name: string) => this.call<{ appPassword: AppPassword; secret: string; username: string; davPath: string }>('POST', '/v1/app-passwords', { name });
  revokeAppPassword = (id: string) => this.call<void>('DELETE', `/v1/app-passwords/${encodeURIComponent(id)}`);
  followCalendar = (groupId: string, body: { name: string; url: string; zone?: string; color?: string; changeId: string }) =>
    this.call<{ calendar: Calendar; source: CalendarSource }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/calendar/sources`, body);
  calendarSource = (groupId: string, calendarId: string) => this.call<CalendarSource>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendars/${encodeURIComponent(calendarId)}/source`);
  refreshCalendarSource = (groupId: string, calendarId: string) => this.call<CalendarSource>('POST', `/v1/groups/${encodeURIComponent(groupId)}/calendars/${encodeURIComponent(calendarId)}/source`);
  calendarFeeds = (groupId: string) => this.call<{ feeds: CalendarFeed[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendar/feeds`);
  createCalendarFeed = (groupId: string, name: string, calendarId?: string) =>
    this.call<{ feed: CalendarFeed; path: string }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/calendar/feeds`, { name, ...(calendarId ? { calendarId } : {}) });
  revokeCalendarFeed = (groupId: string, feedId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/calendar/feeds/${encodeURIComponent(feedId)}`);
  calendarLayers = (groupId: string) => this.call<{ hidden: string[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendar/layers`);
  setCalendarLayers = (groupId: string, hidden: string[]) => this.call<{ hidden: string[] }>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/calendar/layers`, { hidden });
  calendarEvent = (groupId: string, eventId: string) => this.call<CalendarEvent>('GET', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}`);
  createCalendarEvent = (groupId: string, body: CreateCalendarEventRequest) => this.call<CalendarEvent>('POST', `/v1/groups/${encodeURIComponent(groupId)}/events`, body);
  editCalendarEvent = (groupId: string, eventId: string, body: EditCalendarEventRequest) => this.call<CalendarEventEdit>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}`, body);
  previewCalendarEventEdit = (groupId: string, eventId: string, body: EditCalendarEventRequest) => this.call<{ dropped: string[] }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}/impact`, body);
  deleteCalendarEvent = (groupId: string, eventId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/events/${encodeURIComponent(eventId)}`);
  feedPosts = (groupId: string, before?: string, limit?: number) => {
    const q = new URLSearchParams();
    if (before) q.set('before', before);
    if (limit) q.set('limit', String(limit));
    const qs = q.toString();
    return this.call<{ posts: FeedPost[]; canPost: boolean; canInteract: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts${qs ? `?${qs}` : ''}`);
  };
  feedSettings = (groupId: string) => this.call<components['schemas']['FeedSettings']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/feed/settings`);
  setFeedSettings = (groupId: string, activityDays: number, kindDays?: Record<string, number>) => this.call<components['schemas']['FeedSettings']>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/feed/settings`, { activityDays, ...(kindDays ? { kindDays } : {}) });
  feedMemories = (groupId: string, date: string, zone: string) => this.call<FeedMemories>('GET', `/v1/groups/${encodeURIComponent(groupId)}/feed/memories?date=${encodeURIComponent(date)}&zone=${encodeURIComponent(zone)}`);
  feedMemorySettings = (groupId: string) => this.call<FeedMemorySettings>('GET', `/v1/groups/${encodeURIComponent(groupId)}/feed/memories/settings`);
  setFeedMemorySettings = (groupId: string, s: FeedMemorySettings) => this.call<FeedMemorySettings>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/feed/memories/settings`, s);
  kudos = (groupId: string) => this.call<{ kudos: Kudos[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/kudos`);
  kudosWaiting = (groupId: string) => this.call<{ kudos: Kudos[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/kudos/waiting`);
  giveKudos = (groupId: string, body: { toMemberId: string; note: string; stars: number; private: boolean; changeId: string }) => this.call<Kudos>('POST', `/v1/groups/${encodeURIComponent(groupId)}/kudos`, body);
  decideKudos = (groupId: string, id: string, verb: 'approve' | 'decline') => this.call<Kudos>('POST', `/v1/groups/${encodeURIComponent(groupId)}/kudos/${encodeURIComponent(id)}/${verb}`);
  reverseKudos = (groupId: string, id: string, reason: string) => this.call<Kudos>('POST', `/v1/groups/${encodeURIComponent(groupId)}/kudos/${encodeURIComponent(id)}/reverse`, { reason });
  feedActivity = (groupId: string, before?: number, limit?: number) => {
    const q = new URLSearchParams();
    if (before) q.set('before', String(before));
    if (limit) q.set('limit', String(limit));
    const qs = q.toString();
    return this.call<{ items: FeedActivity[]; next?: number }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/feed/activity${qs ? `?${qs}` : ''}`);
  };
  feedComments = (groupId: string, postId: string) => this.call<{ comments: FeedComment[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts/${encodeURIComponent(postId)}/comments`);
  createFeedComment = (groupId: string, postId: string, body: components['schemas']['CreateFeedCommentRequest']) => this.call<FeedComment>('POST', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts/${encodeURIComponent(postId)}/comments`, body);
  deleteFeedComment = (groupId: string, commentId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/feed/comments/${encodeURIComponent(commentId)}`);
  addFeedReaction = (groupId: string, postId: string, kind: FeedReactionKind) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts/${encodeURIComponent(postId)}/reactions/${kind}`);
  removeFeedReaction = (groupId: string, postId: string, kind: FeedReactionKind) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts/${encodeURIComponent(postId)}/reactions/${kind}`);
  createFeedPost = (groupId: string, body: components['schemas']['CreateFeedPostRequest']) => this.call<FeedPost>('POST', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts`, body);
  deleteFeedPost = (groupId: string, postId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/feed/posts/${encodeURIComponent(postId)}`);
  boards = (groupId: string) => this.call<{ boards: Board[]; canMakeShared: boolean; canMakePrivate: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/boards`);
  createBoard = (groupId: string, body: components['schemas']['CreateBoardRequest']) => this.call<Board>('POST', `/v1/groups/${encodeURIComponent(groupId)}/boards`, body);
  deleteBoard = (groupId: string, boardId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/boards/${encodeURIComponent(boardId)}`);
  boardNotices = (groupId: string, boardId: string) => this.call<{ notices: BoardNotice[]; canInteract: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/boards/${encodeURIComponent(boardId)}/notices`);
  boardArchive = (groupId: string, boardId: string) => this.call<{ notices: BoardNotice[]; canInteract: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/boards/${encodeURIComponent(boardId)}/notices/archive`);
  acknowledgeBoardNotice = (groupId: string, noticeId: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/notices/${encodeURIComponent(noticeId)}/acknowledge`);
  boardTakenDown = (groupId: string, boardId: string) => this.call<{ notices: BoardNotice[]; canInteract: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/boards/${encodeURIComponent(boardId)}/notices/taken-down`);
  putBackBoardNotice = (groupId: string, noticeId: string) => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/notices/${encodeURIComponent(noticeId)}/restore`);
  createBoardNotice = (groupId: string, boardId: string, body: components['schemas']['CreateBoardNoticeRequest']) =>
    this.call<BoardNotice>('POST', `/v1/groups/${encodeURIComponent(groupId)}/boards/${encodeURIComponent(boardId)}/notices`, body);
  deleteBoardNotice = (groupId: string, noticeId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/notices/${encodeURIComponent(noticeId)}`);
  polls = (groupId: string, hostId: string, hostKind?: string) =>
    this.call<{ polls: Poll[]; canMake: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/polls?hostId=${encodeURIComponent(hostId)}${hostKind ? `&hostKind=${encodeURIComponent(hostKind)}` : ''}`);
  createPoll = (groupId: string, body: components['schemas']['CreatePollRequest']) => this.call<Poll>('POST', `/v1/groups/${encodeURIComponent(groupId)}/polls`, body);
  votePoll = (groupId: string, pollId: string, choices: string[]) => this.call<Poll>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/polls/${encodeURIComponent(pollId)}/vote`, { choices });
  addPollOption = (groupId: string, pollId: string, text: string) =>
    this.call<Poll>('POST', `/v1/groups/${encodeURIComponent(groupId)}/polls/${encodeURIComponent(pollId)}/options`, { text, changeId: newChangeId() });
  closePoll = (groupId: string, pollId: string) => this.call<Poll>('POST', `/v1/groups/${encodeURIComponent(groupId)}/polls/${encodeURIComponent(pollId)}/close`, { changeId: newChangeId() });
  sendPollResult = (groupId: string, pollId: string, body: components['schemas']['SendPollRequest']) =>
    this.call<Poll>('POST', `/v1/groups/${encodeURIComponent(groupId)}/polls/${encodeURIComponent(pollId)}/send`, body);
  deletePoll = (groupId: string, pollId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/polls/${encodeURIComponent(pollId)}`);
  previewQuickAdd = (groupId: string, text: string, zone: string) => this.call<components['schemas']['QuickAddPreview']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/quickadd/preview`, { text, zone });
  search = (q: string, f: { modules?: string[]; kinds?: string[]; groups?: string[]; from?: string; to?: string } = {}) => {
    const p = new URLSearchParams({ q });
    for (const m of f.modules ?? []) p.append('module', m);
    for (const k of f.kinds ?? []) p.append('kind', k);
    for (const g of f.groups ?? []) p.append('group', g);
    if (f.from) p.set('from', f.from);
    if (f.to) p.set('to', f.to);
    return this.call<components['schemas']['SearchResult']>('GET', `/v1/search?${p}`);
  };
  searchModules = () => this.call<components['schemas']['SearchModuleList']>('GET', '/v1/search/modules');
  suggestSearch = (q: string) => this.call<components['schemas']['SearchSuggestions']>('GET', `/v1/search/suggest?q=${encodeURIComponent(q)}`);
  recentSearches = () => this.call<components['schemas']['SavedSearchList']>('GET', '/v1/search/recent');
  clearRecentSearches = () => this.call<void>('DELETE', '/v1/search/recent');
  savedSearches = () => this.call<components['schemas']['SavedSearchList']>('GET', '/v1/search/saved');
  saveSearch = (name: string, text: string, filters: components['schemas']['SearchFilters']) => this.call<components['schemas']['SavedSearch']>('POST', '/v1/search/saved', { name, text, filters });
  forgetSearch = (id: string) => this.call<void>('DELETE', `/v1/search/saved/${encodeURIComponent(id)}`);
  members = (groupId: string) => this.call<{ members: Member[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/members`);
  async getMemberHome(groupId: string, membershipId: string, surface: string, mode: string): Promise<HomeLayout | null> {
    try {
      return await this.call<HomeLayout>('GET', `/v1/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(membershipId)}/home?surface=${surface}&mode=${mode}`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  }
  putMemberHome = (groupId: string, membershipId: string, surface: string, mode: string, body: { baseVersion: number; columns: number; pageRows: number; items: HomeItem[]; locked: boolean }) =>
    this.call<HomeLayout>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(membershipId)}/home?surface=${surface}&mode=${mode}`, body);
  tasks = (groupId: string, tab: TaskTab) => this.call<{ tasks: Task[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/tasks?tab=${tab}`);
  checklistTemplates = (groupId: string) => this.call<{ templates: ChecklistTemplate[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/checklist-templates`);
  saveChecklistTemplate = (groupId: string, id: string | null, body: components['schemas']['ChecklistTemplateRequest']) =>
    id
      ? this.call<ChecklistTemplate>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/checklist-templates/${encodeURIComponent(id)}`, body)
      : this.call<ChecklistTemplate>('POST', `/v1/groups/${encodeURIComponent(groupId)}/checklist-templates`, body);
  retireChecklistTemplate = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/checklist-templates/${encodeURIComponent(id)}`);
  offerChecklistTemplates = (groupId: string, matches: ChecklistTemplateLink[]) =>
    this.call<{ templates: ChecklistTemplate[] }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/checklist-template-offers`, { matches });
  acceptChecklistTemplate = (groupId: string, id: string, body: components['schemas']['AcceptChecklistTemplateRequest']) =>
    this.call<Task>('POST', `/v1/groups/${encodeURIComponent(groupId)}/checklist-templates/${encodeURIComponent(id)}/accept`, body);
  createTask = (groupId: string, body: components['schemas']['CreateTaskRequest']) => this.call<Task>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks`, body);
  heldTaskReminders = (groupId: string, taskId: string) => this.call<{ due: string[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/held-reminders`);
  editTask = (groupId: string, taskId: string, body: components['schemas']['EditTaskRequest']) => this.call<Task>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}`, body);
  completeTask = (groupId: string, taskId: string, baseRevision: number, changeId: string) => this.call<Task>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/complete`, { baseRevision, changeId });
  reopenTask = (groupId: string, taskId: string, baseRevision: number, changeId: string) => this.call<Task>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/reopen`, { baseRevision, changeId });
  assignTask = (groupId: string, taskId: string, baseRevision: number, changeId: string, assignees: string[]) => this.call<Task>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/assignees`, { baseRevision, changeId, assignees });
  setTaskPrerequisites = (groupId: string, taskId: string, baseRevision: number, changeId: string, prerequisites: string[]) => this.call<Task>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/prerequisites`, { baseRevision, changeId, prerequisites });
  setTaskItem = (groupId: string, taskId: string, itemId: string, baseRevision: number, changeId: string, done: boolean) => this.call<Task>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/items/${encodeURIComponent(itemId)}`, { baseRevision, changeId, done });
  uncheckAllTaskItems = (groupId: string, taskId: string, baseRevision: number, changeId: string) => this.call<Task>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/uncheck-all`, { baseRevision, changeId });
  convertTask = (groupId: string, taskId: string, body: components['schemas']['ConvertTaskRequest']) => this.call<components['schemas']['ConvertTaskResult']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/convert`, body);
  taskVersions = (groupId: string, taskId: string) => this.call<components['schemas']['TaskVersionList']>('GET', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/versions`);
  restoreTaskVersion = (groupId: string, taskId: string, revision: number, changeId: string) => this.call<Task>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/versions/${revision}/restore`, { changeId });
  deleteTask = (groupId: string, taskId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}`);
  restoreTask = (groupId: string, taskId: string) => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/restore`);
  wakeSchedules = (groupId: string) => this.call<{ schedules: WakeSchedule[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/wake-schedules`);
  wakeNow = (groupId: string, scheduleId: string) => this.call<WakeState>('GET', `/v1/groups/${encodeURIComponent(groupId)}/wake-schedules/${encodeURIComponent(scheduleId)}/now`);
  profiles = (groupId: string) => this.call<{ profiles: Profile[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/profiles`);
  profile = (groupId: string, id: string) => this.call<ProfileDetail>('GET', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}`);
  createProfile = (groupId: string, body: components['schemas']['CreateProfileRequest']) => this.call<Profile>('POST', `/v1/groups/${encodeURIComponent(groupId)}/profiles`, body);
  editProfile = (groupId: string, id: string, body: components['schemas']['EditProfileRequest']) => this.call<Profile>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}`, body);
  deleteProfile = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}`);
  linkProfile = (groupId: string, id: string, baseRevision: number, member: string, changeId: string) => this.call<Profile>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}/link`, { baseRevision, member, changeId });
  agentCredentials = (groupId: string) => this.call<{ credentials: AgentCredential[]; scopes: AgentScope[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials`);
  createAgentCredential = (groupId: string, body: components['schemas']['CreateAgentCredentialRequest']) => this.call<{ credential: AgentCredential; secret: string }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials`, body);
  agentCredentialAction = (groupId: string, id: string, action: 'suspend' | 'resume' | 'revoke') => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(id)}/${action}`);
  rotateAgentCredential = (groupId: string, id: string) => this.call<{ secret: string }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(id)}/rotate`);
  reminderSnoozes = (groupId: string) => this.call<{ snoozes: ReminderSnooze[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/snoozes`);
  snoozeReminder = (groupId: string, recordRef: string, until: string, placeId?: string) => this.call<ReminderSnooze>('POST', `/v1/groups/${encodeURIComponent(groupId)}/snoozes`, placeId ? { recordRef, until, placeId } : { recordRef, until });
  cancelSnooze = (groupId: string, snoozeId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/snoozes/${encodeURIComponent(snoozeId)}`);
  serverAudit = () => this.call<AuditLog>('GET', '/v1/server/audit');
  webhooks = (groupId: string, credentialId: string) => this.call<{ webhooks: Webhook[]; kinds: string[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(credentialId)}/webhooks`);
  createWebhook = (groupId: string, credentialId: string, url: string, kinds: string[]) => this.call<{ webhook: Webhook; secret: string }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(credentialId)}/webhooks`, { url, kinds });
  deleteWebhook = (groupId: string, credentialId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(credentialId)}/webhooks/${encodeURIComponent(id)}`);
  resumeWebhook = (groupId: string, credentialId: string, id: string) => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(credentialId)}/webhooks/${encodeURIComponent(id)}/resume`);
  testWebhook = (groupId: string, credentialId: string, id: string) => this.call<{ result: string }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/agent-credentials/${encodeURIComponent(credentialId)}/webhooks/${encodeURIComponent(id)}/test`);
  webhookHosts = () => this.call<{ hosts: string[] }>('GET', '/v1/server/webhook-hosts');
  allowWebhookHost = (host: string) => this.call<{ hosts: string[] }>('POST', '/v1/server/webhook-hosts', { host });
  removeWebhookHost = (host: string) => this.call<{ hosts: string[] }>('DELETE', `/v1/server/webhook-hosts/${encodeURIComponent(host)}`);
  mySettings = (groupId: string) => this.call<{ settings: MySetting[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/me/settings`);
  pushKey = () => this.call<components['schemas']['PushKey']>('GET', '/v1/push/key');
  subscribePush = (body: components['schemas']['PushSubscription']) => this.call<void>('PUT', '/v1/push/subscription', body);
  unsubscribePush = () => this.call<void>('DELETE', '/v1/push/subscription');
  setMySetting = (groupId: string, key: string, value: boolean | string | number) => this.call<MySetting>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/me/settings/${encodeURIComponent(key)}`, { value });
  resetMySetting = (groupId: string, key: string) => this.call<MySetting>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/me/settings/${encodeURIComponent(key)}`);
  profileVaccines = (groupId: string, id: string) => this.call<{ vaccines: ProfileVaccine[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}/vaccines`);
  addProfileVaccine = (groupId: string, id: string, body: components['schemas']['CreateProfileVaccineRequest']) => this.call<ProfileVaccine>('POST', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}/vaccines`, body);
  editProfileVaccine = (groupId: string, vaccineId: string, body: components['schemas']['EditProfileVaccineRequest']) => this.call<ProfileVaccine>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/profile-vaccines/${encodeURIComponent(vaccineId)}`, body);
  removeProfileVaccine = (groupId: string, vaccineId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/profile-vaccines/${encodeURIComponent(vaccineId)}`);
  addProfileSection = (groupId: string, id: string, body: components['schemas']['CreateProfileSectionRequest']) => this.call<ProfileSection>('POST', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(id)}/sections`, body);
  editProfileSection = (groupId: string, sectionId: string, body: components['schemas']['EditProfileSectionRequest']) => this.call<ProfileSection>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/profile-sections/${encodeURIComponent(sectionId)}`, body);
  deleteProfileSection = (groupId: string, sectionId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/profile-sections/${encodeURIComponent(sectionId)}`);
  setProfileSectionAudience = (groupId: string, sectionId: string, audience: components['schemas']['TaskAudience']) => this.call<ProfileSection>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/profile-sections/${encodeURIComponent(sectionId)}/audience`, { audience });
  careCards = (groupId: string, profileId: string) => this.call<{ cards: CareCard[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/care-cards`);
  createCareCard = (groupId: string, profileId: string, body: components['schemas']['CreateCareCardRequest']) => this.call<components['schemas']['CreatedCareCard']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/care-cards`, body);
  previewCareCard = (groupId: string, cardId: string) => this.call<CareCardView>('GET', `/v1/groups/${encodeURIComponent(groupId)}/care-cards/${encodeURIComponent(cardId)}/preview`);
  careCardAccess = (groupId: string, cardId: string) => this.call<{ openings: string[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/care-cards/${encodeURIComponent(cardId)}/access`);
  revokeCareCard = (groupId: string, cardId: string) => this.call<CareCard>('POST', `/v1/groups/${encodeURIComponent(groupId)}/care-cards/${encodeURIComponent(cardId)}/revoke`);
  openCareCard = (secret: string) => this.call<CareCardView>('POST', '/v1/care-cards/open', { secret });
  maintenanceDue = (groupId: string) => this.call<{ items: MaintenanceDueItem[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/due`);
  maintenanceAssets = (groupId: string) => this.call<{ assets: MaintenanceAsset[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets`);
  createMaintenanceAsset = (groupId: string, body: CreateMaintenanceAssetRequest) => this.call<MaintenanceAsset>('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets`, body);
  maintenanceAsset = (groupId: string, id: string) => this.call<MaintenanceAssetDetail>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(id)}`);
  changeMaintenanceRule = (groupId: string, assetId: string, ruleId: string, body: ChangeMaintenanceRuleRequest) => this.call('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/rules/${encodeURIComponent(ruleId)}/change`, body);
  dietaryTags = (groupId: string, person: string) => this.call<{ tags: DietaryTag[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/dietary-tags?person=${encodeURIComponent(person)}`);
  addDietaryTag = (groupId: string, body: { person: string; kind: DietaryTag['kind']; label: string; level: DietaryTag['level']; until?: string; source?: DietaryTag['source']; event?: string; guest?: string; changeId: string }) => this.call<DietaryTag>('POST', `/v1/groups/${encodeURIComponent(groupId)}/dietary-tags`, body);
  removeDietaryTag = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/dietary-tags/${encodeURIComponent(id)}`);
  meetings = (groupId: string) => this.call<{ meetings: Meeting[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/meetings`);
  createMeeting = (groupId: string, body: { title: string; scheduled?: string; items?: MeetingItemInput[]; changeId: string }) => this.call<Meeting>('POST', `/v1/groups/${encodeURIComponent(groupId)}/meetings`, body);
  updateMeeting = (groupId: string, id: string, body: { baseRevision: number; title?: string; scheduled?: string; minutes?: string; chair?: string; items?: MeetingItemInput[]; changeId: string }) => this.call<Meeting>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}`, body);
  meetingSettings = (groupId: string) => this.call<MeetingSettings>('GET', `/v1/groups/${encodeURIComponent(groupId)}/meetings/settings`);
  saveMeetingSettings = (groupId: string, body: { baseRevision: number; chairChore?: string; standing: MeetingStanding[]; changeId: string }) => this.call<MeetingSettings>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/meetings/settings`, body);
  nextMeeting = (groupId: string) => this.call<NextMeeting>('GET', `/v1/groups/${encodeURIComponent(groupId)}/meetings/next`);
  awardMeetingStars = (groupId: string, id: string, body: { member: string; amount: number; reason: string; changeId: string }) => this.call<Meeting>('POST', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}/stars`, body);
  startMeeting = (groupId: string, id: string, changeId: string) => this.call<Meeting>('POST', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}/start`, { changeId });
  volunteerForJob = (groupId: string, id: string, jobId: string, take: boolean, changeId: string) => this.call<Meeting>('POST', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}/jobs/${encodeURIComponent(jobId)}/volunteer`, { take, changeId });
  previewMeetingEnd = (groupId: string, id: string) => this.call<MeetingPreview>('GET', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}/preview`);
  endMeeting = (groupId: string, id: string, accept: string[], changeId: string) => this.call<Meeting>('POST', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}/end`, { accept, changeId });
  deleteMeeting = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/meetings/${encodeURIComponent(id)}`);
  createMaintenanceRule = (groupId: string, assetId: string, body: CreateMaintenanceRuleRequest) => this.call('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/rules`, body);
  addMaintenanceReading = (groupId: string, assetId: string, body: AddMaintenanceReadingRequest) => this.call('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/readings`, body);
  logMaintenanceService = (groupId: string, assetId: string, body: LogMaintenanceServiceRequest) => this.call('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/services`, body);
  homeFeatures = (groupId: string, assetId: string) => this.call<HomeFeatureList>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/home-features`);
  setHomeFeature = (groupId: string, assetId: string, featureId: string, ticked: boolean, changeId: string) => this.call<HomeFeatureList>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/home-features/${encodeURIComponent(featureId)}`, { ticked, changeId });
  binDays = (groupId: string, assetId: string) => this.call<{ binDays: BinDay[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/bin-days`);
  addBinDay = (groupId: string, assetId: string, body: { name: string; start: string; everyWeeks: number; calendar: string; zone: string; reminderMinutes: number; changeId: string }) => this.call<BinDay>('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/bin-days`, body);
  retireBinDay = (groupId: string, assetId: string, id: string, baseRevision: number, changeId: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/bin-days/${encodeURIComponent(id)}/retire`, { baseRevision, changeId });
  removeFillUp = (groupId: string, assetId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/fuel/${encodeURIComponent(id)}`);
  setProfilePhoto = (groupId: string, profileId: string, baseRevision: number, blobId: string, changeId: string) => this.call<Profile>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/photo`, { baseRevision, blobId, changeId });
  fuelLog = (groupId: string, assetId: string) => this.call<FuelLog>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/fuel`);
  logFillUp = (groupId: string, assetId: string, body: LogFillUpRequest) => this.call<components['schemas']['FillUp']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/fuel`, body);
  vehicleCard = (groupId: string, assetId: string) => this.call<VehicleCard>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/card`);
  saveVehicleCard = (groupId: string, assetId: string, baseRevision: number, fields: VehicleCardField[], changeId: string) => this.call<VehicleCard>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/card`, { baseRevision, fields, changeId });
  maintenanceDocuments = (groupId: string, assetId: string, q = '') => this.call<{ documents: MaintenanceDocument[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/documents${q ? `?q=${encodeURIComponent(q)}` : ''}`);
  maintenanceLibrary = (groupId: string, q = '') => this.call<{ documents: MaintenanceDocument[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/documents${q ? `?q=${encodeURIComponent(q)}` : ''}`);
  editMaintenanceAsset = (groupId: string, assetId: string, body: EditMaintenanceAssetRequest) => this.call<MaintenanceAsset>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}`, body);
  addMaintenanceDocument = (groupId: string, assetId: string, body: AddMaintenanceDocumentRequest) => this.call<MaintenanceDocument>('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/documents`, body);
  removeMaintenanceDocument = (groupId: string, assetId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/documents/${encodeURIComponent(id)}`);
  /** Stores a file for the group and returns its id, to attach to a record. */
  async uploadBlob(groupId: string, purpose: string, file: File): Promise<{ id: string }> {
    const t = this.token();
    const headers: Record<string, string> = { Accept: 'application/json', 'Content-Type': 'application/octet-stream' };
    if (t) headers['Authorization'] = `Bearer ${t}`;
    let res: Response;
    try {
      res = await this.fetcher(`/v1/groups/${encodeURIComponent(groupId)}/blobs?purpose=${encodeURIComponent(purpose)}&name=${encodeURIComponent(file.name)}`, { method: 'POST', headers, body: file });
    } catch {
      throw new ApiError('Cannot reach the server. Check the connection and try again.', 0);
    }
    const data = (await res.json().catch(() => null)) as { id?: string; error?: string } | null;
    if (!res.ok || !data?.id) throw new ApiError(data?.error ?? 'Could not store the file.', res.status, data);
    return { id: data.id };
  }
  private dp = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/day-profiles`;
  dayKinds = (groupId: string) => this.call<DayProfileList>('GET', `${this.dp(groupId)}/kinds`);
  makeDayKind = (groupId: string, b: { name: string; color: string; icon?: string; handover?: boolean }) => this.call<components['schemas']['DayProfile']>('POST', `${this.dp(groupId)}/kinds`, b);
  saveDayKind = (groupId: string, id: string, b: { name: string; color: string; icon?: string; handover?: boolean; packing?: string }) => this.call<components['schemas']['DayProfile']>('PUT', `${this.dp(groupId)}/kinds/${encodeURIComponent(id)}`, b);
  retireDayKind = (groupId: string, id: string) => this.call<void>('DELETE', `${this.dp(groupId)}/kinds/${encodeURIComponent(id)}`);
  dayAssignments = (groupId: string, subject: string) => this.call<DayAssignments>('GET', `${this.dp(groupId)}/assignments?subject=${encodeURIComponent(subject)}`);
  addDayRule = (groupId: string, b: DayRuleRequest) => this.call<components['schemas']['DayRule']>('POST', `${this.dp(groupId)}/rules`, b);
  importSchoolCalendar = (groupId: string, b: { subject: string; kindId: string; ics: string; zone?: string; apply?: boolean }) => this.call<components['schemas']['SchoolImportResult']>('POST', `${this.dp(groupId)}/school-import`, b);
  addDayOverride = (groupId: string, b: DayOverrideRequest) => this.call<components['schemas']['DayOverride']>('POST', `${this.dp(groupId)}/overrides`, b);
  removeDayAssignment = (groupId: string, id: string) => this.call<void>('DELETE', `${this.dp(groupId)}/assignments/${encodeURIComponent(id)}`);
  dayProfileDays = (groupId: string, subject: string, from: string, days = 14) => this.call<{ days: DayResolution[] }>('GET', `${this.dp(groupId)}/days?subject=${encodeURIComponent(subject)}&from=${from}&days=${days}`);
  previewDayChange = (groupId: string, b: { subject?: string; from?: string; days?: number; group?: boolean; rule?: DayRuleRequest; override?: DayOverrideRequest }) => this.call<DayPreview>('POST', `${this.dp(groupId)}/preview`, b);
  previewExport = (groupId: string, r: ExportRequest) => this.call<ExportPreview>('POST', `/v1/groups/${encodeURIComponent(groupId)}/exports/preview`, r);
  /** Makes Export My Data as a zip, to save. */
  async makeExport(groupId: string, r: ExportRequest): Promise<{ blob: Blob; notIncluded: number }> {
    const t = this.token();
    let res: Response;
    try {
      res = await this.fetcher(`/v1/groups/${encodeURIComponent(groupId)}/exports`, { method: 'POST', headers: { 'Content-Type': 'application/json', ...(t ? { Authorization: `Bearer ${t}` } : {}) }, body: JSON.stringify(r) });
    } catch {
      throw new ApiError('Cannot reach the server. Check the connection and try again.', 0);
    }
    if (!res.ok) {
      const data = (await res.json().catch(() => null)) as { error?: string } | null;
      throw new ApiError(data?.error ?? 'Could not make the export.', res.status, data);
    }
    return { blob: await res.blob(), notIncluded: Number(res.headers.get('X-Export-Not-Included') ?? 0) };
  }
  /** Fetches a stored file with the person's sign-in, to open or save it. */
  async downloadBlob(groupId: string, blobId: string): Promise<Blob> {
    const t = this.token();
    const res = await this.fetcher(`/v1/groups/${encodeURIComponent(groupId)}/blobs/${encodeURIComponent(blobId)}`, { headers: t ? { Authorization: `Bearer ${t}` } : {} });
    if (!res.ok) throw new ApiError('Could not open the file.', res.status);
    return res.blob();
  }
  cameras = (groupId: string) => this.call<{ cameras: Camera[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/cameras`);
  addCamera = (groupId: string, r: AddCameraRequest) => this.call<Camera>('POST', `/v1/groups/${encodeURIComponent(groupId)}/cameras`, r);
  deleteCamera = (groupId: string, cameraId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}`);
  cameraFrigate = (groupId: string) => this.call<CameraFrigate>('GET', `/v1/groups/${encodeURIComponent(groupId)}/cameras/frigate`);
  setCameraFrigate = (groupId: string, r: SetFrigateRequest) => this.call<CameraFrigate>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/cameras/frigate`, r);
  removeCameraFrigate = (groupId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/cameras/frigate`);
  matchFrigateCamera = (groupId: string, cameraId: string, name: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/frigate`, { name });
  cameraAlerts = (groupId: string) => this.call<CameraAlertPrefs>('GET', `/v1/groups/${encodeURIComponent(groupId)}/cameras/alerts`);
  setCameraAlerts = (groupId: string, r: CameraAlertPrefs) => this.call<CameraAlertPrefs>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/cameras/alerts`, r);
  cameraViewers = (groupId: string, cameraId: string) => this.call<{ viewers: CameraViewer[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/viewers`);
  grantCameraView = (groupId: string, cameraId: string, membershipId: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/viewers/${encodeURIComponent(membershipId)}`);
  revokeCameraView = (groupId: string, cameraId: string, membershipId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/viewers/${encodeURIComponent(membershipId)}`);
  cameraDisplays = (groupId: string, cameraId: string) => this.call<{ displayIds: string[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/displays`);
  grantCameraDisplay = (groupId: string, cameraId: string, displayId: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/displays/${encodeURIComponent(displayId)}`);
  revokeCameraDisplay = (groupId: string, cameraId: string, displayId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/displays/${encodeURIComponent(displayId)}`);
  /** One picture from a camera, read just now. It is shown and dropped, never kept. */
  async cameraSnapshot(groupId: string, cameraId: string): Promise<Blob> {
    const t = this.token();
    let res: Response;
    try {
      res = await this.fetcher(`/v1/groups/${encodeURIComponent(groupId)}/cameras/${encodeURIComponent(cameraId)}/snapshot`, { headers: t ? { Authorization: `Bearer ${t}` } : {}, cache: 'no-store' });
    } catch {
      throw new ApiError('Cannot reach the server. Check the connection and try again.', 0);
    }
    if (!res.ok) {
      const data = (await res.json().catch(() => null)) as { error?: string } | null;
      throw new ApiError(data?.error ?? 'Could not get a picture from this camera.', res.status, data);
    }
    return res.blob();
  }
  albums = (groupId: string) => this.call<{ albums: Album[]; canMakeShared: boolean; canMakePrivate: boolean }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/albums`);
  createAlbum = (groupId: string, name: string, shared: boolean, changeId: string) => this.call<Album>('POST', `/v1/groups/${encodeURIComponent(groupId)}/albums`, { name, changeId, ...(shared ? { audience: { kind: 'everyone' } } : {}) });
  deleteAlbum = (groupId: string, albumId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/albums/${encodeURIComponent(albumId)}`);
  albumPhotos = (groupId: string, albumId: string) => this.call<{ photos: AlbumPhoto[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/albums/${encodeURIComponent(albumId)}/photos`);
  addAlbumPhoto = (groupId: string, albumId: string, fileId: string, caption: string, changeId: string) => this.call<AlbumPhoto>('POST', `/v1/groups/${encodeURIComponent(groupId)}/albums/${encodeURIComponent(albumId)}/photos`, { fileId, caption, changeId });
  screenPin = (groupId: string) => this.call<{ set: boolean; style?: 'digits' | 'pictures' }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/shared-screen-pin`);
  setScreenPin = (groupId: string, pin: string, style: 'digits' | 'pictures' = 'digits') => this.call<{ set: boolean; style?: 'digits' | 'pictures' }>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/shared-screen-pin`, { pin, style });
  clearScreenPin = (groupId: string) => this.call<{ set: boolean }>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/shared-screen-pin`);
  immichSources = (groupId: string) => this.call<{ sources: ImmichSource[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/immich-sources`);
  addImmichSource = (groupId: string, name: string, link: string) => this.call<ImmichSource>('POST', `/v1/groups/${encodeURIComponent(groupId)}/immich-sources`, { name, link });
  deleteImmichSource = (groupId: string, sourceId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/immich-sources/${encodeURIComponent(sourceId)}`);
  outboundHosts = () => this.call<{ hosts: string[] }>('GET', '/v1/server/outbound-hosts');
  allowOutboundHost = (host: string) => this.call<{ hosts: string[] }>('POST', '/v1/server/outbound-hosts', { host });
  removeOutboundHost = (host: string) => this.call<{ hosts: string[] }>('DELETE', `/v1/server/outbound-hosts/${encodeURIComponent(host)}`);
  deleteAlbumPhoto = (groupId: string, photoId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/album-photos/${encodeURIComponent(photoId)}`);
  maintenanceRenewals = (groupId: string, assetId: string) => this.call<{ renewals: MaintenanceRenewal[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/renewals`);
  addMaintenanceRenewal = (groupId: string, assetId: string, body: { kind: MaintenanceRenewal['kind']; title: string; expires: string; changeId: string }) => this.call<MaintenanceRenewal>('POST', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/renewals`, body);
  renewMaintenanceRenewal = (groupId: string, assetId: string, id: string, baseRevision: number, expires: string, changeId: string) => this.call<MaintenanceRenewal>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/maintenance/assets/${encodeURIComponent(assetId)}/renewals/${encodeURIComponent(id)}/renew`, { baseRevision, expires, changeId });
  vault = (groupId: string) => this.call<VaultStatus>('GET', `/v1/groups/${encodeURIComponent(groupId)}/vault`);
  setVaultEditor = (groupId: string, membershipId: string) => this.call<VaultStatus>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/vault/editor`, { membershipId });
  resolveVaultReview = (groupId: string, id: string) => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/vault/reviews/${encodeURIComponent(id)}/resolve`);
  contacts = (groupId: string) => this.call<{ contacts: Contact[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/contacts`);
  setContactPhoto = (groupId: string, id: string, baseRevision: number, blobId: string, changeId: string) =>
    this.call<Contact>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/contacts/${encodeURIComponent(id)}/photo`, { baseRevision, blobId, changeId });
  createContact = (groupId: string, body: ContactRequest) => this.call<Contact>('POST', `/v1/groups/${encodeURIComponent(groupId)}/contacts`, body);
  editContact = (groupId: string, id: string, baseRevision: number, contact: ContactRequest) => this.call<Contact>('PATCH', `/v1/groups/${encodeURIComponent(groupId)}/contacts/${encodeURIComponent(id)}`, { baseRevision, contact });
  deleteContact = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/contacts/${encodeURIComponent(id)}`);
  setContactAudience = (groupId: string, id: string, audience: components['schemas']['TaskAudience']) => this.call<Contact>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/contacts/${encodeURIComponent(id)}/audience`, { audience });
  previewContactImport = (groupId: string, vcard: string) => this.call<{ items: ContactImportItem[] }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/contacts-import/preview`, { vcard });
  importContacts = (groupId: string, body: { vcard: string; picks: number[]; shared?: boolean; addDuplicates?: boolean; changeId: string }) => this.call<{ added: Contact[]; skipped: string[] }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/contacts-import`, body);
  /** The vCard text for one contact, for the person to save as a file. */
  async contactVcard(groupId: string, id: string, notes: boolean): Promise<string> {
    const t = this.token();
    const res = await this.fetcher(`/v1/groups/${encodeURIComponent(groupId)}/contacts/${encodeURIComponent(id)}/vcard${notes ? '?notes=true' : ''}`, { headers: t ? { Authorization: `Bearer ${t}` } : {} });
    if (!res.ok) throw new ApiError('Could not export this contact.', res.status);
    return res.text();
  }
  petCare = (groupId: string, profileId: string) => this.call<{ entries: PetCareEntry[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/care-log`);
  recordVetVisit = (groupId: string, profileId: string, body: components['schemas']['RecordVetVisitRequest']) => this.call<components['schemas']['VetVisitResult']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/vet-visits`, body);
  logPetCare = (groupId: string, profileId: string, body: components['schemas']['LogPetCareRequest']) => this.call<PetCareEntry>('POST', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/care-log`, body);
  setProfileMemorial = (groupId: string, profileId: string, baseRevision: number, memorial: boolean, changeId: string) => this.call<Profile>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/profiles/${encodeURIComponent(profileId)}/memorial`, { baseRevision, memorial, changeId });
  previewInvitation = (token: string) => this.call<InvitationPreview>('POST', '/v1/invitations/preview', { token });
  joinWithInvitation = (r: components['schemas']['JoinWithInvitationRequest']) => this.call<JoinResponse>('POST', '/v1/invitations/join', r);
  acceptInvitation = (token: string, displayName: string) => this.call<GroupMembership>('POST', '/v1/invitations/accept', { token, displayName });
  createInvitation = (groupId: string, opts: { preset?: string; needsApproval?: boolean } = {}) => this.call<Invitation>('POST', `/v1/groups/${encodeURIComponent(groupId)}/invitations`, opts);
  approveMember = (groupId: string, membershipId: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(membershipId)}/suspension`, { suspended: false, confirmed: true });
  removeMember = (groupId: string, membershipId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(membershipId)}`);
  invitations = (groupId: string) => this.call<{ invitations: InvitationStatus[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/invitations`);
  revokeInvitation = (invitationId: string) => this.call<void>('DELETE', `/v1/invitations/${encodeURIComponent(invitationId)}`);
  presets = (groupId: string) => this.call<{ presets: GroupPreset[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/presets`);
  setMemberPreset = (groupId: string, membershipId: string, preset: string) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(membershipId)}/preset`, { preset });
  // Chores (S14): occurrences, settings, approvals and trades.
  private chores = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/chores`;
  choreOccurrences = (groupId: string, tab: 'open' | 'done', mine = false) =>
    this.call<{ occurrences: ChoreOccurrence[] }>('GET', `${this.chores(groupId)}/occurrences?tab=${tab}${mine ? '&mine=true' : ''}`);
  completeChore = (groupId: string, occId: string, changeId: string, note?: string) =>
    this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/complete`, { changeId, note });
  undoChore = (groupId: string, occId: string) => this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/undo`);
  claimChore = (groupId: string, occId: string) => this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/claim`);
  releaseChore = (groupId: string, occId: string) => this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/release`);
  skipChore = (groupId: string, occId: string, reason: string) => this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/skip`, { reason });
  choreSettings = (groupId: string, taskId: string) => this.call<ChoreSettings>('GET', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/chore`);
  saveChoreSettings = (groupId: string, taskId: string, body: ChoreSettings) => this.call<ChoreSettings>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/chore`, body);
  pendingChoreCredits = (groupId: string) => this.call<{ credits: PendingChoreCredit[] }>('GET', `${this.chores(groupId)}/pending`);
  approveChoreCredit = (groupId: string, occId: string) => this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/approve`);
  declineChoreCredit = (groupId: string, occId: string, reason: string) => this.call<ChoreOccurrence>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/decline`, { reason });
  choreTrades = (groupId: string) => this.call<{ trades: ChoreTrade[] }>('GET', `${this.chores(groupId)}/trades`);
  offerChoreTrade = (groupId: string, occId: string, body: { recipient: string; amount?: number; note?: string; changeId: string }) =>
    this.call<ChoreTrade>('POST', `${this.chores(groupId)}/occurrences/${encodeURIComponent(occId)}/trade`, body);
  answerChoreTrade = (groupId: string, tradeId: string, action: 'accept' | 'decline' | 'withdraw' | 'approve', ) =>
    this.call<ChoreTrade>('POST', `${this.chores(groupId)}/trades/${encodeURIComponent(tradeId)}/${action}`);
  rejectChoreTrade = (groupId: string, tradeId: string, reason: string) => this.call<ChoreTrade>('POST', `${this.chores(groupId)}/trades/${encodeURIComponent(tradeId)}/reject`, { reason });
  // Rewards and stars (S14).
  private rewards = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/rewards`;
  permissions = (groupId: string, membershipId: string) => this.call<{ entries: PermissionEntry[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(membershipId)}/permissions`);
  rewardCatalog = (groupId: string) => this.call<{ items: RewardItem[] }>('GET', `${this.rewards(groupId)}/catalog`);
  addReward = (groupId: string, body: { title: string; cost: number; approval?: 'required' | 'none' }) => this.call<RewardItem>('POST', `${this.rewards(groupId)}/catalog`, body);
  retireReward = (groupId: string, itemId: string) => this.call<void>('DELETE', `${this.rewards(groupId)}/catalog/${encodeURIComponent(itemId)}`);
  starLedger = (groupId: string, member = '') => this.call<{ memberId: string; balance: number; entries: RewardEntry[] }>('GET', `${this.rewards(groupId)}/ledger${member ? `?member=${encodeURIComponent(member)}` : ''}`);
  adjustStars = (groupId: string, body: { memberId: string; amount: number; reason: string; changeId: string }) => this.call<RewardEntry>('POST', `${this.rewards(groupId)}/adjust`, body);
  rewardRequests = (groupId: string) => this.call<{ requests: RewardRequest[] }>('GET', `${this.rewards(groupId)}/requests`);
  requestReward = (groupId: string, itemId: string, changeId: string) => this.call<RewardRequest>('POST', `${this.rewards(groupId)}/requests`, { itemId, changeId });
  answerRewardRequest = (groupId: string, id: string, action: 'approve' | 'cancel') => this.call<RewardRequest>('POST', `${this.rewards(groupId)}/requests/${encodeURIComponent(id)}/${action}`);
  declineRewardRequest = (groupId: string, id: string, reason: string) => this.call<RewardRequest>('POST', `${this.rewards(groupId)}/requests/${encodeURIComponent(id)}/decline`, { reason });
  habitSettings = (groupId: string) => this.call<HabitSettings>('GET', `${this.rewards(groupId)}/habits/settings`);
  setHabitSettings = (groupId: string, body: HabitSettings) => this.call<HabitSettings>('PUT', `${this.rewards(groupId)}/habits/settings`, body);
  habits = (groupId: string) => this.call<{ habits: Habit[] }>('GET', `${this.rewards(groupId)}/habits`);
  addHabit = (groupId: string, body: { title: string; kind: 'build' | 'deduct'; points: number; explanation?: string }) => this.call<Habit>('POST', `${this.rewards(groupId)}/habits`, body);
  retireHabit = (groupId: string, id: string) => this.call<void>('DELETE', `${this.rewards(groupId)}/habits/${encodeURIComponent(id)}`);
  recordHabit = (groupId: string, id: string, body: { memberId: string; reason?: string; changeId: string }) => this.call<RewardEntry>('POST', `${this.rewards(groupId)}/habits/${encodeURIComponent(id)}/record`, body);
  choreFairness = (groupId: string, week = '', measure = '') => this.call<ChoreFairness>('GET', `/v1/groups/${encodeURIComponent(groupId)}/chores/fairness?${new URLSearchParams({ ...(week && { week }), ...(measure && { measure }) })}`);
  setFairnessMeasure = (groupId: string, measure: FairnessMeasure) => this.call<{ measure: FairnessMeasure }>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/chores/fairness/measure`, { measure });
  // Routines (S15).
  private routinePath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/routines`;
  routineSchedule = (groupId: string, from: string, to: string) => this.call<{ entries: RoutineScheduleEntry[] }>('GET', `${this.routinePath(groupId)}/schedule?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  calendarHints = (groupId: string, from: string, to: string) => this.call<{ hints: CalendarHint[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/calendar/hints?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  routines = (groupId: string) => this.call<{ routines: Routine[] }>('GET', this.routinePath(groupId));
  saveRoutine = (groupId: string, body: RoutineInput) => (body.id ? this.call<Routine>('PUT', `${this.routinePath(groupId)}/${encodeURIComponent(body.id)}`, body) : this.call<Routine>('POST', this.routinePath(groupId), body));
  retireRoutine = (groupId: string, id: string) => this.call<void>('DELETE', `${this.routinePath(groupId)}/${encodeURIComponent(id)}`);
  startRoutine = (groupId: string, id: string, body: { memberId?: string; once?: boolean } = {}) => this.call<RoutineRun>('POST', `${this.routinePath(groupId)}/${encodeURIComponent(id)}/start`, body);
  routineRuns = (groupId: string, all = false) => this.call<{ runs: RoutineRun[] }>('GET', `${this.routinePath(groupId)}/runs?open=true${all ? '&all=true' : ''}`);
  completeRoutineStep = (groupId: string, runId: string, position: number) => this.call<RoutineRun>('POST', `${this.routinePath(groupId)}/runs/${encodeURIComponent(runId)}/steps/${position}/complete`);
  undoRoutineStep = (groupId: string, runId: string, position: number) => this.call<RoutineRun>('POST', `${this.routinePath(groupId)}/runs/${encodeURIComponent(runId)}/steps/${position}/undo`);
  endRoutineRun = (groupId: string, runId: string) => this.call<RoutineRun>('POST', `${this.routinePath(groupId)}/runs/${encodeURIComponent(runId)}/end`);
  routineHelp = (groupId: string) => this.call<{ help: RoutineHelp[] }>('GET', `${this.routinePath(groupId)}/help`);
  askRoutineHelp = (groupId: string, runId: string, position: number, kind: 'more_time' | 'help') => this.call<RoutineHelp>('POST', `${this.routinePath(groupId)}/runs/${encodeURIComponent(runId)}/steps/${position}/help`, { kind });
  answerRoutineHelp = (groupId: string, id: string, extraSecs = 0) => this.call<RoutineHelp>('POST', `${this.routinePath(groupId)}/help/${encodeURIComponent(id)}/answer`, { extraSecs });
  // Tools shell (S16).
  tools = (groupId: string) => this.call<{ tools: Tool[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/tools`);
  setToolEnabled = (groupId: string, toolId: string, enabled: boolean) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tools/${encodeURIComponent(toolId)}`, { enabled });
  setToolHidden = (groupId: string, toolId: string, hidden: boolean) => this.call<void>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tools/${encodeURIComponent(toolId)}/shortcut`, { hidden });
  // Timers and stopwatches (S16).
  private tripPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/trips`;
  trips = (groupId: string) => this.call<{ trips: Trip[] }>('GET', this.tripPath(groupId));
  createTrip = (groupId: string, body: { name: string; destination?: string; start?: string; end?: string; notes?: string; travelers?: string[]; guests?: string[]; changeId: string }) => this.call<Trip>('POST', this.tripPath(groupId), body);
  copyTrip = (groupId: string, id: string, body: { name: string; start?: string; end?: string; travelers?: string[]; guests?: string[]; changeId: string }) =>
    this.call<Trip>('POST', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/copy`, body);
  editTrip = (groupId: string, id: string, body: { baseRevision: number; changeId: string; name?: string; destination?: string; start?: string; end?: string; notes?: string; travelers?: string[]; guests?: string[]; archived?: boolean }) =>
    this.call<Trip>('PATCH', `${this.tripPath(groupId)}/${encodeURIComponent(id)}`, body);
  removeTrip = (groupId: string, id: string) => this.call<void>('DELETE', `${this.tripPath(groupId)}/${encodeURIComponent(id)}`);
  setTripAudience = (groupId: string, id: string, audience: { kind: 'everyone' | 'selected'; ids?: string[] }) =>
    this.call<Trip>('PUT', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/audience`, { audience });
  tripStops = (groupId: string, id: string) => this.call<{ stops: TripStop[] }>('GET', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/stops`);
  addTripStop = (groupId: string, id: string, body: { kind: TripStop['kind']; title: string; day?: string; place?: string; start?: string; end?: string; notes?: string; changeId: string }) =>
    this.call<TripStop>('POST', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/stops`, body);
  editTripStop = (groupId: string, id: string, stopId: string, body: { baseRevision: number; changeId: string; kind?: TripStop['kind']; title?: string; day?: string; place?: string; start?: string; end?: string; notes?: string }) =>
    this.call<TripStop>('PATCH', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/stops/${encodeURIComponent(stopId)}`, body);
  removeTripStop = (groupId: string, id: string, stopId: string) => this.call<void>('DELETE', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/stops/${encodeURIComponent(stopId)}`);
  reorderTripStops = (groupId: string, id: string, stops: { id: string; day: string }[]) =>
    this.call<{ stops: TripStop[] }>('PUT', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/stop-order`, { stops });
  tripBookings = (groupId: string, id: string) => this.call<{ bookings: TripBooking[] }>('GET', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/bookings`);
  addTripBooking = (groupId: string, id: string, body: { kind: TripBooking['kind']; title: string; stop?: string; provider?: string; reference?: string; notes?: string; expires?: string; changeId: string }) =>
    this.call<TripBooking>('POST', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/bookings`, body);
  editTripBooking = (groupId: string, id: string, bookingId: string, body: { baseRevision: number; changeId: string; kind?: TripBooking['kind']; title?: string; stop?: string; provider?: string; reference?: string; notes?: string; expires?: string }) =>
    this.call<TripBooking>('PATCH', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/bookings/${encodeURIComponent(bookingId)}`, body);
  removeTripBooking = (groupId: string, id: string, bookingId: string) => this.call<void>('DELETE', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/bookings/${encodeURIComponent(bookingId)}`);
  setTripBookingReaders = (groupId: string, id: string, readers: string[]) => this.call<Trip>('PUT', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/booking-readers`, { readers });
  tripPacking = (groupId: string, id: string) => this.call<{ lists: TripPacking[] }>('GET', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/packing`);
  startTripPacking = (groupId: string, id: string, body: { templateId: string; for?: string[]; changeId: string }) =>
    this.call<TripPacking>('POST', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/packing`, body);
  addTripToCalendar = (groupId: string, id: string, calendarId: string, zone: string) =>
    this.call<Trip>('PUT', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/calendar`, { calendarId, zone });
  removeTripFromCalendar = (groupId: string, id: string) => this.call<void>('DELETE', `${this.tripPath(groupId)}/${encodeURIComponent(id)}/calendar`);
  private mealPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/meals`;
  meals = (groupId: string, from: string, days: number) => this.call<{ meals: Meal[] }>('GET', `${this.mealPath(groupId)}?from=${from}&days=${days}`);
  mealSlots = (groupId: string) => this.call<{ slots: string[] }>('GET', `${this.mealPath(groupId)}/slots`);
  planMeal = (groupId: string, body: { day: string; slot: string; title?: string; recipeId?: string; servings?: number; leftoverOf?: string }) => this.call<Meal>('POST', this.mealPath(groupId), body);
  changeMeal = (groupId: string, id: string, body: { day?: string; slot?: string; servings?: number; useLatestRecipe?: boolean; cookId?: string }) =>
    this.call<Meal>('PATCH', `${this.mealPath(groupId)}/${encodeURIComponent(id)}`, body);
  setMealSwap = (groupId: string, id: string, insteadOf: string, use: string) => this.call<Meal>('POST', `${this.mealPath(groupId)}/${encodeURIComponent(id)}/swaps`, { insteadOf, use });
  clearMealSwap = (groupId: string, id: string, insteadOf: string) => this.call<Meal>('DELETE', `${this.mealPath(groupId)}/${encodeURIComponent(id)}/swaps?insteadOf=${encodeURIComponent(insteadOf)}`);
  removeMeal = (groupId: string, id: string) => this.call<void>('DELETE', `${this.mealPath(groupId)}/${encodeURIComponent(id)}`);
  mealShopping = (groupId: string, from: string, days: number) => this.call<{ lines: MealPreviewLine[] }>('GET', `${this.mealPath(groupId)}/shopping-preview?from=${from}&days=${days}`);
  mealsUsingFoodDueSoon = (groupId: string) => this.call<{ recipes: MealUseSoon[] }>('GET', `${this.mealPath(groupId)}/use-soon`);
  mealSuggestions = (groupId: string, day: string) => this.call<{ suggestions: MealSuggestion[] }>('GET', `${this.mealPath(groupId)}/suggestions?day=${day}`);
  mealCookChore = (groupId: string) => this.call<{ choreId: string }>('GET', `${this.mealPath(groupId)}/cooks`);
  setMealCookChore = (groupId: string, choreId: string) => this.call<{ choreId: string }>('PUT', `${this.mealPath(groupId)}/cooks`, { choreId });
  fillMealCooks = (groupId: string, from: string, days: number) => this.call<{ set: number }>('POST', `${this.mealPath(groupId)}/cooks/fill`, { from, days });
  private healthPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/health/entries`;
  healthEntries = (groupId: string, q: { kind?: string; metric?: string; since?: string; until?: string; limit?: number } = {}) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== '') p.set(k, String(v));
    return this.call<{ entries: HealthEntry[] }>('GET', `${this.healthPath(groupId)}${p.size ? `?${p}` : ''}`);
  };
  addHealthEntry = (groupId: string, body: AddHealthEntryRequest) => this.call<HealthEntry>('POST', this.healthPath(groupId), body);
  editHealthEntry = (groupId: string, id: string, body: EditHealthEntryRequest) => this.call<HealthEntry>('PATCH', `${this.healthPath(groupId)}/${encodeURIComponent(id)}`, body);
  deleteHealthEntry = (groupId: string, id: string) => this.call<void>('DELETE', `${this.healthPath(groupId)}/${encodeURIComponent(id)}`);
  private medicinePath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/health/medicines`;
  healthMedicines = (groupId: string) => this.call<{ medicines: HealthMedicine[] }>('GET', this.medicinePath(groupId));
  addHealthMedicine = (groupId: string, body: AddHealthMedicineRequest) => this.call<HealthMedicine>('POST', this.medicinePath(groupId), body);
  editHealthMedicine = (groupId: string, id: string, body: EditHealthMedicineRequest) => this.call<HealthMedicine>('PATCH', `${this.medicinePath(groupId)}/${encodeURIComponent(id)}`, body);
  deleteHealthMedicine = (groupId: string, id: string) => this.call<void>('DELETE', `${this.medicinePath(groupId)}/${encodeURIComponent(id)}`);
  healthDoses = (groupId: string, medicineId: string) => this.call<{ doses: HealthDose[] }>('GET', `${this.medicinePath(groupId)}/${encodeURIComponent(medicineId)}/doses`);
  addHealthDose = (groupId: string, medicineId: string, body: AddHealthDoseRequest) => this.call<HealthDoseAdded>('POST', `${this.medicinePath(groupId)}/${encodeURIComponent(medicineId)}/doses`, body);
  deleteHealthDose = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/health/doses/${encodeURIComponent(id)}`);
  private carePath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/health/care`;
  healthCare = (groupId: string) => this.call<{ grants: HealthCareGrant[] }>('GET', this.carePath(groupId));
  nameHealthCarer = (groupId: string, body: NameHealthCarerRequest) => this.call<HealthCareGrant>('POST', this.carePath(groupId), body);
  endHealthCare = (groupId: string, grantId: string) => this.call<void>('DELETE', `${this.carePath(groupId)}/${encodeURIComponent(grantId)}`);
  healthCareRecords = (groupId: string, memberId: string) => this.call<HealthCareRecords>('GET', `${this.carePath(groupId)}/${encodeURIComponent(memberId)}/records`);
  addHealthCareAppointment = (groupId: string, memberId: string, body: components['schemas']['AddHealthAppointmentRequest']) =>
    this.call<HealthAppointment>('POST', `/v1/groups/${encodeURIComponent(groupId)}/health/care/${encodeURIComponent(memberId)}/appointments`, body);
  addHealthCareIllness = (groupId: string, memberId: string, body: components['schemas']['AddHealthIllnessRequest']) =>
    this.call<HealthIllness>('POST', `/v1/groups/${encodeURIComponent(groupId)}/health/care/${encodeURIComponent(memberId)}/illnesses`, body);
  deleteHealthCareAppointment = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/health/care/appointments/${encodeURIComponent(id)}`);
  deleteHealthCareIllness = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/health/care/illnesses/${encodeURIComponent(id)}`);
  addHealthCareDose = (groupId: string, memberId: string, medicineId: string, body: AddHealthDoseRequest) =>
    this.call<HealthDoseAdded>('POST', `${this.carePath(groupId)}/${encodeURIComponent(memberId)}/medicines/${encodeURIComponent(medicineId)}/doses`, body);
  deleteHealthCareDose = (groupId: string, doseId: string) => this.call<void>('DELETE', `${this.carePath(groupId)}/doses/${encodeURIComponent(doseId)}`);
  private conditionPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/health/conditions`;
  healthConditions = (groupId: string) => this.call<{ conditions: HealthCondition[] }>('GET', this.conditionPath(groupId));
  addHealthCondition = (groupId: string, body: AddHealthConditionRequest) => this.call<HealthCondition>('POST', this.conditionPath(groupId), body);
  editHealthCondition = (groupId: string, id: string, body: EditHealthConditionRequest) => this.call<HealthCondition>('PATCH', `${this.conditionPath(groupId)}/${encodeURIComponent(id)}`, body);
  deleteHealthCondition = (groupId: string, id: string) => this.call<void>('DELETE', `${this.conditionPath(groupId)}/${encodeURIComponent(id)}`);
  private healthAt = (groupId: string, what: string) => `/v1/groups/${encodeURIComponent(groupId)}/health/${what}`;
  healthAppointments = (groupId: string) => this.call<{ appointments: HealthAppointment[] }>('GET', this.healthAt(groupId, 'appointments'));
  addHealthAppointment = (groupId: string, body: components['schemas']['AddHealthAppointmentRequest']) => this.call<HealthAppointment>('POST', this.healthAt(groupId, 'appointments'), body);
  editHealthAppointment = (groupId: string, id: string, body: components['schemas']['EditHealthAppointmentRequest']) => this.call<HealthAppointment>('PATCH', `${this.healthAt(groupId, 'appointments')}/${encodeURIComponent(id)}`, body);
  deleteHealthAppointment = (groupId: string, id: string) => this.call<void>('DELETE', `${this.healthAt(groupId, 'appointments')}/${encodeURIComponent(id)}`);
  healthIllnesses = (groupId: string) => this.call<{ illnesses: HealthIllness[] }>('GET', this.healthAt(groupId, 'illnesses'));
  addHealthIllness = (groupId: string, body: components['schemas']['AddHealthIllnessRequest']) => this.call<HealthIllness>('POST', this.healthAt(groupId, 'illnesses'), body);
  editHealthIllness = (groupId: string, id: string, body: components['schemas']['EditHealthIllnessRequest']) => this.call<HealthIllness>('PATCH', `${this.healthAt(groupId, 'illnesses')}/${encodeURIComponent(id)}`, body);
  deleteHealthIllness = (groupId: string, id: string) => this.call<void>('DELETE', `${this.healthAt(groupId, 'illnesses')}/${encodeURIComponent(id)}`);
  private progressPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/progress`;
  private ledgerPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/ledger`;
  ledgerAccounts = (groupId: string) => this.call<LedgerAccountList>('GET', `${this.ledgerPath(groupId)}/accounts`);
  createLedgerAccount = (groupId: string, body: { name: string; kind: LedgerAccount['kind']; currency: string; opening?: number; changeId: string }) =>
    this.call<LedgerAccount>('POST', `${this.ledgerPath(groupId)}/accounts`, body);
  updateLedgerAccount = (groupId: string, id: string, body: { name: string; archived?: boolean; changeId: string }) =>
    this.call<LedgerAccount>('PUT', `${this.ledgerPath(groupId)}/accounts/${encodeURIComponent(id)}`, body);
  ledgerCategories = (groupId: string) => this.call<{ categories: LedgerCategory[] }>('GET', `${this.ledgerPath(groupId)}/categories`);
  createLedgerCategory = (groupId: string, body: { name: string; flow: LedgerCategory['flow']; parentId?: string; changeId: string }) =>
    this.call<LedgerCategory>('POST', `${this.ledgerPath(groupId)}/categories`, body);
  updateLedgerCategory = (groupId: string, id: string, body: { name: string; archived?: boolean; changeId: string }) =>
    this.call<LedgerCategory>('PUT', `${this.ledgerPath(groupId)}/categories/${encodeURIComponent(id)}`, body);
  ledgerTransactions = (groupId: string, accountId?: string) =>
    this.call<{ transactions: LedgerTransaction[] }>('GET', `${this.ledgerPath(groupId)}/transactions${accountId ? `?accountId=${encodeURIComponent(accountId)}` : ''}`);
  addLedgerTransaction = (groupId: string, body: LedgerTransactionRequest) => this.call<LedgerTransaction>('POST', `${this.ledgerPath(groupId)}/transactions`, body);
  updateLedgerTransaction = (groupId: string, id: string, body: LedgerTransactionRequest) =>
    this.call<LedgerTransaction>('PUT', `${this.ledgerPath(groupId)}/transactions/${encodeURIComponent(id)}`, body);
  deleteLedgerTransaction = (groupId: string, id: string) => this.call<void>('DELETE', `${this.ledgerPath(groupId)}/transactions/${encodeURIComponent(id)}`);
  ledgerBudgets = (groupId: string) => this.call<{ budgets: LedgerBudget[] }>('GET', `${this.ledgerPath(groupId)}/budgets`);
  saveLedgerBudget = (groupId: string, id: string | null, body: LedgerBudgetRequest) =>
    this.call<LedgerBudget>(id ? 'PUT' : 'POST', `${this.ledgerPath(groupId)}/budgets${id ? `/${encodeURIComponent(id)}` : ''}`, body);
  deleteLedgerBudget = (groupId: string, id: string) => this.call<void>('DELETE', `${this.ledgerPath(groupId)}/budgets/${encodeURIComponent(id)}`);
  ledgerBudgetReport = (groupId: string, id: string, day?: string) =>
    this.call<LedgerBudgetReport>('GET', `${this.ledgerPath(groupId)}/budgets/${encodeURIComponent(id)}/report${day ? `?day=${encodeURIComponent(day)}` : ''}`);
  // The family's shared bills use the same calls as the personal ledger's bills, at their own address.
  private billsPath = (groupId: string, shared: boolean) => (shared ? `/v1/groups/${encodeURIComponent(groupId)}/household-bills` : `${this.ledgerPath(groupId)}/bills`);
  ledgerBills = (groupId: string, shared = false) => this.call<{ bills: LedgerBill[] }>('GET', this.billsPath(groupId, shared));
  ledgerPays = (groupId: string) => this.call<{ pays: LedgerPay[] }>('GET', `${this.ledgerPath(groupId)}/pays`);
  saveLedgerPay = (groupId: string, id: string | null, body: LedgerPayRequest) =>
    this.call<LedgerPay>(id ? 'PUT' : 'POST', `${this.ledgerPath(groupId)}/pays${id ? `/${encodeURIComponent(id)}` : ''}`, body);
  deleteLedgerPay = (groupId: string, id: string) => this.call<void>('DELETE', `${this.ledgerPath(groupId)}/pays/${encodeURIComponent(id)}`);
  ledgerForecast = (groupId: string, days: number, period: string, shared = false) =>
    this.call<LedgerForecast>('GET', `${this.billsPath(groupId, shared)}/forecast?days=${days}&period=${encodeURIComponent(period)}`);
  ledgerBillOccurrences = (groupId: string, from?: string, to?: string, shared = false) =>
    this.call<{ occurrences: LedgerBillOccurrence[] }>('GET', `${this.billsPath(groupId, shared)}/occurrences${from && to ? `?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}` : ''}`);
  saveLedgerBill = (groupId: string, id: string | null, body: LedgerBillRequest, shared = false) =>
    this.call<LedgerBill>(id ? 'PUT' : 'POST', `${this.billsPath(groupId, shared)}${id ? `/${encodeURIComponent(id)}` : ''}`, body);
  deleteLedgerBill = (groupId: string, id: string, shared = false) => this.call<void>('DELETE', `${this.billsPath(groupId, shared)}/${encodeURIComponent(id)}`);
  payLedgerBill = (groupId: string, id: string, body: LedgerBillPaymentRequest, shared = false) =>
    this.call<LedgerBillOccurrence>('POST', `${this.billsPath(groupId, shared)}/${encodeURIComponent(id)}/payments`, body);
  deleteLedgerBillPayment = (groupId: string, id: string, paymentId: string, shared = false) =>
    this.call<void>('DELETE', `${this.billsPath(groupId, shared)}/${encodeURIComponent(id)}/payments/${encodeURIComponent(paymentId)}`);
  markLedgerBill = (groupId: string, id: string, date: string, body: LedgerBillMarkRequest, shared = false) =>
    this.call<LedgerBillOccurrence>('PUT', `${this.billsPath(groupId, shared)}/${encodeURIComponent(id)}/occurrences/${encodeURIComponent(date)}`, body);
  private subsPath = (groupId: string, shared: boolean) => (shared ? `/v1/groups/${encodeURIComponent(groupId)}/household-bills/subscriptions` : `${this.ledgerPath(groupId)}/subscriptions`);
  ledgerSubscriptions = (groupId: string, shared = false) => this.call<{ subscriptions: LedgerSubscription[]; totals: LedgerSubscriptionTotal[] }>('GET', this.subsPath(groupId, shared));
  saveLedgerSubscription = (groupId: string, id: string | null, body: LedgerSubscriptionRequest, shared = false) =>
    this.call<LedgerSubscription>(id ? 'PUT' : 'POST', `${this.subsPath(groupId, shared)}${id ? `/${encodeURIComponent(id)}` : ''}`, body);
  deleteLedgerSubscription = (groupId: string, id: string, shared = false) => this.call<void>('DELETE', `${this.subsPath(groupId, shared)}/${encodeURIComponent(id)}`);
  ledgerGoals = (groupId: string) => this.call<{ goals: LedgerGoal[] }>('GET', `${this.ledgerPath(groupId)}/goals`);
  saveLedgerGoal = (groupId: string, id: string | null, body: LedgerGoalRequest) =>
    this.call<LedgerGoal>(id ? 'PUT' : 'POST', `${this.ledgerPath(groupId)}/goals${id ? `/${encodeURIComponent(id)}` : ''}`, body);
  deleteLedgerGoal = (groupId: string, id: string) => this.call<void>('DELETE', `${this.ledgerPath(groupId)}/goals/${encodeURIComponent(id)}`);
  addLedgerContribution = (groupId: string, goalId: string, body: { date: string; amount: number; note?: string; changeId: string }) =>
    this.call<LedgerGoal>('POST', `${this.ledgerPath(groupId)}/goals/${encodeURIComponent(goalId)}/contributions`, body);
  previewLedgerImport = (groupId: string, body: { accountId: string; format: 'csv' | 'ofx' | 'qfx'; content: string; mapping?: LedgerCsvMapping }) =>
    this.call<LedgerImportPreview>('POST', `${this.ledgerPath(groupId)}/imports/preview`, body);
  importLedgerRows = (groupId: string, body: { accountId: string; rows: { date: string; amount: number; payee?: string; note?: string; fitid?: string }[]; changeId: string }) =>
    this.call<{ added: number }>('POST', `${this.ledgerPath(groupId)}/imports`, body);
  addLedgerTransfer = (groupId: string, body: { fromAccountId: string; toAccountId: string; date: string; amount: number; note?: string; changeId: string }) =>
    this.call<{ transactions: LedgerTransaction[] }>('POST', `${this.ledgerPath(groupId)}/transfers`, body);
  trackers = (groupId: string) => this.call<{ trackers: Tracker[] }>('GET', this.progressPath(groupId));
  saveTracker = (groupId: string, id: string | null, body: TrackerRequest) =>
    id ? this.call<Tracker>('PUT', `${this.progressPath(groupId)}/${encodeURIComponent(id)}`, body) : this.call<Tracker>('POST', this.progressPath(groupId), body);
  archiveTracker = (groupId: string, id: string) => this.call<void>('DELETE', `${this.progressPath(groupId)}/${encodeURIComponent(id)}`);
  addTrackerEntry = (groupId: string, id: string, body: { value: number; day?: string; note?: string }) =>
    this.call<Tracker>('POST', `${this.progressPath(groupId)}/${encodeURIComponent(id)}/entries`, body);
  removeTrackerEntry = (groupId: string, id: string, entryId: string) =>
    this.call<Tracker>('DELETE', `${this.progressPath(groupId)}/${encodeURIComponent(id)}/entries/${encodeURIComponent(entryId)}`);
  dietarySwaps = (groupId: string) => this.call<{ swaps: DietarySwap[]; note: string }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/dietary-swaps`);
  addDietarySwap = (groupId: string, insteadOf: string, use: string, note: string) => this.call<DietarySwap>('POST', `/v1/groups/${encodeURIComponent(groupId)}/dietary-swaps`, { insteadOf, use, note });
  deleteDietarySwap = (groupId: string, swapId: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/dietary-swaps/${encodeURIComponent(swapId)}`);
  dietaryCheck = (groupId: string, diners: string[], ingredients: string[]) => this.call<DietaryCheckResult>('POST', `/v1/groups/${encodeURIComponent(groupId)}/dietary-check`, { diners, ingredients });
  private pantryPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/pantry`;
  pantry = (groupId: string) => this.call<{ items: PantryItem[] }>('GET', this.pantryPath(groupId));
  addPantryItem = (groupId: string, body: { name: string; unit?: string; location?: string; category?: string }) => this.call<PantryItem>('POST', this.pantryPath(groupId), body);
  adjustPantry = (groupId: string, id: string, body: { delta: number; reason: PantryReason; note?: string }) => this.call<PantryItem>('POST', `${this.pantryPath(groupId)}/${encodeURIComponent(id)}/adjustments`, body);
  pantryLots = (groupId: string) => this.call<{ lots: PantryLot[] }>('GET', `${this.pantryPath(groupId)}/lots`);
  addPantryLot = (groupId: string, itemId: string, body: AddPantryLotRequest) => this.call<PantryLot>('POST', `${this.pantryPath(groupId)}/${encodeURIComponent(itemId)}/lots`, body);
  closePantryLot = (groupId: string, lotId: string, how: 'used' | 'discarded' | 'donated' | 'frozen') => this.call<{ lot: PantryLot; item: PantryItem }>('POST', `${this.pantryPath(groupId)}/lots/${encodeURIComponent(lotId)}/close`, { how });
  pantryReminder = (groupId: string) => this.call<{ days: number }>('GET', `${this.pantryPath(groupId)}/reminder`);
  setPantryReminder = (groupId: string, days: number) => this.call<{ days: number }>('PUT', `${this.pantryPath(groupId)}/reminder`, { days });
  shopStores = (groupId: string) => this.call<{ stores: ShopStore[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/stores`);
  addShopStore = (groupId: string, name: string) => this.call<ShopStore>('POST', `/v1/groups/${encodeURIComponent(groupId)}/stores`, { name });
  updateShopStore = (groupId: string, id: string, name: string, aisles: string[]) => this.call<ShopStore>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/stores/${encodeURIComponent(id)}`, { name, aisles });
  deleteShopStore = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/stores/${encodeURIComponent(id)}`);
  setShopStoreItem = (groupId: string, id: string, name: string, aisle: string) => this.call<ShopStore>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/stores/${encodeURIComponent(id)}/items`, { name, aisle });
  checklistAisles = (groupId: string, taskId: string) => this.call<AisleGrouping>('GET', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/aisles`);
  linkChecklistStore = (groupId: string, taskId: string, storeId: string) => this.call<AisleGrouping>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/tasks/${encodeURIComponent(taskId)}/store`, { storeId });
  pantryHistory = (groupId: string, id: string) => this.call<{ adjustments: PantryAdjustment[] }>('GET', `${this.pantryPath(groupId)}/${encodeURIComponent(id)}/adjustments`);
  mapServices = (groupId: string) => this.call<MapServices>('GET', `/v1/groups/${encodeURIComponent(groupId)}/map-services`);
  mapSearch = (groupId: string, q: string) => this.call<{ results: MapSearchResult[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/map-search?q=${encodeURIComponent(q)}`);
  adminMapServices = () => this.call<MapServices>('GET', '/v1/server/map-services');
  setMapServices = (body: { tiles?: boolean; search?: boolean }) => this.call<MapServices>('PUT', '/v1/server/map-services', body);
  adminAppUpdates = () => this.call<AppUpdatesAdmin>('GET', '/v1/server/app-updates');
  setAppUpdatesServing = (serving: boolean) => this.call<AppUpdatesAdmin>('PUT', '/v1/server/app-updates', { serving });
  private journeyPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/journeys`;
  myJourneys = (groupId: string) => this.call<{ journeys: Journey[] }>('GET', this.journeyPath(groupId));
  incomingJourneys = (groupId: string) => this.call<{ journeys: IncomingJourney[] }>('GET', `${this.journeyPath(groupId)}/incoming`);
  savedJourneys = (groupId: string) => this.call<{ journeys: SavedJourney[] }>('GET', `${this.journeyPath(groupId)}/saved`);
  startJourney = (groupId: string, body: StartJourneyRequest) => this.call<Journey>('POST', this.journeyPath(groupId), body);
  saveJourney = (groupId: string, body: SaveJourneyRequest) => this.call<SavedJourney>('POST', `${this.journeyPath(groupId)}/saved`, body);
  removeSavedJourney = (groupId: string, id: string) => this.call<void>('DELETE', `${this.journeyPath(groupId)}/saved/${encodeURIComponent(id)}`);
  startSavedJourney = (groupId: string, id: string) => this.call<Journey>('POST', `${this.journeyPath(groupId)}/saved/${encodeURIComponent(id)}/start`);
  journeyEta = (groupId: string, id: string, minutes: number) => this.call<Journey>('POST', `${this.journeyPath(groupId)}/${encodeURIComponent(id)}/eta`, { minutes });
  arriveJourney = (groupId: string, id: string) => this.call<Journey>('POST', `${this.journeyPath(groupId)}/${encodeURIComponent(id)}/arrive`);
  cancelJourney = (groupId: string, id: string) => this.call<Journey>('POST', `${this.journeyPath(groupId)}/${encodeURIComponent(id)}/cancel`);
  private locationPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/location`;
  places = (groupId: string) => this.call<{ places: Place[] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/places`);
  savePlace = (groupId: string, body: PlaceRequest) => this.call<Place>('POST', `/v1/groups/${encodeURIComponent(groupId)}/places`, body);
  removePlace = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/places/${encodeURIComponent(id)}`);
  locationSettings = (groupId: string) => this.call<LocationSettings>('GET', `${this.locationPath(groupId)}/settings`);
  saveLocationSettings = (groupId: string, body: LocationSettings) => this.call<LocationSettings>('PUT', `${this.locationPath(groupId)}/settings`, body);
  pauseLocation = (groupId: string, minutes: number) => this.call<LocationSettings>(minutes > 0 ? 'POST' : 'DELETE', `${this.locationPath(groupId)}/pause`, minutes > 0 ? { minutes } : undefined);
  reportLocation = (groupId: string, lat: number, lng: number, accuracyM: number) => this.call<{ kept: boolean }>('POST', `${this.locationPath(groupId)}/report`, { lat, lng, accuracyM });
  private safetyPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/safety`;
  safetyContacts = (groupId: string) => this.call<{ contacts: SafetyContact[] }>('GET', `${this.safetyPath(groupId)}/contacts`);
  setSafetyContacts = (groupId: string, body: SafetyContactsRequest) => this.call<{ contacts: SafetyContact[] }>('PUT', `${this.safetyPath(groupId)}/contacts`, body);
  safetyCheckIn = (groupId: string, body: SafetyCheckInRequest) => this.call<{ alertId: string }>('POST', `${this.safetyPath(groupId)}/checkins`, body);
  safetyAlerts = (groupId: string) => this.call<{ alerts: SafetyAlert[] }>('GET', `${this.safetyPath(groupId)}/alerts`);
  acknowledgeSafetyAlert = (groupId: string, id: string) => this.call<void>('POST', `${this.safetyPath(groupId)}/alerts/${encodeURIComponent(id)}/acknowledge`);
  safetyPlans = (groupId: string) => this.call<{ plans: SafetyPlan[] }>('GET', `${this.safetyPath(groupId)}/plans`);
  addSafetyPlan = (groupId: string, body: SafetyPlanRequest) => this.call<SafetyPlan>('POST', `${this.safetyPath(groupId)}/plans`, body);
  removeSafetyPlan = (groupId: string, id: string) => this.call<void>('DELETE', `${this.safetyPath(groupId)}/plans/${encodeURIComponent(id)}`);
  safetyNudges = (groupId: string) => this.call<{ nudges: SafetyNudge[] }>('GET', `${this.safetyPath(groupId)}/nudges`);
  sendSafetyNudge = (groupId: string, to: string, kind: SafetyNudge['kind']) => this.call<SafetyNudge>('POST', `${this.safetyPath(groupId)}/nudges`, { to, kind });
  seeSafetyNudge = (groupId: string, id: string) => this.call<void>('POST', `${this.safetyPath(groupId)}/nudges/${encodeURIComponent(id)}/seen`);
  safetyRides = (groupId: string) => this.call<{ rides: SafetyRide[] }>('GET', `${this.safetyPath(groupId)}/rides`);
  requestSafetyRide = (groupId: string, note: string, to: string[]) => this.call<SafetyRide>('POST', `${this.safetyPath(groupId)}/rides`, { note, to });
  answerSafetyRide = (groupId: string, id: string, answer: 'on_my_way' | 'cannot', etaMin: number) => this.call<SafetyRide>('POST', `${this.safetyPath(groupId)}/rides/${encodeURIComponent(id)}/answer`, { answer, etaMin });
  endSafetyRide = (groupId: string, id: string, done: boolean) => this.call<SafetyRide>('POST', `${this.safetyPath(groupId)}/rides/${encodeURIComponent(id)}/end`, { done });
  myEmergencyCard = (groupId: string) => this.call<EmergencyCard>('GET', `${this.safetyPath(groupId)}/emergency`);
  saveMyEmergencyCard = (groupId: string, body: EmergencyCardInput) => this.call<EmergencyCard>('PUT', `${this.safetyPath(groupId)}/emergency`, body);
  removeMyEmergencyCard = (groupId: string) => this.call<void>('DELETE', `${this.safetyPath(groupId)}/emergency`);
  sharedEmergencyCards = (groupId: string) => this.call<{ people: SafetyPerson[] }>('GET', `${this.safetyPath(groupId)}/emergency/shared`);
  emergencyCardOf = (groupId: string, membershipId: string) => this.call<EmergencyCard>('GET', `${this.safetyPath(groupId)}/emergency/${encodeURIComponent(membershipId)}`);
  private chatPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/chat`;
  chatConversations = (groupId: string) => this.call<{ conversations: ChatConversation[] }>('GET', `${this.chatPath(groupId)}/conversations`);
  startChat = (groupId: string, withIds: string[], title: string) => this.call<ChatConversation>('POST', `${this.chatPath(groupId)}/conversations`, { with: withIds, title });
  chatMessages = (groupId: string, id: string) => this.call<{ messages: ChatMessage[] }>('GET', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(id)}/messages`);
  sendChat = (groupId: string, id: string, text: string, attachmentIds?: string[]) => this.call<ChatMessage>('POST', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(id)}/messages`, attachmentIds && attachmentIds.length > 0 ? { text, attachmentIds } : { text });
  /** Fetches a file on a chat message with the person's sign-in. */
  async chatAttachment(groupId: string, messageId: string, fileId: string): Promise<Blob> {
    const t = this.token();
    const res = await this.fetcher(`${this.chatPath(groupId)}/messages/${encodeURIComponent(messageId)}/attachments/${encodeURIComponent(fileId)}`, { headers: t ? { Authorization: `Bearer ${t}` } : {} });
    if (!res.ok) throw new ApiError('Could not open the file.', res.status);
    return res.blob();
  }
  editChat = (groupId: string, id: string, text: string) => this.call<ChatMessage>('PATCH', `${this.chatPath(groupId)}/messages/${encodeURIComponent(id)}`, { text });
  deleteChat = (groupId: string, id: string, who: 'me' | 'everyone') => this.call<void>('DELETE', `${this.chatPath(groupId)}/messages/${encodeURIComponent(id)}?scope=${who}`);
  chatVersions = (groupId: string, id: string) => this.call<{ versions: { text: string; replacedAt: string }[] }>('GET', `${this.chatPath(groupId)}/messages/${encodeURIComponent(id)}/versions`);
  reactChat = (groupId: string, id: string, emoji: string, active: boolean) => this.call<ChatMessage>('PUT', `${this.chatPath(groupId)}/messages/${encodeURIComponent(id)}/reactions`, { emoji, active });
  markChatRead = (groupId: string, id: string) => this.call<void>('POST', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(id)}/read`);
  reportChat = (groupId: string, id: string, reason: string) => this.call<ChatReport>('POST', `${this.chatPath(groupId)}/messages/${encodeURIComponent(id)}/report`, { reason });
  chatReports = (groupId: string) => this.call<{ reports: ChatReport[] }>('GET', `${this.chatPath(groupId)}/reports`);
  reviewChat = (groupId: string, id: string) => this.call<ChatReview>('GET', `${this.chatPath(groupId)}/reports/${encodeURIComponent(id)}`);
  resolveChat = (groupId: string, id: string, remove: boolean) => this.call<ChatReport>('POST', `${this.chatPath(groupId)}/reports/${encodeURIComponent(id)}/resolve`, { remove });
  chatModerators = (groupId: string) => this.call<{ moderators: { membershipId: string; name: string }[] }>('GET', `${this.chatPath(groupId)}/moderators`);
  chatPins = (groupId: string, conversationId: string) => this.call<{ pins: ChatPin[] }>('GET', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(conversationId)}/pins`);
  pinChat = (groupId: string, messageId: string, shared: boolean, expiresAt?: string) => this.call<{ id: string }>('POST', `${this.chatPath(groupId)}/pins`, expiresAt ? { messageId, shared, expiresAt } : { messageId, shared });
  unpinChat = (groupId: string, pinId: string) => this.call<void>('DELETE', `${this.chatPath(groupId)}/pins/${encodeURIComponent(pinId)}`);
  askChatPoll = (groupId: string, conversationId: string, body: components['schemas']['ChatPollNew']) => this.call<components['schemas']['ChatPollMade']>('POST', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(conversationId)}/polls`, body);
  supervisedChatPolls = (groupId: string, conversationId: string) => this.call<components['schemas']['ChatSupervisedPollList']>('GET', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(conversationId)}/polls`);
  chatScheduled = (groupId: string) => this.call<{ scheduled: ChatScheduled[] }>('GET', `${this.chatPath(groupId)}/scheduled`);
  scheduleChat = (groupId: string, conversationId: string, text: string, sendAt: string, more: { attachmentIds?: string[]; repeat?: string; repeatUntil?: string } = {}) => this.call<ChatScheduled>('POST', `${this.chatPath(groupId)}/scheduled`, { conversationId, text, sendAt, ...more });
  editScheduledChat = (groupId: string, id: string, text: string, sendAt: string, more: { repeat?: string; repeatUntil?: string } = {}) => this.call<ChatScheduled>('PUT', `${this.chatPath(groupId)}/scheduled/${encodeURIComponent(id)}`, { text, sendAt, ...more });
  cancelScheduledChat = (groupId: string, id: string) => this.call<void>('DELETE', `${this.chatPath(groupId)}/scheduled/${encodeURIComponent(id)}`);
  sendHeldChat = (groupId: string, id: string) => this.call<ChatMessage>('POST', `${this.chatPath(groupId)}/scheduled/${encodeURIComponent(id)}/send`);
  addChatPeople = (groupId: string, conversationId: string, withIds: string[]) => this.call<ChatConversation>('POST', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(conversationId)}/people`, { with: withIds });
  removeChatPerson = (groupId: string, conversationId: string, membershipId: string) => this.call<void>('DELETE', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(conversationId)}/people/${encodeURIComponent(membershipId)}`);
  leaveChat = (groupId: string, conversationId: string) => this.call<void>('POST', `${this.chatPath(groupId)}/conversations/${encodeURIComponent(conversationId)}/leave`);
  chatSettings = (groupId: string) => this.call<{ editMinutes: number; deleteMinutes: number }>('GET', `${this.chatPath(groupId)}/settings`);
  setChatSettings = (groupId: string, editMinutes: number, deleteMinutes: number) => this.call<{ editMinutes: number; deleteMinutes: number }>('PUT', `${this.chatPath(groupId)}/settings`, { editMinutes, deleteMinutes });
  chatFileKinds = (groupId: string) => this.call<{ members: { membershipId: string; name: string; images: boolean; pdfs: boolean; voice?: boolean }[] }>('GET', `${this.chatPath(groupId)}/file-kinds`);
  setChatFileKinds = (groupId: string, membershipId: string, images: boolean, pdfs: boolean, voice?: boolean) => this.call<void>('PUT', `${this.chatPath(groupId)}/file-kinds/${encodeURIComponent(membershipId)}`, { images, pdfs, ...(voice === undefined ? {} : { voice }) });
  chatBlocks = (groupId: string) => this.call<{ blocked: { membershipId: string; name: string }[] }>('GET', `${this.chatPath(groupId)}/blocks`);
  setChatBlock = (groupId: string, membershipId: string, blocked: boolean) => this.call<void>('PUT', `${this.chatPath(groupId)}/blocks/${encodeURIComponent(membershipId)}`, { blocked });
  setChatModerator = (groupId: string, membershipId: string, reviewer: boolean) => this.call<void>('PUT', `${this.chatPath(groupId)}/moderators/${encodeURIComponent(membershipId)}`, { reviewer });
  chatSupervision = (groupId: string) => this.call<ChatSupervision>('GET', `${this.chatPath(groupId)}/supervision`);
  setChatSupervision = (groupId: string, membershipId: string, on: boolean) => this.call<unknown>('PUT', `${this.chatPath(groupId)}/supervision/${encodeURIComponent(membershipId)}`, { supervised: on });
  setChatContact = (groupId: string, membershipId: string, contactId: string, approved: boolean) => this.call<void>('PUT', `${this.chatPath(groupId)}/contacts`, { membershipId, contactId, approved });
  safeJourneys = (groupId: string) => this.call<{ journeys: SafeJourney[] }>('GET', `${this.safetyPath(groupId)}/journeys`);
  startSafeJourney = (groupId: string, body: { destination: string; durationMin: number; checkInEveryMin: number; watchers: string[]; practice: boolean; shareLocation?: boolean; destinationPlaceId?: string }) => this.call<SafeJourney>('POST', `${this.safetyPath(groupId)}/journeys`, body);
  safeJourneyAction = (groupId: string, id: string, action: 'watch' | 'checkin' | 'arrived' | 'end') => this.call<SafeJourney>('POST', `${this.safetyPath(groupId)}/journeys/${encodeURIComponent(id)}/${action}`);
  extendSafeJourney = (groupId: string, id: string, minutes: number) => this.call<SafeJourney>('POST', `${this.safetyPath(groupId)}/journeys/${encodeURIComponent(id)}/extend`, { minutes });
  safetySos = (groupId: string) => this.call<{ sos: SafetySos[] }>('GET', `${this.safetyPath(groupId)}/sos`);
  startSafetySos = (groupId: string, note: string, practice: boolean, where?: SafetyPositionReport) => this.call<SafetySos>('POST', `${this.safetyPath(groupId)}/sos`, { note, practice, ...where });
  shareSafetySosPosition = (groupId: string, id: string, where: SafetyPositionReport) => this.call<SafetySos>('POST', `${this.safetyPath(groupId)}/sos/${encodeURIComponent(id)}/position`, where);
  shareSafeJourneyPosition = (groupId: string, id: string, where: SafetyPositionReport) => this.call<SafeJourney>('POST', `${this.safetyPath(groupId)}/journeys/${encodeURIComponent(id)}/position`, where);
  respondSafetySos = (groupId: string, id: string, response: 'seen' | 'on_my_way', etaMin: number, shareDistance = false) =>
    this.call<SafetySos>('POST', `${this.safetyPath(groupId)}/sos/${encodeURIComponent(id)}/respond`, shareDistance ? { response, etaMin, shareDistance } : { response, etaMin });
  resolveSafetySos = (groupId: string, id: string) => this.call<SafetySos>('POST', `${this.safetyPath(groupId)}/sos/${encodeURIComponent(id)}/resolve`);
  private zonePath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/privacy-zones`;
  privacyZones = (groupId: string) => this.call<{ zones: PrivacyZone[] }>('GET', this.zonePath(groupId));
  addPrivacyZone = (groupId: string, body: PrivacyZoneInput) => this.call<PrivacyZone>('POST', this.zonePath(groupId), body);
  removePrivacyZone = (groupId: string, id: string) => this.call<void>('DELETE', `${this.zonePath(groupId)}/${encodeURIComponent(id)}`);
  previewPrivacyZones = (groupId: string, lat: number, lng: number, precision: string) => this.call<{ text: string }>('GET', `${this.zonePath(groupId)}/preview?lat=${lat}&lng=${lng}&precision=${encodeURIComponent(precision)}`);
  locationHistory = (groupId: string, person: string, day: string) => this.call<{ points: { at: string; lat: number; lng: number; accuracyM: number; precision: 'exact' | 'approximate' | 'city' }[] }>('GET', `${this.locationPath(groupId)}/history?person=${encodeURIComponent(person)}&day=${encodeURIComponent(day)}`);
  locationHistoryDays = (groupId: string, person: string, month: string) => this.call<{ days: { day: string; points: number; distanceM: number; stays: number; placeMinutes: number }[] }>('GET', `${this.locationPath(groupId)}/history/days?person=${encodeURIComponent(person)}&month=${encodeURIComponent(month)}`);
  locationVisits = (groupId: string, person: string, day: string) => this.call<{ visits: { id: string; placeId: string; placeName: string; icon: string; arrivedAt: string; leftAt: string; minutes: number }[] }>('GET', `${this.locationPath(groupId)}/history/visits?person=${encodeURIComponent(person)}&day=${encodeURIComponent(day)}`);
  async exportLocationHistory(groupId: string, from: string, to: string, format: 'gpx' | 'kml' | 'csv'): Promise<Blob> {
    const t = this.token();
    const res = await this.fetcher(`${this.locationPath(groupId)}/history/export?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}&format=${format}`, { headers: t ? { Authorization: `Bearer ${t}` } : {} });
    if (!res.ok) {
      let msg = 'Could not make the file.';
      try { msg = ((await res.json()) as { error?: string }).error ?? msg; } catch { /* keep the plain words */ }
      throw new ApiError(msg, res.status);
    }
    return res.blob();
  }
  deleteLocationHistory = (groupId: string, from = '') => this.call<void>('DELETE', `${this.locationPath(groupId)}/history${from ? `?from=${encodeURIComponent(from)}` : ''}`);
  locationPeople = (groupId: string) => this.call<{ people: LocationPerson[] }>('GET', `${this.locationPath(groupId)}/people`);
  locationViewers = (groupId: string) => this.call<{ viewers: LocationViewer[] }>('GET', `${this.locationPath(groupId)}/viewers`);
  whatCanIMake = (groupId: string, servings = 0) => this.call<{ recipes: MealCookable[] }>('GET', `${this.mealPath(groupId)}/what-can-i-make${servings > 0 ? `?servings=${servings}` : ''}`);
  retirePantryItem = (groupId: string, id: string) => this.call<void>('DELETE', `${this.pantryPath(groupId)}/${encodeURIComponent(id)}`);
  confirmPurchase = (groupId: string, lines: PurchaseLine[]) => this.call<{ items: PantryItem[] }>('POST', `${this.pantryPath(groupId)}/purchases`, { lines });
  sendMealsToChecklist = (groupId: string, body: { taskId: string; from: string; days: number; onlyShort: boolean }) => this.call<{ added: number; skipped: number }>('POST', `${this.mealPath(groupId)}/send-to-checklist`, body);
  private recipePath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/recipes`;
  recipes = (groupId: string) => this.call<{ recipes: Recipe[] }>('GET', this.recipePath(groupId));
  saveRecipe = (groupId: string, id: string | null, body: { title: string; servings: number; shared: boolean; ingredients: RecipeIngredient[]; steps: string[]; source?: string; notes?: string }) =>
    id ? this.call<Recipe>('PUT', `${this.recipePath(groupId)}/${encodeURIComponent(id)}`, body) : this.call<Recipe>('POST', this.recipePath(groupId), body);
  recipe = (groupId: string, id: string, rev?: number) => this.call<Recipe>('GET', `${this.recipePath(groupId)}/${encodeURIComponent(id)}${rev ? `?rev=${rev}` : ''}`);
  retireRecipe = (groupId: string, id: string) => this.call<void>('DELETE', `${this.recipePath(groupId)}/${encodeURIComponent(id)}`);
  scaleRecipe = (groupId: string, id: string, servings: number) => this.call<{ servings: number; ingredients: RecipeIngredient[] }>('GET', `${this.recipePath(groupId)}/${encodeURIComponent(id)}/scaled?servings=${servings}`);
  private timerPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/timers`;
  timers = (groupId: string) => this.call<{ timers: Timer[] }>('GET', this.timerPath(groupId));
  createTimer = (groupId: string, body: { name: string; kind: 'timer' | 'stopwatch'; durationSecs?: number; shared?: boolean; nextId?: string }) => this.call<Timer>('POST', this.timerPath(groupId), body);
  actOnTimer = (groupId: string, id: string, action: 'start' | 'pause' | 'resume' | 'reset' | 'cancel') => this.call<Timer>('POST', `${this.timerPath(groupId)}/${encodeURIComponent(id)}/actions/${action}`);
  lapTimer = (groupId: string, id: string) => this.call<Timer>('POST', `${this.timerPath(groupId)}/${encodeURIComponent(id)}/laps`);
  saveTimerResult = (groupId: string, id: string, note = '') => this.call<TimerResult>('POST', `${this.timerPath(groupId)}/${encodeURIComponent(id)}/results`, { note });
  shareTimer = (groupId: string, id: string, memberId: string, level: 'view' | 'manage' | 'none') => this.call<void>('PUT', `${this.timerPath(groupId)}/${encodeURIComponent(id)}/shares/${encodeURIComponent(memberId)}`, { level });
  private displayPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}`;
  displayProfiles = (groupId: string) => this.call<{ profiles: DisplayProfile[] }>('GET', `${this.displayPath(groupId)}/display-profiles`);
  saveDisplayProfile = (groupId: string, id: string | null, body: SaveDisplayProfileRequest) =>
    id ? this.call<DisplayProfile>('PUT', `${this.displayPath(groupId)}/display-profiles/${encodeURIComponent(id)}`, body) : this.call<DisplayProfile>('POST', `${this.displayPath(groupId)}/display-profiles`, body);
  duplicateDisplayProfile = (groupId: string, id: string, name: string) =>
    this.call<DisplayProfile>('POST', `${this.displayPath(groupId)}/display-profiles/${encodeURIComponent(id)}/duplicate`, { name });
  retireDisplayProfile = (groupId: string, id: string) => this.call<void>('DELETE', `${this.displayPath(groupId)}/display-profiles/${encodeURIComponent(id)}`);
  previewDisplayProfile = (groupId: string, id: string, displayId?: string) =>
    this.call<DisplayPreview>('GET', `${this.displayPath(groupId)}/display-profiles/${encodeURIComponent(id)}/preview${displayId ? `?displayId=${encodeURIComponent(displayId)}` : ''}`);
  displayNotices = (groupId: string) => this.call<{ notices: DisplayNotice[] }>('GET', `${this.displayPath(groupId)}/display-notices`);
  sendDisplayNotice = (groupId: string, body: SendDisplayNoticeRequest) => this.call<DisplayNotice>('POST', `${this.displayPath(groupId)}/display-notices`, body);
  cancelDisplayNotice = (groupId: string, id: string) => this.call<void>('DELETE', `${this.displayPath(groupId)}/display-notices/${encodeURIComponent(id)}`);
  sharedScreens = (groupId: string) => this.call<{ displays: SharedScreen[] }>('GET', `${this.displayPath(groupId)}/displays`);
  saveSharedScreen = (groupId: string, id: string | null, body: SaveSharedScreenRequest) =>
    id ? this.call<SharedScreen>('PUT', `${this.displayPath(groupId)}/displays/${encodeURIComponent(id)}`, body) : this.call<SharedScreen>('POST', `${this.displayPath(groupId)}/displays`, body);
  retireSharedScreen = (groupId: string, id: string) => this.call<void>('DELETE', `${this.displayPath(groupId)}/displays/${encodeURIComponent(id)}`);
  pairDisplay = (groupId: string, id: string, code: string) => this.call<void>('POST', `${this.displayPath(groupId)}/displays/${encodeURIComponent(id)}/pairing`, { code });
  unpairDisplay = (groupId: string, id: string) => this.call<void>('DELETE', `${this.displayPath(groupId)}/displays/${encodeURIComponent(id)}/pairing`);
  // A screen's own calls. They carry the screen's token, never an account's.
  startDisplayPairing = () => this.call<DisplayPairing>('POST', '/v1/display-pairing');
  claimDisplayPairing = (id: string, secret: string) => this.call<DisplayClaim>('POST', `/v1/display-pairing/${encodeURIComponent(id)}/claim`, { secret });
  displayScreen = () => this.call<DisplayScreen>('GET', '/v1/display/screen');
  private launcherPath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/launcher`;
  launcherDevices = (groupId: string) => this.call<{ devices: LauncherDevice[] }>('GET', `${this.launcherPath(groupId)}/devices`);
  saveLauncherDevice = (groupId: string, id: string | null, body: SaveLauncherDeviceRequest) =>
    id ? this.call<LauncherDevice>('PUT', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}`, body) : this.call<LauncherDevice>('POST', `${this.launcherPath(groupId)}/devices`, body);
  retireLauncherDevice = (groupId: string, id: string) => this.call<void>('DELETE', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}`);
  launcherPolicy = (groupId: string, id: string) => this.call<LauncherPolicyView>('GET', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}/policy`);
  saveLauncherPolicy = (groupId: string, id: string, version: number, policy: LauncherPolicy) =>
    this.call<LauncherPolicyView>('PUT', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}/policy`, { version, policy });
  launcherCar = (groupId: string, id: string) => this.call<LauncherCarProfile>('GET', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}/car`);
  saveLauncherCar = (groupId: string, id: string, body: SaveLauncherCarProfileRequest) => this.call<LauncherCarProfile>('PUT', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}/car`, body);
  grantLauncherAccess = (groupId: string, id: string, body: LauncherGrantRequest) => this.call<unknown>('POST', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}/grants`, body);
  revokeLauncherAccess = (groupId: string, id: string, app?: string) =>
    this.call<void>('DELETE', `${this.launcherPath(groupId)}/devices/${encodeURIComponent(id)}/grants${app ? `?app=${encodeURIComponent(app)}` : ''}`);
  launcherRequests = (groupId: string) => this.call<{ requests: LauncherRequest[] }>('GET', `${this.launcherPath(groupId)}/requests`);
  answerLauncherRequest = (groupId: string, id: string, approve: boolean) => this.call<void>('POST', `${this.launcherPath(groupId)}/requests/${encodeURIComponent(id)}/answer`, { approve });
  private timelinePath = (groupId: string) => `/v1/groups/${encodeURIComponent(groupId)}/timelines`;
  timelines = (groupId: string) => this.call<{ timelines: Timeline[] }>('GET', this.timelinePath(groupId));
  saveTimeline = (groupId: string, id: string | null, body: { name: string; zone: string; shared: boolean; applyNow: boolean; blocks: TimelineBlock[] }) =>
    id ? this.call<Timeline>('PUT', `${this.timelinePath(groupId)}/${encodeURIComponent(id)}`, body) : this.call<Timeline>('POST', this.timelinePath(groupId), body);
  retireTimeline = (groupId: string, id: string) => this.call<void>('DELETE', `${this.timelinePath(groupId)}/${encodeURIComponent(id)}`);
  timelineNow = (groupId: string) => this.call<TimelineNow>('GET', `${this.timelinePath(groupId)}/now`);
  timelineAssignments = (groupId: string, id: string) => this.call<{ assignments: Record<string, number[]> }>('GET', `${this.timelinePath(groupId)}/${encodeURIComponent(id)}/assignments`);
  assignTimeline = (groupId: string, id: string, subject: string, weekdays: number[]) =>
    this.call<void>('PUT', `${this.timelinePath(groupId)}/${encodeURIComponent(id)}/assignments/${encodeURIComponent(subject)}`, { weekdays });
  choreAbsences = (groupId: string) => this.call<{ absences: components['schemas']['ChoreAbsence'][] }>('GET', `/v1/groups/${encodeURIComponent(groupId)}/chores/absences`);
  addChoreAbsence = (groupId: string, b: { memberId: string; from: string; until: string; reason?: string }) => this.call<components['schemas']['ChoreAbsence']>('POST', `/v1/groups/${encodeURIComponent(groupId)}/chores/absences`, b);
  setHouseholdAway = (groupId: string, body: { from: string; until: string; reason?: string; except?: string[] }) => this.call<{ people: number }>('POST', `/v1/groups/${encodeURIComponent(groupId)}/chores/absences/household`, body);
  returnFromChoreAbsence = (groupId: string, id: string, day?: string) => this.call<void>('POST', `/v1/groups/${encodeURIComponent(groupId)}/chores/absences/${encodeURIComponent(id)}/return`, day ? { day } : {});
  removeChoreAbsence = (groupId: string, id: string) => this.call<void>('DELETE', `/v1/groups/${encodeURIComponent(groupId)}/chores/absences/${encodeURIComponent(id)}`);
  saveWakeSchedule = (groupId: string, id: string, b: components['schemas']['SaveWakeScheduleRequest']) => this.call<WakeSchedule>('PUT', `/v1/groups/${encodeURIComponent(groupId)}/wake-schedules/${encodeURIComponent(id)}`, b);
  timelineKindAssignments = (groupId: string, id: string) => this.call<{ assignments: Record<string, string[]> }>('GET', `${this.timelinePath(groupId)}/${encodeURIComponent(id)}/kind-assignments`);
  assignTimelineKinds = (groupId: string, id: string, subject: string, kinds: string[]) =>
    this.call<void>('PUT', `${this.timelinePath(groupId)}/${encodeURIComponent(id)}/kind-assignments/${encodeURIComponent(subject)}`, { kinds });
  timerPresets = (groupId: string) => this.call<{ presets: TimerPreset[] }>('GET', `${this.timerPath(groupId)}/presets`);
  saveTimerPreset = (groupId: string, name: string, durationSecs: number) => this.call<TimerPreset>('POST', `${this.timerPath(groupId)}/presets`, { name, durationSecs });
  deleteTimerPreset = (groupId: string, id: string) => this.call<void>('DELETE', `${this.timerPath(groupId)}/presets/${encodeURIComponent(id)}`);
  logout = () => this.call<void>('DELETE', '/v1/session');
}
