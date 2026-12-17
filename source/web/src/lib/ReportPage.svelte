<script lang="ts">
	// sheet: isi halaman sudah punya kop sendiri (ReportSheet/StatementSheet), dicetak tanpa kartu ringkasan; tegak, kecuali wide.
	// before: dijalankan sebelum CSV/cetak, mis. memuat semua halaman data; hasil false membatalkan.
	// Kerangka halaman laporan: judul, filter, CSV/cetak, kartu ringkasan, dan kepala cetak berisi nama perusahaan.
	import { tick, type Snippet } from 'svelte';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { todayISO } from '#lib/dates.ts';
	import { printPage } from '#lib/export.ts';

	type Stat = { label: string; value: string; note?: string; warn?: boolean };
	let { title, hint, period, error = null, loading = false, stats = [], sheet = false, wide = !sheet, csv, before, filters, children }: {
		title: string; hint: string; period: string; error?: unknown; loading?: boolean; stats?: Stat[]; sheet?: boolean; wide?: boolean; csv?: () => void; before?: () => Promise<boolean>; filters: Snippet; children: Snippet;
	} = $props();
	const company = $derived(co.list.find((c) => c.id === co.active)?.name ?? '');
	let busy = $state(false);
	async function run(go: () => void) {
		busy = true;
		try {
			if (before && !(await before())) return;
			await tick();
			go();
		} finally { busy = false; }
	}
</script>

<svelte:head>{@html `<style>@page { size: A4 ${wide ? 'landscape' : 'portrait'}; margin: 12mm; }</style>`}</svelte:head>

<div class="rp mx-auto max-w-6xl p-8">
	{#if !sheet}<header class="mb-4 hidden border-b pb-3 print:block">
		<p class="text-lg font-semibold">{company}</p>
		<p class="text-base font-medium">{title}</p>
		<p class="text-xs text-slate-500">{period} · {t('ro.printed')} {todayISO()}</p>
	</header>{/if}
	<div class="print:hidden">
		<h1 class="text-2xl font-semibold">{title}</h1>
		<p class="mt-1 text-sm text-slate-500">{hint}</p>
		<div class="mt-4 flex flex-wrap items-end gap-3">
			{@render filters()}
			<button class="rounded border px-3 py-1 text-sm" disabled={!csv || busy} onclick={() => run(csv!)}>CSV</button>
			<button class="rounded border px-3 py-1 text-sm" disabled={!csv || busy} onclick={() => run(printPage)}>{t('sl.print')}</button>
			{#if busy}<span class="text-sm text-slate-500" role="status">{t('lr.preparing')}</span>{/if}
		</div>
	</div>
	{#if error}<p class="mt-3 text-sm text-red-600" role="alert">{te(errKey(error))}</p>
	{:else if loading}<p class="mt-6 text-sm text-slate-500">{t('ro.loading')}</p>
	{:else}
		{#if stats.length}
			<div class="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4 {sheet ? 'print:hidden' : 'print:grid-cols-4'}">
				{#each stats as s (s.label)}
					<div class="rounded border bg-white p-3 text-sm">
						<div class="text-slate-500">{s.label}</div>
						<div class="mt-1 font-mono text-base font-semibold {s.warn ? 'text-amber-700' : ''}">{s.value}</div>
						{#if s.note}<div class="mt-1 text-xs text-slate-500">{s.note}</div>{/if}
					</div>
				{/each}
			</div>
		{/if}
		{@render children()}
	{/if}
</div>
