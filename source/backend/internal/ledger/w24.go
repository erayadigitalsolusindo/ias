package ledger

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// W24: bukti potong (BPPU/BPNR), setoran pajak (kode billing + NTPN), bukti potong masuk.
// Slip dibuat dari pembayaran hutang yang sudah memotong PPh; jurnal tidak berubah.

var depositKinds = map[string]bool{"ppn": true, "pph23": true, "pph4_2": true, "pph_final": true, "other": true}

var (
	regexp15 = regexp.MustCompile(`^[0-9]{15}$`)
	ntpnRe   = regexp.MustCompile(`^[0-9A-Z]{16}$`)
)

type WithholdingSlip struct {
	ID            uuid.UUID  `json:"id"`
	PaymentID     uuid.UUID  `json:"purchase_payment_id"`
	PaymentNumber string     `json:"payment_number"`
	Number        string     `json:"number"`
	Kind          string     `json:"kind"`
	PartnerID     uuid.UUID  `json:"partner_id"`
	PartnerName   string     `json:"partner_name"`
	PartnerNPWP   string     `json:"partner_npwp"`
	Date          string     `json:"date"`
	Period        string     `json:"period"`
	PPHCode       string     `json:"pph_code"`
	PPHRate       string     `json:"pph_rate"`
	DPP           Money      `json:"dpp"`
	PPHAmount     Money      `json:"pph_amount"`
	DepositID     *uuid.UUID `json:"deposit_id"`
	Note          string     `json:"note"`
}

type TaxDeposit struct {
	ID          uuid.UUID `json:"id"`
	TaxKind     string    `json:"tax_kind"`
	Period      string    `json:"period"`
	Amount      Money     `json:"amount"`
	BillingCode string    `json:"billing_code"`
	NTPN        string    `json:"ntpn"`
	PaidDate    string    `json:"paid_date"`
	Note        string    `json:"note"`
	Slips       int       `json:"slips"`   // jumlah bukti potong yang ditutup
	Covered     Money     `json:"covered"` // total PPh bukti potong yang ditutup
}

type WithholdingIn struct {
	ID          uuid.UUID  `json:"id"`
	PartnerID   *uuid.UUID `json:"partner_id"`
	PartnerName string     `json:"partner_name"`
	Number      string     `json:"number"`
	Kind        string     `json:"kind"`
	Date        string     `json:"date"`
	Period      string     `json:"period"`
	DPP         Money      `json:"dpp"`
	PPHAmount   Money      `json:"pph_amount"`
	PPHCode     string     `json:"pph_code"`
	Note        string     `json:"note"`
}

type WithholdingSummary struct {
	Period    string `json:"period"`
	Slips     int    `json:"slips"`
	Withheld  Money  `json:"withheld"`
	Covered   Money  `json:"covered"`   // PPh pada slip yang sudah ditautkan ke setoran
	Deposited Money  `json:"deposited"` // total setoran non-PPN pada masa
	Diff      Money  `json:"diff"`      // deposited − withheld
}

type PayableWithholding struct {
	PaymentID     uuid.UUID `json:"purchase_payment_id"`
	PaymentNumber string    `json:"payment_number"`
	SupplierName  string    `json:"supplier_name"`
	Date          string    `json:"date"`
	PPHCode       string    `json:"pph_code"`
	PPHAmount     Money     `json:"pph_amount"`
}

func slipKind(code string) string {
	if strings.HasPrefix(code, "PPH26") {
		return "bpnr"
	}
	return "bppu"
}

