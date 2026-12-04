package importcsv

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrInvalidMapping means a mapping breaks a rule (the API answers 400
// invalid); the error names the field, for tests and nothing else.
var ErrInvalidMapping = errors.New("importcsv: invalid mapping")

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalidMapping, field) }

// Limits of a mapping.
const (
	// MaxHeaderLine bounds header_line.
	MaxHeaderLine = 100
	// MaxPatterns bounds patterns, MaxContains the characters of one.
	MaxPatterns = 100
	MaxContains = 60
	// MaxAccounts, MaxCategories and MaxLineGroups bound the maps and
	// lists of a mapping; MaxID the characters of an ID.
	MaxAccounts   = 100
	MaxCategories = 1000
	MaxLineGroups = 1000
	MaxID         = 64
	// MaxText bounds the text of an entry with its addition, as
	// store.MaxEntryText.
	MaxText = 140
)

// Areas are the tax areas of a target, as store.Areas.
var Areas = []string{"IDEELL", "VV", "ZB", "WGB"}

// The fields of a row, named by errors and in columns.
const (
	FieldDate       = "date"
	FieldText       = "text"
	FieldAmount     = "amount"
	FieldIncome     = "income"
	FieldExpense    = "expense"
	FieldAccount    = "account"
	FieldCategory   = "category"
	FieldDocNo      = "doc_no"
	FieldTarget     = "target"
	FieldOpening    = "opening"
	FieldEndBalance = "end_balance"
	FieldFile       = "file"
)

// The reasons of a skipped row.
const (
	ReasonNoAmount = "no_amount"
	ReasonSkip     = "skip"
)

// The rules that gave a row its target.
const (
	RuleLines    = "lines"
	RulePattern  = "pattern"
	RuleCategory = "category"
)

// The kinds of an item.
const (
	KindIn          = "IN"
	KindOut         = "OUT"
	KindTransferOut = "TRANSFER_OUT"
	KindTransferIn  = "TRANSFER_IN"
)

// Columns names the columns of the file by their header (trimmed,
// without regard to case). date and text are required, and either amount
// (with sign) or income and expense.
type Columns struct {
	Date     string `json:"date"`
	Text     string `json:"text"`
	Amount   string `json:"amount,omitempty"`
	Income   string `json:"income,omitempty"`
	Expense  string `json:"expense,omitempty"`
	Account  string `json:"account,omitempty"`
	Category string `json:"category,omitempty"`
	DocNo    string `json:"doc_no,omitempty"`
}

// Transfer is the target of a transfer; CounterAccountID books a row
// without a pair against that account.
type Transfer struct {
	CounterAccountID string `json:"counter_account_id,omitempty"`
}

// Target is where a row goes: a category (with area and cost centre), a
// transfer or nowhere (Skip). Exactly one of the three is set.
type Target struct {
	CategoryID   string    `json:"category_id,omitempty"`
	Area         string    `json:"area,omitempty"`
	CostCenterID string    `json:"cost_center_id,omitempty"`
	Transfer     *Transfer `json:"transfer,omitempty"`
	Skip         bool      `json:"skip,omitempty"`
}

// Pattern gives Target to a row whose text contains Contains (without
// regard to case, no regular expression).
type Pattern struct {
	Contains string `json:"contains"`
	Target   Target `json:"target"`
}

// LineTarget gives Target to the rows on Lines (lines of the file).
type LineTarget struct {
	Lines  []int  `json:"lines"`
	Target Target `json:"target"`
}

// Mapping says how the rows of a file become bookings. Its JSON, as
// encoding/json writes it (fields in order, keys of maps sorted), is the
// canonical form the digest of a preview covers.
type Mapping struct {
	HeaderLine int     `json:"header_line"`
	Columns    Columns `json:"columns"`
	Decimal    string  `json:"decimal"`
	// AccountID is the account of every row without a column account;
	// with one, Accounts maps its texts to accounts.
	AccountID  string            `json:"account_id,omitempty"`
	Accounts   map[string]string `json:"accounts,omitempty"`
	Categories map[string]Target `json:"categories,omitempty"`
	Patterns   []Pattern         `json:"patterns,omitempty"`
	Lines      []LineTarget      `json:"lines,omitempty"`
}

func validID(s string, required bool) bool {
	if s == "" {
		return !required
	}
	return utf8.RuneCountInString(s) <= MaxID && strings.IndexFunc(s, unsafeRune) < 0
}

