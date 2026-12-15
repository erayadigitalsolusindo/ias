package ledger

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Money = sen (1/100 rupiah) as int64: exact sums without a decimal dependency.
// JSON/DB form is a decimal string "1234.50"; DB columns are NUMERIC(18,2).
type Money int64

const maxMoney = 9_999_999_999_999_999 // 16 digit rupiah, NUMERIC(18,2)

func (m Money) String() string {
	s := m
	sign := ""
	if s < 0 {
		sign, s = "-", -s
	}
	return fmt.Sprintf("%s%d.%02d", sign, s/100, s%100)
}

func (m Money) MarshalJSON() ([]byte, error) { return []byte(`"` + m.String() + `"`), nil }

// UnmarshalJSON accepts "1234.5", 1234.5 and "" (zero); more than 2 decimals is rejected.
func (m *Money) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(bytes.TrimSpace(b)), `"`)
	if s == "" || s == "null" {
		*m = 0
		return nil
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 || strings.ContainsAny(s, "eE+-") {
		return ErrInvalid
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 || w > maxMoney/100 {
		return ErrInvalid
	}
	f := int64(0)
	if frac != "" {
		if f, err = strconv.ParseInt((frac + "0")[:2], 10, 64); err != nil {
			return ErrInvalid
		}
	}
	*m = Money(w*100 + f)
	return nil
}
