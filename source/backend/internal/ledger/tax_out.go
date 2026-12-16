package ledger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// W21–22: dokumen faktur pajak keluaran. Dokumen membaca faktur penjualan (salinan kode/tarif/aturan
// sudah ada di sales_invoices) dan tidak menyentuh jurnal. NSFP berasal dari Coretax, disimpan per
// perusahaan + tahun, dan ditandai terpakai saat dokumen diterbitkan.

var (
	txCodeRe = regexp.MustCompile(`^(0[1-9]|10)$`)
	digits16 = regexp.MustCompile(`^[0-9]{16}$`)
	digits17 = regexp.MustCompile(`^[0-9]{17}$`)
	digits22 = regexp.MustCompile(`^[0-9]{22}$`)

	// Nama kode transaksi mengikuti PRD Pajak §2.2 (PER-11/PJ/2025 Pasal 37).
	txCodeNames = map[string]string{
		"01": "Penyerahan biasa",
		"02": "Kepada pemungut instansi pemerintah",
		"03": "Kepada pemungut lain/Pasal 32A KUP",
		"04": "DPP nilai lain",
		"05": "Besaran tertentu (termasuk pemakaian sendiri/pemberian cuma-cuma)",
		"06": "Turis asing (VAT refund)",
		"07": "Tidak dipungut/ditanggung pemerintah",
		"08": "Dibebaskan",
		"09": "Aktiva tidak untuk dijual (Pasal 16D)",
		"10": "Penyerahan lain (tarif khusus selain 12%)",
	}
)

type TaxOutInput struct {
	SalesInvoiceID  uuid.UUID `json:"sales_invoice_id"`
	TransactionCode string    `json:"transaction_code"`
	Date            string    `json:"date"`
	BuyerName       string    `json:"buyer_name"`
	BuyerNPWP       *string   `json:"buyer_npwp"`
	BuyerNIK        *string   `json:"buyer_nik"`
	BuyerNITKU      *string   `json:"buyer_nitku"`
	BuyerAddress    *string   `json:"buyer_address"`
	Note            string    `json:"note"`
}

type TaxOutDoc struct {
	ID              uuid.UUID  `json:"id"`
	SalesInvoiceID  uuid.UUID  `json:"sales_invoice_id"`
	InvoiceNumber   string     `json:"invoice_number"`
	Status          string     `json:"status"`
	StatusCode      string     `json:"status_code"` // 00 normal, 01 pengganti
	ReplacesID      *uuid.UUID `json:"replaces_id"`
	ReplacedByID    *uuid.UUID `json:"replaced_by_id"`
	TransactionCode string     `json:"transaction_code"`
	TransactionName string     `json:"transaction_name"`
	Date            string     `json:"date"`
	Period          string     `json:"period"`
	SerialNumber    *string    `json:"serial_number"`
	BuyerName       string     `json:"buyer_name"`
	BuyerNPWP       string     `json:"buyer_npwp"`
	BuyerNIK        string     `json:"buyer_nik"`
	BuyerNITKU      string     `json:"buyer_nitku"`
	BuyerAddress    string     `json:"buyer_address"`
	Note            string     `json:"note"`
	DPP             Money      `json:"dpp"`
	DPPLain         Money      `json:"dpp_lain"`
	PPN             Money      `json:"ppn"`
	Total           Money      `json:"total"`
	TaxCode         string     `json:"tax_code"`
	TaxRate         string     `json:"tax_rate"`
	TaxValidFrom    string     `json:"tax_valid_from"`
	TaxVerification string     `json:"tax_verification"`
	NeedsReview     bool       `json:"needs_review"`
	SellerName      string     `json:"seller_name"`
	SellerNPWP      string     `json:"seller_npwp"`
	SellerNITKU     string     `json:"seller_nitku"`
	SellerAddress   string     `json:"seller_address"`
	IssuedAt        string     `json:"issued_at"`
}

type TaxSerial struct {
	ID        uuid.UUID `json:"id"`
	Year      int       `json:"year"`
	Number    string    `json:"number"`
	Status    string    `json:"status"`
	UsedAt    string    `json:"used_at"`
	InvoiceNo *string   `json:"invoice_number"`
}

type TaxSerialsInput struct {
	Year    int      `json:"year"`
	Numbers []string `json:"numbers"`
}

