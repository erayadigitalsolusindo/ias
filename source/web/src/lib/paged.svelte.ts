import { createInfiniteQuery, keepPreviousData } from '@tanstack/svelte-query';
import { api } from '#lib/api.ts';

type Opts = { key: unknown[]; path: string; field: string; limit?: number; enabled?: boolean };

/** Daftar berkursor: `field` = nama larik di respons. Dipasangkan dengan More.svelte. */
export function paged<T>(opts: () => Opts) {
	let text = $state(''), term = $state('');
	$effect(() => { const s = text.trim(); const h = setTimeout(() => (term = s), 300); return () => clearTimeout(h); });
	const q = createInfiniteQuery(() => {
		const { key, path, limit = 100, enabled = true } = opts();
		return {
			queryKey: [...key, 'paged', path, term],
			placeholderData: keepPreviousData,
			enabled,
			initialPageParam: '',
			queryFn: ({ pageParam }: { pageParam: string }) =>
				api<Record<string, unknown> & { next_cursor: string }>(`${path}${path.includes('?') ? '&' : '?'}${new URLSearchParams({ limit: String(limit), cursor: pageParam, q: term })}`),
			getNextPageParam: (last: { next_cursor: string }) => last.next_cursor || undefined
		};
	});
	const rows = $derived((q.data?.pages ?? []).flatMap((p) => (p as Record<string, unknown>)[opts().field] as T[]));
	return {
		get rows() { return rows; },
		get error() { return q.error; },
		/** Yang tampil belum tentu semuanya: masih ada halaman lagi atau sedang dicari. */
		get partial() { return q.hasNextPage || !!text || !!term; },
		get search() { return text; },
		set search(v: string) { text = v; },
		get hasMore() { return q.hasNextPage; },
		get busy() { return q.isFetchingNextPage; },
		more: () => q.fetchNextPage()
	};
}
