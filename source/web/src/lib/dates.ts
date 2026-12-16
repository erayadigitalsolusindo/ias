import { i18n } from '#lib/i18n/index.svelte.ts';

// Tanggal lokal, bukan UTC: toISOString() bisa memberi tanggal kemarin di WIB.
const pad = (n: number) => String(n).padStart(2, '0');

function isoDate(d: Date): string {
	return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export const todayISO = () => isoDate(new Date());

// Awal tahun buku yang memuat hari ini, dari bulan mulai tahun buku perusahaan (1..12).
export function fiscalStartISO(startMonth = 1, now = new Date()): string {
	const m = Math.min(Math.max(startMonth, 1), 12);
	const year = now.getMonth() + 1 >= m ? now.getFullYear() : now.getFullYear() - 1;
	return `${year}-${pad(m)}-01`;
}

// Pilihan tahun laporan: tahun ini dan lima tahun ke belakang.
export const reportYears = () => Array.from({ length: 6 }, (_, i) => new Date().getFullYear() - i);

// "2026-05" → "Mei 2026" menurut bahasa aktif.
export const monthName = (period: string) => new Date(`${period}-01T00:00:00`).toLocaleDateString(i18n.locale, { month: 'long', year: 'numeric' });

const fmtDate = (iso: string, month: 'long' | 'short') => new Date(`${iso}T00:00:00`).toLocaleDateString(i18n.locale, { day: 'numeric', month, year: 'numeric' });
export const longDate = (iso: string) => fmtDate(iso, 'long');
export const shortDate = (iso: string) => fmtDate(iso, 'short');
