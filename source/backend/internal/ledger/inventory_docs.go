package ledger

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Dokumen stok manual: penyesuaian, opname, transfer, rakitan (BOM), titipan masuk/retur ke pemilik, dan penerimaan dari pemilik.
// Jurnal hanya untuk selisih nilai (adjustment/opname), penerimaan dari pemilik (hutang/ekuitas) dan rakitan (antar akun persediaan).

type StockLineIn struct {
	ItemID   uuid.UUID `json:"item_id"`
	Qty      float64   `json:"qty"`       // adjustment: bertanda; opname: hasil hitung; lainnya > 0 (satuan dasar)
	UnitCost Money     `json:"unit_cost"` // adjustment masuk / titipan masuk / penerimaan pemilik: biaya per unit; adjustment 0 = rata-rata
	BatchNo  string    `json:"batch_no"`
	Expiry   string    `json:"expiry"`
}

type StockDocInput struct {
	Date            string        `json:"date"`
	WarehouseID     uuid.UUID     `json:"warehouse_id"`
	ToWarehouseID   *uuid.UUID    `json:"to_warehouse_id"`   // transfer
	OffsetAccountID *uuid.UUID    `json:"offset_account_id"` // lawan jurnal (adjustment/opname) atau akun hutang/modal (penerimaan pemilik)
	PartnerID       *uuid.UUID    `json:"partner_id"`        // pemilik barang (titipan/penerimaan pemilik)
	Treatment       string        `json:"treatment"`         // owner_receipt: debt | equity
	Memo            string        `json:"memo"`
	Lines           []StockLineIn `json:"lines"`
	Dims
}

type StockDoc struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	Number      string    `json:"number"`
	Date        string    `json:"date"`
	Warehouse   string    `json:"warehouse"`
	ToWarehouse *string   `json:"to_warehouse"`
	Partner     *string   `json:"partner"`
	Memo        string    `json:"memo"`
	Value       Money     `json:"value"` // jumlah nilai bertanda (selisih untuk adjustment/opname)
}

const maxStockLines = 200

var stockDocType = map[string]string{"adjustment": "stock_adjustment", "opname": "stock_opname", "transfer": "stock_transfer", "assembly": "stock_assembly",
	"consign_in": "stock_consign_in", "consign_return": "stock_consign_return", "owner_receipt": "stock_owner_receipt"}
var stockDocMemo = map[string]string{"adjustment": "Penyesuaian stok ", "opname": "Stok opname ", "transfer": "Transfer stok ", "assembly": "Rakitan ",
	"consign_in": "Titipan masuk ", "consign_return": "Retur titipan ", "owner_receipt": "Penerimaan dari pemilik "}

func optDate(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	d, err := parseDate(s)
	if err != nil || d.Year() < 2000 || d.Year() > 2200 {
		return nil, ErrInvalid
	}
	return &d, nil
}