// normalize memeriksa kode transaksi, identitas pembeli (NPWP atau NIK 16 digit, NITKU 22 digit), dan teks.
func (in *TaxOutInput) normalize() error {
	in.TransactionCode = strings.TrimSpace(in.TransactionCode)
	if in.TransactionCode == "" {
		in.TransactionCode = "01"
	}
	if !txCodeRe.MatchString(in.TransactionCode) {
		return ErrInvalid
	}
	in.BuyerName = strings.TrimSpace(in.BuyerName)
	if in.BuyerName == "" || len(in.BuyerName) > 150 {
		return ErrInvalid
	}
	var ok bool
	if in.BuyerNPWP, ok = cleanPtr(in.BuyerNPWP, 30); !ok {
		return ErrInvalid
	}
	if in.BuyerNIK, ok = cleanPtr(in.BuyerNIK, 30); !ok {
		return ErrInvalid
	}
	if in.BuyerNPWP != nil && in.BuyerNIK != nil {
		return ErrBuyerID
	}
	if in.BuyerNPWP == nil && in.BuyerNIK == nil {
		return ErrBuyerID
	}
	// NPWP lama 15 digit diberi awalan 0 (sama dengan NITKU di profil pajak); NIK selalu 16 digit.
	if in.BuyerNPWP != nil {
		d := nonDigits.ReplaceAllString(*in.BuyerNPWP, "")
		if len(d) == 15 {
			d = "0" + d
		}
		if !digits16.MatchString(d) {
			return ErrBuyerID
		}
		in.BuyerNPWP = &d
	}
	if in.BuyerNIK != nil {
		d := nonDigits.ReplaceAllString(*in.BuyerNIK, "")
		if !digits16.MatchString(d) {
			return ErrBuyerID
		}
		in.BuyerNIK = &d
	}
	if in.BuyerNITKU, ok = cleanPtr(in.BuyerNITKU, 30); !ok {
		return ErrInvalid
	}
	if in.BuyerNITKU != nil && (!digits22.MatchString(*in.BuyerNITKU) || in.BuyerNPWP == nil || !strings.HasPrefix(*in.BuyerNITKU, *in.BuyerNPWP)) {
		return ErrInvalid
	}
	if in.BuyerAddress, ok = cleanPtr(in.BuyerAddress, 500); !ok {
		return ErrInvalid
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 500 {
		return ErrInvalid
	}
	return nil
}

const taxOutSelect = `SELECT d.id, d.sales_invoice_id, i.number, d.status, d.status_code, d.replaces_id, d.replaced_by_id, d.transaction_code,
	to_char(d.doc_date,'YYYY-MM-DD'), to_char(d.doc_date,'YYYY-MM'), d.serial_number,
	d.buyer_name, COALESCE(d.buyer_npwp,''), COALESCE(d.buyer_nik,''), COALESCE(d.buyer_nitku,''), COALESCE(d.buyer_address,''), COALESCE(d.note,''),
	(d.dpp*100)::bigint, (d.dpp_lain*100)::bigint, (d.ppn*100)::bigint,
	d.tax_code, d.tax_rate::text, d.tax_verification, to_char(d.tax_valid_from,'YYYY-MM-DD'),
	c.name, COALESCE(c.npwp,''), COALESCE(p.nitku,''), COALESCE(p.tax_address,''),
	COALESCE(to_char(d.issued_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD HH24:MI'), '')
	FROM tax_out_invoices d
	JOIN sales_invoices i ON i.id = d.sales_invoice_id
	JOIN companies c ON c.id = d.company_id
	LEFT JOIN company_tax_profiles p ON p.company_id = d.company_id`

func scanTaxOut(r pgx.Row) (v TaxOutDoc, err error) {
	if err = r.Scan(&v.ID, &v.SalesInvoiceID, &v.InvoiceNumber, &v.Status, &v.StatusCode, &v.ReplacesID, &v.ReplacedByID, &v.TransactionCode, &v.Date, &v.Period, &v.SerialNumber,
		&v.BuyerName, &v.BuyerNPWP, &v.BuyerNIK, &v.BuyerNITKU, &v.BuyerAddress, &v.Note,
		&v.DPP, &v.DPPLain, &v.PPN, &v.TaxCode, &v.TaxRate, &v.TaxVerification, &v.TaxValidFrom,
		&v.SellerName, &v.SellerNPWP, &v.SellerNITKU, &v.SellerAddress, &v.IssuedAt); err != nil {
		return
	}
	v.Total = v.DPP + v.PPN
	v.NeedsReview = v.TaxVerification != "verified"
	v.TransactionName = txCodeNames[v.TransactionCode]
	return
}

func (s *Service) TaxOutDocs(ctx context.Context, cl auth.Claims, status string, pg *Page) (out []TaxOutDoc, err error) {
	if status != "" && status != "draft" && status != "issued" && status != "canceled" {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, taxOutSelect+` WHERE ($1 = '' OR d.status = $1)`,
			"d.doc_date, i.number, d.id", "i.number, d.serial_number, d.buyer_name, d.buyer_npwp", true, []any{status}, func(r pgx.CollectableRow) (TaxOutDoc, error) { return scanTaxOut(r) },
			func(v TaxOutDoc) (string, string, uuid.UUID) { return v.Date, v.InvoiceNumber, v.ID })
		return err
	})
	if out == nil {
		out = []TaxOutDoc{}
	}
	return
}

