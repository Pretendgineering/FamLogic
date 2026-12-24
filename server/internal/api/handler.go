package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/quickadd"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// Identity is what the handlers need from the identity service.
type Identity interface {
	Login(ctx context.Context, username, password, deviceName, deviceKind string) (identity.Session, error)
	Authenticate(ctx context.Context, token string) (identity.Principal, error)
	Logout(ctx context.Context, p identity.Principal) error
	LogoutOthers(ctx context.Context, p identity.Principal) (int, error)
	MyDevices(ctx context.Context, accountID string) ([]identity.MyDevice, error)
	RevokeDevice(ctx context.Context, accountID, deviceID string) error
	ReportApp(ctx context.Context, accountID, deviceID, app, version string) error
	CreatePairingCode(ctx context.Context, creator identity.Principal, targetAccountID string) (identity.PairingCode, error)
	RevokePairingCode(ctx context.Context, p identity.Principal, id string) error
	RedeemPairingCode(ctx context.Context, code, deviceName, deviceKind string) (identity.Session, error)
	Elevate(ctx context.Context, p identity.Principal, password, groupID, code string) (identity.Elevation, error)
	TOTPEnabled(ctx context.Context, accountID string) (bool, error)
	TOTPAvailable() bool
	TOTPBegin(ctx context.Context, p identity.Principal, password string) (identity.TOTPSetup, error)
	TOTPConfirm(ctx context.Context, p identity.Principal, code string) ([]string, error)
	TOTPDisable(ctx context.Context, p identity.Principal, password string) error
	Elevated(ctx context.Context, p identity.Principal) (identity.Elevation, bool, error)
	EndElevation(ctx context.Context, p identity.Principal) error
	RecordElevatedUse(ctx context.Context, p identity.Principal, group, action, detail string) error
	OnGroupSwitch(ctx context.Context, p identity.Principal, newGroupID string) error
	PrivateAccessLog(ctx context.Context, subjectAccountID string) ([]identity.PrivateAccess, error)
	SetupNeeded(ctx context.Context) (bool, error)
	IsServerAdmin(ctx context.Context, accountID string) (bool, error)
	Bootstrap(ctx context.Context, in identity.BootstrapInput) (identity.BootstrapResult, error)
	JoinWithInvitation(ctx context.Context, in identity.JoinInput) (identity.JoinResult, error)
	CreateAppPassword(ctx context.Context, accountID, name string) (identity.AppPassword, string, error)
	AppPasswords(ctx context.Context, accountID string) ([]identity.AppPassword, error)
	RevokeAppPassword(ctx context.Context, accountID, id string) error
}

// Groups is the group workspace's server side.
type Groups interface {
	Create(ctx context.Context, accountID, groupName, displayName string) (groups.Summary, error)
	List(ctx context.Context, accountID string) ([]groups.Summary, error)
	Switch(ctx context.Context, accountID, groupID string) (groups.Summary, error)
	Invite(ctx context.Context, accountID, groupID string) (groups.Invitation, error)
	InviteWith(ctx context.Context, accountID, groupID string, o groups.InviteOptions) (groups.Invitation, error)
	Invitations(ctx context.Context, accountID, groupID string) ([]groups.InvitationStatus, error)
	RevokeInvitation(ctx context.Context, accountID, invitationID string) error
	Preview(ctx context.Context, token string) (groups.InvitationPreview, error)
	Accept(ctx context.Context, accountID, token, displayName string) (groups.Summary, error)
	Members(ctx context.Context, accountID, groupID string) ([]groups.Member, error)
	Leave(ctx context.Context, accountID, groupID string) error
	Suspend(ctx context.Context, actorAccountID, groupID, membershipID, reason string, until *time.Time, confirmed bool) error
	Reinstate(ctx context.Context, actorAccountID, groupID, membershipID string, confirmed bool) error
	Remove(ctx context.Context, actorAccountID, groupID, membershipID string) error
	Archive(ctx context.Context, accountID, groupID string, confirmed bool) error
	Reactivate(ctx context.Context, accountID, groupID string, confirmed bool) error
	RequestDeletion(ctx context.Context, accountID, groupID string, confirmed bool) error
	ApproveDeletion(ctx context.Context, accountID, groupID string, confirmed bool) error
	CancelDeletion(ctx context.Context, accountID, groupID string, confirmed bool) error
	SetAdmin(ctx context.Context, actorAccountID, groupID, membershipID string, admin, confirmed bool) (groups.Member, error)
}

func membership(x groups.Summary) GroupMembership {
	return GroupMembership{GroupId: x.GroupID, GroupName: x.GroupName, MembershipId: x.MembershipID, DisplayName: x.DisplayName, IsGroupAdmin: x.IsGroupAdmin, Archived: x.Archived, DeletionState: GroupMembershipDeletionState(x.DeletionState), Suspended: x.Suspended}
}

// Policy is the capability catalog and the presets and overrides on top of it.
type Policy interface {
	Catalog() *policy.Catalog
	SetPreset(ctx context.Context, actorAccountID, groupID, membershipID, preset string) error
	SetOverride(ctx context.Context, actorAccountID, groupID, membershipID, area, action, state string) error
	Effective(ctx context.Context, requesterAccountID, groupID, membershipID string) ([]policy.Entry, error)
	Presets(ctx context.Context, accountID, groupID string) ([]policy.GroupPreset, error)
	CreatePreset(ctx context.Context, actorAccountID, groupID, label, copyFrom string, changes []policy.Change) (string, error)
	UpdatePreset(ctx context.Context, actorAccountID, groupID, presetID string, changes []policy.Change) error
	PreviewPresetChange(ctx context.Context, actorAccountID, groupID, presetID string, changes []policy.Change) ([]policy.Impact, error)
	ResetOverrides(ctx context.Context, actorAccountID, groupID, membershipID string, only []policy.Grant) error
}

// Check is one readiness check: it returns a plain-words problem, or "" when fine.
type Check func(ctx context.Context) string

