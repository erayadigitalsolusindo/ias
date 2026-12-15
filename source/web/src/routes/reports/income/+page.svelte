<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Row = { account_id: string; code: string; name: string; amount: string };
	type Income = {
		from: string;
		to: string;
		revenue: Row[];
		cogs: Row[];
		expense: Row[];
		other_revenue: Row[];
		other_expense: Row[];
		total_revenue: string;
		total_cogs: string;
		gross_profit: string;
		total_expense: string;
		total_other_revenue: string;
		total_other_expense: string;
		net_profit: string;
	};

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	const today = todayISO();
	let from = $state(start);
	let to = $state(today);
	let applied = $state({ from: start, to: today });
	const q = createQuery(() => ({
		queryKey: ['rpt-income', co.active, applied.from, applied.to],
		queryFn: () => api<Income>(`/api/reports/income?from=${applied.from}&to=${applied.to}`)
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const sections = $derived(
		q.data
			? [
					{ title: 'rpt.revenue', rows: q.data.revenue, total: q.data.total_revenue },
					{ title: 'rpt.cogs', rows: q.data.cogs, total: q.data.total_cogs },
					{ title: 'rpt.gross', rows: [], total: q.data.gross_profit, strong: true },
					{ title: 'rpt.expense', rows: q.data.expense, total: q.data.total_expense },
					{ title: 'rpt.otherRevenue', rows: q.data.other_revenue, total: q.data.total_other_revenue },
					{ title: 'rpt.otherExpense', rows: q.data.other_expense, total: q.data.total_other_expense },
					{ title: 'rpt.netProfit', rows: [], total: q.data.net_profit, strong: true }
				]
			: []
	);
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.income')}</h1>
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
		<button
			type="button"
			class="rounded border bg-white px-3 py-2 hover:bg-slate-100"
			onclick={() => {
				const d = q.data;
				if (!d) return;
				const rows: (string | number)[][] = [];
				for (const s of [
					{ k: 'rpt.revenue', rows: d.revenue, total: d.total_revenue },
					{ k: 'rpt.cogs', rows: d.cogs, total: d.total_cogs },
					{ k: 'rpt.gross', rows: [], total: d.gross_profit },
					{ k: 'rpt.expense', rows: d.expense, total: d.total_expense },
					{ k: 'rpt.otherRevenue', rows: d.other_revenue, total: d.total_other_revenue },
					{ k: 'rpt.otherExpense', rows: d.other_expense, total: d.total_other_expense },
					{ k: 'rpt.netProfit', rows: [], total: d.net_profit }
				]) {
					rows.push([te(s.k), '', '', s.total]);
					for (const r of s.rows) rows.push([te(s.k), r.code, r.name, r.amount]);
				}
				downloadCsv(`laba-rugi-${applied.to}.csv`, ['Kelompok', 'Kode', 'Nama', 'Jumlah'], rows);
			}}>{t('exp.csv')}</button
		>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={printPage}>{t('exp.print')}</button>
		<span class="text-slate-500">{t('rpt.postedOnly')}</span>
	</form>
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if q.data}
		<table class="mt-4 w-full bg-white text-sm">
			<tbody>
				{#each sections as s (s.title)}
					<tr class="border-t bg-slate-50 font-medium {s.strong ? 'text-slate-900' : 'text-slate-600'}">
						<td class="py-2 pl-2" colspan="2">{te(s.title)}</td>
						<td class="pr-2 text-right">{fmtMoney(s.total, loc)}</td>
					</tr>
					{#each s.rows as r (r.account_id)}
						<tr class="border-t">
							<td class="w-24 py-1.5 pl-6 font-mono text-xs">{r.code}</td>
							<td>{r.name}</td>
							<td class="pr-2 text-right">{fmtMoney(r.amount, loc)}</td>
						</tr>
					{/each}
				{/each}
			</tbody>
		</table>
		<p class="mt-3 text-xs text-slate-500">{t('rpt.incomeHint')}</p>
	{/if}
</div>
