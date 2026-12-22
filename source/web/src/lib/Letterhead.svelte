<script lang="ts">
	// Kop dokumen perusahaan aktif: logo, nama, alamat, kontak. Tanpa isian hanya nama perusahaan.
	import { co } from '#lib/company.svelte.ts';
	import { letterheadQuery, png } from '#lib/letterhead.ts';

	let { class: cls = '' }: { class?: string } = $props();
	const q = letterheadQuery();
	const company = $derived(co.list.find((c) => c.id === co.active)?.name ?? '');
</script>

<div class="flex items-center gap-4 {cls}">
	{#if q.data?.logo}<img src={png(q.data.logo)} alt="" class="logo max-h-16 max-w-44 shrink-0 object-contain" />{/if}
	<div class="min-w-0">
		<p class="text-lg font-bold">{company}</p>
		{#if q.data?.address}<p class="whitespace-pre-line text-xs text-slate-600">{q.data.address}</p>{/if}
		{#if q.data?.contact}<p class="text-xs text-slate-600">{q.data.contact}</p>{/if}
	</div>
</div>