func (s *Service) WithholdingSlips(ctx context.Context, cl auth.Claims, period string, pg *Page) (out []WithholdingSlip, err error) {
	if period != "" && !periodRe.MatchString(period) {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT w.id, w.purchase_payment_id, p.number, w.number, w.kind, w.partner_id, w.partner_name,
			COALESCE(w.partner_npwp,''), to_char(w.doc_date,'YYYY-MM-DD'), w.period, w.pph_code, w.pph_rate::text,
			(w.dpp*100)::bigint, (w.pph_amount*100)::bigint, w.deposit_id, COALESCE(w.note,'')
			FROM tax_withholding_slips w JOIN purchase_payments p ON p.id = w.purchase_payment_id
			WHERE ($1 = '' OR w.period = $1)`,
			"w.period, w.number, w.id", "w.number, w.partner_name, p.number", true, []any{period}, func(r pgx.CollectableRow) (WithholdingSlip, error) {
				var v WithholdingSlip
				e := r.Scan(&v.ID, &v.PaymentID, &v.PaymentNumber, &v.Number, &v.Kind, &v.PartnerID, &v.PartnerName,
					&v.PartnerNPWP, &v.Date, &v.Period, &v.PPHCode, &v.PPHRate, &v.DPP, &v.PPHAmount, &v.DepositID, &v.Note)
				return v, e
			},
			func(v WithholdingSlip) (string, string, uuid.UUID) { return v.Period, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []WithholdingSlip{}
	}
	return
}

// PaymentsWithholding = pembayaran ber-PPh yang belum punya bukti potong (untuk pilihan di layar).
func (s *Service) PaymentsWithholding(ctx context.Context, cl auth.Claims, period string, pg *Page) (out []PayableWithholding, err error) {
	if period != "" && !periodRe.MatchString(period) {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT p.id, p.number, s.name, to_char(p.pay_date,'YYYY-MM-DD'), COALESCE(p.pph_code,''), (p.pph_amount*100)::bigint
			FROM purchase_payments p JOIN partners s ON s.id = p.supplier_id
			WHERE p.pph_amount > 0 AND ($1 = '' OR to_char(p.pay_date,'YYYY-MM') = $1)
			AND NOT EXISTS (SELECT 1 FROM tax_withholding_slips w WHERE w.purchase_payment_id = p.id)`,
			"p.pay_date, p.number, p.id", "p.number, s.name", true, []any{period}, func(r pgx.CollectableRow) (PayableWithholding, error) {
				var v PayableWithholding
				e := r.Scan(&v.PaymentID, &v.PaymentNumber, &v.SupplierName, &v.Date, &v.PPHCode, &v.PPHAmount)
				return v, e
			},
			func(v PayableWithholding) (string, string, uuid.UUID) { return v.Date, v.PaymentNumber, v.PaymentID })
		return err
	})
	if out == nil {
		out = []PayableWithholding{}
	}
	return
}

func slipFromPayment(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, account uuid.UUID, paymentID uuid.UUID) (number string, err error) {
	var date time.Time
	var code, rate, supplierName string
	var supplierNPWP *string
	var supplierID uuid.UUID
	var dpp, pph Money
	e := tx.QueryRow(ctx, `SELECT p.pay_date, COALESCE(p.pph_code,''), COALESCE(p.pph_rate,0)::text, (COALESCE(p.pph_base,0)*100)::bigint,
		(p.pph_amount*100)::bigint, p.supplier_id, s.name, s.npwp
		FROM purchase_payments p JOIN partners s ON s.id = p.supplier_id WHERE p.id=$1`, paymentID).
		Scan(&date, &code, &rate, &dpp, &pph, &supplierID, &supplierName, &supplierNPWP)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", ErrNotFound
	} else if e != nil {
		return "", e
	}
	if pph == 0 || code == "" || dpp == 0 {
		return "", ErrNoWithholding
	}
	period := date.Format("2006-01")
	// NPWP lama 15 digit disimpan sebagai 16 digit (awalan 0), sama dengan faktur.
	var npwp any
	if supplierNPWP != nil {
		d := nonDigits.ReplaceAllString(*supplierNPWP, "")
		if len(d) == 15 {
			d = "0" + d
		}
		npwp = d
	}
	number, err = nextNumber(ctx, tx, companyID, "tax_withholding", date.Year())
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tax_withholding_slips (company_id, purchase_payment_id, number, kind, partner_id, partner_name, partner_npwp,
		doc_date, period, pph_code, pph_rate, dpp, pph_amount, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,$9,$10,$11::numeric,$12::bigint/100.0,$13::bigint/100.0,$14)`,
		companyID, paymentID, number, slipKind(code), supplierID, supplierName, npwp, date, period, code, rate, dpp, pph, account); err != nil {
		if company.IsUniqueViolation(err) {
			return "", ErrSlipExists
		}
		return "", err
	}
	return number, nil
}

func (s *Service) CreateWithholdingSlip(ctx context.Context, cl auth.Claims, paymentID uuid.UUID) (number string, err error) {
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		var e error
		if number, e = slipFromPayment(ctx, tx, cl.Company, cl.Account, paymentID); e != nil {
			return e
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "withholding.create", "tax_withholding_slip", number, map[string]any{"payment": paymentID.String()})
	})
	return
}

// GenerateWithholdingSlips membuat slip untuk semua pembayaran ber-PPh pada satu masa yang belum punya slip.
func (s *Service) GenerateWithholdingSlips(ctx context.Context, cl auth.Claims, period string) (n int, err error) {
	if !periodRe.MatchString(period) {
		return 0, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT p.id FROM purchase_payments p
			WHERE p.pph_amount > 0 AND to_char(p.pay_date,'YYYY-MM') = $1
			AND NOT EXISTS (SELECT 1 FROM tax_withholding_slips w WHERE w.purchase_payment_id = p.id)
			ORDER BY p.pay_date`, period)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := slipFromPayment(ctx, tx, cl.Company, cl.Account, id); err != nil {
				return err
			}
			n++
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "withholding.generate", "tax_withholding_slip", period, map[string]any{"count": n})
	})
	return
}