func (s *Service) TaxOutDoc(ctx context.Context, cl auth.Claims, id uuid.UUID) (v TaxOutDoc, err error) {
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		var e error
		v, e = scanTaxOut(tx.QueryRow(ctx, taxOutSelect+` WHERE d.id=$1`, id))
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return e
	})
	return
}

func (s *Service) CreateTaxOut(ctx context.Context, cl auth.Claims, in TaxOutInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil {
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		var npwp *string
		var pkp bool
		if err := tx.QueryRow(ctx, `SELECT npwp, is_pkp FROM companies WHERE id=$1`, cl.Company).Scan(&npwp, &pkp); err != nil {
			return err
		}
		if npwp == nil || !pkp {
			return ErrTaxDisabled
		}
		// Faktur sumber: hanya faktur penjualan ber-PPN. Nilai DPP/PPN disalin, tidak dihitung ulang.
		var kind, invDate string
		var net, tax Money
		var code, rate, verif, from *string
		var bnum, bden *int
		var rule *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT kind, to_char(doc_date,'YYYY-MM-DD'), (net*100)::bigint, (tax*100)::bigint,
			tax_code, tax_rate::text, tax_base_num, tax_base_den, tax_rule_id, to_char(tax_valid_from,'YYYY-MM-DD'), tax_verification
			FROM sales_invoices WHERE id=$1`, in.SalesInvoiceID).
			Scan(&kind, &invDate, &net, &tax, &code, &rate, &bnum, &bden, &rule, &from, &verif)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if kind != "invoice" || tax == 0 || code == nil || rate == nil || bnum == nil || bden == nil || from == nil || verif == nil {
			return ErrTaxDocNoPPN
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tax_out_invoices WHERE sales_invoice_id=$1 AND status IN ('draft','issued'))`, in.SalesInvoiceID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrTaxDocExists
		}
		d := invDate
		if in.Date != "" {
			t, err := parseDate(in.Date)
			if err != nil {
				return ErrInvalid
			}
			d = t.Format("2006-01-02")
		}
		id = uuid.New()
		// DPP nilai lain (mis. 11/12) dihitung sekali dari net faktur; PPN disalin dari faktur.
		dppLain := net
		if *bnum != *bden {
			dppLain = muldiv(int64(*bden), int64(net), int64(*bnum))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tax_out_invoices (id, company_id, sales_invoice_id, transaction_code, doc_date,
			buyer_name, buyer_npwp, buyer_nik, buyer_nitku, buyer_address, note,
			dpp, dpp_lain, ppn, tax_code, tax_rate, tax_base_num, tax_base_den, tax_rule_id, tax_valid_from, tax_verification, created_by)
			VALUES ($1,$2,$3,$4,$5::date,$6,$7,$8,$9,$10,$11,$12::bigint/100.0,$13::bigint/100.0,$14::bigint/100.0,$15,$16::numeric,$17,$18,$19::uuid,$20::date,$21,$22)`,
			id, cl.Company, in.SalesInvoiceID, in.TransactionCode, d, in.BuyerName, in.BuyerNPWP, in.BuyerNIK, in.BuyerNITKU,
			in.BuyerAddress, nullable(in.Note), net, dppLain, tax, code, rate, bnum, bden, rule, from, verif, cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_out.create", "tax_out_invoice", id.String(),
			map[string]any{"invoice": in.SalesInvoiceID.String(), "transaction_code": in.TransactionCode, "dpp": net.String(), "ppn": tax.String()})
	})
	return
}

func (s *Service) UpdateTaxOut(ctx context.Context, cl auth.Claims, id uuid.UUID, in TaxOutInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		var status, invDate string
		err := tx.QueryRow(ctx, `SELECT status, to_char(doc_date,'YYYY-MM-DD') FROM tax_out_invoices WHERE id=$1 FOR UPDATE`, id).Scan(&status, &invDate)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if status != "draft" {
			return ErrTaxDocLocked
		}
		d := in.Date
		if d == "" {
			d = invDate
		} else if t, err := parseDate(d); err != nil {
			return ErrInvalid
		} else {
			d = t.Format("2006-01-02")
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_out_invoices SET transaction_code=$2, doc_date=$3::date, buyer_name=$4,
			buyer_npwp=$5, buyer_nik=$6, buyer_nitku=$7, buyer_address=$8, note=$9 WHERE id=$1`,
			id, in.TransactionCode, d, in.BuyerName, in.BuyerNPWP, in.BuyerNIK, in.BuyerNITKU, in.BuyerAddress, nullable(in.Note)); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_out.update", "tax_out_invoice", id.String(),
			map[string]any{"transaction_code": in.TransactionCode})
	})
}

