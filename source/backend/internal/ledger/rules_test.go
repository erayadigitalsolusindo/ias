package ledger

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestCheckPostable(t *testing.T) {
	a, b, grp, off := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	accts := map[uuid.UUID]acctInfo{a: {Active: true}, b: {Active: true}, grp: {Active: true, IsGroup: true}, off: {}}
	open := &periodInfo{Status: "open"}
	ok := []Line{{AccountID: a, Debit: 10000}, {AccountID: b, Credit: 10000}}
	cases := []struct {
		name  string
		lines []Line
		p     *periodInfo
		want  error
	}{
		{"ok", ok, open, nil},
		{"one line", ok[:1], open, ErrMinLines},
		{"unbalanced", []Line{{AccountID: a, Debit: 10000}, {AccountID: b, Credit: 9999}}, open, ErrUnbalanced},
		{"inactive account", []Line{{AccountID: a, Debit: 5}, {AccountID: off, Credit: 5}}, open, ErrAccountInvalid},
		{"group account", []Line{{AccountID: a, Debit: 5}, {AccountID: grp, Credit: 5}}, open, ErrAccountInvalid},
		{"unknown account", []Line{{AccountID: a, Debit: 5}, {AccountID: uuid.New(), Credit: 5}}, open, ErrAccountInvalid},
		{"closed period", ok, &periodInfo{Status: "closed"}, ErrPeriodClosed},
		{"no period", ok, nil, ErrNoPeriod},
	}
	for _, c := range cases {
		if got := checkPostable("general", c.lines, accts, c.p); !errors.Is(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestCheckLines(t *testing.T) {
	a := uuid.New()
	bad := [][]Line{
		{{AccountID: a}},                      // dua sisi nol
		{{AccountID: a, Debit: 1, Credit: 1}}, // dua sisi terisi
		{{AccountID: a, Debit: -1}},           // negatif
		{{AccountID: uuid.Nil, Debit: 1}},     // tanpa akun
	}
	for i, l := range bad {
		if checkLines(l) == nil {
			t.Errorf("case %d should be invalid", i)
		}
	}
	if err := checkLines([]Line{{AccountID: a, Debit: 1}, {AccountID: a, Credit: 1}}); err != nil {
		t.Fatal(err)
	}
}

func TestMoneyJSON(t *testing.T) {
	var l Line
	if err := json.Unmarshal([]byte(`{"account_id":"`+uuid.NewString()+`","debit":"1234.5","credit":0}`), &l); err != nil || l.Debit != 123450 || l.Credit != 0 {
		t.Fatalf("%v %+v", err, l)
	}
	for _, bad := range []string{`"1.234"`, `"-1"`, `"1e3"`, `"abc"`, `"99999999999999999"`} {
		var m Money
		if json.Unmarshal([]byte(bad), &m) == nil {
			t.Errorf("%s should be rejected", bad)
		}
	}
	if s := Money(100000050).String(); s != "1000000.50" {
		t.Fatal(s)
	}
}

func TestTemplatesWellFormed(t *testing.T) {
	for key, tpl := range templates {
		seen := map[string]tplAccount{}
		for _, a := range tpl {
			if _, dup := seen[a.Code]; dup || !validClass(a.Class) || a.Group && a.CashBank {
				t.Fatalf("%s: bad account %+v", key, a)
			}
			if a.Parent != "" {
				p, ok := seen[a.Parent] // induk harus lebih dulu, berupa grup, kelas sama
				if !ok || !p.Group || p.Class != a.Class {
					t.Fatalf("%s: bad parent for %+v", key, a)
				}
			}
			seen[a.Code] = a
		}
	}
	if len(templates["dagang"]) <= len(templates["jasa"]) {
		t.Fatal("dagang should extend jasa")
	}
}

func TestCheckClose(t *testing.T) {
	open, submitted, closed := "open", "submitted", "closed"
	cases := []struct {
		name   string
		status string
		stage  string // status yang disyaratkan
		prev   *string
		drafts int
		want   error
	}{
		{"first period, no previous", "open", "open", nil, 0, nil},
		{"previous closed", "open", "open", &closed, 0, nil},
		{"previous still open", "open", "open", &open, 0, ErrPeriodOrder},
		{"drafts block", "open", "open", &closed, 2, ErrPeriodDrafts},
		{"already closed", "closed", "open", &closed, 0, ErrConflict},
		{"submit after submitted", "open", "open", &submitted, 0, nil},
		{"approve", "submitted", "submitted", &closed, 0, nil},
		{"approve before previous", "submitted", "submitted", &submitted, 0, ErrPeriodOrder},
		{"approve without submission", "open", "submitted", &closed, 0, ErrConflict},
	}
	for _, c := range cases {
		if got := checkClose(c.status, c.stage, c.prev, c.drafts); !errors.Is(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestCheckReopen(t *testing.T) {
	for _, c := range []struct {
		status string
		later  bool
		want   error
	}{{"closed", false, nil}, {"closed", true, ErrPeriodOrder}, {"submitted", false, nil}, {"open", false, ErrConflict}} {
		if got := checkReopen(c.status, c.later); !errors.Is(got, c.want) {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestOpeningRules(t *testing.T) {
	kas, modal, rev := uuid.New(), uuid.New(), uuid.New()
	accts := map[uuid.UUID]acctInfo{kas: {Active: true, Class: "asset"}, modal: {Active: true, Class: "equity"}, rev: {Active: true, Class: "revenue"}}
	lines := []Line{{AccountID: kas, Debit: 100}, {AccountID: modal, Credit: 100}}
	first, second := &periodInfo{Status: "open", MonthNo: 1}, &periodInfo{Status: "open", MonthNo: 2}
	if err := checkPostable("opening", lines, accts, first); err != nil {
		t.Fatal(err)
	}
	if err := checkPostable("opening", lines, accts, second); !errors.Is(err, ErrOpeningPeriod) {
		t.Errorf("not first period: %v", err)
	}
	if err := checkPostable("general", lines, accts, second); err != nil { // aturan hanya untuk opening
		t.Errorf("general in period 2: %v", err)
	}
	if err := checkPostable("opening", []Line{{AccountID: kas, Debit: 100}, {AccountID: modal, Credit: 90}}, accts, first); !errors.Is(err, ErrUnbalanced) {
		t.Errorf("unbalanced opening: %v", err)
	}
	if err := checkPostable("opening", []Line{{AccountID: kas, Debit: 100}, {AccountID: rev, Credit: 100}}, accts, first); !errors.Is(err, ErrAccountInvalid) {
		t.Errorf("P&L account in opening: %v", err)
	}
}

func TestReverseLines(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	got := reverseLines([]Line{{AccountID: a, Debit: 70, Memo: "x"}, {AccountID: b, Credit: 70}})
	if got[0].Credit != 70 || got[0].Debit != 0 || got[1].Debit != 70 || got[1].Credit != 0 || got[0].Memo != "x" {
		t.Fatalf("%+v", got)
	}
}