func (s *Service) TaxDeposits(ctx context.Context, cl auth.Claims, period string, pg *Page) (out []TaxDeposit, err error) {
	if period != "" && !periodRe.MatchString(period) {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT d.id, d.tax_kind, d.period, (d.amount*100)::bigint, d.billing_code, d.ntpn,
			to_char(d.paid_date,'YYYY-MM-DD'), COALESCE(d.note,''),
			(SELECT count(*) FROM tax_withholding_slips w WHERE w.deposit_id = d.id),
			(SELECT COALESCE(SUM((w.pph_amount*100)::bigint),0)::bigint FROM tax_withholding_slips w WHERE w.deposit_id = d.id)
			FROM tax_deposits d
			WHERE ($1 = '' OR d.period = $1)`,
			"d.period, d.paid_date, d.id", "d.period, d.billing_code, d.ntpn", true, []any{period}, func(r pgx.CollectableRow) (TaxDeposit, error) {
				var v TaxDeposit
				e := r.Scan(&v.ID, &v.TaxKind, &v.Period, &v.Amount, &v.BillingCode, &v.NTPN, &v.PaidDate, &v.Note, &v.Slips, &v.Covered)
				return v, e
			},
			func(v TaxDeposit) (string, string, uuid.UUID) { return v.Period, v.PaidDate, v.ID })
		return err
	})
	if out == nil {
		out = []TaxDeposit{}
	}
	return
}

type DepositInput struct {
	TaxKind     string      `json:"tax_kind"`
	Period      string      `json:"period"`
	Amount      Money       `json:"amount"`
	BillingCode string      `json:"billing_code"`
	NTPN        string      `json:"ntpn"`
	PaidDate    string      `json:"paid_date"`
	Note        string      `json:"note"`
	SlipIDs     []uuid.UUID `json:"slip_ids"` // bukti potong yang ditutup setoran ini
}

// pphFamily memetakan kode potongan ke jenis setoran. Kode tak dikenal masuk "other".
func pphFamily(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	switch {
	case strings.HasPrefix(c, "PPH23"):
		return "pph23"
	case strings.HasPrefix(c, "PPH42"), strings.HasPrefix(c, "PPH4_2"):
		return "pph4_2"
	case strings.HasPrefix(c, "PPH21"):
		return "pph21"
	case strings.HasPrefix(c, "PPH26"):
		return "pph26"
	case strings.HasPrefix(c, "PPHFINAL"), strings.HasPrefix(c, "PPH_FINAL"):
		return "pph_final"
	}
	return "other"
}

// slipFits menilai apakah jenis setoran cocok dengan kode PPh pada slip.
// Setoran PPN tidak pernah menutup slip; setoran "other" menerima kode apa pun.
func slipFits(kind, pphCode string) bool {
	if kind == "ppn" {
		return false
	}
	if kind == "other" {
		return true
	}
	return pphFamily(pphCode) == kind
}

// linkSlips menautkan slip ke setoran: slip harus milik perusahaan, satu masa, belum tertaut,
// jenis pajaknya cocok, dan total PPh-nya tidak melebihi jumlah setoran.
func linkSlips(ctx context.Context, tx pgx.Tx, depositID uuid.UUID, period, kind string, amount Money, slipIDs []uuid.UUID) error {
	if len(slipIDs) == 0 {
		return nil
	}
	if len(slipIDs) > 200 {
		return ErrInvalid
	}
	for _, sid := range slipIDs {
		var slipPeriod, code string
		err := tx.QueryRow(ctx, `SELECT period, COALESCE(pph_code,'') FROM tax_withholding_slips
			WHERE id=$1 AND deposit_id IS NULL AND company_id=(SELECT company_id FROM tax_deposits WHERE id=$2)
			FOR UPDATE`, sid, depositID).Scan(&slipPeriod, &code)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSlipLink
		} else if err != nil {
			return err
		}
		if slipPeriod != period || !slipFits(kind, code) {
			return ErrSlipLink
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_withholding_slips SET deposit_id=$1 WHERE id=$2`, depositID, sid); err != nil {
			return err
		}
	}
	var covered Money
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((pph_amount*100)::bigint),0)::bigint FROM tax_withholding_slips WHERE deposit_id=$1`, depositID).Scan(&covered); err != nil {
		return err
	}
	if covered > amount {
		return ErrSlipLink
	}
	return nil
}

func (s *Service) AssignSlips(ctx context.Context, cl auth.Claims, depositID uuid.UUID, slipIDs []uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		var period, kind string
		var amount Money
		err := tx.QueryRow(ctx, `SELECT period, tax_kind, (amount*100)::bigint FROM tax_deposits WHERE id=$1 FOR UPDATE`, depositID).Scan(&period, &kind, &amount)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := linkSlips(ctx, tx, depositID, period, kind, amount, slipIDs); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_deposit.link", "tax_deposit", depositID.String(), map[string]any{"slips": len(slipIDs)})
	})
}

func (s *Service) UnassignSlip(ctx context.Context, cl auth.Claims, depositID, slipID uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tax_withholding_slips SET deposit_id=NULL WHERE id=$1 AND deposit_id=$2`, slipID, depositID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_deposit.unlink", "tax_deposit", depositID.String(), map[string]any{"slip": slipID.String()})
	})
}

