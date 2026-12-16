<script lang="ts">
	// <select> pelanggan/pemasok/barang yang isinya dicari di server. Popup SelectSearch mengirim "optsearch" saat pengguna mengetik.
	import type { Snippet } from 'svelte';
	import type { HTMLSelectAttributes } from 'svelte/elements';
	import { createQuery, keepPreviousData } from '@tanstack/svelte-query';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fetchMaster, rec, type Rec, type Src } from '#lib/master.svelte.ts';

	type Props = Omit<HTMLSelectAttributes, 'value'> & {
		value: string; src: Src; filter?: Record<string, string>; blank?: string; prefix?: string; skip?: string | null; label?: (r: Rec) => string; children?: Snippet;
	};
	let { value = $bindable(''), src, filter = { active: 'true' }, blank, prefix = '', skip = null, label, children, ...rest }: Props = $props();
	let term = $state('');
	const name = $derived(label ?? ((r: Rec) => (src === 'item' ? `${r.code} — ${r.name}` : r.name)));
	const root = $derived(src === 'item' ? 'items' : 'partners');
	const q = createQuery(() => ({ queryKey: [root, co.active, 'pick', src, filter, term], queryFn: () => fetchMaster(src, { ...filter, limit: '50', q: term }), placeholderData: keepPreviousData }));
	// Nilai yang sudah terisi tetapi belum pernah tampil (mis. baris dari dokumen lama) diambil lewat id-nya.
	const lost = $derived(/^[0-9a-f-]{36}$/.test(value) && !rec(value));
	createQuery(() => ({ queryKey: [root, co.active, 'id', src, value], queryFn: () => fetchMaster(src, { id: value }), enabled: lost }));
	const rows = $derived((q.data?.rows ?? []).filter((r) => r.id !== value && r.id !== skip));
	const search = { onoptsearch: (e: CustomEvent<string>) => (term = e.detail) };
</script>

<select bind:value {...rest} {...search} data-remote data-q={q.isPlaceholderData || !q.isSuccess ? undefined : term} data-more={q.data?.more || undefined}>
	<option value="">{blank ?? t('bank.choose')}</option>
	{@render children?.()}
	{#if rec(value)}<option {value}>{prefix}{name(rec(value)!)}</option>{:else if lost}<option {value}>…</option>{/if}
	{#each rows as r (r.id)}<option value={r.id} data-r>{prefix}{name(r)}</option>{/each}
</select>
