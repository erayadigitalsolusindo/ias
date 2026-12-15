package ledger

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W26: ekspor XML Coretax dari templat berversi, validasi sebelum ekspor,
// dan impor balik hasil (diterima/ditolak) per dokumen.

// CoretaxTemplateVersion menandai versi templat yang dipakai. Ubah bila format DJP berubah.
const CoretaxTemplateVersion = "siak-coretax-2026.1"

type CoretaxIssue struct {
	Number  string `json:"number"`
	Message string `json:"message"`
}

type CoretaxRow struct {
	Number  string `json:"number"`
	Status  string `json:"status"` // accepted | rejected
	Message string `json:"message"`
}

type CoretaxResult struct {
	Kind       string `json:"kind"`
	Number     string `json:"number"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	ImportedAt string `json:"imported_at"`
}

type coretaxDoc struct {
	ID       string
	Number   string
	Date     string
	NPWP     string
	Name     string
	Code     string
	Period   string
	DPP      Money
	DPPOther Money
	Tax      Money // PPN untuk faktur, PPh untuk bukti potong
}

func (s *Service) coretaxDocs(ctx context.Context, tx pgx.Tx, kind, period string) ([]coretaxDoc, error) {
	var q string
	switch kind {
	case "faktur":
		q = `SELECT t.id::text, COALESCE(t.serial_number,''), to_char(t.doc_date,'YYYY-MM-DD'),
			COALESCE(t.buyer_npwp, t.buyer_nik, ''), t.buyer_name, t.transaction_code || t.status_code,
			to_char(t.doc_date,'YYYY-MM'), (t.dpp*100)::bigint, (t.dpp_lain*100)::bigint, (t.ppn*100)::bigint
			FROM tax_out_invoices t WHERE t.status='issued' AND to_char(t.doc_date,'YYYY-MM')=$1
			ORDER BY t.doc_date, 2`
	case "bupot":
		q = `SELECT w.id::text, w.number, to_char(w.doc_date,'YYYY-MM-DD'), COALESCE(w.partner_npwp,''),
			w.partner_name, COALESCE(w.pph_code,''), w.period, (w.dpp*100)::bigint, 0::bigint, (w.pph_amount*100)::bigint
			FROM tax_withholding_slips w WHERE w.period=$1 ORDER BY w.doc_date, w.number`
	default:
		return nil, ErrInvalid
	}
	rows, err := tx.Query(ctx, q, period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []coretaxDoc{}
	for rows.Next() {
		var d coretaxDoc
		if err := rows.Scan(&d.ID, &d.Number, &d.Date, &d.NPWP, &d.Name, &d.Code, &d.Period, &d.DPP, &d.DPPOther, &d.Tax); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func coretaxIssues(docs []coretaxDoc, kind string) []CoretaxIssue {
	out := []CoretaxIssue{}
	for _, d := range docs {
		add := func(msg string) { out = append(out, CoretaxIssue{Number: d.Number, Message: msg}) }
		if kind == "faktur" && !digits17.MatchString(d.Number) {
			add("Nomor faktur pajak (NSFP) harus 17 digit.")
		}
		if kind == "bupot" && strings.TrimSpace(d.Number) == "" {
			add("Nomor bukti potong kosong.")
		}
		if !digits16.MatchString(d.NPWP) {
			add("NPWP pihak harus 16 digit.")
		}
		if strings.TrimSpace(d.Name) == "" {
			add("Nama pihak kosong.")
		}
		if d.DPP <= 0 {
			add("DPP harus lebih dari 0.")
		}
		if d.Tax <= 0 {
			add("Nilai pajak harus lebih dari 0.")
		}
	}
	return out
}

func xmlText(b *strings.Builder, s string) {
	_ = xml.EscapeText(b, []byte(s))
}

func buildFakturXML(docs []coretaxDoc) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<CoretaxImport template="` + CoretaxTemplateVersion + `" type="Faktur">` + "\n")
	for _, d := range docs {
		b.WriteString("  <Faktur>\n")
		code, status := d.Code, ""
		if len(d.Code) >= 4 {
			code, status = d.Code[:2], d.Code[2:4]
		}
		for _, f := range []struct{ tag, val string }{
			{"NSFP", d.Number}, {"Tanggal", d.Date}, {"KodeTransaksi", code}, {"Status", status},
			{"NPWP", d.NPWP}, {"Nama", d.Name}, {"DPP", d.DPP.String()}, {"DPPNilaiLain", d.DPPOther.String()},
			{"PPN", d.Tax.String()}, {"MasaPajak", d.Period},
		} {
			b.WriteString("    <" + f.tag + ">")
			xmlText(&b, f.val)
			b.WriteString("</" + f.tag + ">\n")
		}
		b.WriteString("  </Faktur>\n")
	}
	b.WriteString("</CoretaxImport>\n")
	return []byte(b.String())
}