func (s *Service) CreateTaxDeposit(ctx context.Context, cl auth.Claims, in DepositInput) (id uuid.UUID, err error) {
	in.BillingCode = strings.TrimSpace(in.BillingCode)
	in.NTPN = strings.ToUpper(strings.TrimSpace(in.NTPN))
	in.Note = strings.TrimSpace(in.Note)
	if !depositKinds[in.TaxKind] || !periodRe.MatchString(in.Period) || in.Amount <= 0 || in.Amount > maxMoney ||
		!regexp15.MatchString(in.BillingCode) || !ntpnRe.MatchString(in.NTPN) || len(in.Note) > 500 {
		return uuid.Nil, ErrInvalid
	}
	d, err := parseDate(in.PaidDate)
	if err != nil {
		return uuid.Nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		id = uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO tax_deposits (id, company_id, tax_kind, period, amount, billing_code, ntpn, paid_date, note, created_by)
			VALUES ($1,$2,$3,$4,$5::bigint/100.0,$6,$7,$8::date,$9,$10)`,
			id, cl.Company, in.TaxKind, in.Period, int64(in.Amount), in.BillingCode, in.NTPN, d, nullable(in.Note), cl.Account); err != nil {
			if company.IsUniqueViolation(err) {
				return ErrDepositExists
			}
			return err
		}
		if err := linkSlips(ctx, tx, id, in.Period, in.TaxKind, in.Amount, in.SlipIDs); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_deposit.create", "tax_deposit", id.String(),
			map[string]any{"period": in.Period, "amount": in.Amount.String(), "ntpn": in.NTPN})
	})
	return
}

func (s *Service) DeleteTaxDeposit(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM tax_deposits WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_deposit.delete", "tax_deposit", id.String(), map[string]any{})
	})
}

func (s *Service) WithholdingIns(ctx context.Context, cl auth.Claims, period string, pg *Page) (out []WithholdingIn, err error) {
	if period != "" && !periodRe.MatchString(period) {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT w.id, w.partner_id, COALESCE(p.name,''), w.number, w.kind, to_char(w.doc_date,'YYYY-MM-DD'),
			w.period, (w.dpp*100)::bigint, (w.pph_amount*100)::bigint, COALESCE(w.pph_code,''), COALESCE(w.note,'')
			FROM tax_withholding_in w LEFT JOIN partners p ON p.id = w.partner_id
			WHERE ($1 = '' OR w.period = $1)`,
			"w.period, w.number, w.id", "w.number, p.name", true, []any{period}, func(r pgx.CollectableRow) (WithholdingIn, error) {
				var v WithholdingIn
				e := r.Scan(&v.ID, &v.PartnerID, &v.PartnerName, &v.Number, &v.Kind, &v.Date, &v.Period, &v.DPP, &v.PPHAmount, &v.PPHCode, &v.Note)
				return v, e
			},
			func(v WithholdingIn) (string, string, uuid.UUID) { return v.Period, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []WithholdingIn{}
	}
	return
}

type WithholdingInInput struct {
	PartnerID *uuid.UUID `json:"partner_id"`
	Number    string     `json:"number"`
	Kind      string     `json:"kind"`
	Date      string     `json:"date"`
	Period    string     `json:"period"`
	DPP       Money      `json:"dpp"`
	PPHAmount Money      `json:"pph_amount"`
	PPHCode   string     `json:"pph_code"`
	Note      string     `json:"note"`
}

func (s *Service) CreateWithholdingIn(ctx context.Context, cl auth.Claims, in WithholdingInInput) (id uuid.UUID, err error) {
	in.Number = strings.TrimSpace(in.Number)
	in.PPHCode = strings.TrimSpace(in.PPHCode)
	in.Note = strings.TrimSpace(in.Note)
	if in.Kind != "bppu" && in.Kind != "bpnr" {
		return uuid.Nil, ErrInvalid
	}
	if in.Number == "" || len(in.Number) > 60 || in.DPP <= 0 || in.DPP > maxMoney || in.PPHAmount <= 0 ||
		in.PPHAmount > in.DPP || len(in.Note) > 500 {
		return uuid.Nil, ErrInvalid
	}
	d, err := parseDate(in.Date)
	if err != nil {
		return uuid.Nil, ErrInvalid
	}
	period := in.Period
	if period == "" {
		period = d.Format("2006-01")
	}
	if !periodRe.MatchString(period) {
		return uuid.Nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		if in.PartnerID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='customer')`, *in.PartnerID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrInvalid
			}
		}
		id = uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO tax_withholding_in (id, company_id, partner_id, number, kind, doc_date, period, dpp, pph_amount, pph_code, note, created_by)
			VALUES ($1,$2,$3,$4,$5,$6::date,$7,$8::bigint/100.0,$9::bigint/100.0,$10,$11,$12)`,
			id, cl.Company, in.PartnerID, in.Number, in.Kind, d, period, int64(in.DPP), int64(in.PPHAmount),
			nullable(in.PPHCode), nullable(in.Note), cl.Account); err != nil {
			if company.IsUniqueViolation(err) {
				return ErrWithholdingInDupl
			}
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "withholding_in.create", "tax_withholding_in", in.Number,
			map[string]any{"id": id, "period": period, "pph": in.PPHAmount.String()})
	})
	return
}

