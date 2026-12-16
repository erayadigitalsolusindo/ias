<script lang="ts">
	// Pencarian di server, hanya tampil bila daftarnya belum termuat semua (sisanya sudah dilayani bilah filter tabel).
	import { t } from '#lib/i18n/index.svelte.ts';
	let { q }: { q: { partial: boolean; search: string } } = $props();
</script>

{#if q.partial}
	<div class="relative mt-4 max-w-sm print:hidden">
		<i class="icon-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400"></i>
		<input type="search" data-nofl bind:value={q.search} maxlength="200" placeholder={t('sel.all')} aria-label={t('sel.all')} class="w-full rounded-lg border border-slate-200 bg-white py-1.5 pl-9 pr-3 text-sm" />
	</div>
{/if}