// IssueTaxOut menerbitkan dokumen: NSFP harus tersedia, tahunnya sama dengan tahun dokumen, dan
// langsung ditandai terpakai dalam transaksi yang sama.
func (s *Service) IssueTaxOut(ctx context.Context, cl auth.Claims, id, serialID uuid.UUID) error {
	return s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		var status, docDate string
		err := tx.QueryRow(ctx, `SELECT status, to_char(doc_date,'YYYY-MM-DD') FROM tax_out_invoices WHERE id=$1 FOR UPDATE`, id).Scan(&status, &docDate)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if status != "draft" {
			return ErrTaxDocLocked
		}
		var code, codeStatus string
		if err := tx.QueryRow(ctx, `SELECT transaction_code, status_code FROM tax_out_invoices WHERE id=$1`, id).Scan(&code, &codeStatus); err != nil {
			return err
		}
		var number, serialStatus string
		var year int
		err = tx.QueryRow(ctx, `SELECT number, year, status FROM tax_serials WHERE id=$1 FOR UPDATE`, serialID).Scan(&number, &year, &serialStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNSFPUnusable
		} else if err != nil {
			return err
		}
		// NSFP 17 digit = kode transaksi (2) + kode status (2) + tahun (2) + urut (11); status normal = 00.
		if serialStatus != "available" || year != atoiYear(docDate) ||
			number[:2] != code || number[2:4] != codeStatus || number[4:6] != docDate[2:4] {
			return ErrNSFPUnusable
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_serials SET status='used', used_at=now() WHERE id=$1`, serialID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_out_invoices SET status='issued', serial_id=$2, serial_number=$3, issued_at=now() WHERE id=$1`, id, serialID, number); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_out.issue", "tax_out_invoice", id.String(),
			map[string]any{"serial": number})
	})
}

func (s *Service) CancelTaxOut(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		var status, codeStatus string
		var replacesID *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT status, status_code, replaces_id FROM tax_out_invoices WHERE id=$1 FOR UPDATE`, id).Scan(&status, &codeStatus, &replacesID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		// Faktur batal (salah identitas): draf maupun yang sudah terbit boleh dibatalkan; NSFP tetap terpakai.
		if status != "draft" && status != "issued" {
			return ErrTaxDocLocked
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_out_invoices SET status='canceled' WHERE id=$1`, id); err != nil {
			return err
		}
		// Pengganti yang dibatalkan mengembalikan faktur asal ke status semula agar bisa diganti/dibatalkan lagi.
		restored := ""
		if codeStatus == "01" && replacesID != nil {
			if err := tx.QueryRow(ctx, `UPDATE tax_out_invoices SET replaced_by_id=NULL,
				status=CASE WHEN serial_number IS NOT NULL THEN 'issued' ELSE 'draft' END
				WHERE id=$1 AND status='replaced' RETURNING status`, *replacesID).Scan(&restored); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_out.cancel", "tax_out_invoice", id.String(),
			map[string]any{"previous": status, "restored": restored})
	})
}