// Deps is what the handlers need. Version is the server version.
type Deps struct {
	Version  string
	Checks   []Check
	Identity Identity
	Groups   Groups
	Policy   Policy
	// Live gives the event stream the heads of a person's groups. Nil leaves the stream off.
	Live Live
	// Outbox serves a device its waiting alerts and adds a notice event to the stream. Nil leaves both off.
	Outbox Outbox
	// Changes serves the change feed. Nil leaves it off.
	Changes Changes
	// Home serves saved Home layouts. Nil leaves them off.
	Home Home
	// Tasks serves tasks. Nil leaves them off.
	Tasks TaskService
	// Profiles serves profile cards and their sections. Nil leaves them off.
	Profiles ProfileService
	// Maintenance serves assets, service rules, history and meter readings. Nil leaves them off.
	Maintenance MaintenanceService
	// Dietary serves per-person dietary tags and the meal check. Nil leaves them off.
	Dietary DietaryService
	// Meetings serves Family Meetings. Nil leaves them off.
	Meetings MeetingService
	// Vault serves the vault folder's editor and review list. Nil leaves them off.
	Vault VaultService
	// Chores serves chores and their occurrences. Nil leaves them off.
	Chores ChoreService
	// Snoozes serves a person's own snoozed reminders. Nil leaves them off.
	Snoozes SnoozeService
	// Audit serves the audit log to an elevated Server Admin. Nil leaves it off.
	Audit AuditService
	// Timers serves timers and stopwatches. Nil leaves them off.
	Timers TimerService
	// Progress serves the Progress Tracker. Nil leaves it off.
	Progress ProgressService
	// Health serves each person's own health entries. Nil leaves it off.
	Health HealthService
	// Ledger serves Budget's personal ledger. Nil leaves it off.
	Ledger LedgerService
	// HouseholdBills serves the family's shared bills with the same calls as the personal ledger's bills. Nil leaves them off.
	HouseholdBills LedgerService
	// Export serves Export My Data. Nil leaves it off.
	Export ExportService
	// DayProfiles serves the kinds of day and their assignments. Nil leaves them off.
	DayProfiles DayProfileService
	// Places serves saved places on the map. Nil leaves them off.
	Places PlacesService
	// Location serves location sharing. Nil leaves it off.
	Location LocationService
	// PrivacyZones serves private location zones. Nil leaves them off.
	PrivacyZones PrivacyZoneService
	// Settings serves a person's own settings in a group. Nil leaves it off.
	Settings PersonalSettings
	// AwayShared says which of the members are away now and chose to let the group see it (member id to
	// the last day away). Nil shows nobody.
	AwayShared func(ctx context.Context, group string, members []string, at time.Time) map[string]string
	// Agents manages agent credentials. Nil leaves it off.
	Agents AgentService
	// Webhooks is outgoing webhooks for agent credentials; nil leaves the routes out.
	Webhooks WebhookService
	// AgentAuth accepts an agent credential on the few routes that opt in. Nil refuses every credential.
	AgentAuth AgentAuth
	// MCP serves the Model Context Protocol door for agent credentials. Nil leaves it off.
	MCP MCPGroups
	// PlaceReminders serves personal place reminders. Nil leaves them off.
	PlaceReminders PlaceReminderService
	// MapServices serves the outside map services, off until a server admin switches them on. Nil leaves them off.
	MapServices MapServicesService
	// AppUpdates offers the signed Android apps this server was built with. Nil leaves the routes out.
	AppUpdates AppUpdateService
	// Journeys serves "I'm leaving now" and ETA sharing. Nil leaves them off.
	Journeys JourneyService
	// Chat serves conversations and messages. Nil leaves them off.
	Chat ChatService
	// Safety serves check-ins and arrival windows. Nil leaves them off.
	Safety SafetyService
	// Blobs serves file uploads and downloads. Nil leaves them off.
	Blobs BlobService
	// BlobMaxBytes is the largest upload; 0 means the default.
	BlobMaxBytes int64
	// Timelines serves timelines. Nil leaves them off.
	Timelines TimelineService
	// WakeClock serves the Wake Up Clock. Nil leaves it off.
	WakeClock WakeClockService
	// Displays serves display profiles and shared screens. Nil leaves them off.
	Displays DisplayService
	// Launcher serves Launcher devices, guardian rules and requests. Nil leaves them off.
	Launcher LauncherService
	// Recipes serves recipes. Nil leaves them off.
	Recipes RecipeService
	// Meals serves the meal plan. Nil leaves it off.
	Meals MealService
	// Trips serves the trip planner. Nil leaves it off.
	Trips TripService
	// Pantry serves stock. Nil leaves it off. MealHandoff adds the plan's ingredients to a checklist.
	Pantry PantryService
	// Stores keeps each store's aisle order and groups a checklist by it. Nil leaves it off.
	Stores      StoreService
	MealHandoff MealHandoff
	// Tools serves the tool catalog and shortcuts. Nil leaves them off.
	Tools ToolService
	// Routines serves the routine bank and runs. Nil leaves them off.
	Routines RoutineService
	// Rewards serves the star ledger and reward catalog. Nil leaves them off.
	Rewards RewardService
	// Kudos serves thank-yous between members. Nil leaves them off.
	Kudos KudosService
	// Feed serves the Family Feed. Nil leaves it off.
	Feed FeedService
	// Board serves the Bulletin Board. Nil leaves it off.
	Board BoardService
	// ScreenIdentity serves PINs for shared screens and identifying at a screen. Nil leaves them off.
	ScreenIdentity ScreenIdentityService
	// Immich serves the server admin's allow-list of outside addresses and Immich
	// sources for picture frames. Nil leaves them off.
	Immich ImmichService
	// Cameras serves the household camera registry, viewing grants and snapshots. Nil leaves them off.
	Cameras CameraService
	// Albums serves photo albums and the pictures a paired screen shows. Nil leaves them off.
	Albums AlbumService
	// Polls serves shared polls. Nil leaves them off.
	Polls PollService
	// Search and SearchHistory serve Universal Search. Nil leaves it off.
	Search        *search.Service
	SearchHistory *search.History
	// Calendar serves calendars and events. Nil leaves them off.
	Calendar CalendarService
	// CalDAV is the calendar-app door (/dav/ and /.well-known/caldav). Nil leaves it off.
	CalDAV interface{ Register(*http.ServeMux) }
	// Unread serves the group switcher's counters. Nil leaves them off.
	Unread Unread
	// RecoveryKit makes the recovery kit. Nil leaves it off.
	RecoveryKit RecoveryKit
	// BackupDestinations manages where backups are copied. Nil leaves it off.
	BackupDestinations BackupDestinations
	// Console serves the server administration page. Nil leaves it off.
	Console ServerConsole
	// Web serves the web app on every path no API route claims. Nil leaves it off.
	Web http.Handler
	// Push serves Web Push registration. Nil leaves it off.
	Push Push
	// StreamTick is how often the event stream looks for changes and re-checks the device. Zero means one second.
	StreamTick time.Duration
	// SetupPassword guards first-run setup (spec 06B). Empty turns setup off:
	// nobody who can reach the server can claim it.
	SetupPassword string
	// Demo marks a demo server; the web app shows a banner.
	Demo bool
}

