import { SvelteMap } from 'svelte/reactivity';
import { api } from '#lib/api.ts';

// Data master (mitra, barang) diambil per pencarian, tidak pernah seluruhnya. Baris yang pernah tampil disimpan di sini
// supaya layar bisa membaca rinciannya (harga, NPWP) dari id yang dipilih.
export type Src = 'customer' | 'supplier' | 'item';
export type Rec = { id: string; code: string; name: string } & Record<string, unknown>;

const seen = new SvelteMap<string, Rec>();
export const rec = <T = Rec>(id: string | null | undefined) => (id ? (seen.get(id) as T | undefined) : undefined);

export async function fetchMaster(src: Src, query: Record<string, string>) {
	const item = src === 'item';
	const r = await api<{ items?: Rec[]; partners?: Rec[]; next_cursor: string }>(`/api/${item ? 'items' : 'partners'}?${new URLSearchParams(item ? query : { kind: src, ...query })}`);
	const rows = r.items ?? r.partners ?? [];
	for (const x of rows) seen.set(x.id, x);
	return { rows, more: !!r.next_cursor };
}

export async function findMaster<T = Rec>(src: Src, id: string): Promise<T | undefined> {
	if (!seen.has(id)) await fetchMaster(src, { id });
	return rec<T>(id);
}
