package ledger

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// MaxImportRows and MaxImportBytes bound one file. A longer statement is imported in parts.
const (
	MaxImportRows  = 2000
	MaxImportBytes = 1 << 20
)

// Row is one line read from a statement, before anything is stored. Amounts are signed minor units: money out
// is negative.
type Row struct {
	Date   string `json:"date"`
	Amount int64  `json:"amount"`
	Payee  string `json:"payee,omitempty"`
	Note   string `json:"note,omitempty"`
	FITID  string `json:"fitid,omitempty"`
}

// CSVMapping says which column of a CSV file holds what. A column is a zero-based index, or -1 for none. Either
// Amount or Debit and Credit carry the money. DateOrder is iso, mdy or dmy; Decimal is "." or "," and empty means
// work it out from the number.
type CSVMapping struct {
	Delimiter string `json:"delimiter,omitempty"`
	HasHeader bool   `json:"hasHeader"`
	Date      int    `json:"date"`
	Amount    int    `json:"amount"`
	Debit     int    `json:"debit"`
	Credit    int    `json:"credit"`
	Payee     int    `json:"payee"`
	Note      int    `json:"note"`
	DateOrder string `json:"dateOrder,omitempty"`
	Decimal   string `json:"decimal,omitempty"`
}

// Parsed is what a file held: the rows, any lines that were left out and why, and for a CSV file the headers and
// the mapping that was used.
type Parsed struct {
	Rows     []Row
	Warnings []string
	Headers  []string
	Mapping  *CSVMapping
	Currency string
}

// errors carry only row numbers and column names, never the content of a statement.
var errParse = errors.New("the file could not be read")

func perr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBad, fmt.Sprintf(format, args...))
}

// ParseAmount reads a money amount into minor units exactly. It takes a leading or trailing minus, brackets for
// a negative, currency signs and spaces, and thousands separators. decimal is "." or ",", or empty to work it out.
func ParseAmount(s string, digits int, decimal string) (int64, error) {
	t := strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg = true
		t = t[1 : len(t)-1]
	}
	t = strings.NewReplacer("\u00a0", "", "\u202f", "", " ", "", "$", "", "€", "", "£", "", "¥", "", "₹", "").Replace(t)
	switch {
	case strings.HasPrefix(t, "-") || strings.HasPrefix(t, "\u2212"):
		neg = !neg
		t = strings.TrimPrefix(strings.TrimPrefix(t, "-"), "\u2212")
	case strings.HasPrefix(t, "+"):
		t = t[1:]
	case strings.HasSuffix(t, "-"):
		neg = !neg
		t = t[:len(t)-1]
	}
	if t == "" {
		return 0, errParse
	}
	for _, r := range t {
		if (r < '0' || r > '9') && r != '.' && r != ',' {
			return 0, errParse
		}
	}
	dec := decimal
	if dec == "" {
		last := strings.LastIndexAny(t, ".,")
		switch {
		case last < 0:
		case strings.Contains(t, ".") && strings.Contains(t, ","):
			dec = string(t[last])
		case strings.Count(t, string(t[last])) > 1:
			dec = "" // the same mark repeated: thousands
		default:
			after := len(t) - last - 1
			if after >= 1 && after <= digits && digits > 0 {
				dec = string(t[last])
			} else if after == 3 && digits != 3 {
				dec = ""
			} else {
				return 0, errParse
			}
		}
	}
	whole, frac := t, ""
	if dec != "" {
		if i := strings.LastIndex(t, dec); i >= 0 {
			whole, frac = t[:i], t[i+1:]
		}
	}
	other := "."
	if dec == "." {
		other = ","
	}
	if dec == "" {
		if !groupedOK(whole) {
			return 0, errParse
		}
		whole = strings.NewReplacer(".", "", ",", "").Replace(whole)
	} else {
		if !groupedOK(strings.ReplaceAll(whole, dec, "\x00")) {
			return 0, errParse
		}
		if strings.Contains(frac, other) || strings.Contains(frac, dec) {
			return 0, errParse
		}
		whole = strings.ReplaceAll(whole, other, "")
		if strings.Contains(whole, dec) {
			return 0, errParse
		}
	}
	if whole == "" && frac == "" {
		return 0, errParse
	}
	if len(frac) > digits || len(whole) > 16 {
		return 0, errParse
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", digits-len(frac)), 10, 64)
	if err != nil || n > MaxMinor {
		return 0, errParse
	}
	if neg {
		n = -n
	}
	return n, nil
}