// Handler serves the routes defined in contracts/openapi.yaml, using the
// generated types for every response body.
func Handler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, Health{Status: HealthStatusOk})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		problems := []string{}
		for _, c := range d.Checks {
			if p := c(r.Context()); p != "" {
				problems = append(problems, p)
			}
		}
		if len(problems) > 0 {
			writeJSON(w, http.StatusServiceUnavailable, NotReady{Status: NotReadyStatusNotReady, Problems: problems})
			return
		}
		writeJSON(w, http.StatusOK, Health{Status: HealthStatusOk})
	})
	mux.HandleFunc("GET /v1/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, Ping{Status: PingStatusOk, Version: d.Version})
	})
	if d.Identity != nil {
		identityRoutes(mux, d.Identity, newSetupGuard(d.SetupPassword), d.Groups, d.Policy, d.Demo, func(ctx context.Context, a records.Actor) {
			// A new group starts with one calendar for everyone, so the calendar is usable
			// at once. Best effort: the group exists either way, and the change id makes
			// a repeat a no-op.
			if d.Calendar != nil {
				_, _ = d.Calendar.CreateCalendar(ctx, a, calendar.CalendarInput{Name: "Family", Color: "blue", Audience: &policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: "family-calendar:" + a.GroupID})
			}
		}, d.AwayShared)
		if d.BackupDestinations != nil {
			backupDestinationRoutes(mux, d.Identity, d.BackupDestinations)
		}
		if d.Console != nil {
			serverConsoleRoutes(mux, d.Identity, d.Console)
		}
		if d.RecoveryKit != nil {
			recoveryKitRoutes(mux, d.Identity, d.RecoveryKit)
		}
		if d.Changes != nil {
			changeRoutes(mux, d.Identity, d.Changes)
		}
		if d.Home != nil && d.Groups != nil {
			homeRoutes(mux, d.Identity, d.Groups, d.Home)
			if hs, ok := d.Home.(HomeShare); ok {
				homeShareRoutes(mux, d.Identity, d.Groups, hs)
			}
		}
		if d.Tasks != nil && d.Groups != nil {
			taskRoutes(mux, d.Identity, d.Groups, d.Tasks, d.AgentAuth)
			if d.MCP != nil {
				mcpRoutes(mux, d.Groups, d.MCP, d.Tasks, d.Calendar, d.Meals, d.Recipes, d.Pantry)
			}
			if tt, ok := d.Tasks.(TemplateService); ok {
				templateRoutes(mux, d.Identity, d.Groups, tt)
			}
		}
		if d.Profiles != nil && d.Groups != nil {
			profileRoutes(mux, d.Identity, d.Groups, d.Profiles)
			contactRoutes(mux, d.Identity, d.Groups, d.Profiles)
		}
		if d.Maintenance != nil && d.Groups != nil {
			maintenanceRoutes(mux, d.Identity, d.Groups, d.Maintenance)
		}
		if d.Dietary != nil && d.Groups != nil {
			dietaryRoutes(mux, d.Identity, d.Groups, d.Dietary)
		}
		if d.Meetings != nil && d.Groups != nil {
			meetingRoutes(mux, d.Identity, d.Groups, d.Meetings)
		}
		if d.Vault != nil && d.Groups != nil {
			vaultRoutes(mux, d.Identity, d.Groups, d.Vault)
		}
		if d.Chores != nil && d.Groups != nil {
			choreRoutes(mux, d.Identity, d.Groups, d.Chores)
		}
		if d.DayProfiles != nil && d.Groups != nil {
			dayProfilesRoutes(mux, d.Identity, d.Groups, d.DayProfiles)
		}
		if d.Export != nil && d.Groups != nil {
			exportRoutes(mux, d.Identity, d.Groups, d.Export)
		}
		if d.Progress != nil && d.Groups != nil {
			progressRoutes(mux, d.Identity, d.Groups, d.Progress)
		}
		if d.Health != nil && d.Groups != nil {
			healthRoutes(mux, d.Identity, d.Groups, d.Health)
		}
		if d.Ledger != nil && d.Groups != nil {
			ledgerRoutes(mux, d.Identity, d.Groups, d.Ledger, d.HouseholdBills)
		}
		if d.PlaceReminders != nil && d.Groups != nil {
			placeReminderRoutes(mux, d.Identity, d.Groups, d.PlaceReminders)
		}
		if d.MapServices != nil && d.Groups != nil {
			mapServiceRoutes(mux, d.Identity, d.Groups, d.MapServices)
		}
		if d.AppUpdates != nil {
			appUpdateRoutes(mux, d.Identity, d.AppUpdates)
		}
		if d.Journeys != nil && d.Groups != nil {
			journeyRoutes(mux, d.Identity, d.Groups, d.Journeys)
		}
		if d.Safety != nil && d.Groups != nil {
			safetyRoutes(mux, d.Identity, d.Groups, d.Safety)
		}
		if d.Chat != nil && d.Groups != nil {
			chatRoutes(mux, d.Identity, d.Groups, d.Chat)
		}
		if d.Agents != nil && d.Groups != nil {
			agentRoutes(mux, d.Identity, d.Groups, d.Agents)
		}
		if d.Webhooks != nil && d.Groups != nil {
			webhookRoutes(mux, d.Identity, d.Groups, d.Webhooks)
		}
		if d.Settings != nil && d.Groups != nil {
			mySettingsRoutes(mux, d.Identity, d.Groups, d.Settings)
		}
		if d.Location != nil && d.Groups != nil {
			locationRoutes(mux, d.Identity, d.Groups, d.Location)
		}
		if d.PrivacyZones != nil && d.Groups != nil {
			privacyZoneRoutes(mux, d.Identity, d.Groups, d.PrivacyZones)
		}
		if d.Places != nil && d.Groups != nil {
			placeRoutes(mux, d.Identity, d.Groups, d.Places)
		}
		if d.Audit != nil {
			auditRoutes(mux, d.Identity, d.Audit)
		}
		if d.Snoozes != nil && d.Groups != nil {
			snoozeRoutes(mux, d.Identity, d.Groups, d.Snoozes)
		}
		if d.Timers != nil && d.Groups != nil {
			timerRoutes(mux, d.Identity, d.Groups, d.Timers)
		}
		if d.Blobs != nil && d.Groups != nil {
			blobRoutes(mux, d.Identity, d.Groups, d.Blobs, d.BlobMaxBytes)
		}
		if d.Timelines != nil && d.Groups != nil {
			timelineRoutes(mux, d.Identity, d.Groups, d.Timelines)
		}
		if d.WakeClock != nil && d.Groups != nil {
			wakeRoutes(mux, d.Identity, d.Groups, d.WakeClock)
		}
		if d.Launcher != nil && d.Groups != nil {
			launcherRoutes(mux, d.Identity, d.Groups, d.Launcher)
		}
		if d.Displays != nil {
			var pictures any = d.Albums
			if d.Immich != nil {
				pictures = d.Immich
			}
			displayScreenRoutes(mux, d.Displays, ScreenReaders{Calendar: d.Calendar, Meals: d.Meals, Board: d.Board, Wake: d.WakeClock, People: d.Profiles, Tasks: d.Tasks, Maintenance: d.Maintenance, Albums: pictures, Timelines: d.Timelines, Feed: d.Feed, Identity: d.ScreenIdentity, Cameras: d.Cameras})
		}
		if d.ScreenIdentity != nil && d.Groups != nil {
			screenPinRoutes(mux, d.Identity, d.Groups, d.ScreenIdentity)
		}
		if d.Immich != nil && d.Albums != nil && d.Groups != nil {
			immichRoutes(mux, d.Identity, d.Groups, d.Albums, d.Immich)
		}
		if d.Cameras != nil && d.Groups != nil {
			cameraRoutes(mux, d.Identity, d.Groups, d.Cameras)
		}
		if d.Displays != nil && d.Groups != nil {
			displayRoutes(mux, d.Identity, d.Groups, d.Displays)
		}
		if d.Recipes != nil && d.Groups != nil {
			recipeRoutes(mux, d.Identity, d.Groups, d.Recipes, d.AgentAuth)
		}
		if d.Meals != nil && d.Groups != nil {
			mealRoutes(mux, d.Identity, d.Groups, d.Meals, d.AgentAuth)
		}
		if d.Trips != nil && d.Groups != nil {
			tripRoutes(mux, d.Identity, d.Groups, d.Trips)
		}
		if d.Stores != nil && d.Groups != nil {
			storeRoutes(mux, d.Identity, d.Groups, d.Stores)
		}
		if d.Pantry != nil && d.Groups != nil {
			pantryRoutes(mux, d.Identity, d.Groups, d.Pantry, d.MealHandoff, d.AgentAuth)
		}
		if d.Tools != nil && d.Groups != nil {
			toolRoutes(mux, d.Identity, d.Groups, d.Tools)
		}
		if d.Routines != nil && d.Groups != nil {
			routineRoutes(mux, d.Identity, d.Groups, d.Routines)
		}
		if d.Rewards != nil && d.Groups != nil {
			rewardRoutes(mux, d.Identity, d.Groups, d.Rewards)
		}
		if d.Kudos != nil && d.Groups != nil {
			kudosRoutes(mux, d.Identity, d.Groups, d.Kudos)
		}
		if d.Search != nil && d.SearchHistory != nil {
			searchRoutes(mux, d.Identity, d.Search, d.SearchHistory)
		}
		if d.Board != nil && d.Groups != nil {
			boardRoutes(mux, d.Identity, d.Groups, d.Board)
		}
		if d.Albums != nil && d.Groups != nil {
			albumRoutes(mux, d.Identity, d.Groups, d.Albums)
		}
		if d.Polls != nil && d.Groups != nil {
			pollRoutes(mux, d.Identity, d.Groups, d.Polls)
		}
		if d.Feed != nil && d.Groups != nil {
			feedRoutes(mux, d.Identity, d.Groups, d.Feed)
			if fs, ok := d.Feed.(FeedSettingsService); ok {
				feedSettingsRoutes(mux, d.Identity, d.Groups, fs)
			}
			if fm, ok := d.Feed.(FeedMemoriesService); ok {
				feedMemoriesRoutes(mux, d.Identity, d.Groups, fm)
			}
		}
		if d.Calendar != nil && d.Groups != nil {
			calendarRoutes(mux, d.Identity, d.Groups, d.Calendar, d.AgentAuth)
		}
		if d.Unread != nil && d.Groups != nil {
			unreadRoutes(mux, d.Identity, d.Groups, d.Unread)
		}
		if d.Policy != nil {
			policyRoutes(mux, d.Identity, d.Policy)
		}
		if d.Push != nil {
			pushRoutes(mux, d.Identity, d.Push)
		}
		if d.Live != nil {
			eventRoutes(mux, d.Identity, d.Live, d.Outbox, d.StreamTick)
		}
		if d.Outbox != nil {
			notificationRoutes(mux, d.Identity, d.Outbox)
		}
	}
	if d.CalDAV != nil {
		d.CalDAV.Register(mux)
	}
	if d.Web != nil {
		mux.Handle("GET /", d.Web)
	}
	if d.Audit != nil {
		return auditing(mux, d.Identity, d.Audit)
	}
	return mux
}

