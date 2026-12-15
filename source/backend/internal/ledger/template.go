package ledger

import "strings"

type tplAccount struct {
	Code, Name, Class, Parent string
	PL, SysKey, Subledger     string // PL kosong: ikut induk / default kelas
	Depr                      string
	Group, CashBank, Contra   bool
	MustHave                  bool
}

// Templat COA UKM (5 kelas tetap). Baris: kode|nama|kelas|induk|bendera|pl_section|sys_key|subledger|depr.
// Bendera: g = induk (Parent), c = kas/bank, k = contra, m = must-have onboarding.
const tplJasa = `1000|Aset|asset||g
1100|Kas & Bank|asset|1000|g
1101|Kas|asset|1100|cm|||bank
1102|Bank|asset|1100|cm|||bank
1200|Piutang|asset|1000|g
1201|Piutang Usaha|asset|1200|m|||contact
1300|Persediaan|asset|1000|g
1301|Persediaan Barang|asset|1300|m|||item
1400|Aset Tetap|asset|1000|g
1401|Tanah|asset|1400|m|||fixed_asset
1402|Bangunan|asset|1400|m|||fixed_asset|straight_line
1403|Peralatan & Mesin|asset|1400|m|||fixed_asset|straight_line
1412|Akumulasi Penyusutan Bangunan|asset|1400|k
1413|Akumulasi Penyusutan Peralatan & Mesin|asset|1400|k
1500|Pembayaran di Muka|asset|1000|g
1501|Sewa Dibayar di Muka|asset|1500|m|||prepaid
1502|Uang Muka Pembelian|asset|1500|
1503|PPN Masukan|asset|1500|
2000|Utang|liability||g
2100|Utang Usaha|liability|2000|g
2101|Utang Usaha|liability|2100||||contact
2200|Utang Pajak|liability|2000|g
2201|PPN Keluaran|liability|2200|
2202|Utang Pajak Lainnya|liability|2200|
2300|Utang Lain|liability|2000|g
2301|Utang Gaji|liability|2300|
2302|Uang Muka Diterima|liability|2300|
2303|Utang kepada Pemilik|liability|2300|||owner_loan
2304|Utang Pembiayaan|liability|2300|||financing_loan
3000|Ekuitas|equity||g
3101|Modal Disetor|equity|3000|||capital
3102|Prive|equity|3000|k||draw
3103|Saldo Laba Ditahan|equity|3000|||retained_earnings
3104|Laba Tahun Berjalan|equity|3000|||current_earnings
3105|Dividen|equity|3000|k||dividend
4000|Pendapatan|revenue||g
4100|Pendapatan Usaha|revenue|4000|g|revenue
4101|Pendapatan Jasa|revenue|4100|
4103|Diskon Penjualan|revenue|4100|k
4200|Pendapatan Lain|revenue|4000|g|other_revenue
4201|Pendapatan Bunga|revenue|4200|
4202|Pendapatan Lain-lain|revenue|4200|
5000|Beban|expense||g
5200|Beban Operasional|expense|5000|g|opex
5201|Beban Gaji|expense|5200|
5202|Beban Sewa|expense|5200|
5203|Beban Listrik, Air & Telepon|expense|5200|
5204|Beban Perlengkapan Kantor|expense|5200|
5205|Beban Penyusutan|expense|5200|
5206|Beban Pemasaran|expense|5200|
5207|Beban Administrasi & Umum|expense|5200|
5300|Beban Lain|expense|5000|g|other_expense
5301|Beban Bunga & Administrasi Bank|expense|5300|||bank_interest
5302|Beban Lain-lain|expense|5300|`

// Dagang = jasa + penjualan barang, cadangan piutang, HPP.
const tplDagangExtra = `1202|Cadangan Kerugian Piutang|asset|1200|k
4102|Penjualan Barang|revenue|4100|
4104|Retur Penjualan|revenue|4100|k
5100|Harga Pokok Penjualan|expense|5000|g|cogs
5101|HPP Barang Dagang|expense|5100|
5102|Pembelian Barang|expense|5100|
5103|Retur Pembelian|expense|5100|k
5104|Ongkos Angkut Pembelian|expense|5100|
5105|Selisih Persediaan|expense|5100|`

var templates = map[string][]tplAccount{}

func init() {
	jasa := parseTpl(tplJasa)
	templates["jasa"] = jasa
	templates["dagang"] = append(append([]tplAccount{}, jasa...), parseTpl(tplDagangExtra)...)
}

func parseTpl(s string) (out []tplAccount) {
	for _, ln := range strings.Split(s, "\n") {
		f := append(strings.Split(ln, "|"), "", "", "", "", "", "", "", "")
		fl := f[4]
		out = append(out, tplAccount{Code: f[0], Name: f[1], Class: f[2], Parent: f[3], PL: f[5], SysKey: f[6], Subledger: f[7], Depr: f[8],
			Group: strings.Contains(fl, "g"), CashBank: strings.Contains(fl, "c"), Contra: strings.Contains(fl, "k"), MustHave: strings.Contains(fl, "m")})
	}
	return out
}
