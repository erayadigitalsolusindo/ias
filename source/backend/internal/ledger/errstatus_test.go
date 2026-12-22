package ledger

import (
	"fmt"
	"testing"
)

func TestErrStatus(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		msg  string
	}{
		{ErrConflict, 409, "conflict"},
		{checkClose("closed", "open", nil, 0), 409, "conflict"},
		{ErrNothingToRevalue, 422, "FX_NOTHING_TO_REVALUE"},
		{fmt.Errorf("bungkus: %w", ErrConflict), 409, "conflict"},
		{fmt.Errorf("lain"), 500, "server_error"},
	} {
		if code, msg := ErrStatus(c.err); code != c.code || msg != c.msg {
			t.Errorf("%v: dapat %d %s, harus %d %s", c.err, code, msg, c.code, c.msg)
		}
	}
}