func (s *Service) CreateStockDoc(ctx context.Context, cl auth.Claims, kind string, in StockDocInput) (id uuid.UUID, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || len(in.Lines) == 0 || len(in.Lines) > maxStockLines || in.WarehouseID == uuid.Nil || stockDocType[kind] == "" {
		return uuid.Nil, ErrInvalid
	}
	needOffset := kind == "adjustment" || kind == "opname" || kind == "owner_receipt"
	needPartner := kind == "consign_in" || kind == "consign_return" || kind == "owner_receipt"
	if (kind == "transfer") != (in.ToWarehouseID != nil) || needOffset != (in.OffsetAccountID != nil) || needPartner != (in.PartnerID != nil) ||
		(kind == "owner_receipt") != (in.Treatment != "") || (kind == "owner_receipt" && in.Treatment != "debt" && in.Treatment != "equity") ||
		(kind == "assembly" && len(in.Lines) != 1) {
		return uuid.Nil, ErrInvalid
	}
	if kind == "transfer" && *in.ToWarehouseID == in.WarehouseID {
		return uuid.Nil, ErrInvalid
	}
	if in.PartnerID != nil && (kind == "consign_in" || kind == "owner_receipt") {
		in.LegalOwner = in.PartnerID // pemilik sah barang = pemilik yang menitipkan/menyerahkan
	}
	type pl struct {
		StockLineIn
		q   int64
		exp *time.Time
	}
	lines := make([]pl, 0, len(in.Lines))
	seen := map[string]bool{}
	for _, l := range in.Lines {
		q := qty4(l.Qty)
		key := l.ItemID.String() + "|" + l.BatchNo
		if seen[key] || math.IsNaN(l.Qty) || l.Qty > 1e9 || l.Qty < -1e9 || l.UnitCost < 0 || l.UnitCost > 1e13 || len(l.BatchNo) > 60 {
			return uuid.Nil, ErrInvalid
		}
		seen[key] = true
		if (kind == "opname" && q < 0) || (kind != "opname" && q == 0) || (kind != "adjustment" && kind != "opname" && q < 0) {
			return uuid.Nil, ErrInvalid
		}
		exp, err := optDate(l.Expiry)
		if err != nil {
			return uuid.Nil, err
		}
		lines = append(lines, pl{StockLineIn: l, q: q, exp: exp})
	}
	sort.Slice(lines, func(a, b int) bool {
		if lines[a].ItemID != lines[b].ItemID {
			return lines[a].ItemID.String() < lines[b].ItemID.String()
		}
		return lines[a].BatchNo < lines[b].BatchNo
	})
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if err := checkWarehouse(ctx, tx, in.WarehouseID); err != nil {
			return err
		}
		if in.ToWarehouseID != nil {
			if err := checkWarehouse(ctx, tx, *in.ToWarehouseID); err != nil {
				return err
			}
		}
		if err := checkDims(ctx, tx, in.Dims); err != nil {
			return err
		}
		if in.PartnerID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='supplier' AND active)`, in.PartnerID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrInvalid
			}
		}
		if in.OffsetAccountID != nil {
			if err := counterAccountOK(ctx, tx, *in.OffsetAccountID); err != nil {
				return err
			}
			if kind == "owner_receipt" {
				want := map[string]string{"debt": "liability", "equity": "equity"}[in.Treatment]
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT class=$2 FROM gl_accounts WHERE id=$1`, in.OffsetAccountID, want).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return ErrAccountInvalid
				}
			}
		}
		var sl []SalesLineIn
		for _, l := range lines {
			i := l.ItemID
			sl = append(sl, SalesLineIn{ItemID: &i})
		}
		stock, err := stockItems(ctx, tx, sl)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if _, ok := stock[l.ItemID]; !ok {
				return ErrStockItem
			}
		}
		number, err := nextNumber(ctx, tx, cl.Company, stockDocType[kind], d.Year())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stock_docs (id, company_id, kind, number, doc_date, warehouse_id, to_warehouse_id, memo, created_by, partner_id, treatment) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''))`,
			id, cl.Company, kind, number, d, in.WarehouseID, in.ToWarehouseID, in.Memo, cl.Account, in.PartnerID, in.Treatment); err != nil {
			return err
		}
		var inv acctSum
		var total Money
		mv := func(l pl, k string, q int64) moveIn {
			return moveIn{Item: l.ItemID, Warehouse: in.WarehouseID, Date: d, Kind: k, Q4: q, SrcType: "stock_doc", SrcID: id, Dims: in.Dims, Batch: l.BatchNo, Expiry: l.exp, Memo: in.Memo}
		}
		costOf := func(l pl) Money { return muldiv(10000, l.q, int64(l.UnitCost)) }
		var docLines []struct {
			item uuid.UUID
			q    int64
			sysQ *int64
			unit Money
			val  Money
		}
		addLine := func(l pl, sysQ *int64, val Money) {
			docLines = append(docLines, struct {
				item uuid.UUID
				q    int64
				sysQ *int64
				unit Money
				val  Money
			}{l.ItemID, l.q, sysQ, l.UnitCost, val})
			if val != 0 {
				inv.add(stock[l.ItemID].Inv, val)
				total += val
			}
		}
		switch kind {
		case "transfer":
			for _, l := range lines {
				for _, w := range sortedIDs(in.WarehouseID, *in.ToWarehouseID) { // kunci urut: transfer silang tak saling tunggu
					if _, _, err := lockBalance(ctx, tx, cl.Company, l.ItemID, w, nil); err != nil {
						return err
					}
				}
				exp := l.exp
				if l.BatchNo != "" {
					if _, e, err := batchQty(ctx, tx, l.ItemID, in.WarehouseID, l.BatchNo); err != nil {
						return err
					} else if exp == nil {
						exp = e
					}
				}
				out := mv(l, "transfer_out", -l.q)
				v, err := applyMove(ctx, tx, cl, out)
				if err != nil {
					return err
				}
				inn := mv(l, "transfer_in", l.q)
				inn.Warehouse, inn.Value, inn.Expiry = *in.ToWarehouseID, v, exp
				if _, err := applyMove(ctx, tx, cl, inn); err != nil {
					return err
				}
				addLine(l, nil, 0)
			}
		case "opname":
			for _, l := range lines {
				bq, bv, err := lockBalance(ctx, tx, cl.Company, l.ItemID, in.WarehouseID, nil)
				if err != nil {
					return err
				}
				sys := bq
				if stock[l.ItemID].Tracking != "none" {
					if l.BatchNo == "" {
						return ErrBatchRequired
					}
					if sys, _, err = batchQty(ctx, tx, l.ItemID, in.WarehouseID, l.BatchNo); err != nil {
						return err
					}
				}
				diff := l.q - sys
				var val Money
				if diff != 0 {
					m := mv(l, "opname", diff)
					if diff > 0 {
						m.Value = avgValue(bq, bv, diff)
					}
					v, err := applyMove(ctx, tx, cl, m)
					if err != nil {
						return err
					}
					val = signed(v, diff)
				}
				addLine(l, &sys, val)
			}
		case "assembly":
			l := lines[0]
			rows, err := tx.Query(ctx, `SELECT component_id, (qty*10000)::bigint FROM item_bom WHERE parent_id=$1 ORDER BY component_id`, l.ItemID)
			if err != nil {
				return err
			}
			type comp struct {
				id uuid.UUID
				q  int64
			}
			var comps []comp
			for rows.Next() {
				var c comp
				if err := rows.Scan(&c.id, &c.q); err != nil {
					rows.Close()
					return err
				}
				comps = append(comps, c)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if len(comps) == 0 {
				return ErrBOMEmpty
			}
			var csl []SalesLineIn
			for _, c := range comps {
				i := c.id
				csl = append(csl, SalesLineIn{ItemID: &i})
			}
			cst, err := stockItems(ctx, tx, csl)
			if err != nil {
				return err
			}
			var cost Money
			for _, c := range comps {
				ci, ok := cst[c.id]
				if !ok || ci.Tracking != "none" {
					return ErrStockItem
				}
				need := muldiv(10000, l.q, c.q)
				if need <= 0 {
					return ErrInvalid
				}
				v, err := applyMove(ctx, tx, cl, moveIn{Item: c.id, Warehouse: in.WarehouseID, Date: d, Kind: "assembly_out", Q4: -int64(need), SrcType: "stock_doc", SrcID: id, Dims: in.Dims, Memo: in.Memo})
				if err != nil {
					return err
				}
				cost += v
				inv.add(ci.Inv, -v)
			}
			m := mv(l, "assembly_in", l.q)
			m.Value = cost
			if _, err := applyMove(ctx, tx, cl, m); err != nil {
				return err
			}
			inv.add(stock[l.ItemID].Inv, cost)
			docLines = append(docLines, struct {
				item uuid.UUID
				q    int64
				sysQ *int64
				unit Money
				val  Money
			}{l.ItemID, l.q, nil, 0, cost})
		case "consign_in", "consign_return":
			for _, l := range lines {
				m := mv(l, kind, l.q)
				m.Consignor = in.PartnerID
				if kind == "consign_in" {
					m.Value = costOf(l)
				} else {
					m.Kind, m.Q4 = "consign_out", -l.q
				}
				if _, err := applyMove(ctx, tx, cl, m); err != nil {
					return err
				}
				addLine(l, nil, 0)
			}
		default: // adjustment, owner_receipt
			for _, l := range lines {
				m := mv(l, kind, l.q)
				if kind == "owner_receipt" {
					m.Kind, m.Value = "receipt", costOf(l)
				} else if l.q > 0 {
					if l.UnitCost > 0 {
						m.Value = costOf(l)
					} else {
						bq, bv, err := lockBalance(ctx, tx, cl.Company, l.ItemID, in.WarehouseID, nil)
						if err != nil {
							return err
						}
						m.Value = avgValue(bq, bv, l.q)
					}
				}
				v, err := applyMove(ctx, tx, cl, m)
				if err != nil {
					return err
				}
				addLine(l, nil, signed(v, l.q))
			}
		}
		for _, x := range docLines {
			var sq *float64
			if x.sysQ != nil {
				f := float64(*x.sysQ) / 1e4
				sq = &f
			}
			var uc *float64
			if x.unit > 0 {
				f := float64(x.unit) / 100
				uc = &f
			}
			if _, err := tx.Exec(ctx, `INSERT INTO stock_doc_lines (company_id, doc_id, item_id, qty, system_qty, unit_cost, value) VALUES ($1,$2,$3,$4::bigint/10000.0,$5,$6,$7::bigint/100.0)`,
				cl.Company, id, x.item, x.q, sq, uc, int64(x.val)); err != nil {
				return err
			}
		}
		var jl []Line
		for _, a := range inv.ids {
			if ln, ok := signedLine(a, inv.m[a]); ok {
				jl = append(jl, ln)
			}
		}
		if len(jl) > 0 {
			if total != 0 {
				ln, _ := signedLine(*in.OffsetAccountID, -total)
				jl = append(jl, ln)
			}
			jid, err := postAuto(ctx, tx, cl, d, stockDocMemo[kind]+number, jl)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_docs SET journal_id=$2 WHERE id=$1`, id, jid); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "stock_"+kind+".create", "stock_doc", number, map[string]any{"id": id, "kind": kind, "lines": len(lines), "value": total.String()})
	})
	return
}