func (t Target) validate(field string) error {
	set := 0
	if t.CategoryID != "" {
		set++
	}
	if t.Transfer != nil {
		set++
	}
	if t.Skip {
		set++
	}
	switch {
	case set != 1:
		return invalid(field)
	case !validID(t.CategoryID, false) || !validID(t.CostCenterID, false):
		return invalid(field)
	case t.CategoryID == "" && (t.Area != "" || t.CostCenterID != ""):
		return invalid(field)
	case t.Area != "" && !slices.Contains(Areas, t.Area):
		return invalid(field + ".area")
	case t.Transfer != nil && !validID(t.Transfer.CounterAccountID, false):
		return invalid(field + ".transfer")
	}
	return nil
}

// foldKeys checks the keys of a map: at most MaxCell characters, unique
// without regard to case and spaces around.
func foldKeys[T any](m map[string]T, field string) (map[string]T, error) {
	out := make(map[string]T, len(m))
	for k, v := range m {
		if utf8.RuneCountInString(k) > MaxCell {
			return nil, invalid(field)
		}
		f := fold(k)
		if _, dup := out[f]; dup {
			return nil, invalid(field)
		}
		out[f] = v
	}
	return out, nil
}

func fold(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Normalize checks m and sets the default of header_line (1). An error
// wraps ErrInvalidMapping.
func (m *Mapping) Normalize() error {
	if m.HeaderLine == 0 {
		m.HeaderLine = 1
	}
	if m.HeaderLine < 1 || m.HeaderLine > MaxHeaderLine {
		return invalid("header_line")
	}
	c := m.Columns
	if c.Date == "" || c.Text == "" {
		return invalid("columns")
	}
	if (c.Amount != "") == (c.Income != "" || c.Expense != "") || (c.Amount == "" && (c.Income == "" || c.Expense == "")) {
		return invalid("columns")
	}
	seen := map[string]bool{}
	for _, name := range []string{c.Date, c.Text, c.Amount, c.Income, c.Expense, c.Account, c.Category, c.DocNo} {
		if name == "" {
			continue
		}
		f := fold(name)
		if f == "" || utf8.RuneCountInString(name) > MaxCell || seen[f] {
			return invalid("columns")
		}
		seen[f] = true
	}
	if m.Decimal != "," && m.Decimal != "." {
		return invalid("decimal")
	}
	if c.Account == "" {
		if !validID(m.AccountID, true) || m.Accounts != nil {
			return invalid("account_id")
		}
	} else {
		if m.AccountID != "" || len(m.Accounts) == 0 || len(m.Accounts) > MaxAccounts {
			return invalid("accounts")
		}
		for _, id := range m.Accounts {
			if !validID(id, true) {
				return invalid("accounts")
			}
		}
		if _, err := foldKeys(m.Accounts, "accounts"); err != nil {
			return err
		}
	}
	if len(m.Categories) > 0 && c.Category == "" {
		return invalid("categories")
	}
	if len(m.Categories) > MaxCategories {
		return invalid("categories")
	}
	if _, err := foldKeys(m.Categories, "categories"); err != nil {
		return err
	}
	for _, t := range m.Categories {
		if err := t.validate("categories"); err != nil {
			return err
		}
	}
	if len(m.Patterns) > MaxPatterns {
		return invalid("patterns")
	}
	for _, p := range m.Patterns {
		if n := utf8.RuneCountInString(strings.TrimSpace(p.Contains)); n < 1 || n > MaxContains || strings.IndexFunc(p.Contains, unsafeRune) >= 0 {
			return invalid("patterns")
		}
		if err := p.Target.validate("patterns"); err != nil {
			return err
		}
	}
	if len(m.Lines) > MaxLineGroups {
		return invalid("lines")
	}
	lines, total := map[int]bool{}, 0
	for _, g := range m.Lines {
		total += len(g.Lines)
		if len(g.Lines) == 0 || total > MaxRows {
			return invalid("lines")
		}
		for _, l := range g.Lines {
			if l < 1 || lines[l] {
				return invalid("lines")
			}
			lines[l] = true
		}
		if err := g.Target.validate("lines"); err != nil {
			return err
		}
	}
	return nil
}

// Value is a text of a column with the number of rows it stands in.
type Value struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Values are the texts of the columns account and category, for the
// mapping.
type Values struct {
	Accounts   []Value `json:"accounts"`
	Categories []Value `json:"categories"`
}

// Item is a row that becomes (half of) a booking. Amount is positive;
// Text has the old document number added. A transfer names the other
// account and, when the other half is a row of the file, its line; both
// halves carry the text of the expense row, which the booking takes.
// Area is "" for the default area of the category.
type Item struct {
	Line             int    `json:"line"`
	BookedOn         string `json:"booked_on"`
	Kind             string `json:"kind"`
	AccountID        string `json:"account_id"`
	CounterAccountID string `json:"counter_account_id,omitempty"`
	PairLine         int    `json:"pair_line,omitempty"`
	AmountCents      int64  `json:"amount_cents"`
	Text             string `json:"text"`
	CategoryID       string `json:"category_id,omitempty"`
	Area             string `json:"area,omitempty"`
	CostCenterID     string `json:"cost_center_id,omitempty"`
	Rule             string `json:"rule"`
	// PatternIndex is the index of the pattern that matched (rule
	// pattern), nil otherwise.
	PatternIndex *int `json:"pattern_index,omitempty"`
}

// Skipped is a row with a mapped cell that is not booked.
type Skipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// RowError is an error of a row (Line > 0) or of an account (Line 0,
// AccountID set): field and code, never content.
type RowError struct {
	Line      int    `json:"line"`
	Field     string `json:"field"`
	Code      string `json:"code"`
	AccountID string `json:"account_id,omitempty"`
}

// Result is a file mapped: the header, the texts of accounts and
// categories, the items of the rows without errors, the rows skipped and
// the errors, all by line. Rows counts the rows with a mapped cell.
type Result struct {
	Columns []string
	Values  Values
	Items   []Item
	Skipped []Skipped
	Errors  []RowError
	Rows    int
}

// column finds the index of name in header (trimmed, without regard to
// case).
func column(header []string, name, field string) (int, error) {
	at := -1
	for i, h := range header {
		if fold(h) == fold(name) {
			if at >= 0 {
				return 0, &FileError{Code: CodeColumnDuplicate, Field: field}
			}
			at = i
		}
	}
	if at < 0 {
		return 0, &FileError{Code: CodeColumnMissing, Field: field}
	}
	return at, nil
}

// transferRow is a row with the target transfer, before pairing.
type transferRow struct {
	item    Item
	counter string
}

// Apply maps the rows of t by m (Normalize first) for an import into
// year, today being the last day allowed. A column of m missing or twice
// in the header fails with a *FileError; everything else is in Result.
func Apply(t Table, m Mapping, year int, today time.Time) (Result, error) {
	idx := map[string]int{}
	for field, name := range map[string]string{FieldDate: m.Columns.Date, FieldText: m.Columns.Text, FieldAmount: m.Columns.Amount,
		FieldIncome: m.Columns.Income, FieldExpense: m.Columns.Expense, FieldAccount: m.Columns.Account,
		FieldCategory: m.Columns.Category, FieldDocNo: m.Columns.DocNo} {
		if name == "" {
			continue
		}
		i, err := column(t.Header, name, field)
		if err != nil {
			return Result{}, err
		}
		idx[field] = i
	}
	accounts, _ := foldKeys(m.Accounts, "accounts")
	categories, _ := foldKeys(m.Categories, "categories")
	lineTargets := map[int]Target{}
	for _, g := range m.Lines {
		for _, l := range g.Lines {
			lineTargets[l] = g.Target
		}
	}
	patterns := make([]string, len(m.Patterns))
	for i, p := range m.Patterns {
		patterns[i] = fold(p.Contains)
	}
	dec := m.Decimal[0]

	out := Result{Columns: t.Header, Items: []Item{}, Skipped: []Skipped{}, Errors: []RowError{}}
	accountValues, categoryValues := map[string]int{}, map[string]int{}
	var transfers []transferRow
	for _, rec := range t.Rows {
		cell := func(field string) string {
			i, ok := idx[field]
			if !ok || i >= len(rec.Cells) {
				return ""
			}
			return rec.Cells[i]
		}
		mapped := false
		for field := range idx {
			if strings.TrimSpace(cell(field)) != "" {
				mapped = true
				break
			}
		}
		if !mapped {
			continue
		}
		out.Rows++
		if v := strings.TrimSpace(cell(FieldAccount)); v != "" {
			accountValues[v]++
		}
		if v := strings.TrimSpace(cell(FieldCategory)); v != "" {
			categoryValues[v]++
		}

		// The target first: a row skipped is not checked further.
		var target *Target
		rule := ""
		var patternIndex *int
		if lt, ok := lineTargets[rec.Line]; ok {
			target, rule = &lt, RuleLines
		} else {
			text := fold(cell(FieldText))
			for i, p := range patterns {
				if strings.Contains(text, p) {
					target, rule = &m.Patterns[i].Target, RulePattern
					patternIndex = &i
					break
				}
			}
			if target == nil && m.Columns.Category != "" {
				if ct, ok := categories[fold(cell(FieldCategory))]; ok {
					target, rule = &ct, RuleCategory
				}
			}
		}
		if target != nil && target.Skip {
			out.Skipped = append(out.Skipped, Skipped{Line: rec.Line, Reason: ReasonSkip})
			continue
		}

		var errs []RowError
		fail := func(field, code string) { errs = append(errs, RowError{Line: rec.Line, Field: field, Code: code}) }
		var cents int64
		present := false
		if m.Columns.Amount != "" {
			v, code := ParseAmount(cell(FieldAmount), dec)
			if code != "" {
				fail(FieldAmount, code)
				present = true
			}
			cents = v
			present = present || v != 0
		} else {
			in, inCode := ParseAmount(cell(FieldIncome), dec)
			ex, exCode := ParseAmount(cell(FieldExpense), dec)
			for _, c := range []struct {
				field, code string
				v           int64
			}{{FieldIncome, inCode, in}, {FieldExpense, exCode, ex}} {
				switch {
				case c.code != "":
					fail(c.field, c.code)
					present = true
				case c.v < 0:
					fail(c.field, CodeNegativeAmount)
					present = true
				}
			}
			switch {
			case len(errs) > 0:
			case in != 0 && ex != 0:
				fail(FieldAmount, CodeBothAmounts)
				present = true
			case in != 0:
				cents, present = in, true
			case ex != 0:
				cents, present = -ex, true
			}
		}
		if !present {
			out.Skipped = append(out.Skipped, Skipped{Line: rec.Line, Reason: ReasonNoAmount})
			continue
		}
		day, code := ParseDate(cell(FieldDate), year, today)
		if code == CodeDateMissing {
			// A sum or a note: nothing else of the row is checked.
			out.Errors = append(out.Errors, RowError{Line: rec.Line, Field: FieldDate, Code: code})
			continue
		}
		if code != "" {
			errs = append([]RowError{{Line: rec.Line, Field: FieldDate, Code: code}}, errs...)
		}
		text, code := Text(cell(FieldText), MaxText)
		switch {
		case code != "":
			fail(FieldText, code)
		case text == "":
			fail(FieldText, CodeTextMissing)
		}
		docNo, docCode := Text(cell(FieldDocNo), MaxCell)
		if docCode != "" {
			fail(FieldDocNo, docCode)
		}
		if code == "" && docCode == "" && text != "" && docNo != "" {
			text += " (Beleg alt " + docNo + ")"
			if utf8.RuneCountInString(text) > MaxText {
				fail(FieldText, CodeTextTooLong)
			}
		}
		account := m.AccountID
		if m.Columns.Account != "" {
			v, code := Text(cell(FieldAccount), MaxCell)
			id, ok := accounts[fold(v)]
			switch {
			case code != "":
				fail(FieldAccount, code)
			case !ok:
				fail(FieldAccount, CodeUnknownAccount)
			}
			account = id
		}
		categoryOK := true
		if m.Columns.Category != "" {
			if _, code := Text(cell(FieldCategory), MaxCell); code != "" {
				fail(FieldCategory, code)
				categoryOK = false
			}
		}
		if target == nil && categoryOK {
			fail(FieldTarget, CodeUnmapped)
		}
		if len(errs) > 0 {
			out.Errors = append(out.Errors, errs...)
			continue
		}
		it := Item{Line: rec.Line, BookedOn: day.Format(time.DateOnly), AccountID: account, AmountCents: cents, Text: text,
			Rule: rule, PatternIndex: patternIndex}
		if cents < 0 {
			it.AmountCents = -cents
		}
		if target.Transfer != nil {
			it.Kind = KindTransferIn
			if cents < 0 {
				it.Kind = KindTransferOut
			}
			transfers = append(transfers, transferRow{item: it, counter: target.Transfer.CounterAccountID})
			continue
		}
		it.Kind = KindIn
		if cents < 0 {
			it.Kind = KindOut
		}
		it.CategoryID, it.Area, it.CostCenterID = target.CategoryID, target.Area, target.CostCenterID
		out.Items = append(out.Items, it)
	}
	items, errs := pair(transfers)
	out.Items = append(out.Items, items...)
	out.Errors = append(out.Errors, errs...)
	slices.SortStableFunc(out.Items, func(a, b Item) int { return cmp.Compare(a.Line, b.Line) })
	slices.SortStableFunc(out.Errors, func(a, b RowError) int { return cmp.Compare(a.Line, b.Line) })
	out.Values = Values{Accounts: values(accountValues), Categories: values(categoryValues)}
	return out, nil
}

func values(m map[string]int) []Value {
	out := make([]Value, 0, len(m))
	for v, n := range m {
		out = append(out, Value{Value: v, Count: n})
	}
	slices.SortFunc(out, func(a, b Value) int { return strings.Compare(a.Value, b.Value) })
	return out
}

// pair pairs the rows of transfers by day and amount. An expense on
// account A and an income on account B fit when A != B and a counter
// account given on either row names the other's account. Rows that fit
// no row of the other side are alone. When the rows that fit have one
// account on each side, they are paired in file order; more than one
// account on a side is ambiguous. A row alone needs its counter account.
func pair(rows []transferRow) ([]Item, []RowError) {
	type key struct {
		day    string
		amount int64
	}
	groups := map[key][]int{}
	var order []key
	for i, r := range rows {
		k := key{r.item.BookedOn, r.item.AmountCents}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], i)
	}
	var items []Item
	var errs []RowError
	fail := func(r transferRow, code string) {
		errs = append(errs, RowError{Line: r.item.Line, Field: FieldTarget, Code: code})
	}
	fits := func(o, n transferRow) bool {
		return o.item.AccountID != n.item.AccountID &&
			(o.counter == "" || o.counter == n.item.AccountID) &&
			(n.counter == "" || n.counter == o.item.AccountID)
	}
	for _, k := range order {
		var outs, ins []transferRow
		for _, i := range groups[k] {
			if rows[i].item.Kind == KindTransferOut {
				outs = append(outs, rows[i])
			} else {
				ins = append(ins, rows[i])
			}
		}
		// alone books a row by its counter account. Without one, a row of
		// the other side on the same account means both were meant as a
		// pair on one account.
		alone := func(r transferRow, others []transferRow) {
			switch r.counter {
			case "":
				for _, o := range others {
					if o.item.AccountID == r.item.AccountID {
						fail(r, CodeTransferSameAccount)
						return
					}
				}
				fail(r, CodeTransferUnpaired)
			case r.item.AccountID:
				fail(r, CodeTransferSameAccount)
			default:
				it := r.item
				it.CounterAccountID = r.counter
				items = append(items, it)
			}
		}
		var pairOuts, pairIns []transferRow
		for _, o := range outs {
			if slices.ContainsFunc(ins, func(n transferRow) bool { return fits(o, n) }) {
				pairOuts = append(pairOuts, o)
			} else {
				alone(o, ins)
			}
		}
		for _, n := range ins {
			if slices.ContainsFunc(outs, func(o transferRow) bool { return fits(o, n) }) {
				pairIns = append(pairIns, n)
			} else {
				alone(n, outs)
			}
		}
		if len(pairOuts) == 0 {
			continue
		}
		oneAccount := func(rs []transferRow) bool {
			return !slices.ContainsFunc(rs, func(r transferRow) bool { return r.item.AccountID != rs[0].item.AccountID })
		}
		if !oneAccount(pairOuts) || !oneAccount(pairIns) {
			for _, r := range append(pairOuts, pairIns...) {
				fail(r, CodeTransferAmbiguous)
			}
			continue
		}
		// One account on each side: every row fits every row of the other
		// side, so file order decides.
		n := min(len(pairOuts), len(pairIns))
		for i := range n {
			o, in := pairOuts[i].item, pairIns[i].item
			o.CounterAccountID, o.PairLine = in.AccountID, in.Line
			in.CounterAccountID, in.PairLine, in.Text = o.AccountID, o.Line, o.Text
			items = append(items, o, in)
		}
		for _, r := range pairOuts[n:] {
			alone(r, nil)
		}
		for _, r := range pairIns[n:] {
			alone(r, nil)
		}
	}
	return items, errs
}
