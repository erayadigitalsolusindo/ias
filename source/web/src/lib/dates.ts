// Tanggal lokal, bukan UTC: toISOString() bisa memberi tanggal kemarin di WIB.
const pad = (n: number) => String(n).padStart(2, '0');

export function isoDate(d: Date): string {
	return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export const todayISO = () => isoDate(new Date());

// Awal tahun buku yang memuat hari ini, dari bulan mulai tahun buku perusahaan (1..12).
export function fiscalStartISO(startMonth = 1, now = new Date()): string {
	const m = Math.min(Math.max(startMonth, 1), 12);
	const year = now.getMonth() + 1 >= m ? now.getFullYear() : now.getFullYear() - 1;
	return `${year}-${pad(m)}-01`;
}
