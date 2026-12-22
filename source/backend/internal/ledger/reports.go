package ledger

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// Laporan W7: jurnal umum, neraca saldo, buku besar. Semua hanya membaca jurnal posted;
// saldo selalu diturunkan dari journal_lines (tidak ada kolom saldo). Uang dihitung dalam sen.

// dateRange validates an inclusive [from, to] range (YYYY-MM-DD).
func dateRange(from, to string) (time.Time, time.Time, error) {
	f, err := parseDate(from)
	if err != nil {
		return f, f, ErrInvalid
	}
	t, err := parseDate(to)
	if err != nil || t.Before(f) || f.Year() < 2000 || t.Year() > 2100 {
		return f, t, ErrInvalid
	}
	return f, t, nil
}

type TrialRow struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Class     string    `json:"class"`
	Opening   Money     `json:"opening"` // saldo sebelum `from`; debit positif, kredit negatif
	Debit     Money     `json:"debit"`
	Credit    Money     `json:"credit"`
	Closing   Money     `json:"closing"`
	AdjDebit  Money     `json:"adj_debit"` // bagian debit/kredit yang berasal dari jurnal penyesuaian dan pembaliknya
	AdjCredit Money     `json:"adj_credit"`
}

type TrialBalance struct {
	From         string     `json:"from"`
	To           string     `json:"to"`
	Rows         []TrialRow `json:"rows"`
	TotalOpening Money      `json:"total_opening"`
	TotalDebit   Money      `json:"total_debit"`
	TotalCredit  Money      `json:"total_credit"`
	TotalClosing Money      `json:"total_closing"`
	Balanced     bool       `json:"balanced"` // Σdebit = Σkredit dan Σsaldo akhir = 0
}

