package records

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/pretendgineering/famlogic/server/internal/journal"
	"github.com/pretendgineering/famlogic/server/internal/policy"
)

// AllMembers is the rule that stands for everyone the record's audience
// reaches. An individual rule beats it (03G).
const AllMembers = "*"

// ShareRule is one sharing setting on one record (03F): a level, a custom
// action list that replaces the level, or no access. MemberID is a membership
// id or AllMembers.
type ShareRule struct {
	MemberID string
	Level    string
	Custom   []string
	NoAccess bool
}

func (r ShareRule) rule() *policy.Rule {
	return &policy.Rule{NoAccess: r.NoAccess, Level: r.Level, Custom: r.Custom}
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadShares(ctx context.Context, q queryer, id string) ([]ShareRule, error) {
	rows, err := q.QueryContext(ctx, `SELECT member_id, level, custom, no_access FROM record_shares WHERE record_id = ? ORDER BY member_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShareRule
	for rows.Next() {
		var r ShareRule
		var custom sql.NullString
		var no int
		if err := rows.Scan(&r.MemberID, &r.Level, &custom, &no); err != nil {
			return nil, err
		}
		r.NoAccess = no != 0
		if custom.Valid {
			if err := json.Unmarshal([]byte(custom.String), &r.Custom); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// actionsFor works out what a member may do with a record under its sharing
// rules. The owner may do everything. Sharing never widens what the group's
// permissions allow: callers still check the area grant for the same action,
// which is the administrative restriction that always wins (03C, 03G).
func actionsFor(rules []ShareRule, memberID string, owner bool, all []string) map[string]bool {
	out := map[string]bool{}
	if owner {
		for _, a := range all {
			out[a] = true
		}
		return out
	}
	var broader, own *policy.Rule
	for _, r := range rules {
		switch r.MemberID {
		case AllMembers:
			broader = r.rule()
		case memberID:
			own = r.rule()
		}
	}
	for _, v := range policy.EffectiveSharing(broader, own, nil, all) {
		if v.Allowed {
			out[v.Action] = true
		}
	}
	return out
}

// ItemActions returns the actions the actor may take on one record under its
// sharing rules, out of all. A record they cannot read is reported as missing.
func (s *Service) ItemActions(ctx context.Context, a Actor, id string, all []string) (map[string]bool, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return nil, ErrNotFound
	}
	r, err := s.loadRow(ctx, s.DB, id)
	if err != nil || r.group != a.GroupID || r.deleted.Valid {
		return nil, ErrNotFound
	}
	if ok, err := s.canRead(ctx, s.DB, m, r); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotFound
	}
	rules, err := loadShares(ctx, s.DB, id)
	if err != nil {
		return nil, err
	}
	return actionsFor(rules, m.id, r.owner == m.id, all), nil
}

// Shares returns a record's sharing rules to its owner and to anyone who may
// change its sharing.
func (s *Service) Shares(ctx context.Context, a Actor, id string) ([]ShareRule, error) {
	acts, err := s.ItemActions(ctx, a, id, policy.AllListActions())
	if err != nil {
		return nil, err
	}
	if !acts["change_sharing"] {
		return nil, ErrNotAllowed
	}
	return loadShares(ctx, s.DB, id)
}

// SetShares replaces a record's sharing rules and brings its audience in line:
// everyone who can view it is in the audience, and a record nobody else can
// view becomes private again. It needs the owner, or the Manage level (or the
// change-sharing action), and is applied once however often it is repeated.
func (s *Service) SetShares(ctx context.Context, a Actor, id string, rules []ShareRule, changeID string) error {
	if changeID == "" {
		return ErrBadInput
	}
	all := policy.AllListActions()
	return s.write(ctx, a.GroupID, func(tx *sql.Tx) error {
		m, err := s.member(ctx, tx, a)
		if err != nil {
			return ErrNotFound
		}
		r, err := s.loadRow(ctx, tx, id)
		if err != nil || r.group != a.GroupID || r.deleted.Valid {
			return ErrNotFound
		}
		if ok, err := s.canRead(ctx, tx, m, r); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrNotFound
		}
		cur, err := loadShares(ctx, tx, id)
		if err != nil {
			return err
		}
		if !actionsFor(cur, m.id, r.owner == m.id, all)["change_sharing"] {
			return ErrNotAllowed
		}
		if _, ok, err := s.replay(ctx, tx, changeID); err != nil {
			return err
		} else if ok {
			return nil
		}
		el, err := s.eligible(ctx, tx, r.group)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, e := range el {
			known[e] = true
		}
		seen := map[string]bool{}
		for i := range rules {
			if err := checkRule(&rules[i], known, r.owner, seen, all); err != nil {
				return err
			}
		}
		// Everyone who can view, other than the owner.
		var viewers []string
		for _, e := range el {
			if e != r.owner && actionsFor(rules, e, false, []string{"view"})["view"] {
				viewers = append(viewers, e)
			}
		}
		sort.Strings(viewers)
		aud, class := policy.Audience{Kind: policy.AudiencePrivate}, r.class
		// A rule for everyone keeps the record shared with everyone even while the owner
		// is the only member, so people who join later can read it.
		if len(viewers) > 0 || hasAllViewRule(rules) {
			if class == ClassPrivate {
				class = ClassShared
			}
			if everyoneBut(rules, el, r.owner, viewers) {
				aud = policy.Audience{Kind: policy.AudienceEveryone}
			} else {
				aud = policy.Audience{Kind: policy.AudienceSelected, IDs: viewers}
			}
		} else if class == ClassShared {
			class = ClassPrivate
		}
		if class != r.class {
			if err := s.reclass(ctx, tx, r, class); err != nil {
				return err
			}
		}
		blob, _ := json.Marshal(aud)
		if _, err := tx.ExecContext(ctx, `UPDATE records SET class = ?, audience = ?, updated_at = ? WHERE id = ?`, class, string(blob), stamp(s.now()), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM record_shares WHERE record_id = ?`, id); err != nil {
			return err
		}
		for _, sr := range rules {
			var custom any
			if sr.Custom != nil {
				b, _ := json.Marshal(sr.Custom)
				custom = string(b)
			}
			no := 0
			if sr.NoAccess {
				no = 1
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO record_shares (record_id, member_id, level, custom, no_access) VALUES (?, ?, ?, ?, ?)`, id, sr.MemberID, sr.Level, custom, no); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO record_changes (change_id, record_id, revision, at) VALUES (?, ?, ?, ?)`, changeID, id, r.rev, stamp(s.now())); err != nil {
			return err
		}
		_, err = journal.Append(ctx, tx, r.group, r.family+".shared", id, s.now())
		return err
	})
}