func sortedIDs(a, b uuid.UUID) []uuid.UUID {
	if a.String() > b.String() {
		a, b = b, a
	}
	return []uuid.UUID{a, b}
}

func signed(v Money, q int64) Money {
	if q < 0 {
		return -v
	}
	return v
}

// avgValue = nilai q unit pada biaya rata-rata saat ini (0 bila saldo kosong).
func avgValue(bq int64, bv Money, q int64) Money {
	if bq <= 0 || bv <= 0 {
		return 0
	}
	return muldiv(bq, int64(bv), q)
}

func (s *Service) StockDocs(ctx context.Context, cl auth.Claims, kind string, pg *Page) (out []StockDoc, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT d.id, d.kind, d.number, to_char(d.doc_date,'YYYY-MM-DD'), w.code, t.code, p.name, d.memo,
			(COALESCE((SELECT sum(value) FROM stock_doc_lines WHERE doc_id=d.id),0)*100)::bigint
			FROM stock_docs d JOIN warehouses w ON w.id=d.warehouse_id LEFT JOIN warehouses t ON t.id=d.to_warehouse_id LEFT JOIN partners p ON p.id=d.partner_id
			WHERE ($1='' OR d.kind=$1)`,
			"d.doc_date, d.number, d.id", "d.number, w.code, p.name, d.memo", true, []any{kind}, pgx.RowToStructByPos[StockDoc],
			func(v StockDoc) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []StockDoc{}
	}
	return
}