// TrialBalance returns opening, movement and closing balance per non-group account.
// Accounts without any balance or movement are left out.
func (s *Service) TrialBalance(ctx context.Context, cl auth.Claims, from, to string) (tb TrialBalance, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return tb, err
	}
	tb.From, tb.To, tb.Rows = from, to, []TrialRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		// Baris dan jurnal digabung lebih dulu (inner join, bisa hash join); join kiri langsung ke jurnal 2x lebih lambat pada 2 juta baris (docs/UJI-SKALA.md).
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class,
			COALESCE(SUM(CASE WHEN x.journal_date < $1 THEN ((x.debit - x.credit)*100)::bigint ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN x.journal_date >= $1 THEN (x.debit*100)::bigint ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN x.journal_date >= $1 THEN (x.credit*100)::bigint ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN x.journal_date >= $1 AND x.adj THEN (x.debit*100)::bigint ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN x.journal_date >= $1 AND x.adj THEN (x.credit*100)::bigint ELSE 0 END), 0)::bigint
			FROM gl_accounts a
			LEFT JOIN (SELECT l.account_id, j.journal_date, l.debit, l.credit,
				j.kind = 'adjustment' OR j.kind = 'reversal' AND EXISTS (SELECT 1 FROM journals o WHERE o.id = j.reverses_id AND o.kind = 'adjustment') AS adj FROM journal_lines l
				JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= $2) x ON x.account_id = a.id
			WHERE NOT a.is_group
			GROUP BY a.id ORDER BY a.code`, f, t)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r TrialRow
			var open, deb, cred int64
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &r.Class, &open, &deb, &cred, &r.AdjDebit, &r.AdjCredit); err != nil {
				return err
			}
			r.Opening, r.Debit, r.Credit = Money(open), Money(deb), Money(cred)
			r.Closing = r.Opening + r.Debit - r.Credit
			if r.Opening == 0 && r.Debit == 0 && r.Credit == 0 {
				continue
			}
			tb.Rows = append(tb.Rows, r)
			tb.TotalOpening += r.Opening
			tb.TotalDebit += r.Debit
			tb.TotalCredit += r.Credit
			tb.TotalClosing += r.Closing
		}
		return rows.Err()
	})
	tb.Balanced = tb.TotalDebit == tb.TotalCredit && tb.TotalClosing == 0
	return
}

type LedgerRow struct {
	JournalID uuid.UUID `json:"journal_id"`
	Date      string    `json:"date"`
	Number    string    `json:"number"`
	Memo      string    `json:"memo"`
	Contra    []string  `json:"contra"` // akun lawan ("kode nama"): sisi seberang pada jurnal yang sama, nilai terbesar lebih dulu
	Debit     Money     `json:"debit"`
	Credit    Money     `json:"credit"`
	Balance   Money     `json:"balance"` // saldo berjalan (debit positif)
}

type Ledger struct {
	Account     TrialRow    `json:"account"` // hanya id/code/name/class yang berarti
	Opening     Money       `json:"opening"`
	Rows        []LedgerRow `json:"rows"`
	TotalDebit  Money       `json:"total_debit"` // seluruh rentang, bukan hanya halaman ini
	TotalCredit Money       `json:"total_credit"`
	Closing     Money       `json:"closing"`
	NextCursor  string      `json:"next_cursor"`
}

// parseLedgerCursor reads "date|journal_id|line_no".
func parseLedgerCursor(s string) (time.Time, uuid.UUID, int, error) {
	var d time.Time
	ds, rest, ok := strings.Cut(s, "|")
	if !ok {
		return d, uuid.Nil, 0, ErrInvalid
	}
	is, ns, ok := strings.Cut(rest, "|")
	if !ok {
		return d, uuid.Nil, 0, ErrInvalid
	}
	id, err := uuid.Parse(is)
	if err != nil {
		return d, uuid.Nil, 0, ErrInvalid
	}
	n, err := strconv.Atoi(ns)
	if err != nil || n < 1 {
		return d, uuid.Nil, 0, ErrInvalid
	}
	d, err = parseDate(ds)
	if err != nil {
		return d, uuid.Nil, 0, ErrInvalid
	}
	return d, id, n, nil
}

// GeneralLedger lists the posted lines of one account in date order with a running balance.
// Cursor = "date|journal_id|line_no"; keyset keeps pages stable while data grows.
func (s *Service) GeneralLedger(ctx context.Context, cl auth.Claims, accountID uuid.UUID, from, to, cursor string) (out Ledger, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return out, err
	}
	out.Rows, out.NextCursor = []LedgerRow{}, ""
	const limit = 100
	var cd *time.Time
	var cid *uuid.UUID
	var cn int
	if cursor != "" {
		d, id, n, err := parseLedgerCursor(cursor)
		if err != nil {
			return out, err
		}
		cd, cid, cn = &d, &id, n
	}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		var group bool
		if err := tx.QueryRow(ctx, `SELECT code, name, class, is_group FROM gl_accounts WHERE id = $1`, accountID).
			Scan(&out.Account.Code, &out.Account.Name, &out.Account.Class, &group); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if group {
			return ErrInvalid
		}
		out.Account.AccountID = accountID
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
			FROM journal_lines l JOIN journals j ON j.id = l.journal_id
			WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date < $2`, accountID, f).Scan((*int64)(&out.Opening)); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((l.debit*100)::bigint), 0)::bigint, COALESCE(SUM((l.credit*100)::bigint), 0)::bigint
			FROM journal_lines l JOIN journals j ON j.id = l.journal_id
			WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date BETWEEN $2 AND $3`, accountID, f, t).Scan((*int64)(&out.TotalDebit), (*int64)(&out.TotalCredit)); err != nil {
			return err
		}
		out.Closing = out.Opening + out.TotalDebit - out.TotalCredit
		// Saldo berjalan dihitung di dalam CTE: bila dihitung di query luar, filter keyset bisa
		// didorong ke dalam dan jendela mulai dari nol setiap halaman.
		rows, err := tx.Query(ctx, `WITH lines AS (
				SELECT j.journal_date, j.id AS journal_id, l.line_no, j.number,
					COALESCE(NULLIF(l.memo, ''), j.memo) AS memo,
					(l.debit*100)::bigint AS debit, (l.credit*100)::bigint AS credit,
					($4::bigint + SUM(((l.debit - l.credit)*100)::bigint) OVER (ORDER BY j.journal_date, j.id, l.line_no))::bigint AS balance
				FROM journal_lines l JOIN journals j ON j.id = l.journal_id
				WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date BETWEEN $2 AND $3
			)
			SELECT journal_date, journal_id, line_no, number, memo, debit, credit, balance,
				ARRAY(SELECT a.code || ' ' || a.name FROM journal_lines x JOIN gl_accounts a ON a.id = x.account_id
					WHERE x.journal_id = lines.journal_id AND (x.debit - x.credit) * (lines.debit - lines.credit) < 0
					GROUP BY a.id ORDER BY sum(abs(x.debit - x.credit)) DESC, a.code)
			FROM lines
			WHERE ($5::date IS NULL OR (journal_date, journal_id, line_no) > ($5::date, $6::uuid, $7::int))
			ORDER BY journal_date, journal_id, line_no LIMIT $8`,
			accountID, f, t, int64(out.Opening), cd, cid, cn, limit+1)
		if err != nil {
			return err
		}
		// Cursor diambil dari baris terakhir yang benar-benar dikirim (bukan baris ke-101).
		var dates []time.Time
		var ids []uuid.UUID
		var nos []int
		for rows.Next() {
			var r LedgerRow
			var date time.Time
			var id uuid.UUID
			var no int
			var debit, credit, bal int64
			var number *string
			if err := rows.Scan(&date, &id, &no, &number, &r.Memo, &debit, &credit, &bal, &r.Contra); err != nil {
				return err
			}
			if number != nil {
				r.Number = *number
			}
			r.JournalID, r.Date = id, date.Format("2006-01-02")
			r.Debit, r.Credit, r.Balance = Money(debit), Money(credit), Money(bal)
			out.Rows = append(out.Rows, r)
			dates, ids, nos = append(dates, date), append(ids, id), append(nos, no)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(out.Rows) > limit {
			out.Rows = out.Rows[:limit]
			i := limit - 1
			out.NextCursor = dates[i].Format("2006-01-02") + "|" + ids[i].String() + "|" + strconv.Itoa(nos[i])
		}
		return nil
	})
	return
}

type ReportLine struct {
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
	Debit       Money  `json:"debit"`
	Credit      Money  `json:"credit"`
	Memo        string `json:"memo"`
}

type ReportJournal struct {
	ID     uuid.UUID    `json:"id"`
	Number string       `json:"number"`
	Date   string       `json:"date"`
	Memo   string       `json:"memo"`
	Kind   string       `json:"kind"`
	Total  Money        `json:"total"`
	Lines  []ReportLine `json:"lines"`
}

// JournalReport lists posted journals in [from, to] with their lines, oldest first (keyset).
func (s *Service) JournalReport(ctx context.Context, cl auth.Claims, from, to, cursor string) (out []ReportJournal, next string, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return nil, "", err
	}
	const limit = 50
	var cd *time.Time
	var cid *uuid.UUID
	if cursor != "" {
		ds, is, ok := strings.Cut(cursor, "|")
		if !ok {
			return nil, "", ErrInvalid
		}
		d, e1 := parseDate(ds)
		id, e2 := uuid.Parse(is)
		if e1 != nil || e2 != nil {
			return nil, "", ErrInvalid
		}
		cd, cid = &d, &id
	}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT j.id, j.number, to_char(j.journal_date,'YYYY-MM-DD'), j.memo, j.kind,
			(COALESCE((SELECT sum(debit) FROM journal_lines WHERE journal_id = j.id),0)*100)::bigint
			FROM journals j
			WHERE j.status = 'posted' AND j.journal_date BETWEEN $1 AND $2
				AND ($3::date IS NULL OR (j.journal_date, j.id) > ($3::date, $4::uuid))
			ORDER BY j.journal_date, j.id LIMIT $5`, f, t, cd, cid, limit+1)
		if err != nil {
			return err
		}
		for rows.Next() {
			var j ReportJournal
			var total int64
			if err := rows.Scan(&j.ID, &j.Number, &j.Date, &j.Memo, &j.Kind, &total); err != nil {
				return err
			}
			j.Total, j.Lines = Money(total), []ReportLine{}
			out = append(out, j)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(out) > limit {
			out = out[:limit]
			next = out[limit-1].Date + "|" + out[limit-1].ID.String()
		}
		if len(out) == 0 {
			return nil
		}
		ids := make([]uuid.UUID, len(out))
		idx := map[uuid.UUID]int{}
		for i, j := range out {
			ids[i], idx[j.ID] = j.ID, i
		}
		lrows, err := tx.Query(ctx, `SELECT l.journal_id, a.code, a.name, (l.debit*100)::bigint, (l.credit*100)::bigint, l.memo
			FROM journal_lines l JOIN gl_accounts a ON a.id = l.account_id
			WHERE l.journal_id = ANY($1) ORDER BY l.line_no`, ids)
		if err != nil {
			return err
		}
		defer lrows.Close()
		for lrows.Next() {
			var jid uuid.UUID
			var ln ReportLine
			var d, c int64
			if err := lrows.Scan(&jid, &ln.AccountCode, &ln.AccountName, &d, &c, &ln.Memo); err != nil {
				return err
			}
			ln.Debit, ln.Credit = Money(d), Money(c)
			if i, ok := idx[jid]; ok {
				out[i].Lines = append(out[i].Lines, ln)
			}
		}
		return lrows.Err()
	})
	return out, next, err
}

