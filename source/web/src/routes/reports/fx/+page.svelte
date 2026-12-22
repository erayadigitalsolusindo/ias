<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';
	import Letterhead from '#lib/Letterhead.svelte';

	type Row = { currency: string; count: number; receivable: string; payable: string; receivable_idr: string; payable_idr: string; overdue_idr: string };
	type Cash = { account_id: string; code: string; name: string; currency: string; foreign: string; idr: string };
	type V = { as_of: string; rows: Row[]; cash: Cash[]; total_receivable_idr: string; total_payable_idr: string; total_cash_idr: string; rates: { currency: string; rate: string; rate_date: string; source: string }[] };
	let asOf = $state(todayISO());
	let basis = $state<'' | 'latest'>('');
	const q = createQuery(() => ({
		queryKey: ['r-fx-bal', co.active, asOf, basis],
		queryFn: () => api<V>(`/api/fx/balances?as_of=${asOf}${basis && '&rates=latest'}`),
		refetchInterval: basis ? 60_000 : false
	}));
	const v = $derived(q.data);
	const cell = 'text-right font-mono';
	function csv() {
		if (v) downloadCsv(`saldo-valas-${asOf}.csv`, [t('fx.currency'), t('txr.docs'), t('fx.recv'), t('fx.pay'), t('fx.recvIdr'), t('fx.payIdr'), t('fx.overdue')], v.rows.map((r) => [r.currency, r.count, r.receivable, r.payable, r.receivable_idr, r.payable_idr, r.overdue_idr]));
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<Letterhead class="mb-3 hidden border-b pb-3 print:flex" />
	<h1 class="text-2xl font-semibold">{t('fx.balancesTitle')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('fx.balanceHint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3 print:hidden">
		<label class="text-sm">{t('sl.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('fx.basis')}<select bind:value={basis} class="ml-1 rounded border px-2 py-1"><option value="">{t('fx.basisDoc')}</option><option value="latest">{t('fx.basisLatest')}</option></select></label>
		<button class="rounded border px-3 py-1 text-sm" onclick={csv}>CSV</button>
		<button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if q.error}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if v}
		{#if v.rates.length}
			<p class="mt-3 text-sm">{t('fx.ratesUsed')}: {#each v.rates as r, i (r.currency)}{i ? ' · ' : ''}<span class="font-mono">{r.currency} {Number(r.rate).toLocaleString('id-ID', { maximumFractionDigits: 2 })}</span> ({r.rate_date}, {te(`fx.src.${r.source}`)}){/each}</p>
		{/if}
		<table class="mt-4 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('fx.currency')}</th><th class="text-right">{t('txr.docs')}</th><th class="text-right">{t('fx.recv')}</th><th class="text-right">{t('fx.pay')}</th><th class="text-right">{t('fx.recvIdr')}</th><th class="text-right">{t('fx.payIdr')}</th><th class="text-right">{t('fx.overdue')}</th></tr></thead>
			<tbody>
				{#each v.rows as r (r.currency)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{r.currency}</td><td class={cell}>{r.count}</td><td class={cell}>{fmtMoney(r.receivable)}</td><td class={cell}>{fmtMoney(r.payable)}</td><td class={cell}>{fmtMoney(r.receivable_idr)}</td><td class={cell}>{fmtMoney(r.payable_idr)}</td><td class={cell}>{fmtMoney(r.overdue_idr)}</td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('fx.noBalance')}</td></tr>{/each}
			</tbody>
			<tfoot><tr class="border-t font-semibold"><td class="py-1" colspan="4">{t('sl.total')}</td><td class={cell}>{fmtMoney(v.total_receivable_idr)}</td><td class={cell}>{fmtMoney(v.total_payable_idr)}</td><td></td></tr></tfoot>
		</table>
		<h2 class="mt-6 font-medium">{t('fx.cash')}</h2>
		<table class="mt-2 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('rpt.account')}</th><th>{t('fx.currency')}</th><th class="text-right">{t('fx.amountForeign')}</th><th class="text-right">{t('fx.cashValue')}</th></tr></thead>
			<tbody>
				{#each v.cash as c (c.account_id)}
					<tr class="border-t"><td class="py-1">{c.code} {c.name}</td><td class="font-mono text-xs">{c.currency}</td><td class={cell}>{fmtMoney(c.foreign)}</td><td class={cell}>{fmtMoney(c.idr)}</td></tr>
				{:else}<tr><td colspan="4" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
			<tfoot><tr class="border-t font-semibold"><td class="py-1" colspan="3">{t('sl.total')}</td><td class={cell}>{fmtMoney(v.total_cash_idr)}</td></tr></tfoot>
		</table>
		<p class="mt-4 text-xs text-slate-500">{t(basis ? 'fx.latestNote' : 'fx.balanceNote')}</p>
	{/if}
</div>
