<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Row = { account_id: string; code: string; name: string; amount: string };
	type Section = { rows: Row[]; total: string };
	type Balance = {
		as_of: string;
		assets: Section;
		liabilities: Section;
		equity: Section;
		current_earnings: string;
		total_assets: string;
		total_liabilities: string;
		total_equity: string;
		total_liabilities_equity: string;
		balanced: boolean;
	};

	let asOf = $state(todayISO());
	let applied = $state(todayISO());
	const q = createQuery(() => ({
		queryKey: ['rpt-balance', co.active, applied],
		queryFn: () => api<Balance>(`/api/reports/balance-sheet?as_of=${applied}`)
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.bs')}</h1>
	<form
		class="mt-4 flex flex-wrap items-end gap-2 text-sm"
		onsubmit={(e) => {
			e.preventDefault();
			applied = asOf;
		}}
	>
		<label>{t('rpt.asOf')}<input type="date" bind:value={asOf} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('rpt.show')}</button>
		<button
			type="button"
			class="rounded border bg-white px-3 py-2 hover:bg-slate-100"
			onclick={() => {
				const d = q.data;
				if (!d) return;
				const rows: (string | number)[][] = [];
				for (const s of [
					{ k: 'rpt.assets', sec: d.assets },
					{ k: 'rpt.liabilities', sec: d.liabilities },
					{ k: 'rpt.equity', sec: d.equity }
				]) {
					rows.push([te(s.k), '', '', s.sec.total]);
					for (const r of s.sec.rows) rows.push([te(s.k), r.code, r.name, r.amount]);
				}
				rows.push([t('rpt.currentEarnings'), '', '', d.current_earnings]);
				downloadCsv(`neraca-${applied}.csv`, ['Kelompok', 'Kode', 'Nama', 'Jumlah'], rows);
			}}>{t('exp.csv')}</button
		>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={printPage}>{t('exp.print')}</button>
		<span class="text-slate-500">{t('rpt.postedOnly')}</span>
	</form>
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if q.data}
		<table class="mt-4 w-full bg-white text-sm">
			<tbody>
				<tr class="border-t bg-slate-100 font-semibold">
					<td class="py-2 pl-2" colspan="2">{t('rpt.assets')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.total_assets, loc)}</td>
				</tr>
				{#each q.data.assets.rows as r (r.account_id)}
					<tr class="border-t">
						<td class="w-24 py-1.5 pl-6 font-mono text-xs">{r.code}</td>
						<td>{r.name}</td>
						<td class="pr-2 text-right">{fmtMoney(r.amount, loc)}</td>
					</tr>
				{/each}
				<tr class="border-t bg-slate-100 font-semibold">
					<td class="py-2 pl-2" colspan="2">{t('rpt.liabilities')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.total_liabilities, loc)}</td>
				</tr>
				{#each q.data.liabilities.rows as r (r.account_id)}
					<tr class="border-t">
						<td class="w-24 py-1.5 pl-6 font-mono text-xs">{r.code}</td>
						<td>{r.name}</td>
						<td class="pr-2 text-right">{fmtMoney(r.amount, loc)}</td>
					</tr>
				{/each}
				<tr class="border-t bg-slate-100 font-semibold">
					<td class="py-2 pl-2" colspan="2">{t('rpt.equity')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.total_equity, loc)}</td>
				</tr>
				{#each q.data.equity.rows as r (r.account_id)}
					<tr class="border-t">
						<td class="w-24 py-1.5 pl-6 font-mono text-xs">{r.code}</td>
						<td>{r.name}</td>
						<td class="pr-2 text-right">{fmtMoney(r.amount, loc)}</td>
					</tr>
				{/each}
				<tr class="border-t">
					<td class="w-24 py-1.5 pl-6"></td>
					<td class="italic text-slate-600">{t('rpt.currentEarnings')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.current_earnings, loc)}</td>
				</tr>
				<tr class="border-t-2 font-semibold">
					<td class="py-2 pl-2" colspan="2">{t('rpt.totalLiabilitiesEquity')}</td>
					<td class="pr-2 text-right">{fmtMoney(q.data.total_liabilities_equity, loc)}</td>
				</tr>
			</tbody>
		</table>
		<p class="mt-3 text-sm {q.data.balanced ? 'text-green-700' : 'text-red-600'}">
			{q.data.balanced ? t('rpt.bsOk') : t('rpt.bsBad')}
		</p>
		<p class="mt-1 text-xs text-slate-500">{t('rpt.balanceHint')}</p>
	{/if}
</div>