func (s *Service) DeleteWithholdingIn(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "sales", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM tax_withholding_in WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "withholding_in.delete", "tax_withholding_in", id.String(), map[string]any{})
	})
}

// WithholdingSummary: total PPh dipotong (slip) vs setoran pada satu masa.
func (s *Service) WithholdingSummary(ctx context.Context, cl auth.Claims, period string) (v WithholdingSummary, err error) {
	if !periodRe.MatchString(period) {
		return v, ErrInvalid
	}
	v.Period = period
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(SUM((pph_amount*100)::bigint),0)::bigint
			FROM tax_withholding_slips WHERE period=$1`, period).Scan(&v.Slips, &v.Withheld); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((amount*100)::bigint),0)::bigint FROM tax_deposits WHERE period=$1 AND tax_kind <> 'ppn'`, period).Scan(&v.Deposited); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((pph_amount*100)::bigint),0)::bigint FROM tax_withholding_slips WHERE period=$1 AND deposit_id IS NOT NULL`, period).Scan(&v.Covered); err != nil {
			return err
		}
		v.Diff = v.Deposited - v.Withheld
		return nil
	})
	return
}

// ---- HTTP ----

func (h *Handler) w24Routes(r chi.Router) {
	r.Get("/api/tax/withholding/slips", h.withholdingSlips)
	r.Post("/api/tax/withholding/slips", h.createWithholdingSlip)
	r.Post("/api/tax/withholding/slips/generate", h.generateWithholdingSlips)
	r.Get("/api/tax/withholding/payments", h.withholdingPayments)
	r.Get("/api/tax/withholding/deposits", h.taxDeposits)
	r.Post("/api/tax/withholding/deposits", h.createTaxDeposit)
	r.Delete("/api/tax/withholding/deposits/{id}", h.deleteTaxDeposit)
	r.Post("/api/tax/withholding/deposits/{id}/slips", h.assignDepositSlips)
	r.Delete("/api/tax/withholding/deposits/{id}/slips/{slipID}", h.unassignDepositSlip)
	r.Get("/api/tax/withholding/in", h.withholdingIns)
	r.Post("/api/tax/withholding/in", h.createWithholdingIn)
	r.Delete("/api/tax/withholding/in/{id}", h.deleteWithholdingIn)
	r.Get("/api/tax/withholding/summary", h.withholdingSummary)
}

func (h *Handler) withholdingSlips(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.WithholdingSlips(r.Context(), claims(r), r.URL.Query().Get("period"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"slips": l, "next_cursor": pg.Next})
}

func (h *Handler) withholdingPayments(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.PaymentsWithholding(r.Context(), claims(r), r.URL.Query().Get("period"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"payments": l, "next_cursor": pg.Next})
}

func (h *Handler) createWithholdingSlip(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PaymentID uuid.UUID `json:"purchase_payment_id"`
	}
	if !body(w, r, &in) {
		return
	}
	n, err := h.svc.CreateWithholdingSlip(r.Context(), claims(r), in.PaymentID)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]string{"number": n})
}

func (h *Handler) generateWithholdingSlips(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Period string `json:"period"`
	}
	if !body(w, r, &in) {
		return
	}
	n, err := h.svc.GenerateWithholdingSlips(r.Context(), claims(r), in.Period)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]int{"created": n})
}

func (h *Handler) taxDeposits(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.TaxDeposits(r.Context(), claims(r), r.URL.Query().Get("period"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"deposits": l, "next_cursor": pg.Next})
}

func (h *Handler) createTaxDeposit(w http.ResponseWriter, r *http.Request) {
	var in DepositInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateTaxDeposit(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) deleteTaxDeposit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	done(w, h.svc.DeleteTaxDeposit(r.Context(), claims(r), id))
}

func (h *Handler) assignDepositSlips(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		SlipIDs []uuid.UUID `json:"slip_ids"`
	}
	if !body(w, r, &in) {
		return
	}
	done(w, h.svc.AssignSlips(r.Context(), claims(r), id, in.SlipIDs))
}

func (h *Handler) unassignDepositSlip(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "slipID"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	done(w, h.svc.UnassignSlip(r.Context(), claims(r), id, sid))
}

func (h *Handler) withholdingIns(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.WithholdingIns(r.Context(), claims(r), r.URL.Query().Get("period"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"slips": l, "next_cursor": pg.Next})
}

func (h *Handler) createWithholdingIn(w http.ResponseWriter, r *http.Request) {
	var in WithholdingInInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateWithholdingIn(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) deleteWithholdingIn(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	done(w, h.svc.DeleteWithholdingIn(r.Context(), claims(r), id))
}

func (h *Handler) withholdingSummary(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.WithholdingSummary(r.Context(), claims(r), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}