const maxBody = 64 << 10

func identityRoutes(mux *http.ServeMux, id Identity, guard *setupGuard, gs Groups, pol Policy, demo bool, groupStarted func(context.Context, records.Actor), awayShared func(ctx context.Context, group string, members []string, at time.Time) map[string]string) {
	mux.HandleFunc("GET /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		need, err := id.SetupNeeded(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, SetupStatus{NeedsSetup: need, SetupEnabled: guard.enabled(), Demo: &demo})
	})
	mux.HandleFunc("POST /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		var req SetupRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "send a username, a password and a group name")
			return
		}
		// Already set up is answered first, so the password is never a way to
		// learn anything about a finished server.
		need, err := id.SetupNeeded(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if !need {
			writeError(w, http.StatusConflict, "this server is already set up")
			return
		}
		switch guard.check(req.SetupPassword) {
		case setupOff:
			writeError(w, http.StatusForbidden, "setup is turned off. Set FAMLOGIC_SETUP_PASSWORD on the server, restart it, and try again")
			return
		case setupTooMany:
			writeError(w, http.StatusTooManyRequests, "too many wrong setup passwords. Wait a minute and try again")
			return
		case setupWrong:
			writeError(w, http.StatusForbidden, "the setup password is not right")
			return
		}
		in := identity.BootstrapInput{Username: req.Username, Password: req.Password, GroupName: req.GroupName}
		if req.DisplayName != nil {
			in.DisplayName = *req.DisplayName
		}
		if req.DeviceName != nil {
			in.DeviceName = *req.DeviceName
		}
		if req.DeviceKind != nil {
			in.DeviceKind = string(*req.DeviceKind)
		}
		res, err := id.Bootstrap(r.Context(), in)
		switch {
		case errors.Is(err, identity.ErrAlreadySetUp):
			writeError(w, http.StatusConflict, "this server is already set up")
		case errors.Is(err, identity.ErrInvalidUsername), errors.Is(err, identity.ErrWeakPassword), errors.Is(err, identity.ErrInvalidSetup):
			writeError(w, http.StatusBadRequest, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusCreated, SetupResponse{
				Token: res.Session.Token, ExpiresAt: res.Session.ExpiresAt, AccountId: res.Account.ID,
				DeviceId: res.Session.DeviceID, GroupId: res.Group.ID, MembershipId: res.Membership.ID,
			})
		}
	})
	mux.HandleFunc("POST /v1/session", func(w http.ResponseWriter, r *http.Request) {
		var req LoginRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		if err := dec.Decode(&req); err != nil || req.Username == "" || req.Password == "" {
			writeError(w, http.StatusBadRequest, "send a username and a password")
			return
		}
		kind := "other"
		if req.DeviceKind != nil {
			kind = string(*req.DeviceKind)
		}
		name := ""
		if req.DeviceName != nil {
			name = *req.DeviceName
		}
		sess, err := id.Login(r.Context(), req.Username, req.Password, name, kind)
		switch {
		case errors.Is(err, identity.ErrBadCredentials):
			writeError(w, http.StatusUnauthorized, "wrong username or password")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, LoginResponse{Token: sess.Token, ExpiresAt: sess.ExpiresAt, AccountId: sess.AccountID, DeviceId: sess.DeviceID})
		}
	})
	mux.HandleFunc("DELETE /v1/session", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := id.Logout(r.Context(), p); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("DELETE /v1/session/others", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		n, err := id.LogoutOthers(r.Context(), p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, LogoutOthersResponse{Revoked: n})
	}))
	mux.HandleFunc("GET /v1/me/devices", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		list, err := id.MyDevices(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := make([]MyDevice, 0, len(list))
		for _, d := range list {
			out = append(out, MyDevice{Id: d.ID, Name: d.Name, Kind: d.Kind, AddedAt: d.Added, LastSeenAt: d.LastSeen, ThisDevice: d.ID == p.DeviceID, App: optional(d.App), AppVersion: optional(d.Version)})
		}
		writeJSON(w, http.StatusOK, MyDeviceList{Items: out})
	}))
	mux.HandleFunc("PUT /v1/me/devices/current", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in ReportApp
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "the request was not understood")
			return
		}
		switch err := id.ReportApp(r.Context(), p.AccountID, p.DeviceID, in.App, in.Version); {
		case errors.Is(err, identity.ErrBadApp):
			writeError(w, http.StatusBadRequest, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	mux.HandleFunc("DELETE /v1/me/devices/{deviceId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		err := id.RevokeDevice(r.Context(), p.AccountID, r.PathValue("deviceId"))
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "that device was not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/pairing-codes", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var req CreatePairingCodeRequest
		if r.ContentLength != 0 {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, "the request was not understood")
				return
			}
		}
		target := ""
		if req.AccountId != nil {
			target = *req.AccountId
		}
		pc, err := id.CreatePairingCode(r.Context(), p, target)
		switch {
		case errors.Is(err, identity.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you can't pair a device for that account")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusCreated, PairingCode{Id: pc.ID, Code: pc.Code, AccountId: pc.AccountID, ExpiresAt: pc.ExpiresAt})
		}
	}))
	mux.HandleFunc("DELETE /v1/pairing-codes/{id}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		switch err := id.RevokePairingCode(r.Context(), p, r.PathValue("id")); {
		case errors.Is(err, identity.ErrInvalidCode):
			writeError(w, http.StatusNotFound, "no unused code of yours has that ID")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	mux.HandleFunc("POST /v1/pairing", func(w http.ResponseWriter, r *http.Request) {
		var req RedeemPairingCodeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil || req.Code == "" {
			writeError(w, http.StatusBadRequest, "send the pairing code")
			return
		}
		name, kind := "", "other"
		if req.DeviceName != nil {
			name = *req.DeviceName
		}
		if req.DeviceKind != nil {
			kind = string(*req.DeviceKind)
		}
		sess, err := id.RedeemPairingCode(r.Context(), req.Code, name, kind)
		switch {
		case errors.Is(err, identity.ErrTooManyTries):
			writeError(w, http.StatusTooManyRequests, "too many wrong codes; wait a minute and try again")
		case errors.Is(err, identity.ErrInvalidCode):
			writeError(w, http.StatusUnauthorized, "that code does not work")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, LoginResponse{Token: sess.Token, ExpiresAt: sess.ExpiresAt, AccountId: sess.AccountID, DeviceId: sess.DeviceID})
		}
	})
	if g := gs; g != nil {
		mux.HandleFunc("GET /v1/groups", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			list, err := g.List(r.Context(), p.AccountID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "something went wrong")
				return
			}
			out := make([]GroupMembership, 0, len(list))
			for _, x := range list {
				out = append(out, membership(x))
			}
			writeJSON(w, http.StatusOK, GroupList{Groups: out})
		}))
		mux.HandleFunc("POST /v1/groups", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			var in CreateGroupRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "send a group name and your display name")
				return
			}
			x, err := g.Create(r.Context(), p.AccountID, in.Name, in.DisplayName)
			switch {
			case errors.Is(err, groups.ErrNotAllowed):
				writeError(w, http.StatusForbidden, "this account may not create groups")
			case err != nil && strings.Contains(err.Error(), "needs a name"):
				writeError(w, http.StatusBadRequest, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				groupStarted(r.Context(), records.Actor{AccountID: p.AccountID, GroupID: x.GroupID})
				writeJSON(w, http.StatusCreated, membership(x))
			}
		}))
		mux.HandleFunc("GET /v1/groups/{groupId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			x, err := g.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
			switch {
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such group")
			case err == nil && x.Suspended:
				writeError(w, http.StatusForbidden, groups.ErrSuspended.Error())
			case err == nil && id.OnGroupSwitch(r.Context(), p, x.GroupID) != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				writeJSON(w, http.StatusOK, membership(x))
			}
		}))
	}
	if g := gs; g != nil {
		mux.HandleFunc("POST /v1/groups/{groupId}/invitations", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			var in CreateInvitationRequest
			if r.ContentLength != 0 {
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, "the request was not understood")
					return
				}
			}
			opts := groups.InviteOptions{}
			if in.Preset != nil {
				opts.Preset = *in.Preset
			}
			if in.NeedsApproval != nil {
				opts.NeedsApproval = *in.NeedsApproval
			}
			if opts.Preset != "" && opts.Preset != "friend" {
				ok := false
				if pol != nil {
					if list, err := pol.Presets(r.Context(), p.AccountID, r.PathValue("groupId")); err == nil {
						for _, x := range list {
							ok = ok || x.ID == opts.Preset
						}
					}
				}
				if !ok {
					writeError(w, http.StatusBadRequest, "this group has no such role")
					return
				}
			}
			inv, err := g.InviteWith(r.Context(), p.AccountID, r.PathValue("groupId"), opts)
			switch {
			case errors.Is(err, groups.ErrNotAllowed):
				writeError(w, http.StatusForbidden, "only a Group Admin can invite")
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				writeJSON(w, http.StatusCreated, Invitation{Id: inv.ID, Token: inv.Token, ExpiresAt: inv.ExpiresAt})
			}
		}))
		mux.HandleFunc("GET /v1/groups/{groupId}/invitations", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			list, err := g.Invitations(r.Context(), p.AccountID, r.PathValue("groupId"))
			switch {
			case errors.Is(err, groups.ErrNotAllowed):
				writeError(w, http.StatusForbidden, "only a Group Admin can see invitations")
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				out := make([]InvitationStatus, 0, len(list))
				for _, x := range list {
					out = append(out, InvitationStatus{Id: x.ID, Status: InvitationStatusStatus(x.Status), ExpiresAt: x.ExpiresAt, Preset: x.Preset, NeedsApproval: x.NeedsApproval})
				}
				writeJSON(w, http.StatusOK, InvitationList{Invitations: out})
			}
		}))
		mux.HandleFunc("DELETE /v1/invitations/{invitationId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			switch err := g.RevokeInvitation(r.Context(), p.AccountID, r.PathValue("invitationId")); {
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such invitation")
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}))
		mux.HandleFunc("GET /v1/groups/{groupId}/members", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			list, err := g.Members(r.Context(), p.AccountID, r.PathValue("groupId"))
			switch {
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such group")
			case errors.Is(err, groups.ErrSuspended):
				writeError(w, http.StatusForbidden, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				out := make([]Member, 0, len(list))
				var away map[string]string
				if awayShared != nil {
					ids := make([]string, 0, len(list))
					for _, m := range list {
						ids = append(ids, m.MembershipID)
					}
					away = awayShared(r.Context(), r.PathValue("groupId"), ids, time.Now().UTC())
				}
				for _, m := range list {
					mem := Member{MembershipId: m.MembershipID, DisplayName: m.DisplayName, IsGroupAdmin: m.IsGroupAdmin, Suspended: m.Suspended}
					if u, ok := away[m.MembershipID]; ok {
						mem.AwayUntil = &u
					}
					if m.Preset != "" {
						pr := m.Preset
						mem.Preset = &pr
						aw := m.AwaitingApproval
						mem.AwaitingApproval = &aw
					}
					out = append(out, mem)
				}
				writeJSON(w, http.StatusOK, MemberList{Members: out})
			}
		}))
		mux.HandleFunc("POST /v1/groups/{groupId}/quickadd/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			var req QuickAddRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" || len(req.Text) > 300 {
				writeError(w, http.StatusBadRequest, "send a line of up to 300 characters")
				return
			}
			loc := time.UTC
			if req.Zone != nil && *req.Zone != "" {
				l, err := time.LoadLocation(*req.Zone)
				if err != nil {
					writeError(w, http.StatusBadRequest, "unknown time zone")
					return
				}
				loc = l
			}
			list, err := g.Members(r.Context(), p.AccountID, r.PathValue("groupId"))
			switch {
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such group")
			case errors.Is(err, groups.ErrSuspended):
				writeError(w, http.StatusForbidden, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				var who []quickadd.Member
				for _, m := range list {
					if !m.Suspended {
						who = append(who, quickadd.Member{ID: m.MembershipID, Name: m.DisplayName})
					}
				}
				pv := quickadd.Parse(req.Text, time.Now().In(loc), who)
				out := QuickAddPreview{Destination: QuickAddPreviewDestination(pv.Destination), Title: pv.Title, Ready: pv.Ready()}
				if pv.Date != "" {
					out.Date = &pv.Date
				}
				if pv.Time != "" {
					out.Time = &pv.Time
				}
				if pv.Repeat != "" {
					out.Repeat = &pv.Repeat
				}
				if len(pv.People) > 0 {
					out.People = &pv.People
				}
				if len(pv.Questions) > 0 {
					qs := make([]QuickAddQuestion, 0, len(pv.Questions))
					for _, q := range pv.Questions {
						qq := QuickAddQuestion{Field: QuickAddQuestionField(q.Field), Message: q.Message}
						if len(q.Options) > 0 {
							o := q.Options
							qq.Options = &o
						}
						qs = append(qs, qq)
					}
					out.Questions = &qs
				}
				writeJSON(w, http.StatusOK, out)
			}
		}))
		mux.HandleFunc("PUT /v1/groups/{groupId}/members/{membershipId}/admin", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			var in SetGroupAdminRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "send isGroupAdmin and confirmed")
				return
			}
			m, err := g.SetAdmin(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("membershipId"), in.IsGroupAdmin, in.Confirmed)
			switch {
			case errors.Is(err, groups.ErrNotConfirmed):
				writeError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, groups.ErrNotAllowed):
				writeError(w, http.StatusForbidden, "only a Group Admin can change Group Admins")
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such member")
			case errors.Is(err, groups.ErrLastGroupAdmin):
				writeError(w, http.StatusConflict, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				writeJSON(w, http.StatusOK, Member{MembershipId: m.MembershipID, DisplayName: m.DisplayName, IsGroupAdmin: m.IsGroupAdmin, Suspended: m.Suspended})
			}
		}))
		ending := func(w http.ResponseWriter, err error) {
			switch {
			case errors.Is(err, groups.ErrNotAllowed):
				writeError(w, http.StatusForbidden, "only a Group Admin can remove members")
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such member")
			case errors.Is(err, groups.ErrLastGroupAdmin), errors.Is(err, groups.ErrCannotRemoveSelf):
				writeError(w, http.StatusConflict, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}
		mux.HandleFunc("DELETE /v1/groups/{groupId}/membership", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			ending(w, g.Leave(r.Context(), p.AccountID, r.PathValue("groupId")))
		}))
		mux.HandleFunc("DELETE /v1/groups/{groupId}/members/{membershipId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			ending(w, g.Remove(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("membershipId")))
		}))
		mux.HandleFunc("PUT /v1/groups/{groupId}/members/{membershipId}/suspension", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			var in SetSuspensionRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "send suspended and confirmed")
				return
			}
			gid, mid := r.PathValue("groupId"), r.PathValue("membershipId")
			var err error
			if in.Suspended {
				reason := ""
				if in.Reason != nil {
					reason = *in.Reason
				}
				err = g.Suspend(r.Context(), p.AccountID, gid, mid, reason, in.Until, in.Confirmed)
			} else {
				err = g.Reinstate(r.Context(), p.AccountID, gid, mid, in.Confirmed)
			}
			switch {
			case errors.Is(err, groups.ErrNotConfirmed):
				writeError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, groups.ErrNotAllowed):
				writeError(w, http.StatusForbidden, "only a Group Admin can suspend members")
			case errors.Is(err, groups.ErrNotFound):
				writeError(w, http.StatusNotFound, "no such member")
			case errors.Is(err, groups.ErrWrongState):
				writeError(w, http.StatusConflict, "a Group Admin or yourself cannot be suspended")
			case err != nil && strings.Contains(err.Error(), "in the future"):
				writeError(w, http.StatusBadRequest, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}))
		closing := func(pattern string, act func(ctx context.Context, accountID, groupID string, confirmed bool) error) {
			mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
				var in ConfirmRequest
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, "send confirmed")
					return
				}
				switch err := act(r.Context(), p.AccountID, r.PathValue("groupId"), in.Confirmed); {
				case errors.Is(err, groups.ErrNotConfirmed):
					writeError(w, http.StatusBadRequest, err.Error())
				case errors.Is(err, groups.ErrNotAllowed):
					writeError(w, http.StatusForbidden, "only a Group Admin can do that")
				case errors.Is(err, groups.ErrWrongState), errors.Is(err, groups.ErrNeedsSecondAdmin):
					writeError(w, http.StatusConflict, err.Error())
				case err != nil:
					writeError(w, http.StatusInternalServerError, "something went wrong")
				default:
					w.WriteHeader(http.StatusNoContent)
				}
			}))
		}
		closing("POST /v1/groups/{groupId}/archive", g.Archive)
		closing("POST /v1/groups/{groupId}/reactivate", g.Reactivate)
		closing("POST /v1/groups/{groupId}/deletion", g.RequestDeletion)
		closing("POST /v1/groups/{groupId}/deletion/approve", g.ApproveDeletion)
		closing("POST /v1/groups/{groupId}/deletion/cancel", g.CancelDeletion)
		mux.HandleFunc("POST /v1/invitations/preview", func(w http.ResponseWriter, r *http.Request) {
			var in InvitationToken
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Token == "" {
				writeError(w, http.StatusBadRequest, "send the invitation token")
				return
			}
			pv, err := g.Preview(r.Context(), in.Token)
			switch {
			case errors.Is(err, groups.ErrInvalidInvitation):
				writeError(w, http.StatusNotFound, "that invitation does not work")
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				writeJSON(w, http.StatusOK, InvitationPreview{GroupName: pv.GroupName, ExpiresAt: pv.ExpiresAt})
			}
		})
		mux.HandleFunc("POST /v1/invitations/join", func(w http.ResponseWriter, r *http.Request) {
			var in JoinWithInvitationRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Token == "" || in.Username == "" || in.Password == "" {
				writeError(w, http.StatusBadRequest, "send the invitation token, a username and a password")
				return
			}
			ji := identity.JoinInput{Token: in.Token, Username: in.Username, Password: in.Password}
			if in.DisplayName != nil {
				ji.DisplayName = *in.DisplayName
			}
			if in.DeviceName != nil {
				ji.DeviceName = *in.DeviceName
			}
			if in.DeviceKind != nil {
				ji.DeviceKind = string(*in.DeviceKind)
			}
			res, err := id.JoinWithInvitation(r.Context(), ji)
			switch {
			case errors.Is(err, groups.ErrInvalidInvitation):
				writeError(w, http.StatusNotFound, "that invitation does not work")
			case errors.Is(err, identity.ErrUsernameTaken):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, identity.ErrInvalidUsername), errors.Is(err, identity.ErrWeakPassword):
				writeError(w, http.StatusBadRequest, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				writeJSON(w, http.StatusCreated, JoinWithInvitationResponse{
					Token: res.Session.Token, ExpiresAt: res.Session.ExpiresAt, AccountId: res.Account.ID,
					DeviceId: res.Session.DeviceID, Membership: membership(res.Membership),
				})
			}
		})
		mux.HandleFunc("POST /v1/invitations/accept", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			var in AcceptInvitationRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Token == "" || strings.TrimSpace(in.DisplayName) == "" {
				writeError(w, http.StatusBadRequest, "send the invitation token and your display name")
				return
			}
			x, err := g.Accept(r.Context(), p.AccountID, in.Token, in.DisplayName)
			switch {
			case errors.Is(err, groups.ErrInvalidInvitation):
				writeError(w, http.StatusNotFound, "that invitation does not work")
			case errors.Is(err, groups.ErrAlreadyMember):
				writeError(w, http.StatusConflict, err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "something went wrong")
			default:
				writeJSON(w, http.StatusOK, membership(x))
			}
		}))
	}
	mux.HandleFunc("POST /v1/session/elevate", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in ElevateRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Password == "" || in.GroupId == "" {
			writeError(w, http.StatusBadRequest, "send your password and the group")
			return
		}
		code := ""
		if in.Code != nil {
			code = *in.Code
		}
		e, err := id.Elevate(r.Context(), p, in.Password, in.GroupId, code)
		switch {
		case errors.Is(err, identity.ErrWrongPassword), errors.Is(err, identity.ErrNeedCode), errors.Is(err, identity.ErrBadCode):
			writeError(w, http.StatusUnauthorized, err.Error())
		case errors.Is(err, identity.ErrTooManyElevates):
			writeError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, identity.ErrNotServerAdmin), errors.Is(err, identity.ErrBadDevice):
			writeError(w, http.StatusForbidden, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, Elevation{GroupId: e.GroupID, ExpiresAt: e.ExpiresAt})
		}
	}))
	mux.HandleFunc("DELETE /v1/session/elevate", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := id.EndElevation(r.Context(), p); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/session/elevation", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		e, ok, err := id.Elevated(r.Context(), p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if !ok {
			writeJSON(w, http.StatusOK, ElevationStatus{Elevated: false})
			return
		}
		writeJSON(w, http.StatusOK, ElevationStatus{Elevated: true, GroupId: &e.GroupID, ExpiresAt: &e.ExpiresAt})
	}))
	mux.HandleFunc("GET /v1/me/private-access", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		list, err := id.PrivateAccessLog(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := make([]PrivateAccess, 0, len(list))
		for _, x := range list {
			out = append(out, PrivateAccess{Actor: x.Actor, GroupId: x.GroupID, RecordId: x.RecordID, Reason: x.Reason, At: x.At})
		}
		writeJSON(w, http.StatusOK, PrivateAccessList{Accesses: out})
	}))
	mux.HandleFunc("GET /v1/me/totp", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		on, err := id.TOTPEnabled(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, TotpStatus{Enabled: on, Available: id.TOTPAvailable()})
	}))
	totpFail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, identity.ErrWrongPassword):
			writeError(w, http.StatusUnauthorized, err.Error())
		case errors.Is(err, identity.ErrTOTPUnavailable):
			writeError(w, http.StatusServiceUnavailable, err.Error())
		case errors.Is(err, identity.ErrBadCode):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, identity.ErrTOTPNotStarted), errors.Is(err, identity.ErrTOTPAlreadyOn):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	mux.HandleFunc("POST /v1/me/totp/begin", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in PasswordRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send your password")
			return
		}
		setup, err := id.TOTPBegin(r.Context(), p, in.Password)
		if err != nil {
			totpFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, TotpSetup{Secret: setup.Secret, Url: setup.URL})
	}))
	mux.HandleFunc("POST /v1/me/totp/confirm", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in TotpCodeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send the code")
			return
		}
		codes, err := id.TOTPConfirm(r.Context(), p, in.Code)
		if err != nil {
			totpFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, RecoveryCodes{Codes: codes})
	}))
	mux.HandleFunc("POST /v1/me/totp/disable", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in PasswordRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send your password")
			return
		}
		if err := id.TOTPDisable(r.Context(), p, in.Password); err != nil {
			totpFail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/app-passwords", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		list, err := id.AppPasswords(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := AppPasswordList{AppPasswords: make([]AppPassword, 0, len(list))}
		for _, a := range list {
			out.AppPasswords = append(out.AppPasswords, apiAppPassword(a))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/app-passwords", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var req CreateAppPasswordRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "name the app")
			return
		}
		ap, secret, err := id.CreateAppPassword(r.Context(), p.AccountID, req.Name)
		if errors.Is(err, identity.ErrBadAppPassword) {
			writeError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "that app password cannot be made: "))
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusCreated, AppPasswordCreated{AppPassword: apiAppPassword(ap), Secret: secret, Username: p.Username, DavPath: "/dav/"})
	}))
	mux.HandleFunc("DELETE /v1/app-passwords/{appPasswordId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		err := id.RevokeAppPassword(r.Context(), p.AccountID, r.PathValue("appPasswordId"))
		if errors.Is(err, identity.ErrNoAppPassword) {
			writeError(w, http.StatusNotFound, "no such app password")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/me", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		admin, err := id.IsServerAdmin(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, Me{AccountId: p.AccountID, Username: p.Username, DeviceId: p.DeviceID, ServerAdmin: &admin})
	}))
}