// ReplaceTaxOut membuat faktur pajak pengganti (kode status 01) dan menandai dokumen asal
// 'replaced'. Dokumen baru mulai sebagai draf; NSFP pengganti (status 01) diberikan saat terbit.
func (s *Service) ReplaceTaxOut(ctx context.Context, cl auth.Claims, id uuid.UUID, date string) (nid uuid.UUID, err error) {
	if date != "" {
		if _, err := parseDate(date); err != nil {
			return uuid.Nil, ErrInvalid
		}
	}
	err = s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		var status, codeStatus, invDate, txCode, buyerName, taxCode, taxRate, taxVerif, taxFrom string
		var buyerNPWP, buyerNIK, buyerNITKU, buyerAddress, note *string
		var dpp, dppLain, ppn Money
		var bnum, bden int
		var rule *uuid.UUID
		e := tx.QueryRow(ctx, `SELECT status, status_code, to_char(doc_date,'YYYY-MM-DD'), transaction_code, buyer_name,
			buyer_npwp, buyer_nik, buyer_nitku, buyer_address, note, (dpp*100)::bigint, (dpp_lain*100)::bigint, (ppn*100)::bigint,
			tax_code, tax_rate::text, tax_base_num, tax_base_den, tax_rule_id, to_char(tax_valid_from,'YYYY-MM-DD'), tax_verification
			FROM tax_out_invoices WHERE id=$1 FOR UPDATE`, id).Scan(&status, &codeStatus, &invDate, &txCode, &buyerName,
			&buyerNPWP, &buyerNIK, &buyerNITKU, &buyerAddress, &note, &dpp, &dppLain, &ppn,
			&taxCode, &taxRate, &bnum, &bden, &rule, &taxFrom, &taxVerif)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		if (status != "draft" && status != "issued") || codeStatus != "00" {
			return ErrReplaceLocked
		}
		var replaced *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT replaced_by_id FROM tax_out_invoices WHERE id=$1`, id).Scan(&replaced); err != nil {
			return err
		}
		if replaced != nil {
			return ErrReplaceLocked
		}
		d := invDate
		if date != "" {
			t, _ := parseDate(date)
			d = t.Format("2006-01-02")
		}
		nid = uuid.New()
		// Dokumen asal ditandai 'replaced' lebih dulu agar indeks "satu dokumen aktif per faktur" tetap terpenuhi.
		if _, err := tx.Exec(ctx, `UPDATE tax_out_invoices SET status='replaced' WHERE id=$1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tax_out_invoices (id, company_id, sales_invoice_id, status, status_code, replaces_id, transaction_code, doc_date,
			buyer_name, buyer_npwp, buyer_nik, buyer_nitku, buyer_address, note, dpp, dpp_lain, ppn,
			tax_code, tax_rate, tax_base_num, tax_base_den, tax_rule_id, tax_valid_from, tax_verification, created_by)
			SELECT $1, company_id, sales_invoice_id, 'draft', '01', id, transaction_code, $2::date,
			buyer_name, buyer_npwp, buyer_nik, buyer_nitku, buyer_address, note, dpp, dpp_lain, ppn,
			tax_code, tax_rate, tax_base_num, tax_base_den, tax_rule_id, tax_valid_from, tax_verification, $3
			FROM tax_out_invoices WHERE id=$4`, nid, d, cl.Account, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_out_invoices SET replaced_by_id=$2 WHERE id=$1`, id, nid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_out.replace", "tax_out_invoice", id.String(),
			map[string]any{"replacement": nid.String()})
	})
	return
}

