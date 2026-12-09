package main

// Budget, first part: the family's bills. Each is a line in Budget/Bills.md, readable and
// editable in Obsidian:
//
//	- Rent: $1200.00, day 1, monthly, paid 2026-12 %%by:mom%%
//
// (the format the vault guide has always given for Budget/Bills.md, so bills Steward or a person
// wrote there before are read too; "due on the 1st" is read as well). A bill that isn't monthly
// ("yearly") is left as it is, for now.
// FamLogic ticks a bill paid for the month (the "paid" month), shows what's due soon and
// what's overdue, and the month's total. The family's bills are for grown-ups.
//
// Each person can also keep a budget of their own (?whose=me): their own bills, in a note of
// their own (Budget/People/<Name>.md, who_id: their id), that only they see. A teen (the teen
// defaults) keeps one; an older child can look at theirs; an admin in Admin Mode reaches a
// child's (?whose=<id>), never another grown-up's.
// Lines it doesn't recognise are kept as they are. The rest of Budget (spending, debt,
// receipts) is still to come; the module stays "coming soon" until it is.

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Bill struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Cents     int64  `json:"cents"`
	Amount    string `json:"amount"` // "1200.00"
	Day       int    `json:"day"`    // day of the month it's due (1-31; the last day in shorter months)
	PaidFor   string `json:"paidFor,omitempty"`
	Paid      bool   `json:"paid"`    // paid for this month
	NextDue   string `json:"nextDue"` // the date it's next due (YYYY-MM-DD)
	Status    string `json:"status"`  // paid, overdue, soon (within a week) or ""
	By        string `json:"by,omitempty"`
	CanDelete bool   `json:"canDelete"`
}

var (
	budgetMu = sync.Mutex{}
	billRe   = regexp.MustCompile(`^[-*]\s+(.+?):\s+\$?([0-9][0-9,]*(?:\.[0-9]{1,2})?),\s+(?:day (\d{1,2})|due on the (\d{1,2})(?:st|nd|rd|th))(?:,\s+monthly)?(?:,\s+paid (\d{4}-\d{2}))?\s*$`)
)

const billsHead = "---\ntype: bills\n---\n# Bills\n\nWhat goes out each month. FamLogic ticks a bill paid for the month; edit freely, one bill a line.\n\n"

func (s *Server) billsPath() string { return filepath.Join(s.vault.dir, "Budget", "Bills.md") }

// parseCents reads "1,200.5" as 120050.
func parseCents(s string) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "$")), ",", "")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" || len(frac) > 2 {
		return 0, errors.New("say the amount like 85 or 85.50")
	}
	w, err := strconv.ParseInt("0"+whole, 10, 64)
	if err != nil || w > 1e9 {
		return 0, errors.New("say the amount like 85 or 85.50")
	}
	f, err := strconv.ParseInt((frac + "00")[:2], 10, 64)
	if err != nil {
		return 0, errors.New("say the amount like 85 or 85.50")
	}
	return w*100 + f, nil
}

func centsText(c int64) string { return fmt.Sprintf("%d.%02d", c/100, c%100) }

func billLine(b Bill) string {
	l := "- " + b.Name + ": $" + centsText(b.Cents) + ", day " + strconv.Itoa(b.Day) + ", monthly"
	if b.PaidFor != "" {
		l += ", paid " + b.PaidFor
	}
	return withBy(l, b.By)
}

// dueIn is the date a bill falls due in a month (the month's last day if it's shorter).
func dueIn(day int, month time.Time) time.Time {
	y, m, _ := month.Date()
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, month.Location()).Day()
	return time.Date(y, m, min(day, last), 0, 0, 0, 0, month.Location())
}

// billState fills in what follows from the date: paid this month, when it's next due, and how urgent.
func billState(b *Bill, now time.Time) {
	month := now.Format("2006-01")
	b.Amount = centsText(b.Cents)
	b.Paid = b.PaidFor >= month
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	due := dueIn(b.Day, first)
	if b.Paid {
		due = dueIn(b.Day, first.AddDate(0, 1, 0))
	}
	b.NextDue = due.Format("2006-01-02")
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case b.Paid:
		b.Status = "paid"
	case due.Before(today):
		b.Status = "overdue"
	case due.Sub(today) <= 7*24*time.Hour:
		b.Status = "soon"
	}
}

// billBook: which bills a request is about: the family's, or one person's own.
type billBook struct {
	path     string
	head     string
	owner    *Member // nil: the family's
	canWrite bool
}

