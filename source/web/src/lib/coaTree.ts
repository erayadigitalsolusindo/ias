// Urutan bagan akun sebagai pohon (induk lalu anak, menurut kode) dengan kedalamannya, untuk daftar pilihan akun.
type A = { id: string; code: string; parent_id?: string | null };

export function coaTree<T extends A>(list: T[]): { a: T; depth: number }[] {
	const ids = new Set(list.map((a) => a.id)), out: { a: T; depth: number }[] = [];
	const kids = new Map<string | null, T[]>();
	for (const a of list) {
		const p = a.parent_id && ids.has(a.parent_id) ? a.parent_id : null;
		kids.set(p, [...(kids.get(p) ?? []), a]);
	}
	const walk = (p: string | null, depth: number) => {
		for (const a of (kids.get(p) ?? []).sort((x, y) => x.code.localeCompare(y.code, undefined, { numeric: true }))) {
			out.push({ a, depth });
			walk(a.id, depth + 1);
		}
	};
	walk(null, 0);
	return out;
}
