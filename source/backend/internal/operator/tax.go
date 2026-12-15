package operator

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Verifikasi aturan & kode pajak (PRD Pajak §5, §16): needs_review <-> verified, tercatat di operator_audit.

type TaxRow struct {
	ID           uuid.UUID `json:"id"`
	Label        string    `json:"label"`
	ValidFrom    string    `json:"valid_from"`
	Detail       string    `json:"detail"`
	Verification string    `json:"verification"`
}

func (s *Service) TaxRows(ctx context.Context) (rules, codes []TaxRow, err error) {
	q := func(sql string) ([]TaxRow, error) {
		rows, err := s.pool.Query(ctx, sql)
		if err != nil {
			return nil, err
		}
		l, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TaxRow])
		if l == nil {
			l = []TaxRow{}
		}
		return l, err
	}
	if rules, err = q(`SELECT id, domain||'/'||key, to_char(valid_from,'YYYY-MM-DD'), source_ref, verification FROM tax_rules ORDER BY domain, key, valid_from`); err != nil {
		return
	}
	codes, err = q(`SELECT id, code, to_char(valid_from,'YYYY-MM-DD'), name, verification FROM tax_codes ORDER BY kind, code, valid_from`)
	return
}

// SetTaxVerification: table = "rules" | "codes".
func (s *Service) SetTaxVerification(ctx context.Context, op uuid.UUID, table string, id uuid.UUID, verification string) error {
	if verification != "verified" && verification != "needs_review" || table != "rules" && table != "codes" {
		return ErrInvalid
	}
	tbl := map[string]string{"rules": "tax_rules", "codes": "tax_codes"}[table]
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE `+tbl+` SET verification=$2,
		approved_by = CASE WHEN $2='verified' THEN $3::uuid END, approved_at = CASE WHEN $2='verified' THEN now() END WHERE id=$1`, id, verification, op)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,'tax.verify',$2,$3)`,
		op, tbl+"/"+id.String(), mustJSON(map[string]any{"verification": verification})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (h *Handler) taxRows(w http.ResponseWriter, r *http.Request) {
	rules, codes, err := h.svc.TaxRows(r.Context())
	if err != nil {
		h.planErr(w, err)
		return
	}
	write(w, 200, map[string]any{"rules": rules, "codes": codes})
}

func (h *Handler) taxVerify(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	var in struct {
		Verification string `json:"verification"`
	}
	if err != nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in) != nil {
		h.planErr(w, ErrInvalid)
		return
	}
	if err := h.svc.SetTaxVerification(r.Context(), authAccount(r), chi.URLParam(r, "table"), id, in.Verification); err != nil {
		h.planErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