// personalBillsPath: a person's own bills note (found by who_id, so a renamed note or person still matches).
func (s *Server) personalBillsPath(m *Member) string {
	dir := filepath.Join(s.vault.dir, "Budget", "People")
	entries, _ := os.ReadDir(dir)
	taken := map[string]bool{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		taken[strings.ToLower(e.Name())] = true
		if n, err := readNote(filepath.Join(dir, e.Name())); err == nil {
			if id, _ := n.field("who_id"); id == m.ID {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	name := strings.Join(strings.FieldsFunc(m.Name, func(r rune) bool { return strings.ContainsRune(`/\:*?"<>|%#^[]`, r) || r < 32 }), " ")
	if name == "" || taken[strings.ToLower(name+".md")] {
		name = strings.TrimSpace(name + " " + m.ID)
	}
	return filepath.Join(dir, name+".md")
}

// billBookFor: the bills this request may read (and whether it may change them), or an error sent.
func (s *Server) billBookFor(w http.ResponseWriter, r *http.Request, me *Member, write bool) (billBook, bool) {
	if s.vault == nil {
		writeError(w, http.StatusServiceUnavailable, "Budget needs the notes vault, which isn't available on this server")
		return billBook{}, false
	}
	if !s.store.Modules().Enabled["ledger"] || me.level("ledger") == LevelOff {
		writeError(w, http.StatusForbidden, "Budget isn't switched on for you")
		return billBook{}, false
	}
	whose := r.URL.Query().Get("whose")
	if whose == "" || whose == "family" {
		if !isAdult(me) && me.ID != "admin" {
			writeError(w, http.StatusForbidden, "the family's bills are for grown-ups")
			return billBook{}, false
		}
		return billBook{path: s.billsPath(), head: billsHead, canWrite: true}, true
	}
	owner := me
	if whose != "me" && whose != me.ID {
		o, ok := s.store.MemberByID(whose)
		acting := withAdminMode(r, me)
		if !ok || o.role() != RoleChild || !actingAdmin(acting) || !adminReaches(acting, o) {
			writeError(w, http.StatusNotFound, "no such budget")
			return billBook{}, false
		}
		owner = o
	} else if !hasOwnList(me) {
		writeError(w, http.StatusForbidden, "a budget of your own needs your own sign-in")
		return billBook{}, false
	}
	b := billBook{path: s.personalBillsPath(owner), owner: owner, canWrite: true,
		head: "---\ntype: bills\nwho_id: " + owner.ID + "\n---\n# " + owner.Name + "'s bills\n\nWhat goes out each month, for " + owner.Name + " alone. FamLogic ticks a bill paid for the month; edit freely, one bill a line.\n\n"}
	if owner == me && me.role() == RoleChild {
		b.canWrite = levelAtLeast(me.level("ledger"), LevelAdd)
	}
	if write && !b.canWrite {
		writeError(w, http.StatusForbidden, "you can look at your budget; a parent changes it")
		return billBook{}, false
	}
	return b, true
}

// readBills reads the note: every line, and the bills among them (with the line each is on).
func (s *Server) readBills(path string) (lines []string, bills []Bill, at []int) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil
	}
	lines = strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	seen := map[string]int{}
	for i, l := range lines {
		by := ""
		if m := byMarkRe.FindStringSubmatch(l); m != nil {
			by = m[1]
		}
		m := billRe.FindStringSubmatch(strings.TrimSpace(byMarkRe.ReplaceAllString(l, "")))
		if m == nil {
			continue
		}
		cents, err1 := parseCents(m[2])
		day, err2 := strconv.Atoi(m[3] + m[4])
		if err1 != nil || err2 != nil || day < 1 || day > 31 {
			continue
		}
		id := homeSlug(m[1])
		if id == "" {
			id = "bill"
		}
		if seen[id]++; seen[id] > 1 {
			id += "-" + strconv.Itoa(seen[id])
		}
		bills = append(bills, Bill{ID: id, Name: m[1], Cents: cents, Day: day, PaidFor: m[5], By: by})
		at = append(at, i)
	}
	return lines, bills, at
}

func (s *Server) writeBills(book billBook, lines []string) error {
	text := strings.Join(lines, "\n")
	if strings.TrimSpace(text) == "" {
		text = strings.TrimRight(book.head, "\n")
	}
	if err := os.MkdirAll(filepath.Dir(book.path), 0o755); err != nil {
		return err
	}
	journalBefore(book.path) // so Steward's last answer can be undone
	return writeAtomic(book.path, []byte(text+"\n"))
}

func (s *Server) billsReply(w http.ResponseWriter, me *Member, book billBook, status int) {
	_, bills, _ := s.readBills(book.path)
	now := time.Now()
	var total int64
	for i := range bills {
		billState(&bills[i], now)
		bills[i].CanDelete = mayDelete(me, bills[i].By)
		if book.owner != nil {
			bills[i].CanDelete = book.canWrite // their own
		}
		total += bills[i].Cents
	}
	if bills == nil {
		bills = []Bill{}
	}
	rel, _ := filepath.Rel(s.vault.dir, book.path)
	whose := "family"
	if book.owner != nil {
		whose = book.owner.ID
	}
	writeJSON(w, status, map[string]any{"bills": bills, "monthly": centsText(total), "note": filepath.ToSlash(rel),
		"whose": whose, "canWrite": book.canWrite, "canFamily": isAdult(me) || me.ID == "admin", "canOwn": hasOwnList(me)})
}

// GET /api/budget/bills
func (s *Server) handleBills(w http.ResponseWriter, r *http.Request, me *Member) {
	book, ok := s.billBookFor(w, r, me, false)
	if !ok {
		return
	}
	s.billsReply(w, me, book, http.StatusOK)
}

type billInput struct {
	Name   *string `json:"name"`
	Amount *string `json:"amount"`
	Day    *int    `json:"day"`
	Paid   *bool   `json:"paid"`
}

// apply checks and applies what was sent to a bill.
func (in billInput) apply(b *Bill, now time.Time) error {
	if in.Name != nil {
		n := strings.Join(strings.Fields(strings.NewReplacer(":", " ", "%", " ").Replace(*in.Name)), " ")
		if n == "" || len(n) > 80 {
			return errors.New("give the bill a short name")
		}
		b.Name = n
	}
	if in.Amount != nil {
		c, err := parseCents(*in.Amount)
		if err != nil {
			return err
		}
		b.Cents = c
	}
	if in.Day != nil {
		if *in.Day < 1 || *in.Day > 31 {
			return errors.New("the day it's due is 1 to 31")
		}
		b.Day = *in.Day
	}
	if in.Paid != nil {
		if *in.Paid {
			b.PaidFor = now.Format("2006-01")
		} else if b.PaidFor >= now.Format("2006-01") {
			b.PaidFor = now.AddDate(0, -1, 0).Format("2006-01")
		}
	}
	return nil
}

// POST /api/budget/bills {name, amount, day}
func (s *Server) handleAddBill(w http.ResponseWriter, r *http.Request, me *Member) {
	book, ok := s.billBookFor(w, r, me, true)
	if !ok {
		return
	}
	var in billInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name == nil || in.Amount == nil || in.Day == nil {
		writeError(w, http.StatusBadRequest, "a bill needs a name, an amount and the day it's due")
		return
	}
	b := Bill{By: me.ID}
	if me.ID == "admin" {
		b.By = ""
	}
	if err := in.apply(&b, time.Now()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	budgetMu.Lock()
	lines, _, _ := s.readBills(book.path)
	if lines == nil {
		lines = strings.Split(strings.TrimSuffix(book.head, "\n"), "\n") // ends with a blank line
	}
	err := s.writeBills(book, append(lines, billLine(b)))
	budgetMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the bill")
		return
	}
	s.billsReply(w, me, book, http.StatusCreated)
}

// PATCH /api/budget/bills/{id} {name, amount, day, paid}: any grown-up can change a bill or tick it paid.
func (s *Server) handleSetBill(w http.ResponseWriter, r *http.Request, me *Member) {
	book, ok := s.billBookFor(w, r, me, true)
	if !ok {
		return
	}
	var in billInput
	if !readJSON(w, r, &in) {
		return
	}
	budgetMu.Lock()
	lines, bills, at := s.readBills(book.path)
	i := billIndex(bills, r.PathValue("id"))
	if i < 0 {
		budgetMu.Unlock()
		writeError(w, http.StatusNotFound, "no such bill")
		return
	}
	b := bills[i]
	if err := in.apply(&b, time.Now()); err != nil {
		budgetMu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lines[at[i]] = billLine(b)
	err := s.writeBills(book, lines)
	budgetMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the bill")
		return
	}
	s.billsReply(w, me, book, http.StatusOK)
}

// DELETE /api/budget/bills/{id}: whoever added it, or an admin.
func (s *Server) handleDeleteBill(w http.ResponseWriter, r *http.Request, me *Member) {
	book, ok := s.billBookFor(w, r, me, true)
	if !ok {
		return
	}
	budgetMu.Lock()
	lines, bills, at := s.readBills(book.path)
	i := billIndex(bills, r.PathValue("id"))
	if i < 0 {
		budgetMu.Unlock()
		writeError(w, http.StatusNotFound, "no such bill")
		return
	}
	if book.owner == nil && !mayDelete(me, bills[i].By) {
		budgetMu.Unlock()
		writeError(w, http.StatusForbidden, cantDeleteWhy(bills[i].By, s.nameOf(bills[i].By)))
		return
	}
	lines = append(lines[:at[i]], lines[at[i]+1:]...)
	err := s.writeBills(book, lines)
	budgetMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't delete the bill")
		return
	}
	s.billsReply(w, me, book, http.StatusOK)
}

func billIndex(bills []Bill, id string) int {
	for i, b := range bills {
		if b.ID == id {
			return i
		}
	}
	return -1
}
