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
	type Section = { rows: Row[]; total: string };
	type CashFlow = {
		from: string;
		to: string;
		opening_cash: string;
		operating: Section;
		investing: Section;
		financing: Section;
		net_change: string;
		closing_cash: string;
	};

	// Default: awal tahun buku perusahaan aktif s/d hari ini, tanggal lokal.
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	const today = todayISO();
	let from = $state(start);
	let to = $state(today);
	let applied = $state({ from: start, to: today });
	const q = createQuery(() => ({
		queryKey: ['rpt-cashflow', co.active, applied.from, applied.to],
		queryFn: () => api<CashFlow>(`/api/reports/cash-flow?from=${applied.from}&to=${applied.to}`)
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const sections = $derived(
		q.data
			? [
					{ title: 'rpt.operating', section: q.data.operating },
					{ title: 'rpt.investing', section: q.data.investing },
					{ title: 'rpt.financing', section: q.data.financing }
				]
			: []
	);
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.cashflow')}</h1>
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
				const rows: (string | number)[][] = [[t('rpt.openingCash'), '', '', d.opening_cash]];
				for (const s of [
					{ k: 'rpt.operating', sec: d.operating },
					{ k: 'rpt.investing', sec: d.investing },
					{ k: 'rpt.financing', sec: d.financing }
				]) {
					rows.push([te(s.k), '', '', s.sec.total]);
					for (const r of s.sec.rows) rows.push([te(s.k), r.code, r.name, r.amount]);
				}
				rows.push([t('rpt.netChange'), '', '', d.net_change], [t('rpt.closingCash'), '', '', d.closing_cash]);
				downloadCsv(`arus-kas-${applied.to}.csv`, [t('op.group'), t('coa.code'), t('coa.name'), t('bank.amount')], rows);
			}}>{t('exp.csv')}</button
		>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={printPage}>{t('exp.print')}</button>
		<span class="text-slate-500">{t('rpt.postedOnly')}</span>
	</form>
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if q.data}
		<table class="mt-4 w-full bg-white text-sm">
			<tbody>
				<tr class="border-t font-medium">
					<td class="py-2 pl-2" colspan="2">{t('rpt.openingCash')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.opening_cash, loc)}</td>
				</tr>
				{#each sections as s (s.title)}
					<tr class="border-t bg-slate-50 font-medium text-slate-600">
						<td class="py-2 pl-2" colspan="2">{te(s.title)}</td>
						<td class="pr-2 text-right">{fmtMoney(s.section.total, loc)}</td>
					</tr>
					{#each s.section.rows as r (r.account_id)}
						<tr class="border-t">
							<td class="w-24 py-1.5 pl-6 font-mono text-xs">{r.code}</td>
							<td>{r.name}</td>
							<td class="pr-2 text-right">{fmtMoney(r.amount, loc)}</td>
						</tr>
					{/each}
				{/each}
				<tr class="border-t font-medium">
					<td class="py-2 pl-2" colspan="2">{t('rpt.netChange')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.net_change, loc)}</td>
				</tr>
				<tr class="border-t-2 font-semibold">
					<td class="py-2 pl-2" colspan="2">{t('rpt.closingCash')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.closing_cash, loc)}</td>
				</tr>
			</tbody>
		</table>
		<p class="mt-3 text-xs text-slate-500">{t('rpt.cashflowHint')}</p>
	{/if}
</div>
