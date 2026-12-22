<script lang="ts">
	// Lembar laporan resmi: kop perusahaan, isi, lalu kolom tanda tangan dan nomor halaman saat dicetak.
	// Tabel di dalamnya memakai kelas `rt`; baris: sec (judul bagian), sub (jumlah bagian), tot (jumlah akhir).
	import type { Snippet } from 'svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import Letterhead from '#lib/Letterhead.svelte';
	import { letterheadQuery } from '#lib/letterhead.ts';
	import { viewActive, viewNote } from '#lib/viewCurrency.svelte.ts';
	import { longDate, todayISO } from '#lib/dates.ts';

	let { title, period, sub = '', sign = false, children }: { title: string; period: string; sub?: string; sign?: boolean; children: Snippet } = $props();
	const lh = letterheadQuery();
	const printed = $derived(`${t('ro.printed')} ${longDate(todayISO())}`.replace(/^./, (c) => c.toUpperCase()));
</script>

<svelte:head>{#if sign}{@html `<style>@page { @bottom-left { content: "${printed}"; font-size: 7pt; color: #64748b; } @bottom-right { content: counter(page) " / " counter(pages); font-size: 7pt; color: #64748b; } }</style>`}{/if}</svelte:head>

<section class="sheet mx-auto mt-6 rounded-xl border border-slate-200 bg-white px-4 py-8 sm:px-10 print:m-0 print:border-0 print:p-0">
	<header class="border-b-2 border-slate-700 pb-4 text-center">
		<Letterhead class="mb-2 justify-center" />
		{#if sub}<p class="text-xs text-slate-500">{sub}</p>{/if}
		<h2 class="mt-0.5 text-xl font-semibold">{title}</h2>
		<p class="mt-1 text-sm text-slate-600">{period}</p>
		<p class="text-xs italic text-slate-500">{viewActive() ? viewNote() : t('st.inRupiah')}</p>
	</header>
	{@render children()}
	{#if sign}
		<footer class="mt-6 hidden break-before-avoid break-inside-avoid text-xs print:block">
			<div class="grid grid-cols-3 gap-12 text-center">
				{#each [t('lr.prepared'), t('lr.reviewed'), t('lr.approved')] as who, i (who)}<div><p>{who}</p><div class="mt-12 border-t border-slate-500"></div>{#if i === 2}<p class="mt-1 font-semibold">{lh.data?.signer_name}</p><p>{lh.data?.signer_title}</p>{/if}</div>{/each}
			</div>
		</footer>
	{/if}
</section>

<style>
	.sheet :global(table.rt) { width: 100%; font-size: 0.82rem; }
	.sheet :global(.rt th) { padding: 0.4rem 0.6rem; text-align: left; color: var(--color-slate-700); border-bottom: 1px solid var(--color-slate-500); }
	.sheet :global(.rt thead tr:first-child th) { border-top: 1px solid var(--color-slate-500); }
	.sheet :global(.rt :is(th, td).num) { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
	.sheet :global(.rt th.mid) { text-align: center; }
	.sheet :global(.rt td) { padding: 0.28rem 0.6rem; vertical-align: top; }
	.sheet :global(.rt .code) { color: var(--color-slate-500); white-space: nowrap; }
	.sheet :global(.rt .edge) { border-left: 1px solid var(--color-slate-200); }
	.sheet :global(.rt .sec td) { padding-top: 0.8rem; font-weight: 700; color: var(--color-primary-900); }
	.sheet :global(.rt .sub td) { font-weight: 700; border-top: 1px solid var(--color-slate-400); }
	.sheet :global(.rt .tot td) { padding-block: 0.5rem; font-weight: 700; background: var(--color-slate-100); border-top: 1px solid var(--color-slate-500); border-bottom: 4px double var(--color-slate-700); print-color-adjust: exact; }
	.sheet :global(h3) { margin-top: 1.75rem; margin-bottom: 0.4rem; font-weight: 700; color: var(--color-primary-900); break-after: avoid; }
	@media print {
		.sheet :global(table.rt) { font-size: 7.5pt; }
		.sheet :global(.rt th) { font-size: inherit; }
		.sheet :global(.rt td .text-xs) { font-size: 0.9em; }
		.sheet :global(.rt :is(th, td)) { padding: 2px 4px; }
		.sheet :global(.rt tfoot) { display: table-row-group; } /* total hanya di halaman terakhir, tidak diulang */
		.sheet :global(h3) { margin-top: 10pt; font-size: 9pt; }
	}
</style>
