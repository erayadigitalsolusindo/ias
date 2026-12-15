package fx

import (
	"testing"
	"time"
)

func TestParseRates(t *testing.T) {
	// freecurrencyapi: nilai = 1 IDR dalam mata uang asing; SIAK membaliknya.
	got, err := ParseRates([]byte(`{"data":{"USD":0.0000625,"SGD":0.0000833,"IDR":1}}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if got["USD"] != "16000.0000000000" {
		t.Fatalf("USD: %s", got["USD"])
	}
	if _, ok := got["IDR"]; ok {
		t.Fatal("IDR tidak boleh ikut disimpan")
	}
	// currencyapi v3: data[CODE].value
	got, err = ParseRates([]byte(`{"data":{"EUR":{"code":"EUR","value":0.0000588}}}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if got["EUR"] == "" || got["EUR"][0] != '1' {
		t.Fatalf("EUR: %s", got["EUR"])
	}
	if _, err := ParseRates([]byte(`{"data":{}}`), false); err == nil {
		t.Fatal("respons kosong harus ditolak")
	}
	// /historical membungkus per tanggal (freecurrencyapi & currencyapi v3).
	got, err = ParseRates([]byte(`{"data":{"2026-01-02":{"USD":0.0000625},"2026-01-03":{"USD":0.0000620}}}`), false)
	if err != nil || got["USD"] != "16129.0322580645" {
		t.Fatalf("historis free: %v %v", got, err)
	}
	got, err = ParseRates([]byte(`{"data":{"2026-01-03":{"USD":{"code":"USD","value":0.0000625}}}}`), true)
	if err != nil || got["USD"] != "16000.0000000000" {
		t.Fatalf("historis currencyapi: %v %v", got, err)
	}
	if _, err := ParseRates([]byte(`{"data":{"USD":0}}`), false); err == nil {
		t.Fatal("kurs nol harus ditolak")
	}
	if _, err := ParseRates([]byte(`not json`), false); err == nil {
		t.Fatal("bukan JSON harus ditolak")
	}
}

func TestParseRateRows(t *testing.T) {
	rows, err := parseRateRows("tanggal;kode;kurs\r\n2026-12-14;USD;16250,00;dari BI\n2026-12-14,sgd,13200\n\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].code != "USD" || rows[0].note != "dari BI" || rows[1].code != "SGD" || rows[1].rate != "13200" {
		t.Fatalf("baris: %+v", rows)
	}
	for _, bad := range []string{"", "USD;16250", "14/12/2026;USD;16250"} {
		if _, err := parseRateRows(bad); err == nil {
			t.Fatalf("harus ditolak: %q", bad)
		}
	}
	// "US" bukan tanggal, jadi ditolak sebagai baris judul/data rusak.
	if _, err := parseRateRows("2026-12-14;USD;0"); err != nil {
		t.Fatal(err) // nol baru ditolak saat menulis
	}
}

func TestRoundHalfUp(t *testing.T) {
	cases := []struct {
		sen  int64
		rate string
		want int64
	}{
		{10_000, "15000", 150_000_000}, // US$100 × 15.000
		{1, "0.5", 1},                  // 0,5 → 1 (setengah naik)
		{1, "0.4999999", 0},
		{3, "1.5", 5}, // 4,5 → 5
	}
	for _, c := range cases {
		got, err := MulSen(c.sen, c.rate)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("%d × %s = %d, mau %d", c.sen, c.rate, got, c.want)
		}
	}
	if got, _ := DivSen(150_000_000, "15000"); got != 10_000 {
		t.Fatalf("balik: %d", got)
	}
	if _, err := ParseRate("0"); err == nil {
		t.Fatal("kurs nol harus ditolak")
	}
	if _, err := ParseRate("1e5"); err == nil {
		t.Fatal("notasi eksponen harus ditolak")
	}
}

func TestNextSlotAndCutoff(t *testing.T) {
	loc := WIB
	at := func(h, m int) time.Time { return time.Date(2026, 1, 5, h, m, 0, 0, loc) }
	if next, slot := NextSlot(at(6, 0), loc); !next.Equal(at(7, 0)) || slot != "07:00" {
		t.Fatalf("06:00 → %s %s", next, slot)
	}
	if next, _ := NextSlot(at(19, 30), loc); next.Day() != 6 || next.Hour() != 7 {
		t.Fatalf("19:30 → %s", next)
	}
	if next, _ := NextSlot(at(19, 0), loc); !next.Equal(at(19, 0)) && next.Day() == 5 {
		t.Fatalf("19:00 tepat harus dianggap lewat: %s", next)
	}
	d := time.Date(2026, 1, 5, 0, 0, 0, 0, loc)
	if cutoff := Cutoff(d, at(10, 0)); !cutoff.Equal(at(10, 0)) {
		t.Fatalf("belum 19:00: cutoff %s", cutoff)
	}
	if cutoff := Cutoff(d, at(21, 0)); cutoff.Hour() != 19 {
		t.Fatalf("sesudah 19:00: cutoff %s", cutoff)
	}
}

func TestSnapshotAt(t *testing.T) {
	day := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, WIB) }
	// Isi mundur: tanggal lampau dicatat pada 19:00 hari itu, bukan jam sekarang.
	if got := snapshotAt(day(2026, 12, 10, 0), day(2026, 12, 14, 23)); !got.Equal(day(2026, 12, 10, 19)) {
		t.Fatalf("lampau: %s", got)
	}
	// Pagi hari ini: dicatat sekarang, supaya cutoff 19:00 tidak terlewati.
	if got := snapshotAt(day(2026, 12, 14, 0), day(2026, 12, 14, 10)); !got.Equal(day(2026, 12, 14, 10)) {
		t.Fatalf("pagi: %s", got)
	}
	// Manual sesudah 19:00: dicatat pada 19:00 agar langsung dipakai dokumen hari itu.
	if got := snapshotAt(day(2026, 12, 14, 0), day(2026, 12, 14, 23)); !got.Equal(day(2026, 12, 14, 19)) {
		t.Fatalf("malam: %s", got)
	}
}

func TestImportTax(t *testing.T) {
	rows, err := ImportTax("USD;16250,50\nSGD;12000\n", "2026-01-07")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Currency != "SGD" || rows[0].Rate != "12000.0000000000" {
		t.Fatalf("csv: %+v", rows)
	}
	html := `<table><tr><td>Mata Uang</td><td>Kurs</td></tr>
		<tr><td>USD</td><td>16.250,00</td></tr><tr><td>EUR</td><td>17.900,25</td></tr></table>`
	rows, err = ImportTax(html, "2026-01-05")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1].Currency != "USD" || rows[1].Rate != "16250.0000000000" || rows[1].WeekStart != "2026-01-05" {
		t.Fatalf("html: %+v", rows)
	}
	if _, err := ImportTax("<table><tr><td>tidak ada</td></tr></table>", ""); err == nil {
		t.Fatal("tanpa baris kurs harus ditolak")
	}
}
