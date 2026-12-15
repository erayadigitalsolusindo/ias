package ledger

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/fx"
)

// Dokumen valas: nilai IDR (net/tax/total) tetap seperti sebelumnya. Mata uang + kurs disalin ke dokumen
// (NFR-TX-01) dan nilai valas disimpan di sampingnya. Piutang/hutang dalam valas dipakai saat pelunasan;
// selisih kurs terealisasi dijurnal ke akun laba/rugi selisih kurs.

type docFX struct {
	Currency string
	Rate     string
	Note     string
}

// resolveDocFX memvalidasi mata uang (harus aktif untuk perusahaan) dan menyusun kurs dokumen.
// Kurs manual per dokumen menang atas tabel kurs; kosong = tabel kurs tanggal itu.
func resolveDocFX(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, currency, date, override, note string) (docFX, error) {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	note = strings.TrimSpace(note)
	override = strings.TrimSpace(override)
	if len(note) > 300 || len(override) > 32 {
		return docFX{}, ErrInvalid
	}
	if cur == "" {
		cur = "IDR"
	}
	if len(cur) != 3 {
		return docFX{}, ErrFXCurrency
	}
	if cur == "IDR" {
		if override != "" && override != "1" {
			return docFX{}, ErrInvalid
		}
		return docFX{Currency: "IDR", Rate: "1", Note: note}, nil
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT active FROM currencies WHERE company_id=$1 AND code=$2), false)`, companyID, cur).Scan(&active); err != nil {
		return docFX{}, err
	}
	if !active {
		return docFX{}, ErrFXCurrency
	}
	if override != "" {
		r, err := fx.ParseRate(override)
		if err != nil {
			return docFX{}, ErrInvalid
		}
		return docFX{Currency: cur, Rate: r.FloatString(10), Note: note}, nil
	}
	d, err := parseDate(date)
	if err != nil {
		return docFX{}, ErrInvalid
	}
	res, err := fx.RateFor(ctx, tx, cur, d, time.Now())
	if errors.Is(err, fx.ErrRateMissing) {
		return docFX{}, ErrRateMissing
	}
	if err != nil {
		return docFX{}, err
	}
	return docFX{Currency: cur, Rate: res.Rate, Note: note}, nil
}

// foreignOf = nilai valas (sen) dari nilai IDR (sen) pada kurs dokumen.
func foreignOf(idr Money, rate string) (Money, error) {
	if idr == 0 {
		return 0, nil
	}
	if rate == "1" {
		return idr, nil
	}
	v, err := fx.DivSen(int64(idr), rate)
	if err != nil {
		return 0, ErrInvalid
	}
	if v <= 0 {
		return 0, ErrInvalid
	}
	return Money(v), nil
}

// idrOf = nilai IDR (sen) dari nilai valas (sen) pada kurs tertentu.
func idrOf(foreign Money, rate string) (Money, error) {
	if foreign == 0 {
		return 0, nil
	}
	if rate == "1" {
		return foreign, nil
	}
	v, err := fx.MulSen(int64(foreign), rate)
	if err != nil || v < 0 {
		return 0, ErrInvalid
	}
	return Money(v), nil
}

// fxAccounts mengambil akun laba/rugi selisih kurs; wajib ada hanya saat ada selisih.
func fxAccounts(ctx context.Context, tx pgx.Tx) (gain, loss *uuid.UUID, err error) {
	e := tx.QueryRow(ctx, `SELECT gain_account_id, loss_account_id FROM fx_settings`).Scan(&gain, &loss)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil, ErrFXSettings
	}
	if e != nil {
		return nil, nil, e
	}
	if gain == nil || loss == nil {
		return nil, nil, ErrFXSettings
	}
	return gain, loss, nil
}

// lockInvoiceFX seperti lockInvoice tetapi juga mengembalikan mata uang & kurs faktur (salinan dokumen).
func lockInvoiceFX(ctx context.Context, tx pgx.Tx, id, customer uuid.UUID) (out Money, cur, rate string, err error) {
	var cust uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT customer_id, currency, fx_rate::text FROM sales_invoices WHERE id=$1 AND kind='invoice' FOR UPDATE`, id).Scan(&cust, &cur, &rate); errors.Is(err, pgx.ErrNoRows) {
		return 0, "", "", ErrInvalid
	} else if err != nil {
		return
	}
	if cust != customer {
		return 0, "", "", ErrInvalid
	}
	err = tx.QueryRow(ctx, `SELECT `+outstandingSQL+` FROM sales_invoices i WHERE i.id=$2`, nil, id).Scan(&out)
	return
}

func lockBillFX(ctx context.Context, tx pgx.Tx, id, supplier uuid.UUID) (out Money, cur, rate string, creditable bool, err error) {
	var sup uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT supplier_id, tax_creditable, currency, fx_rate::text FROM purchase_bills WHERE id=$1 AND kind='bill' FOR UPDATE`, id).
		Scan(&sup, &creditable, &cur, &rate); errors.Is(err, pgx.ErrNoRows) {
		return 0, "", "", false, ErrInvalid
	} else if err != nil {
		return
	}
	if sup != supplier {
		return 0, "", "", false, ErrInvalid
	}
	err = tx.QueryRow(ctx, `SELECT `+pOutstandingSQL+` FROM purchase_bills i WHERE i.id=$2`, nil, id).Scan(&out)
	return
}

// refDocFX: nota kredit/debit mewarisi mata uang & kurs dokumen asal; input hanya boleh mengulang nilai itu.
func refDocFX(ctx context.Context, tx pgx.Tx, table, col string, id uuid.UUID, in docFX) (docFX, error) {
	var cur, rate, note string
	if err := tx.QueryRow(ctx, `SELECT currency, fx_rate::text, fx_note FROM `+table+` WHERE id=$1`, id).Scan(&cur, &rate, &note); err != nil {
		return docFX{}, err
	}
	if strings.ToUpper(strings.TrimSpace(in.Currency)) != "" && strings.ToUpper(strings.TrimSpace(in.Currency)) != cur {
		return docFX{}, ErrFXCurrencyMismatch
	}
	// Kurs selalu mengikuti dokumen asal; input kurs pada nota hanya informasi.
	return docFX{Currency: cur, Rate: rate, Note: note}, nil
}