func buildBupotXML(docs []coretaxDoc) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<CoretaxImport template="` + CoretaxTemplateVersion + `" type="Bupot">` + "\n")
	for _, d := range docs {
		b.WriteString("  <Bupot>\n")
		for _, f := range []struct{ tag, val string }{
			{"Nomor", d.Number}, {"Tanggal", d.Date}, {"NPWP", d.NPWP}, {"Nama", d.Name},
			{"KodePPh", d.Code}, {"DPP", d.DPP.String()}, {"PPh", d.Tax.String()}, {"MasaPajak", d.Period},
		} {
			b.WriteString("    <" + f.tag + ">")
			xmlText(&b, f.val)
			b.WriteString("</" + f.tag + ">\n")
		}
		b.WriteString("  </Bupot>\n")
	}
	b.WriteString("</CoretaxImport>\n")
	return []byte(b.String())
}

// CoretaxCheck memeriksa dokumen satu masa tanpa membuat berkas.
func (s *Service) CoretaxCheck(ctx context.Context, cl auth.Claims, kind, period string) (count int, issues []CoretaxIssue, err error) {
	if kind != "faktur" && kind != "bupot" || !periodRe.MatchString(period) {
		return 0, nil, ErrInvalid
	}
	issues = []CoretaxIssue{}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		docs, err := s.coretaxDocs(ctx, tx, kind, period)
		if err != nil {
			return err
		}
		count = len(docs)
		issues = coretaxIssues(docs, kind)
		return nil
	})
	return
}

// CoretaxExport membuat berkas XML. Ekspor ditolak bila masih ada masalah validasi.
func (s *Service) CoretaxExport(ctx context.Context, cl auth.Claims, kind, period string) (content, filename string, issues []CoretaxIssue, err error) {
	if kind != "faktur" && kind != "bupot" || !periodRe.MatchString(period) {
		return "", "", nil, ErrInvalid
	}
	issues = []CoretaxIssue{}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		docs, err := s.coretaxDocs(ctx, tx, kind, period)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return ErrNotFound
		}
		if issues = coretaxIssues(docs, kind); len(issues) > 0 {
			return nil
		}
		var b []byte
		if kind == "faktur" {
			b = buildFakturXML(docs)
		} else {
			b = buildBupotXML(docs)
		}
		content, filename = string(b), fmt.Sprintf("coretax-%s-%s.xml", kind, period)
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_coretax.export", "tax_coretax", period,
			map[string]any{"kind": kind, "docs": len(docs), "template": CoretaxTemplateVersion})
	})
	return
}

// CoretaxResults membaca hasil impor satu masa.
func (s *Service) CoretaxResults(ctx context.Context, cl auth.Claims, period string) (out []CoretaxResult, err error) {
	out = []CoretaxResult{}
	if !periodRe.MatchString(period) {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT kind, doc_number, status, message, to_char(imported_at,'YYYY-MM-DD HH24:MI')
			FROM tax_coretax_results WHERE period=$1 ORDER BY kind, doc_number`, period)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (CoretaxResult, error) {
			var v CoretaxResult
			return v, r.Scan(&v.Kind, &v.Number, &v.Status, &v.Message, &v.ImportedAt)
		})
		return err
	})
	return
}