// sectionSQL: bagian laba rugi akun (revenue/cogs/expense/other_revenue/other_expense) dari pl_section.
const sectionSQL = `CASE a.pl_section WHEN 'opex' THEN 'expense' ELSE a.pl_section END`

type IncomeRow struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Class     string    `json:"-"`
	Amount    Money     `json:"amount"`     // selalu positif menurut sifat akun (pendapatan: kredit, beban: debit)
	GroupCode string    `json:"group_code"` // kelompok akun; kosong = tanpa kelompok
	GroupName string    `json:"group_name"`
	Contra    bool      `json:"contra"` // akun pengurang
}

// IncomeStatement = laba rugi satu rentang tanggal. Akun nominal tidak punya saldo awal;
// laba bersih = pendapatan - HPP - beban + pendapatan lain - beban lain.
type IncomeStatement struct {
	From              string      `json:"from"`
	To                string      `json:"to"`
	Revenue           []IncomeRow `json:"revenue"`
	Cogs              []IncomeRow `json:"cogs"`
	Expense           []IncomeRow `json:"expense"`
	OtherRevenue      []IncomeRow `json:"other_revenue"`
	OtherExpense      []IncomeRow `json:"other_expense"`
	TotalRevenue      Money       `json:"total_revenue"`
	TotalCogs         Money       `json:"total_cogs"`
	GrossProfit       Money       `json:"gross_profit"`
	TotalExpense      Money       `json:"total_expense"`
	OperatingProfit   Money       `json:"operating_profit"` // laba kotor − beban operasional
	TotalOtherRevenue Money       `json:"total_other_revenue"`
	TotalOtherExpense Money       `json:"total_other_expense"`
	NetProfit         Money       `json:"net_profit"`
}

