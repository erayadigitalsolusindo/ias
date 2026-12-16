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

export const printPage = () => window.print();
