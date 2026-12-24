package policy

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A Group Admin holds every policy grant automatically (03I, Decide rule 3). So nothing the spec says a Group
// Admin must not reach may be guarded by a policy action: it would be open to every Group Admin. Private data is
// protected by a relation instead (its owner, a named audience, a named reader, a traveler, a designated guardian
// or reviewer), and the services that hold it must not branch on Group Admin status at all. These tests keep it
// that way. They found one case while being written (chat report review, fixed by naming reviewers explicitly).

func TestAGroupAdminHoldsEveryCatalogGrantSoNoGrantCanGuardPrivateData(t *testing.T) {
	c := cat(t)
	m := Member{IsGroupAdmin: true}
	for _, g := range c.Grants() {
		if d := c.Decide(m, g[0], g[1]); !d.Allowed || d.Source != SourceGroupAdmin {
			t.Errorf("a Group Admin must hold %s/%s, got %+v", g[0], g[1], d)
		}
	}
}

// names that promise a power over other people's private data. Such a power cannot be a policy action, because a
// Group Admin would hold it automatically.
var privateDataActionNames = regexp.MustCompile(`(?i)^(moderate|review|review_.*|read_private.*|read_all.*|read_messages|override_privacy|view_private.*|read_emergency.*|view_camera.*|read_history.*|read_vault_all|impersonate.*)$`)

func TestNoCatalogActionPromisesAnAuthorityAGroupAdminMustNotHave(t *testing.T) {
	c := cat(t)
	for _, g := range c.Grants() {
		if privateDataActionNames.MatchString(g[1]) {
			t.Errorf("%s/%s reads like authority over private data, but a Group Admin holds every grant: use an explicit relation instead", g[0], g[1])
		}
	}
	raw, err := os.ReadFile("../../../contracts/capabilities/actions.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// a meaning that says a Group Admin does NOT get the action cannot be true
	denies := regexp.MustCompile(`(?i)(not|never|nor|without)[^"\n]{0,40}group admin`)
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "meaning:") && denies.MatchString(line) {
			t.Errorf("an action says a Group Admin does not get it, which Decide cannot do: %s", strings.TrimSpace(line))
		}
	}
}

// Packages whose private data is protected by a relation. None of them may read Group Admin status in code that
// is not a test; if one genuinely must (chat names reviewers and checks supervision authority), it is listed here
// with the reason, and its own tests prove an unnamed Group Admin gets nothing.
var relationProtected = map[string]string{
	"safety":       "emergency card readers, SOS recipients, journey watchers, contacts: all named by the owner",
	"privacyzones": "a zone belongs to its owner alone",
	"thereabouts":  "location audiences and viewers chosen by the person, battery and history likewise",
	"places":       "a personal place is its owner's",
	"progress":     "a private tracker is its owner's, and a goal shared with chosen people is theirs; a Group Admin who is not one of them reads nothing",
	"ledger":       "a personal ledger is sealed and its owner's alone; the grants only say who may keep one",
	"trips":        "a trip is visible to its maker and the travelers they pick; bookings stay private",
	"profiles":     "sensitive sections and a gift list's subject are never shown to the subject or admins",
	"dayprofiles":  "reading is by assign, an adult grant, not admin status",
	"dietary":      "reading follows the family view grant, not admin status",
	"cameras":      "a viewing grant for one person and one camera; admin is not a grant",
	"vault":        "sealed documents follow the vault's own readers",
	"journal":      "a personal journal is its owner's",
	"kudos":        "a private kudos is read only by its giver and its receiver",
	"agents":       "a credential belongs to the person who made it; only they can list, pause, revoke or renew it",
	"webhooks":     "a webhook belongs to its credential's maker, and each delivery rechecks who may see the record",
	"maintenance":  "costs follow their own grant and an asset follows its audience; the vault mirror takes only what everyone may read",
	"health":       "a health entry is its maker's alone; only a named carer reads the sections a care grant names, and Group Admin status is never a grant",
	"meetings":     "a meeting follows its audience; the vault mirror takes minutes of what everyone may read",
}

