// Penyusun baris laporan keuangan (laba rugi, neraca). Semua angka dalam sen.
import { toCents } from '#lib/money.ts';

export type Acc = { account_id: string; code: string; name: string; group_code: string; group_name: string; amount: string; noncurrent?: string };
export type Kind = 'head' | 'sub' | 'group' | 'row' | 'groupTotal' | 'subtotal' | 'total' | 'grand';
export type Line = { kind: Kind; label: string; code?: string; amt?: number; prev?: number; note?: string };
type Pair = { code: string; name: string; gcode: string; gname: string; amt: number; prev: number; note?: string };

/** Menggabungkan baris periode ini dan pembanding per akun; akun yang nol di keduanya dilewati. */
export function pair(cur: Acc[], prev: Acc[] | undefined, pick: (r: Acc) => number = (r) => toCents(r.amount)): Pair[] {
	const m: Record<string, Pair> = {};
	const put = (r: Acc, key: 'amt' | 'prev') => {
		const p = (m[r.account_id] ??= { code: r.code, name: r.name, gcode: r.group_code, gname: r.group_name, amt: 0, prev: 0 });
		p[key] += pick(r);
	};
	cur.forEach((r) => put(r, 'amt'));
	prev?.forEach((r) => put(r, 'prev'));
	return Object.values(m).filter((p) => p.amt || p.prev).sort((a, b) => a.code.localeCompare(b.code, undefined, { numeric: true }));
}

export const sum = (rows: { amt: number; prev: number }[]) => rows.reduce((s, r) => ({ amt: s.amt + r.amt, prev: s.prev + r.prev }), { amt: 0, prev: 0 });

/** Judul di tengah kalimat: "Aset lancar" → "aset lancar" (singkatan seperti HPP dibiarkan). */
export const lower = (s: string) => (/^\p{Lu}\p{Lu}/u.test(s) ? s : s.charAt(0).toLowerCase() + s.slice(1));

/** Baris per kelompok akun. brief: hanya jumlah tiap kelompok. Kelompok berisi satu akun, atau satu-satunya kelompok di bagian itu, tidak diberi baris jumlah. */
export function grouped(rows: Pair[], brief: boolean, totalOf: string): Line[] {
	const out: Line[] = [];
	const groups: Record<string, Pair[]> = {};
	for (const r of rows) (groups[r.gcode || `~${r.code}`] ??= []).push(r);
	for (const g of Object.values(groups)) {
		const { gcode, gname } = g[0], s = sum(g);
		if (!gcode) out.push({ kind: 'row', label: g[0].name, code: g[0].code, amt: s.amt, prev: s.prev, note: g[0].note });
		else if (brief) out.push({ kind: 'row', label: gname, code: gcode, ...s });
		else {
			out.push({ kind: 'group', label: gname });
			for (const r of g) out.push({ kind: 'row', label: r.name, code: r.code, amt: r.amt, prev: r.prev, note: r.note });
			if (g.length > 1 && Object.keys(groups).length > 1) out.push({ kind: 'groupTotal', label: `${totalOf} ${gname}`, ...s });
		}
	}
	return out;
}

const pad = (n: number) => String(n).padStart(2, '0');
const iso = (y: number, m: number, d: number) => {
	const last = new Date(y, m + 1, 0); // m boleh negatif; tanggal dipotong ke akhir bulan (31 Mar → 28 Feb)
	return `${last.getFullYear()}-${pad(last.getMonth() + 1)}-${pad(Math.min(d, last.getDate()))}`;
};
const parts = (s: string) => { const [y, m, d] = s.split('-').map(Number); return { y, m: m - 1, d, last: d === new Date(y, m, 0).getDate() }; };

/** Tanggal yang sama tahun lalu; akhir bulan tetap akhir bulan. */
export const lastYear = (s: string) => { const p = parts(s); return iso(p.y - 1, p.m, p.last ? 31 : p.d); };

/** Periode tepat sebelumnya dengan panjang sama: bulan penuh digeser per bulan, selain itu per hari. */
export function prevPeriod(from: string, to: string): { from: string; to: string } {
	const f = parts(from), t = parts(to);
	if (f.d === 1 && t.last) {
		const n = (t.y - f.y) * 12 + t.m - f.m + 1;
		return { from: iso(f.y, f.m - n, 1), to: iso(f.y, f.m - 1, 31) };
	}
	const day = (y: number, m: number, d: number) => { const x = new Date(y, m, d); return `${x.getFullYear()}-${pad(x.getMonth() + 1)}-${pad(x.getDate())}`; };
	const n = Math.round((Date.UTC(t.y, t.m, t.d) - Date.UTC(f.y, f.m, f.d)) / 864e5) + 1;
	return { from: day(f.y, f.m, f.d - n), to: day(f.y, f.m, f.d - 1) };
}