// ImportCoretaxResults menyimpan hasil unggah: diterima atau ditolak per dokumen.
func (s *Service) ImportCoretaxResults(ctx context.Context, cl auth.Claims, kind string, rows []CoretaxRow) (n int, issues []CoretaxIssue, err error) {
	issues = []CoretaxIssue{}
	if kind != "faktur" && kind != "bupot" || len(rows) == 0 {
		return 0, nil, ErrInvalid
	}
	if len(rows) > 500 {
		return 0, nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		for _, r := range rows {
			num := strings.TrimSpace(r.Number)
			status := strings.ToLower(strings.TrimSpace(r.Status))
			if num == "" || (status != "accepted" && status != "rejected") || len(r.Message) > 500 {
				issues = append(issues, CoretaxIssue{Number: num, Message: "Baris tidak sah. Isi nomor, status accepted/rejected, pesan maksimal 500 karakter."})
				continue
			}
			var id, period string
			q := `SELECT id::text, period FROM tax_withholding_slips WHERE number=$1`
			if kind == "faktur" {
				q = `SELECT id::text, to_char(doc_date,'YYYY-MM') FROM tax_out_invoices WHERE serial_number=$1 AND status='issued'`
			}
			err := tx.QueryRow(ctx, q, num).Scan(&id, &period)
			if errors.Is(err, pgx.ErrNoRows) {
				issues = append(issues, CoretaxIssue{Number: num, Message: "Dokumen tidak ditemukan di perusahaan ini."})
				continue
			} else if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO tax_coretax_results (company_id, kind, period, doc_number, ref_id, status, message, imported_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
				ON CONFLICT (company_id, kind, doc_number) DO UPDATE
				SET status=EXCLUDED.status, message=EXCLUDED.message, period=EXCLUDED.period,
					imported_by=EXCLUDED.imported_by, imported_at=now()`,
				cl.Company, kind, period, num, id, status, strings.TrimSpace(r.Message), cl.Account); err != nil {
				return err
			}
			n++
		}
		if n > 0 {
			return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_coretax.import", "tax_coretax", kind,
				map[string]any{"rows": n, "issues": len(issues)})
		}
		return nil
	})
	return
}

func (h *Handler) coretaxCheck(w http.ResponseWriter, r *http.Request) {
	count, issues, err := h.svc.CoretaxCheck(r.Context(), claims(r), r.URL.Query().Get("kind"), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"count": count, "issues": issues})
}

func (h *Handler) coretaxExport(w http.ResponseWriter, r *http.Request) {
	content, name, issues, err := h.svc.CoretaxExport(r.Context(), claims(r), r.URL.Query().Get("kind"), r.URL.Query().Get("period"))
	if len(issues) > 0 {
		write(w, http.StatusUnprocessableEntity, map[string]any{"error": "CORETAX_INVALID", "issues": issues})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"filename": name, "content": content, "template": CoretaxTemplateVersion})
}

// W28: daftar periksa sebelum unggah nyata ke Coretax.
type PreflightCheck struct {
	Key    string `json:"key"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type CoretaxPreflight struct {
	Period   string           `json:"period"`
	Ready    bool             `json:"ready"`
	Template string           `json:"template"`
	Checks   []PreflightCheck `json:"checks"`
}

func issueSummary(issues []CoretaxIssue) string {
	if len(issues) == 0 {
		return ""
	}
	s := issues[0].Message
	if len(issues) > 1 {
		s = fmt.Sprintf("%s (+%d masalah lain)", s, len(issues)-1)
	}
	return s
}

// CoretaxPreflight memeriksa semua syarat unggah satu masa: validasi dokumen,
// rekap SPT = buku besar, setoran PPh, dan tidak ada hasil Coretax yang ditolak.
func (s *Service) CoretaxPreflight(ctx context.Context, cl auth.Claims, period string) (out CoretaxPreflight, err error) {
	if !periodRe.MatchString(period) {
		return out, ErrInvalid
	}
	out = CoretaxPreflight{Period: period, Template: CoretaxTemplateVersion, Checks: []PreflightCheck{}}

	total := 0
	for _, kind := range []string{"faktur", "bupot"} {
		count, issues, err := s.CoretaxCheck(ctx, cl, kind, period)
		if err != nil {
			return out, err
		}
		total += count
		detail := fmt.Sprintf("%d dokumen siap", count)
		if count == 0 {
			detail = "Tidak ada dokumen pada masa ini"
		}
		if len(issues) > 0 {
			detail = issueSummary(issues)
		}
		out.Checks = append(out.Checks, PreflightCheck{Key: "validasi_" + kind, OK: len(issues) == 0, Detail: detail})
	}

	spt, err := s.SPTReport(ctx, cl, period)
	if err != nil {
		return out, err
	}
	glOK, detail := true, "Akun pajak belum diatur; rekonsiliasi dilewati"
	if len(spt.GL) > 0 {
		glOK, detail = true, "Buku besar sama dengan rekap"
		for _, g := range spt.GL {
			if g.Diff != 0 {
				glOK = false
				detail = fmt.Sprintf("Selisih %s pada akun %s", g.Diff.String(), g.Account)
				break
			}
		}
	}
	out.Checks = append(out.Checks, PreflightCheck{Key: "rekap_gl", OK: glOK, Detail: detail})

	setorOK := spt.DepositDiff == 0
	setorDetail := "PPh dipotong sama dengan disetor"
	if !setorOK {
		setorDetail = fmt.Sprintf("Selisih PPh dipotong dan disetor %s", spt.DepositDiff.String())
	}
	out.Checks = append(out.Checks, PreflightCheck{Key: "setoran_pph", OK: setorOK, Detail: setorDetail})

	var rejected int
	if err := s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM tax_coretax_results WHERE period=$1 AND status='rejected'`, period).Scan(&rejected)
	}); err != nil {
		return out, err
	}
	rejDetail := "Tidak ada hasil Coretax yang ditolak"
	if rejected > 0 {
		rejDetail = fmt.Sprintf("%d dokumen ditolak Coretax; perbaiki dulu", rejected)
	}
	out.Checks = append(out.Checks, PreflightCheck{Key: "hasil_ditolak", OK: rejected == 0, Detail: rejDetail})

	if total == 0 {
		out.Checks = append([]PreflightCheck{{Key: "dokumen", OK: false, Detail: "Belum ada dokumen pada masa ini"}}, out.Checks...)
	}
	out.Ready = total > 0
	for _, c := range out.Checks {
		if !c.OK {
			out.Ready = false
		}
	}
	return out, nil
}

func (h *Handler) coretaxPreflight(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CoretaxPreflight(r.Context(), claims(r), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) coretaxResults(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CoretaxResults(r.Context(), claims(r), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) coretaxImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string       `json:"kind"`
		Rows []CoretaxRow `json:"rows"`
	}
	if !body(w, r, &in) {
		return
	}
	n, issues, err := h.svc.ImportCoretaxResults(r.Context(), claims(r), in.Kind, in.Rows)
	if len(issues) > 0 {
		write(w, http.StatusUnprocessableEntity, map[string]any{"error": "CORETAX_ROWS_INVALID", "created": n, "issues": issues})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"created": n})
}