func (s *Service) TaxSerials(ctx context.Context, cl auth.Claims, year int, status string, pg *Page) (out []TaxSerial, err error) {
	if (year != 0 && (year < 2000 || year > 2100)) || (status != "" && status != "available" && status != "used") {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT s.id, s.year, s.number, s.status,
			COALESCE(to_char(s.used_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD HH24:MI'), ''), i.number
			FROM tax_serials s
			LEFT JOIN tax_out_invoices d ON d.serial_id = s.id
			LEFT JOIN sales_invoices i ON i.id = d.sales_invoice_id
			WHERE ($1 = 0 OR s.year = $1) AND ($2 = '' OR s.status = $2)`,
			"s.number, s.status, s.id", "s.number, i.number", false, []any{year, status}, func(r pgx.CollectableRow) (TaxSerial, error) {
				var v TaxSerial
				err := r.Scan(&v.ID, &v.Year, &v.Number, &v.Status, &v.UsedAt, &v.InvoiceNo)
				return v, err
			},
			func(v TaxSerial) (string, string, uuid.UUID) { return v.Number, v.Status, v.ID })
		return err
	})
	if out == nil {
		out = []TaxSerial{}
	}
	return
}

// AddTaxSerials menyimpan nomor seri baru. Satu nomor ganda (di berkas atau sudah ada) membatalkan
// seluruh berkas: nomor seri tidak boleh dipakai dua kali.
func (s *Service) AddTaxSerials(ctx context.Context, cl auth.Claims, in TaxSerialsInput) (added int, err error) {
	if in.Year < 2000 || in.Year > 2100 || len(in.Numbers) == 0 || len(in.Numbers) > 500 {
		return 0, ErrInvalid
	}
	seen := map[string]bool{}
	nums := make([]string, 0, len(in.Numbers))
	for _, n := range in.Numbers {
		n = strings.TrimSpace(n)
		if !digits17.MatchString(n) || !txCodeRe.MatchString(n[:2]) || (n[2:4] != "00" && n[2:4] != "01") {
			return 0, ErrInvalid
		}
		// Tahun pada NSFP (digit 5–6) harus sama dengan tahun yang diisi.
		if n[4:6] != strconv.Itoa(in.Year)[2:] {
			return 0, ErrInvalid
		}
		if seen[n] {
			return 0, ErrNSFPDuplicate
		}
		seen[n] = true
		nums = append(nums, n)
	}
	err = s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		for _, n := range nums {
			if _, err := tx.Exec(ctx, `INSERT INTO tax_serials (company_id, year, number) VALUES ($1,$2,$3)`, cl.Company, in.Year, n); err != nil {
				if company.IsUniqueViolation(err) {
					return ErrNSFPDuplicate
				}
				return err
			}
			added++
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_out.serials", "tax_serials", time.Now().Format("2006"),
			map[string]any{"year": in.Year, "count": added})
	})
	return
}

// ---- HTTP ----

func (h *Handler) taxOutRoutes(r chi.Router) {
	r.Get("/api/tax/out", h.taxOutList)
	r.Get("/api/tax/out/codes", h.taxOutCodes)
	r.Post("/api/tax/out", h.createTaxOut)
	r.Get("/api/tax/out/{id}", h.getTaxOut)
	r.Put("/api/tax/out/{id}", h.updateTaxOut)
	r.Post("/api/tax/out/{id}/issue", h.issueTaxOut)
	r.Post("/api/tax/out/{id}/cancel", h.cancelTaxOut)
	r.Get("/api/tax/serials", h.taxSerials)
	r.Post("/api/tax/serials", h.addTaxSerials)
}

func (h *Handler) taxOutList(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.TaxOutDocs(r.Context(), claims(r), r.URL.Query().Get("status"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"docs": l, "next_cursor": pg.Next})
}

// taxOutCodes = daftar kode transaksi 01–10 untuk pilihan di layar.
func (h *Handler) taxOutCodes(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]string, 0, len(txCodeNames))
	for c := 1; c <= 10; c++ {
		code := fmt.Sprintf("%02d", c)
		out = append(out, map[string]string{"code": code, "name": txCodeNames[code]})
	}
	write(w, 200, out)
}

func (h *Handler) getTaxOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := h.svc.TaxOutDoc(r.Context(), claims(r), id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) createTaxOut(w http.ResponseWriter, r *http.Request) {
	var in TaxOutInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateTaxOut(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) updateTaxOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in TaxOutInput
	if !body(w, r, &in) {
		return
	}
	done(w, h.svc.UpdateTaxOut(r.Context(), claims(r), id, in))
}

func (h *Handler) issueTaxOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		SerialID uuid.UUID `json:"serial_id"`
	}
	if !body(w, r, &in) {
		return
	}
	done(w, h.svc.IssueTaxOut(r.Context(), claims(r), id, in.SerialID))
}

func (h *Handler) cancelTaxOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	done(w, h.svc.CancelTaxOut(r.Context(), claims(r), id))
}

func (h *Handler) taxSerials(w http.ResponseWriter, r *http.Request) {
	year := 0
	if s := r.URL.Query().Get("year"); s != "" {
		y, err := strconv.Atoi(s)
		if err != nil {
			fail(w, ErrInvalid)
			return
		}
		year = y
	}
	pg := pageOf(r)
	l, err := h.svc.TaxSerials(r.Context(), claims(r), year, r.URL.Query().Get("status"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"serials": l, "next_cursor": pg.Next})
}

func (h *Handler) addTaxSerials(w http.ResponseWriter, r *http.Request) {
	var in TaxSerialsInput
	if !body(w, r, &in) {
		return
	}
	n, err := h.svc.AddTaxSerials(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"added": n})
}

func atoiYear(d string) int {
	if len(d) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(d[:4])
	return y
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