var adminBranch = regexp.MustCompile(`is_group_admin|IsGroupAdmin|\.admin\b|\.Admin\b`)

// withException are the packages that do branch on Group Admin status, and why.
var withException = map[string]string{
	"chat": "supervision needs a designated guardian who is a Group Admin; Group Admins name the report reviewers; TestOnlyANamedPersonReviewsAndBeingAGroupAdminIsNotEnough and TestGroupAdminAloneReadsNoPrivateConversation prove the limits",
}

func TestServicesHoldingPrivateDataNeverBranchOnGroupAdminStatus(t *testing.T) {
	for pkg, why := range relationProtected {
		dir := filepath.Join("..", pkg)
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			continue // a package that is not built yet protects nothing yet
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, _ := os.ReadFile(f)
			if adminBranch.Match(b) {
				t.Errorf("%s reads Group Admin status; it protects private data by relation (%s). If this is deliberate, move %q to withException with the reason and a test", f, why, pkg)
			}
		}
	}
	for pkg := range withException {
		if _, ok := relationProtected[pkg]; ok {
			t.Errorf("%s is in both lists", pkg)
		}
	}
}

// Every test the exception list names must still exist, so the list cannot rot into a claim nothing checks.
func TestTheTestsNamedAsProofOfAnAdminLimitStillExist(t *testing.T) {
	var src strings.Builder
	_ = filepath.WalkDir("..", func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, "_test.go") {
			b, _ := os.ReadFile(p)
			src.Write(b)
		}
		return nil
	})
	for _, name := range []string{
		"TestOnlyANamedPersonReviewsAndBeingAGroupAdminIsNotEnough",
		"TestGroupAdminAloneReadsNoPrivateConversation",
		"TestEmergencyCardIsSealedAndOnlyReadByWhoTheOwnerNamed",
		"TestSeeingACameraTakesAGrantMembershipAndAdminBadgeGrantNothing",
		"TestAPersonalPlaceIsOnlyItsOwnersAndASharedOneIsTheGroups",
		"TestAPrivateTrackerIsOnlyItsOwnersAndACountAddsUp",
		"TestAGroupAdminWhoIsNotTheOwnerGetsNothingFromAPersonalLedger",
		"TestBookingsStayPrivate",
		"TestOnlyTheChosenViewersSeeAndOnlyAtTheChosenPrecision",
		"TestAGroupAdminWhoIsNotNamedReadsNoPrivateProfileData",
		"TestAGroupAdminWhoDidNotMakeACredentialCannotSeeOrChangeIt",
		"TestKudosAndStars",
		"TestOwnerOnlyAndTest",
		"TestMirrorsOnlySharedTasks",
		"TestAGoalSharedWithChosenPeopleIsNotTheGroupsAndNotAnAdminsAsSuch",
		"TestAGroupAdminWhoIsNotTheMakerReadsNoHealthEntry",
		"TestAGroupAdminWhoIsNotTheMakerReadsNoMedicine",
		"TestAGroupAdminWhoIsNotTheMakerReadsNoCondition",
		"TestAGroupAdminOrACarerReadsNoVisitNoteOrIllnessEpisode",
		"TestAGroupAdminNamesCarersForAYoungerChildWhoCannotEndThem",
		"TestATeenagerNamesAndEndsTheirOwnCarersAndNobodyCanOverrideThem",
		"TestACarerAllowedToLogDosesRecordsThemInThePersonsHistory",
		"TestACarerReadsAndAddsVisitNotesAndEpisodesOnlyWhenTheGrantSaysSo",
	} {
		if !strings.Contains(src.String(), "func "+name+"(") {
			t.Errorf("the proof test %s no longer exists", name)
		}
	}
}