// everyoneBut reports whether the viewers are exactly the eligible members
// other than the owner, with an everyone rule behind it, so the audience can
// stay "everyone" and reach people who join later (03C).
// hasAllViewRule reports whether the rules let everyone view the record.
func hasAllViewRule(rules []ShareRule) bool {
	for _, r := range rules {
		if r.MemberID == AllMembers && !r.NoAccess && actionsFor([]ShareRule{r}, "", false, []string{"view"})["view"] {
			return true
		}
	}
	return false
}

func everyoneBut(rules []ShareRule, eligible []string, owner string, viewers []string) bool {
	has := false
	for _, r := range rules {
		if r.MemberID == AllMembers && !r.NoAccess && actionsFor([]ShareRule{r}, "", false, []string{"view"})["view"] {
			has = true
		}
	}
	n := 0
	for _, e := range eligible {
		if e != owner {
			n++
		}
	}
	return has && n == len(viewers)
}

func checkRule(r *ShareRule, known map[string]bool, owner string, seen map[string]bool, all []string) error {
	if r.MemberID != AllMembers && (!known[r.MemberID] || r.MemberID == owner) {
		return fmt.Errorf("%w: unknown person in sharing", ErrBadInput)
	}
	if seen[r.MemberID] {
		return fmt.Errorf("%w: a person is listed twice in sharing", ErrBadInput)
	}
	seen[r.MemberID] = true
	switch {
	case r.NoAccess:
		r.Level, r.Custom = "", nil
	case r.Custom != nil:
		ok := map[string]bool{}
		for _, a := range all {
			ok[a] = true
		}
		hasView := false
		for _, a := range r.Custom {
			if !ok[a] {
				return fmt.Errorf("%w: unknown sharing action %q", ErrBadInput, a)
			}
			hasView = hasView || a == "view"
		}
		if !hasView {
			return fmt.Errorf("%w: custom sharing needs view", ErrBadInput)
		}
		r.Level = ""
	case r.Level == policy.LevelView, r.Level == policy.LevelContribute, r.Level == policy.LevelEdit, r.Level == policy.LevelManage:
	default:
		return fmt.Errorf("%w: unknown sharing level %q", ErrBadInput, r.Level)
	}
	return nil
}

// reclass moves a record between the private (sealed) and shared (plain)
// classes: every stored revision and every kept conflict value is opened under
// the old class and stored under the new one, so history stays readable.
func (s *Service) reclass(ctx context.Context, tx *sql.Tx, r row, to string) error {
	type rev struct {
		n    int
		blob []byte
	}
	rows, err := tx.QueryContext(ctx, `SELECT revision, payload FROM record_revisions WHERE record_id = ?`, r.id)
	if err != nil {
		return err
	}
	var revs []rev
	for rows.Next() {
		var v rev
		if err := rows.Scan(&v.n, &v.blob); err != nil {
			rows.Close()
			return err
		}
		revs = append(revs, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, v := range revs {
		p, err := s.decode(ctx, r.group, r.class, r.id, v.n, v.blob)
		if err != nil {
			return err
		}
		nb, err := s.encode(ctx, r.group, to, r.id, v.n, p)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE record_revisions SET payload = ? WHERE record_id = ? AND revision = ?`, nb, r.id, v.n); err != nil {
			return err
		}
		if v.n == r.rev {
			if _, err := tx.ExecContext(ctx, `UPDATE records SET payload = ? WHERE id = ?`, nb, r.id); err != nil {
				return err
			}
		}
	}
	type cf struct {
		id             string
		kept, rejected []byte
	}
	crows, err := tx.QueryContext(ctx, `SELECT id, kept, rejected FROM record_conflicts WHERE record_id = ?`, r.id)
	if err != nil {
		return err
	}
	var cfs []cf
	for crows.Next() {
		var c cf
		if err := crows.Scan(&c.id, &c.kept, &c.rejected); err != nil {
			crows.Close()
			return err
		}
		cfs = append(cfs, c)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}
	move := func(blob []byte, aad string) ([]byte, error) {
		if r.class != ClassShared {
			var err error
			if blob, err = s.Seal.Open(ctx, r.group, r.class, blob, []byte(aad)); err != nil {
				return nil, err
			}
		}
		if to != ClassShared {
			return s.Seal.Seal(ctx, r.group, to, blob, []byte(aad))
		}
		return blob, nil
	}
	for _, c := range cfs {
		k, err := move(c.kept, c.id+":k")
		if err != nil {
			return err
		}
		x, err := move(c.rejected, c.id+":r")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE record_conflicts SET kept = ?, rejected = ? WHERE id = ?`, k, x, c.id); err != nil {
			return err
		}
	}
	return nil
}