// authed wraps a handler so it only runs for a valid bearer token. The
// refusal is the same whether the token is missing, unknown, revoked or
// expired.
func authed(id Identity, h func(http.ResponseWriter, *http.Request, identity.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		p, err := id.Authenticate(r.Context(), strings.TrimSpace(token))
		if err != nil {
			status := http.StatusUnauthorized
			if !errors.Is(err, identity.ErrNotSignedIn) {
				status = http.StatusInternalServerError
			}
			writeError(w, status, "not signed in")
			return
		}
		h(w, r, p)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, Error{Error: msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func policyRoutes(mux *http.ServeMux, id Identity, pol Policy) {
	mux.HandleFunc("GET /v1/policy/catalog", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		c := pol.Catalog()
		out := PolicyCatalog{Version: c.Version}
		out.Actions = make([]struct {
			Id      string `json:"id"`
			Meaning string `json:"meaning"`
		}, 0, len(c.Actions))
		for _, a := range c.Actions {
			out.Actions = append(out.Actions, struct {
				Id      string `json:"id"`
				Meaning string `json:"meaning"`
			}{a.ID, a.Meaning})
		}
		for _, a := range c.Areas {
			out.Areas = append(out.Areas, struct {
				Actions []string `json:"actions"`
				Id      string   `json:"id"`
				Label   string   `json:"label"`
			}{a.Actions, a.ID, a.Label})
		}
		for _, x := range c.Presets {
			out.Presets = append(out.Presets, struct {
				Grants   map[string][]string `json:"grants"`
				Id       string              `json:"id"`
				Label    string              `json:"label"`
				Proposed bool                `json:"proposed"`
			}{x.Grants, x.ID, x.Label, x.Proposed})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, policy.ErrNotAllowed):
			writeError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, policy.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such member")
		case errors.Is(err, policy.ErrNameTaken):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, policy.ErrUnknownGrant), errors.Is(err, policy.ErrUnknownPreset), errors.Is(err, policy.ErrBadState), errors.Is(err, policy.ErrBadPresetName), errors.Is(err, policy.ErrNeverGranted):
			writeError(w, http.StatusBadRequest, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
	mux.HandleFunc("PUT /v1/groups/{groupId}/members/{membershipId}/preset", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in SetPresetRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send a preset")
			return
		}
		fail(w, pol.SetPreset(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("membershipId"), in.Preset))
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/members/{membershipId}/overrides", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in SetOverrideRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send area, action and state")
			return
		}
		fail(w, pol.SetOverride(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("membershipId"), in.Area, in.Action, string(in.State)))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/members/{membershipId}/permissions", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		es, err := pol.Effective(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("membershipId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := make([]PermissionEntry, 0, len(es))
		for _, e := range es {
			out = append(out, PermissionEntry{Area: e.Area, Action: e.Action, Allowed: e.Allowed, Source: PermissionEntrySource(e.Source)})
		}
		writeJSON(w, http.StatusOK, EffectivePermissions{Entries: out, Summary: pol.Catalog().Sentences(es)})
	}))
	changes := func(in []GrantChange) []policy.Change {
		out := make([]policy.Change, 0, len(in))
		for _, c := range in {
			out = append(out, policy.Change{Area: c.Area, Action: c.Action, Allowed: c.Allowed})
		}
		return out
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/presets", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		list, err := pol.Presets(r.Context(), p.AccountID, r.PathValue("groupId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := make([]GroupPreset, 0, len(list))
		for _, x := range list {
			gs := make([]GrantRef, 0, len(x.Grants))
			for _, g := range x.Grants {
				gs = append(gs, GrantRef{Area: g.Area, Action: g.Action})
			}
			out = append(out, GroupPreset{Id: x.ID, Label: x.Label, Grants: gs})
		}
		writeJSON(w, http.StatusOK, GroupPresetList{Presets: out})
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/presets", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in CreatePresetRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send label and copyFrom")
			return
		}
		var ch []GrantChange
		if in.Changes != nil {
			ch = *in.Changes
		}
		pid, err := pol.CreatePreset(r.Context(), p.AccountID, r.PathValue("groupId"), in.Label, in.CopyFrom, changes(ch))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, CreatedPreset{Id: pid})
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/presets/{presetId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in PresetChangesRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send changes")
			return
		}
		fail(w, pol.UpdatePreset(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("presetId"), changes(in.Changes)))
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/presets/{presetId}/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in PresetChangesRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send changes")
			return
		}
		imp, err := pol.PreviewPresetChange(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("presetId"), changes(in.Changes))
		if err != nil {
			fail(w, err)
			return
		}
		out := make([]PresetImpact, 0, len(imp))
		for _, x := range imp {
			out = append(out, PresetImpact{MembershipId: x.MembershipID, DisplayName: x.DisplayName, Area: x.Area, Action: x.Action, Effect: PresetImpactEffect(x.Effect)})
		}
		writeJSON(w, http.StatusOK, PresetImpactList{Impacts: out})
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/members/{membershipId}/overrides/reset", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in ResetOverridesRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send grants")
			return
		}
		only := make([]policy.Grant, 0, len(in.Grants))
		for _, g := range in.Grants {
			only = append(only, policy.Grant{Area: g.Area, Action: g.Action})
		}
		fail(w, pol.ResetOverrides(r.Context(), p.AccountID, r.PathValue("groupId"), r.PathValue("membershipId"), only))
	}))
}

func apiAppPassword(a identity.AppPassword) AppPassword {
	return AppPassword{Id: a.ID, Name: a.Name, CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt}
}
