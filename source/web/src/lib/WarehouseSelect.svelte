<script lang="ts">
	// Pilihan gudang untuk dokumen yang memuat barang bertanda stok; otomatis memilih gudang aktif pertama.
	import { createQuery } from '@tanstack/svelte-query';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';

	let { value = $bindable('') }: { value: string } = $props();
	const q = createQuery(() => ({ queryKey: ['warehouses', co.active], queryFn: () => api<{ warehouses: { id: string; code: string; name: string; active: boolean }[] }>('/api/warehouses') }));
	const list = $derived((q.data?.warehouses ?? []).filter((w) => w.active));
	$effect(() => {
		if (!value && list.length) value = list[0].id;
	});
</script>

{#if list.length}
	<label class="text-sm">{t('inv.warehouse')}<select bind:value class="mt-1 block rounded border px-2 py-1">{#each list as w (w.id)}<option value={w.id}>{w.code} — {w.name}</option>{/each}</select></label>
{/if}
