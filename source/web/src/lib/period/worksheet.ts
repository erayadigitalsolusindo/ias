// Neraca lajur dari neraca saldo. Semua angka dalam sen; saldo bertanda: debit positif.
import { toCents } from '#lib/money.ts';

export type WorksheetRow = { account_id: string; code: string; name: string; opening: string; debit: string; credit: string; adj_debit: string; adj_credit: string };
export type SheetAccount = { id: string; code: string; name: string };
export type AdjInput = { d: string; c: string };

const side = (c: number) => (c > 0 ? [c, 0] : [0, 0 - c]);
const add = (a: number[], b: number[]) => a.map((v, i) => v + b[i]);

/** cols = [awal D,K, mutasi D,K, sebelum D,K, penyesuaian D,K, sesudah D,K]; posted = penyesuaian yang sudah diposting.
 *  extra = akun tanpa saldo yang ditambahkan pengguna; input = penyesuaian yang sedang diisi, langsung terhitung di kolomnya. */
export function worksheet(tb: WorksheetRow[], extra: SheetAccount[], input: Record<string, AdjInput>) {
	const zero = { opening: '0', debit: '0', credit: '0', adj_debit: '0', adj_credit: '0' };
	const all = [...tb, ...extra.filter((a) => !tb.some((r) => r.account_id === a.id)).map((a) => ({ ...zero, account_id: a.id, code: a.code, name: a.name }))]
		.sort((a, b) => a.code.localeCompare(b.code, undefined, { numeric: true }));
	const rows = all.map((r) => {
		const posted = [toCents(r.adj_debit), toCents(r.adj_credit)];
		const move = [toCents(r.debit) - posted[0], toCents(r.credit) - posted[1]];
		const before = toCents(r.opening) + move[0] - move[1];
		const adj = add(posted, [toCents(input[r.account_id]?.d ?? ''), toCents(input[r.account_id]?.c ?? '')]);
		return { id: r.account_id, code: r.code, name: r.name, posted, cols: [...side(toCents(r.opening)), ...move, ...side(before), ...adj, ...side(before + adj[0] - adj[1])] };
	});
	const lines = Object.entries(input).filter(([, v]) => v.d || v.c).map(([account_id, v]) => ({ account_id, debit: v.d, credit: v.c, memo: '' })).filter((l) => toCents(l.debit) !== 0 || toCents(l.credit) !== 0); // NaN tetap ikut supaya terhitung salah
	const diff = lines.reduce((s, l) => s + toCents(l.debit) - toCents(l.credit), 0), bad = Number.isNaN(diff);
	return { rows, total: rows.reduce((s, r) => add(s, r.cols), Array<number>(10).fill(0)), lines, diff, bad, ok: !bad && !diff && lines.length > 1 };
}
