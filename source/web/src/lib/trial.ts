// Neraca saldo dua sisi (debit/kredit) per kelas akun. Semua angka dalam sen; saldo bertanda: debit positif.
import { toCents } from '#lib/money.ts';

export type TrialRow = { account_id: string; code: string; name: string; class: string; opening: string; debit: string; credit: string; closing: string };
/** [awal D, awal K, mutasi D, mutasi K, akhir D, akhir K] */
export type Six = [number, number, number, number, number, number];

const side = (c: number) => (c > 0 ? [c, 0] : [0, 0 - c]);
const six = (r: TrialRow) => [...side(toCents(r.opening)), toCents(r.debit), toCents(r.credit), ...side(toCents(r.closing))] as Six;
export const addSix = (rows: Six[]) => rows.reduce<Six>((s, r) => s.map((v, i) => v + r[i]) as Six, [0, 0, 0, 0, 0, 0]);

/** Kelompok per kelas, urut neraca lalu laba rugi. */
export function byClass(rows: TrialRow[]) {
	return ['asset', 'liability', 'equity', 'revenue', 'expense'].map((cls) => {
		const list = rows.filter((r) => r.class === cls).map((r) => ({ ...r, six: six(r) }));
		return { cls, rows: list, sum: addSix(list.map((r) => r.six)) };
	}).filter((g) => g.rows.length);
}