type CashFlowRow struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Amount    Money     `json:"amount"` // positif = arus masuk
}

type CashFlowSection struct {
	Rows  []CashFlowRow `json:"rows"`
	Total Money         `json:"total"`
}

// openingJournal: jurnal saldo awal (atau pembaliknya). Kas di dalamnya adalah saldo yang dibawa masuk, bukan arus kas.
const openingJournal = `(j.kind = 'opening' OR EXISTS (SELECT 1 FROM journals o WHERE o.id = j.reverses_id AND o.kind = 'opening'))`

// CashFlow = arus kas metode langsung dari akun bertanda is_cash_bank, dikelompokkan menurut akun lawannya:
//   - investasi: aset tidak lancar (sama dengan neraca) dan laba/rugi pelepasan aset tetap;
//   - pendanaan: ekuitas, pinjaman (pembiayaan dan pemilik), dan kewajiban berpenanda tidak lancar;
//   - operasi: sisanya, termasuk piutang, persediaan, utang usaha, dan pajak.
type CashFlow struct {
	From        string          `json:"from"`
	To          string          `json:"to"`
	OpeningCash Money           `json:"opening_cash"`
	Operating   CashFlowSection `json:"operating"`
	Investing   CashFlowSection `json:"investing"`
	Financing   CashFlowSection `json:"financing"`
	NetChange   Money           `json:"net_change"`
	ClosingCash Money           `json:"closing_cash"`
}

