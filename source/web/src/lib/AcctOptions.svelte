<script lang="ts">
	// Isi <select> akun: seluruh bagan akun sebagai pohon; yang tidak ada di `ok` tampil merah dan tidak bisa dipilih.
	import { createQuery } from '@tanstack/svelte-query';
	import { api } from '#lib/api.ts';
	import { coaTree } from '#lib/coaTree.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type A = { id: string; code: string; name: string; parent_id?: string | null; is_group?: boolean; active?: boolean };
	let { ok }: { ok: A[] } = $props();
	const q = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts'), enabled: can('coa') }));
	const ids = $derived(new Set(ok.map((a) => a.id)));
	// Tanpa izin melihat bagan akun: hanya akun yang boleh dipilih.
	const tree = $derived(coaTree(q.data ? q.data.accounts.filter((a) => a.active || ids.has(a.id)) : ok));
</script>

{#each tree as { a, depth } (a.id)}<option value={a.id} disabled={!ids.has(a.id)} class={a.is_group ? 'hdr' : ids.has(a.id) ? '' : 'no'} data-depth={depth}>{a.code} {a.name}</option>{/each}