// groupedOK says whether a whole part uses thousands marks properly: a first group of one to three digits, then
// groups of exactly three, all with the same mark. A number with no marks is fine.
func groupedOK(whole string) bool {
	if !strings.ContainsAny(whole, ".,") {
		return true
	}
	mark := string(whole[strings.IndexAny(whole, ".,")])
	parts := strings.Split(whole, mark)
	for i, p := range parts {
		if i == 0 && (len(p) < 1 || len(p) > 3) {
			return false
		}
		if i > 0 && len(p) != 3 {
			return false
		}
		if strings.ContainsAny(p, ".,") {
			return false
		}
	}
	return true
}

var (
	reISO     = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`)
	reCompact = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})(?:\D|\d|$)`)
	reSlash   = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4}|\d{2})(?:\D|$)`)
)

// ParseDay reads a date into 2026-12-24 form. order is iso, mdy or dmy; an empty order accepts only the forms with
// the year first, which are not open to doubt.
func ParseDay(s, order string) (string, error) {
	t := strings.TrimSpace(s)
	var y, m, d int
	switch {
	case reISO.MatchString(t):
		g := reISO.FindStringSubmatch(t)
		y, m, d = atoi(g[1]), atoi(g[2]), atoi(g[3])
	case reCompact.MatchString(t) && len(t) >= 8 && !strings.ContainsAny(t[:8], "-/. "):
		g := reCompact.FindStringSubmatch(t)
		y, m, d = atoi(g[1]), atoi(g[2]), atoi(g[3])
	case reSlash.MatchString(t):
		g := reSlash.FindStringSubmatch(t)
		a, b, yy := atoi(g[1]), atoi(g[2]), atoi(g[3])
		if len(g[3]) == 2 {
			yy += 2000
		}
		switch order {
		case "mdy":
			m, d = a, b
		case "dmy":
			d, m = a, b
		default:
			return "", errParse
		}
		y = yy
	default:
		return "", errParse
	}
	if m < 1 || m > 12 || d < 1 || d > 31 || y < 1900 || y > 2200 {
		return "", errParse
	}
	iso := fmt.Sprintf("%04d-%02d-%02d", y, m, d)
	if _, ok := day(iso); !ok {
		return "", errParse
	}
	return iso, nil
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// inferOrder looks at every slashed date in a column: a first part above 12 means day first, a second part above 12
// means month first, and when neither shows the file does not say. It returns "" when it cannot tell.
func inferOrder(cells []string) string {
	dmy, mdy := false, false
	for _, c := range cells {
		g := reSlash.FindStringSubmatch(strings.TrimSpace(c))
		if g == nil {
			continue
		}
		if atoi(g[1]) > 12 {
			dmy = true
		}
		if atoi(g[2]) > 12 {
			mdy = true
		}
	}
	switch {
	case dmy && !mdy:
		return "dmy"
	case mdy && !dmy:
		return "mdy"
	}
	return ""
}

var headerNames = map[string][]string{
	"date":   {"date", "posted", "posting date", "posted date", "transaction date", "booking date", "value date"},
	"amount": {"amount", "value", "amt", "transaction amount"},
	"debit":  {"debit", "withdrawal", "withdrawals", "paid out", "money out", "debit amount"},
	"credit": {"credit", "deposit", "deposits", "paid in", "money in", "credit amount"},
	"payee":  {"description", "payee", "name", "merchant", "details", "narrative", "counterparty"},
	"note":   {"memo", "note", "notes", "reference", "category"},
}

func guessMapping(head []string) CSVMapping {
	m := CSVMapping{HasHeader: true, Date: -1, Amount: -1, Debit: -1, Credit: -1, Payee: -1, Note: -1}
	set := map[string]*int{"date": &m.Date, "amount": &m.Amount, "debit": &m.Debit, "credit": &m.Credit, "payee": &m.Payee, "note": &m.Note}
	for i, h := range head {
		name := strings.ToLower(strings.TrimSpace(h))
		for field, names := range headerNames {
			if *set[field] >= 0 {
				continue
			}
			for _, n := range names {
				if name == n {
					*set[field] = i
				}
			}
		}
	}
	return m
}

func detectDelimiter(text string) string {
	line := text
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		line = text[:i]
	}
	best, n := ",", -1
	for _, d := range []string{",", ";", "\t"} {
		if c := strings.Count(line, d); c > n {
			best, n = d, c
		}
	}
	return best
}

func at(rec []string, i int) string {
	if i < 0 || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[i])
}

// ParseCSV reads a CSV statement. With no mapping it works the columns out from the header row. digits is the
// number of minor-unit digits of the account's currency.
func ParseCSV(text string, m *CSVMapping, digits int) (Parsed, error) {
	if strings.TrimSpace(text) == "" {
		return Parsed{}, perr("the file is empty")
	}
	text = strings.TrimPrefix(text, "\ufeff")
	delim := detectDelimiter(text)
	if m != nil && m.Delimiter != "" {
		delim = m.Delimiter
	}
	if len(delim) != 1 {
		return Parsed{}, perr("the separator is one character")
	}
	rd := csv.NewReader(strings.NewReader(text))
	rd.Comma = rune(delim[0])
	rd.FieldsPerRecord = -1
	rd.LazyQuotes = true
	var recs [][]string
	var lines []int
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Parsed{}, perr("the file is not a table of values separated by %q", delim)
		}
		line, _ := rd.FieldPos(0)
		recs, lines = append(recs, rec), append(lines, line)
	}
	if len(recs) == 0 {
		return Parsed{}, perr("the file is empty")
	}
	var mp CSVMapping
	if m == nil {
		mp = guessMapping(recs[0])
		if mp.Date < 0 && mp.Amount < 0 && mp.Debit < 0 && mp.Credit < 0 {
			mp.HasHeader = false
		}
	} else {
		mp = *m
	}
	mp.Delimiter = delim
	out := Parsed{Mapping: &mp}
	body, bodyLines := recs, lines
	if mp.HasHeader {
		out.Headers = recs[0]
		body, bodyLines = recs[1:], lines[1:]
	} else if len(recs) > 0 {
		out.Headers = make([]string, len(recs[0]))
		for i := range out.Headers {
			out.Headers[i] = fmt.Sprintf("Column %d", i+1)
		}
	}
	if mp.Date < 0 || (mp.Amount < 0 && mp.Debit < 0 && mp.Credit < 0) {
		return out, perr("choose which column holds the date and which holds the amount")
	}
	if len(body) > MaxImportRows {
		return out, perr("a file holds at most %d rows; import it in parts", MaxImportRows)
	}
	order := mp.DateOrder
	if order == "" || order == "iso" {
		cells := make([]string, 0, len(body))
		for _, r := range body {
			cells = append(cells, at(r, mp.Date))
		}
		if inf := inferOrder(cells); inf != "" {
			order = inf
		} else if order == "" {
			for _, c := range cells {
				if reSlash.MatchString(c) {
					return out, perr("the dates could be month first or day first: choose which the file uses")
				}
			}
		}
	}
	mp.DateOrder = order
	skipped := 0
	for i, rec := range body {
		allEmpty := true
		for _, c := range rec {
			if strings.TrimSpace(c) != "" {
				allEmpty = false
			}
		}
		if allEmpty {
			continue
		}
		line := bodyLines[i]
		d, err := ParseDay(at(rec, mp.Date), order)
		if err != nil {
			skipped++
			out.Warnings = append(out.Warnings, fmt.Sprintf("Line %d was left out: the date could not be read.", line))
			continue
		}
		var amt int64
		if mp.Amount >= 0 {
			amt, err = ParseAmount(at(rec, mp.Amount), digits, mp.Decimal)
		} else {
			var out1, in1 int64
			if s := at(rec, mp.Debit); s != "" {
				out1, err = ParseAmount(s, digits, mp.Decimal)
			}
			if err == nil {
				if s := at(rec, mp.Credit); s != "" {
					in1, err = ParseAmount(s, digits, mp.Decimal)
				}
			}
			if out1 < 0 {
				out1 = -out1
			}
			amt = in1 - out1
		}
		if err != nil || amt == 0 {
			skipped++
			out.Warnings = append(out.Warnings, fmt.Sprintf("Line %d was left out: the amount could not be read or is zero.", line))
			continue
		}
		out.Rows = append(out.Rows, Row{Date: d, Amount: amt, Payee: clip(at(rec, mp.Payee), 120), Note: clip(at(rec, mp.Note), 500)})
	}
	if len(out.Rows) == 0 {
		return out, perr("no rows could be read; check the columns and the date and number style")
	}
	return out, nil
}

func clip(s string, n int) string {
	if len(s) > n {
		s = s[:n]
		for len(s) > 0 && s[len(s)-1]&0xC0 == 0x80 { // do not cut a character in half
			s = s[:len(s)-1]
		}
	}
	return s
}

var (
	reTran                                           = regexp.MustCompile(`(?is)<STMTTRN>(.*?)(?:</STMTTRN>|<STMTTRN>|</BANKTRANLIST>|</CCSTMTRS>|</STMTRS>|$)`)
	reTag                                            = func(tag string) *regexp.Regexp { return regexp.MustCompile(`(?is)<` + tag + `>\s*([^<\r\n]*)`) }
	reCur                                            = reTag("CURDEF")
	tagDT, tagAmt, tagID, tagName, tagPayee, tagMemo = reTag("DTPOSTED"), reTag("TRNAMT"), reTag("FITID"), reTag("NAME"), reTag("PAYEE"), reTag("MEMO")
	xmlText                                          = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'")
)

func tagValue(re *regexp.Regexp, block string) string {
	m := re.FindStringSubmatch(block)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(xmlText.Replace(m[1]))
}

// ParseOFX reads an OFX or QFX statement, in its older tag form or as XML. The amounts are in the statement's own
// currency, which must be the account's.
func ParseOFX(text string, digits int) (Parsed, error) {
	if !strings.Contains(strings.ToUpper(text), "<STMTTRN>") {
		return Parsed{}, perr("no transactions were found in the file")
	}
	out := Parsed{}
	if c := tagValue(reCur, text); c != "" {
		out.Currency = strings.ToUpper(c)
	}
	blocks := reTran.FindAllStringSubmatch(text, -1)
	if len(blocks) > MaxImportRows {
		return out, perr("a file holds at most %d rows; import it in parts", MaxImportRows)
	}
	for i, b := range blocks {
		d, err := ParseDay(tagValue(tagDT, b[1]), "")
		if err != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("Transaction %d was left out: the date could not be read.", i+1))
			continue
		}
		amt, err := ParseAmount(tagValue(tagAmt, b[1]), digits, "")
		if err != nil || amt == 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("Transaction %d was left out: the amount could not be read or is zero.", i+1))
			continue
		}
		payee := tagValue(tagName, b[1])
		if payee == "" {
			payee = tagValue(tagPayee, b[1])
		}
		out.Rows = append(out.Rows, Row{Date: d, Amount: amt, Payee: clip(payee, 120), Note: clip(tagValue(tagMemo, b[1]), 500), FITID: clip(tagValue(tagID, b[1]), 80)})
	}
	if len(out.Rows) == 0 {
		return out, perr("no transactions could be read from the file")
	}
	return out, nil
}