// addCashRow menggabungkan akun yang muncul dua kali di satu bagian (mis. dari jurnal pelepasan dan jurnal biasa).
func addCashRow(s *CashFlowSection, r CashFlowRow) {
	if n := len(s.Rows); n > 0 && s.Rows[n-1].AccountID == r.AccountID { // urut kode akun, jadi kembarannya selalu baris terakhir
		s.Rows[n-1].Amount += r.Amount
		return
	}
	s.Rows = append(s.Rows, r)
}

func (s *Service) CashFlow(ctx context.Context, cl auth.Claims, from, to string) (out CashFlow, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return out, err
	}
	out.From, out.To = from, to
	out.Operating.Rows, out.Investing.Rows, out.Financing.Rows = []CashFlowRow{}, []CashFlowRow{}, []CashFlowRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		var opening int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
			FROM journal_lines l JOIN journals j ON j.id = l.journal_id
			JOIN gl_accounts a ON a.id = l.account_id
			WHERE j.status = 'posted' AND a.is_cash_bank AND (j.journal_date < $1 OR j.journal_date <= $2 AND `+openingJournal+`)`, f, t).Scan(&opening); err != nil {
			return err
		}
		out.OpeningCash = Money(opening)
		groups, err := accountGroups(ctx, tx)
		if err != nil {
			return err
		}
		marked, longAsset, err := longTerm(ctx, tx, groups)
		if err != nil {
			return err
		}
		loans, err := accountSet(ctx, tx, `SELECT id FROM gl_accounts WHERE sys_key IN ('owner_loan','financing_loan')
			UNION SELECT liability_account_id FROM financing_loans
			UNION SELECT l.account_id FROM equity_entries e JOIN journal_lines l ON l.journal_id = e.journal_id
				JOIN gl_accounts a ON a.id = l.account_id AND a.class = 'liability' WHERE e.kind IN ('loan_in','loan_repay')`)
		if err != nil {
			return err
		}

		// Jurnal yang menyentuh akun kas/bank: tiap akun lawan memberi arah arus sebaliknya
		// (kredit akun lawan = kas masuk). Transfer antar kas/bank tidak punya akun lawan, jadi terlewat.
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class, d.id IS NOT NULL AS disposal,
			COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
			FROM journals j
			JOIN journal_lines l ON l.journal_id = j.id
			JOIN gl_accounts a ON a.id = l.account_id
			LEFT JOIN fixed_assets d ON d.disposal_journal_id = COALESCE(j.reverses_id, j.id)
			WHERE j.status = 'posted' AND j.journal_date BETWEEN $1 AND $2 AND NOT a.is_cash_bank AND NOT `+openingJournal+`
			AND EXISTS (SELECT 1 FROM journal_lines cl JOIN gl_accounts ca ON ca.id = cl.account_id
				WHERE cl.journal_id = j.id AND ca.is_cash_bank)
			GROUP BY a.id, disposal ORDER BY a.code`, f, t)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r CashFlowRow
			var class string
			var disposal bool
			var net int64
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &class, &disposal, &net); err != nil {
				return err
			}
			if net == 0 {
				continue
			}
			r.Amount = -Money(net)
			switch {
			case disposal, class == "asset" && longAsset(r.AccountID):
				addCashRow(&out.Investing, r)
			case class == "equity", class == "liability" && (loans[r.AccountID] || marked[r.AccountID]):
				addCashRow(&out.Financing, r)
			default:
				addCashRow(&out.Operating, r)
			}
		}
		return rows.Err()
	})
	sum := func(rows []CashFlowRow) (m Money) {
		for _, r := range rows {
			m += r.Amount
		}
		return
	}
	out.Operating.Total, out.Investing.Total, out.Financing.Total = sum(out.Operating.Rows), sum(out.Investing.Rows), sum(out.Financing.Rows)
	out.NetChange = out.Operating.Total + out.Investing.Total + out.Financing.Total
	out.ClosingCash = out.OpeningCash + out.NetChange
	return
}

