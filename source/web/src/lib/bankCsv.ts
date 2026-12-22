// Membaca laporan mutasi bank (CSV) memakai format kolom yang disimpan per rekening, lalu mencocokkannya dengan baris jurnal.
// Semua uang dalam sen; positif = uang masuk ke rekening.
import { toCents } from '#lib/money.ts';

export type StatementFormat = { delimiter: string; header_rows: number; date_format: string; date_col: number; desc_col: number; debit_col: number | null; credit_col: number | null; amount_col: number | null; balance_col: number | null };
export type StatementRow = { date: string; desc: string; amount: number; balance: number | null };
type BookLine = { journal_id: string; date: string; debit: string; credit: string };

function splitCsv(text: string, sep: string): string[][] {
	const rows: string[][] = [[]];
	let cell = '', quoted = false;
	const end = () => { rows.at(-1)!.push(cell.trim()); cell = ''; };
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quoted) {
			if (c !== '"') cell += c;
			else if (text[i + 1] === '"') { cell += c; i++; } else quoted = false;
		} else if (c === '"' && !cell.trim()) { cell = ''; quoted = true; }
		else if (c === sep) end();
		else if (c === '\n') { end(); rows.push([]); }
		else if (c !== '\r') cell += c;
	}
	end();
	return rows;
}

/** "1.234.567,89", "1,234,567.89", "(500)", "500.00 DB" → sen. Pemisah terakhir dianggap desimal hanya bila diikuti 1–2 angka. */
export function bankCents(s: string): number {
	const v = s.trim();
	if (!v || v === '-') return 0;
	const neg = /^\(.*\)$|-|\b(DB|DR|D)\.?$/i.test(v);
	const m = /^(.*?)(?:[.,](\d{1,2}))?$/.exec(v.replace(/[^\d.,]/g, ''))!;
	const c = toCents(`${m[1].replace(/\D/g, '')}.${m[2] ?? '0'}`);
	return neg ? -c : c;
}

function bankDate(s: string, fmt: string, year: string): string {
	const p = s.trim().split(/[^\d]+/).filter(Boolean);
	let [y, m, d] = fmt === 'iso' ? p : fmt === 'mdy' ? [p[2], p[0], p[1]] : [p[2], p[1], p[0]];
	y ??= year; // sebagian bank hanya menulis hari/bulan
	if (y.length === 2) y = `20${y}`;
	const iso = `${y}-${(m ?? '').padStart(2, '0')}-${(d ?? '').padStart(2, '0')}`;
	return /^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/.test(iso) ? iso : '';
}

/** Baris tanpa tanggal yang sah (kosong, saldo awal, kaki laporan) dilewati dan dihitung di `skipped`. year dipakai bila tanggalnya tanpa tahun. */
export function parseStatement(text: string, f: StatementFormat, year: string): { rows: StatementRow[]; skipped: number } {
	const rows: StatementRow[] = [];
	let skipped = 0;
	for (const c of splitCsv(text.replace(/^\uFEFF/, ''), f.delimiter === 'tab' ? '\t' : f.delimiter).slice(f.header_rows)) {
		if (c.every((x) => !x)) continue;
		const date = bankDate(c[f.date_col] ?? '', f.date_format, year);
		const amount = f.amount_col !== null ? bankCents(c[f.amount_col] ?? '') : Math.abs(bankCents(c[f.credit_col!] ?? '')) - Math.abs(bankCents(c[f.debit_col!] ?? ''));
		if (!date || !amount) { skipped++; continue; }
		const bal = f.balance_col === null ? '' : (c[f.balance_col] ?? '');
		rows.push({ date, desc: c[f.desc_col] ?? '', amount, balance: bal ? bankCents(bal) : null });
	}
	return { rows, skipped };
}

/** Saldo akhir rekening koran; berkas bisa urut lama→baru atau sebaliknya. */
export function endingBalance(rows: StatementRow[]): number | null {
	if (!rows.length) return null;
	return (rows[0].date > rows.at(-1)!.date ? rows[0] : rows.at(-1)!).balance;
}

const day = (iso: string) => Date.parse(iso) / 86_400_000;

/** Pasangkan tiap mutasi bank dengan satu baris jurnal bernilai sama yang tanggalnya terdekat (maks 5 hari). */
export function matchStatement(rows: StatementRow[], lines: BookLine[]) {
	const free = new Map<number, BookLine[]>();
	for (const l of lines) {
		const c = toCents(l.debit) - toCents(l.credit);
		free.set(c, [...(free.get(c) ?? []), l]);
	}
	const matched: string[] = [], missing: StatementRow[] = [];
	for (const r of rows) {
		const list = free.get(r.amount) ?? [];
		const gap = (l: BookLine) => Math.abs(day(l.date) - day(r.date));
		const best = list.reduce<BookLine | null>((b, l) => (gap(l) <= 5 && (!b || gap(l) < gap(b)) ? l : b), null);
		if (!best) { missing.push(r); continue; }
		list.splice(list.indexOf(best), 1);
		matched.push(best.journal_id);
	}
	return { matched, missing };
}
