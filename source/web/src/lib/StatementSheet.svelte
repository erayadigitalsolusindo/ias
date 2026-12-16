<script lang="ts">
	// Lembar laporan keuangan: kop perusahaan, kolom pembanding dan persen, lalu baris bertingkat dari statement.ts.
	import { t, i18n } from '#lib/i18n/index.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents } from '#lib/money.ts';
	import type { Line } from '#lib/statement.ts';

	let { title, period, lines, curLabel, prevLabel = '', base, basePrev = 0, pctLabel }: {
		title: string; period: string; lines: Line[]; curLabel: string; prevLabel?: string; base: number; basePrev?: number; pctLabel: string;
	} = $props();
	const company = $derived(co.list.find((c) => c.id === co.active)?.name ?? '');
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const compare = $derived(!!prevLabel);
	const cols = $derived(compare ? 6 : 3);
	const money = (c?: number) => (c === undefined ? '' : c === 0 ? '–' : fmtCents(c, loc));
	const pct = (c: number | undefined, b: number) => {
		if (!c || b <= 0) return '';
		const s = `${(Math.abs(c / b) * 100).toLocaleString(loc, { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%`;
		return c < 0 ? `(${s})` : s;
	};
	const change = (l: Line) => (l.amt === undefined ? '' : money(l.amt - (l.prev ?? 0)));
</script>

<section class="sheet mx-auto mt-6 max-w-5xl rounded-xl border bg-white px-4 py-8 sm:px-10">
	<header class="border-b-2 border-slate-700 pb-4 text-center">
		<p class="text-lg font-bold uppercase tracking-wide">{company}</p>
		<h2 class="mt-0.5 text-xl font-semibold">{title}</h2>
		<p class="mt-1 text-sm text-slate-600">{period}</p>
		<p class="text-xs italic text-slate-500">{t('st.inRupiah')}</p>
	</header>
	<div class="overflow-x-auto">
		<table class="w-full text-sm" data-nofilter>
			<thead>
				<tr>
					<th class="text-left">{t('st.desc')}</th>
					<th class="text-right">{curLabel}</th>
					<th class="text-right">{pctLabel}</th>
					{#if compare}<th class="text-right">{prevLabel}</th><th class="text-right">{pctLabel}</th><th class="text-right">{t('st.change')}</th>{/if}
				</tr>
			</thead>
			<tbody>
				{#each lines as l, i (i)}
					{#if l.kind === 'head' || l.kind === 'sub' || l.kind === 'group'}
						<tr class="st-{l.kind}"><td colspan={cols}>{l.label}</td></tr>
					{:else}
						<tr class="st-{l.kind}">
							<td>{#if l.code}<span class="mr-2 font-mono text-xs text-slate-400">{l.code}</span>{/if}{l.label}{#if l.note}<span class="ml-1 text-xs text-slate-500">({l.note})</span>{/if}</td>
							<td class="num">{money(l.amt)}</td>
							<td class="num pc">{pct(l.amt, base)}</td>
							{#if compare}<td class="num">{money(l.prev)}</td><td class="num pc">{pct(l.prev, basePrev)}</td><td class="num">{change(l)}</td>{/if}
						</tr>
					{/if}
				{/each}
			</tbody>
		</table>
	</div>
</section>

<style>
	.num { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
	.pc { color: var(--color-slate-500); font-size: 0.8em; }
	tbody tr { border-bottom: 0; }
	tbody td { padding-block: 0.28rem; }
	.st-head td { padding-top: 1.1rem; font-size: 1.02em; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; color: var(--color-primary-900); }
	.st-sub td { padding-top: 0.7rem; padding-left: 1.25rem; font-weight: 700; }
	.st-group td { padding-top: 0.45rem; padding-left: 2rem; font-weight: 600; color: var(--color-slate-600); }
	.st-row td:first-child { padding-left: 2.75rem; }
	.st-groupTotal td { font-weight: 600; }
	.st-groupTotal td:first-child { padding-left: 2rem; }
	.st-groupTotal .num { border-top: 1px solid var(--color-slate-300); }
	.st-subtotal td { font-weight: 700; }
	.st-subtotal td:first-child { padding-left: 1.25rem; }
	.st-subtotal .num { border-top: 1px solid var(--color-slate-500); }
	.st-total td, .st-grand td { padding-block: 0.5rem; font-weight: 700; background: var(--color-slate-100); border-top: 1px solid var(--color-slate-500); }
	.st-grand td { border-bottom: 4px double var(--color-slate-700); }
	.st-total .pc, .st-grand .pc, .st-subtotal .pc { color: inherit; }
	@media print {
		.sheet { margin: 0; max-width: none; border: 0; padding: 0; }
		/* Enam kolom harus muat di A4 tegak, sebisanya satu halaman. */
		.sheet table { font-size: 7pt; }
		.sheet th { padding: 2px 4px; white-space: normal; }
		.sheet tbody td { padding: 1px 4px; }
		.sheet .st-head td { padding-top: 7px; }
		.sheet .st-sub td { padding-top: 4px; padding-left: 8px; }
		.sheet .st-group td, .sheet .st-groupTotal td:first-child { padding-left: 14px; }
		.sheet .st-row td:first-child { padding-left: 22px; }
		.sheet .st-subtotal td:first-child { padding-left: 8px; }
		.sheet td span { font-size: 6.5pt; }
		.st-total td, .st-grand td { print-color-adjust: exact; }
	}
</style>