type BalanceRow struct {
	AccountID  uuid.UUID `json:"account_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Class      string    `json:"-"`
	Amount     Money     `json:"amount"`     // aset: debit positif; kewajiban/ekuitas: kredit positif
	GroupCode  string    `json:"group_code"` // kelompok akun; kosong = tanpa kelompok
	GroupName  string    `json:"group_name"`
	Contra     bool      `json:"contra"`     // akun pengurang
	Noncurrent Money     `json:"noncurrent"` // bagian tidak lancar / jangka panjang dari amount
}

type BalanceSection struct {
	Rows  []BalanceRow `json:"rows"`
	Total Money        `json:"total"`
}

// BalanceSheet = neraca per satu tanggal. Laba berjalan (akun nominal yang belum ditutup)
// ditambah saldo akun laba tahun berjalan masuk ke ekuitas supaya aset = kewajiban + ekuitas.
type BalanceSheet struct {
	AsOf                   string         `json:"as_of"`
	Assets                 BalanceSection `json:"assets"`
	Liabilities            BalanceSection `json:"liabilities"`
	Equity                 BalanceSection `json:"equity"`
	CurrentEarnings        Money          `json:"current_earnings"`
	TotalAssets            Money          `json:"total_assets"`
	TotalLiabilities       Money          `json:"total_liabilities"`
	NoncurrentAssets       Money          `json:"noncurrent_assets"`      // sisanya aset lancar
	NoncurrentLiabilities  Money          `json:"noncurrent_liabilities"` // sisanya jangka pendek
	TotalEquity            Money          `json:"total_equity"`           // akun ekuitas + laba berjalan
	TotalLiabilitiesEquity Money          `json:"total_liabilities_equity"`
	Balanced               bool           `json:"balanced"`
}

func (s *Service) BalanceSheet(ctx context.Context, cl auth.Claims, asOf string) (out BalanceSheet, err error) {
	d, err := parseDate(asOf)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return out, ErrInvalid
	}
	out.AsOf = asOf
	out.Assets.Rows, out.Liabilities.Rows, out.Equity.Rows = []BalanceRow{}, []BalanceRow{}, []BalanceRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		groups, err := accountGroups(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class, a.is_contra,
			COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
			FROM gl_accounts a
			JOIN journal_lines l ON l.account_id = a.id
			JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= $1
			WHERE NOT a.is_group AND a.class IN ('asset','liability','equity') AND a.sys_key IS DISTINCT FROM 'current_earnings' -- masuk laba berjalan di bawah
			GROUP BY a.id ORDER BY a.code`, d)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r BalanceRow
			var amt int64
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &r.Class, &r.Contra, &amt); err != nil {
				return err
			}
			r.GroupCode, r.GroupName = groups[r.AccountID].Code, groups[r.AccountID].Name
			if amt == 0 {
				continue
			}
			r.Amount = Money(amt)
			switch r.Class {
			case "asset":
				out.Assets.Rows = append(out.Assets.Rows, r)
			case "liability":
				r.Amount = -r.Amount
				out.Liabilities.Rows = append(out.Liabilities.Rows, r)
			case "equity":
				r.Amount = -r.Amount
				out.Equity.Rows = append(out.Equity.Rows, r)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := splitTerms(ctx, tx, d, groups, out.Assets.Rows, out.Liabilities.Rows); err != nil {
			return err
		}
		var earnings int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.credit - l.debit)*100)::bigint), 0)::bigint
			FROM journal_lines l JOIN journals j ON j.id = l.journal_id
			JOIN gl_accounts a ON a.id = l.account_id
			WHERE j.status = 'posted' AND j.journal_date <= $1
			AND `+earningsAccounts, d).Scan(&earnings); err != nil {
			return err
		}
		out.CurrentEarnings = Money(earnings)
		return nil
	})
	sum := func(rows []BalanceRow) (m Money) {
		for _, r := range rows {
			m += r.Amount
		}
		return
	}
	out.Assets.Total, out.Liabilities.Total, out.Equity.Total = sum(out.Assets.Rows), sum(out.Liabilities.Rows), sum(out.Equity.Rows)
	for _, r := range out.Assets.Rows {
		out.NoncurrentAssets += r.Noncurrent
	}
	for _, r := range out.Liabilities.Rows {
		out.NoncurrentLiabilities += r.Noncurrent
	}
	out.TotalAssets = out.Assets.Total
	out.TotalLiabilities = out.Liabilities.Total
	out.TotalEquity = out.Equity.Total + out.CurrentEarnings
	out.TotalLiabilitiesEquity = out.TotalLiabilities + out.TotalEquity
	out.Balanced = out.TotalAssets == out.TotalLiabilitiesEquity
	return
}

func (s *Service) IncomeStatement(ctx context.Context, cl auth.Claims, from, to string) (out IncomeStatement, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return out, err
	}
	out.From, out.To = from, to
	out.Revenue, out.Cogs, out.Expense = []IncomeRow{}, []IncomeRow{}, []IncomeRow{}
	out.OtherRevenue, out.OtherExpense = []IncomeRow{}, []IncomeRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		groups, err := accountGroups(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, `+sectionSQL+`, a.is_contra,
			COALESCE(SUM(((l.credit - l.debit)*100)::bigint), 0)::bigint
			FROM gl_accounts a
			JOIN journal_lines l ON l.account_id = a.id
			JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date BETWEEN $1 AND $2
				AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals c WHERE c.id = j.reverses_id AND c.kind = 'closing')
			WHERE NOT a.is_group AND a.class IN ('revenue','cogs','expense','other_revenue','other_expense')
			GROUP BY a.id ORDER BY a.code`, f, t)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r IncomeRow
			var amt int64
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &r.Class, &r.Contra, &amt); err != nil {
				return err
			}
			r.GroupCode, r.GroupName = groups[r.AccountID].Code, groups[r.AccountID].Name
			if amt == 0 {
				continue
			}
			r.Amount = Money(amt)
			switch r.Class {
			case "revenue":
				out.Revenue = append(out.Revenue, r)
			case "cogs": // HPP dan beban bertambah di debit: tampilkan positif
				r.Amount = -r.Amount
				out.Cogs = append(out.Cogs, r)
			case "expense":
				r.Amount = -r.Amount
				out.Expense = append(out.Expense, r)
			case "other_revenue":
				out.OtherRevenue = append(out.OtherRevenue, r)
			case "other_expense":
				r.Amount = -r.Amount
				out.OtherExpense = append(out.OtherExpense, r)
			}
		}
		return rows.Err()
	})
	sum := func(rows []IncomeRow) (m Money) {
		for _, r := range rows {
			m += r.Amount
		}
		return
	}
	out.TotalRevenue, out.TotalCogs, out.TotalExpense = sum(out.Revenue), sum(out.Cogs), sum(out.Expense)
	out.TotalOtherRevenue, out.TotalOtherExpense = sum(out.OtherRevenue), sum(out.OtherExpense)
	out.GrossProfit = out.TotalRevenue - out.TotalCogs
	out.OperatingProfit = out.GrossProfit - out.TotalExpense
	out.NetProfit = out.OperatingProfit + out.TotalOtherRevenue - out.TotalOtherExpense
	return
}
