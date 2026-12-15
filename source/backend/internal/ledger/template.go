package ledger

import "strings"

type tplAccount struct {
	Code, Name, Class, Parent string
	Group, CashBank           bool
}

// Templat COA UKM. Baris: kode|nama|kelas|induk|bendera (g = grup, c = kas/bank).
const tplJasa = `1000|Aset|asset||g
1100|Kas & Bank|asset|1000|g
1101|Kas|asset|1100|c
1102|Bank|asset|1100|c
1200|Piutang|asset|1000|g
1201|Piutang Usaha|asset|1200|
1300|Aset Lancar Lain|asset|1000|g
1301|Uang Muka Dibayar|asset|1300|
1302|PPN Masukan|asset|1300|
1400|Aset Tetap|asset|1000|g
1401|Peralatan & Inventaris|asset|1400|
1402|Akumulasi Penyusutan|asset|1400|
2000|Kewajiban|liability||g
2101|Utang Usaha|liability|2000|
2102|PPN Keluaran|liability|2000|
2103|Utang Pajak|liability|2000|
2104|Uang Muka Diterima|liability|2000|
2105|Utang Gaji|liability|2000|
2106|Utang kepada Pemilik|liability|2000|
3000|Ekuitas|equity||g
3101|Modal Disetor|equity|3000|
3102|Prive|equity|3000|
3103|Saldo Laba Ditahan|equity|3000|
3104|Laba Tahun Berjalan|equity|3000|
3105|Dividen|equity|3000|
4000|Pendapatan|revenue||g
4101|Pendapatan Jasa|revenue|4000|
4102|Diskon Penjualan|revenue|4000|
6000|Beban Operasional|expense||g
6101|Beban Gaji|expense|6000|
6102|Beban Sewa|expense|6000|
6103|Beban Listrik, Air & Telepon|expense|6000|
6104|Beban Perlengkapan Kantor|expense|6000|
6105|Beban Penyusutan|expense|6000|
6106|Beban Pemasaran|expense|6000|
6107|Beban Administrasi & Umum|expense|6000|
7000|Pendapatan Lain|other_revenue||g
7101|Pendapatan Bunga|other_revenue|7000|
7102|Pendapatan Lain-lain|other_revenue|7000|
8000|Beban Lain|other_expense||g
8101|Beban Bunga & Administrasi Bank|other_expense|8000|
8102|Beban Lain-lain|other_expense|8000|`

// Dagang = jasa + persediaan, penjualan barang, HPP.
const tplDagangExtra = `1202|Cadangan Kerugian Piutang|asset|1200|
1303|Persediaan Barang Dagang|asset|1300|
4103|Penjualan Barang|revenue|4000|
4104|Retur Penjualan|revenue|4000|
5000|Harga Pokok Penjualan|cogs||g
5101|HPP Barang Dagang|cogs|5000|
5102|Pembelian Barang|cogs|5000|
5103|Retur Pembelian|cogs|5000|
5104|Ongkos Angkut Pembelian|cogs|5000|
5105|Selisih Persediaan|cogs|5000|`

var templates = map[string][]tplAccount{}

func init() {
	jasa := parseTpl(tplJasa)
	templates["jasa"] = jasa
	templates["dagang"] = append(append([]tplAccount{}, jasa...), parseTpl(tplDagangExtra)...)
}

func parseTpl(s string) (out []tplAccount) {
	for _, ln := range strings.Split(s, "\n") {
		f := strings.Split(ln, "|")
		out = append(out, tplAccount{f[0], f[1], f[2], f[3], strings.Contains(f[4], "g"), strings.Contains(f[4], "c")})
	}
	return out
}
