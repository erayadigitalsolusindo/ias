<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Row = { account_id: string; code: string; name: string; class: string; opening: string; debit: string; credit: string; closing: string };
	type TB = {
		from: string;
		to: string;
		rows: Row[];
		total_opening: string;
		total_debit: string;
		total_credit: string;
		total_closing: string;
		balanced: boolean;
	};

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	const today = todayISO();
	let from = $state(start);
	let to = $state(today);
	let applied = $state({ from: start, to: today });
	const q = createQuery(() => ({
		queryKey: ['rpt-tb', co.active, applied.from, applied.to],
		queryFn: () => api<TB>(`/api/reports/trial-balance?from=${applied.from}&to=${applied.to}`)
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.trial')}</h1>
	<form
		class="mt-4 flex flex-wrap items-end gap-2 text-sm"
		onsubmit={(e) => {
			e.preventDefault();
			applied = { from, to };
		}}
	>
		<label>{t('rpt.from')}<input type="date" bind:value={from} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<label>{t('rpt.to')}<input type="date" bind:value={to} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('rpt.show')}</button>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={() => q.data && downloadCsv(`neraca-saldo-${applied.to}.csv`, [t('coa.code'), t('coa.name'), t('rpt.opening'), t('jr.debit'), t('jr.credit'), t('rpt.closing')], q.data.rows.map((r) => [r.code, r.name, r.opening, r.debit, r.credit, r.closing]))}>{t('exp.csv')}</button>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={printPage}>{t('exp.print')}</button>
	</form>
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if q.data}
		<p class="mt-3 text-sm {q.data.balanced ? 'text-green-700' : 'text-red-600'}">
			{q.data.balanced ? t('rpt.balanced') : t('rpt.unbalanced')} · {t('rpt.signed')}
		</p>
		<table class="mt-2 w-full bg-white text-sm">
			<thead>
				<tr class="text-left text-slate-500">
					<th class="py-2">{t('rpt.code')}</th>
					<th>{t('rpt.name')}</th>
					<th class="text-right">{t('rpt.opening')}</th>
					<th class="text-right">{t('jr.debit')}</th>
					<th class="text-right">{t('jr.credit')}</th>
					<th class="text-right">{t('rpt.closing')}</th>
				</tr>
			</thead>
			<tbody>
				{#each q.data.rows as r (r.account_id)}
					<tr class="border-t hover:bg-slate-50">
						<td class="py-1.5 font-mono text-xs">{r.code}</td>
						<td>{r.name}</td>
						<td class="text-right">{r.opening === '0.00' ? '' : fmtMoney(r.opening, loc)}</td>
						<td class="text-right">{r.debit === '0.00' ? '' : fmtMoney(r.debit, loc)}</td>
						<td class="text-right">{r.credit === '0.00' ? '' : fmtMoney(r.credit, loc)}</td>
						<td class="text-right font-medium">{fmtMoney(r.closing, loc)}</td>
					</tr>
				{/each}
				<tr class="border-t-2 font-semibold">
					<td class="py-2" colspan="2">{t('rpt.total')}</td>
					<td class="text-right">{fmtMoney(q.data.total_opening, loc)}</td>
					<td class="text-right">{fmtMoney(q.data.total_debit, loc)}</td>
					<td class="text-right">{fmtMoney(q.data.total_credit, loc)}</td>
					<td class="text-right">{fmtMoney(q.data.total_closing, loc)}</td>
				</tr>
			</tbody>
		</table>
		{#if !q.data.rows.length}<p class="mt-4 text-slate-500">{t('rpt.empty')}</p>{/if}
	{/if}
</div>
