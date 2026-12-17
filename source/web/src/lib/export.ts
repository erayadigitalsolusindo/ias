// Ekspor klien tanpa pustaka baru: CSV (Excel bisa membuka) dan cetak halaman ke PDF lewat dialog browser.
export function downloadCsv(filename: string, header: string[], rows: (string | number)[][]) {
	const esc = (v: string | number) => `"${String(v).replace(/"/g, '""')}"`;
	// Titik koma + BOM: Excel dengan locale Indonesia memisahkan kolom dengan ";".
	const csv = [header, ...rows].map((r) => r.map(esc).join(';')).join('\r\n');
	const url = URL.createObjectURL(new Blob(['\ufeff' + csv], { type: 'text/csv;charset=utf-8' }));
	const a = document.createElement('a');
	a.href = url;
	a.download = filename;
	a.click();
	URL.revokeObjectURL(url);
}

// Rumus ="…" agar Excel tidak membulatkan nomor panjang (NPWP, NIK, nomor faktur, NTPN).
export const excelText = (v: string) => (v ? `="${v}"` : '');

// Memuat semua sisa halaman sebelum cetak/CSV, supaya hasilnya tidak terpotong di baris yang kebetulan sudah tampil. false = gagal.
// shortcut: seluruh rentang dipegang di memori peramban, ganti ke ekspor dari server bila satu periode berisi ratusan ribu baris.
export async function loadAll(q: { hasNextPage: boolean; fetchNextPage: () => Promise<{ hasNextPage: boolean; isError: boolean }> }) {
	for (let more = q.hasNextPage; more; ) {
		const r = await q.fetchNextPage();
		if (r.isError) return false;
		more = r.hasNextPage;
	}
	await new Promise((r) => setTimeout(r)); // beri giliran TanStack Query menyiarkan data terakhir
	return true;
}

export const printPage = () => window.print();
