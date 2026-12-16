<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { paged } from '#lib/paged.svelte.ts';
	import More from '#lib/More.svelte';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type R = { partner_id: string; name: string; stock_qty: number; stock_value: string; sold_qty: number; revenue: string; share: string; commission: string; settled: string; payable: string };
	type P = { id: string; number: string; date: string; partner: string; amount: string; memo: string };
	const qc = useQueryClient();
	let asOf = $state(todayISO());
	const rq = createQuery(() => ({ queryKey: ['r-consign', co.active, asOf], queryFn: () => api<{ rows: R[] }>(`/api/reports/consignment?as_of=${asOf}`) }));
	const pq = paged<P>(() => ({ key: ['consign-payments', co.active], path: '/api/stock/consign-payments', field: 'payments', limit: 500 }));
	const cq = createQuery(() => ({ queryKey: ['cash-accounts', co.active], queryFn: () => api<{ accounts: { id: string; code: string; name: string }[] }>('/api/banking/accounts') }));
	let partner = $state(''), cash = $state(''), amount = $state(''), date = $state(todayISO()), memo = $state(''), error = $state('');
	const n = (x: number) => x.toLocaleString('id-ID', { maximumFractionDigits: 4 });
	const cell = 'text-right font-mono';
	async function pay(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api('/api/stock/consign-payments', { date, partner_id: partner, cash_account_id: cash, amount, memo });
			amount = memo = '';
			await qc.invalidateQueries({ queryKey: ['r-consign'] });
			await qc.invalidateQueries({ queryKey: ['consign-payments'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('inv.consignment')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('inv.consignmentHint')}</p>
	<label class="mt-3 block text-sm">{t('sl.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>
	{#if rq.error}<p class="mt-3 text-sm text-red-600">{te(errKey(rq.error))}</p>{/if}
	<table class="mt-4 w-full text-sm">
		<thead><tr class="text-left text-slate-500"><th>{t('inv.owner')}</th><th class="text-right">{t('inv.stockQty')}</th><th class="text-right">{t('inv.stockValueOwner')}</th><th class="text-right">{t('inv.soldQty')}</th><th class="text-right">{t('inv.revenue')}</th><th class="text-right">{t('inv.ownerShare')}</th><th class="text-right">{t('inv.commission')}</th><th class="text-right">{t('inv.settled')}</th><th class="text-right">{t('inv.payable')}</th></tr></thead>
		<tbody>
			{#each rq.data?.rows ?? [] as r (r.partner_id)}
				<tr class="border-t"><td class="py-1">{r.name}</td><td class={cell}>{n(r.stock_qty)}</td><td class={cell}>{fmtMoney(r.stock_value)}</td><td class={cell}>{n(r.sold_qty)}</td><td class={cell}>{fmtMoney(r.revenue)}</td><td class={cell}>{fmtMoney(r.share)}</td><td class={cell}>{fmtMoney(r.commission)}</td><td class={cell}>{fmtMoney(r.settled)}</td><td class={cell}>{fmtMoney(r.payable)}</td></tr>
			{:else}<tr><td colspan="9" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
		</tbody>
	</table>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if can('purchase.stock', 'create')}
		<form class="mt-6 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={pay}>
			<label class="text-sm">{t('inv.owner')}<select bind:value={partner} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each rq.data?.rows ?? [] as r (r.partner_id)}<option value={r.partner_id}>{r.name}</option>{/each}</select></label>
			<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('inv.cashAccount')}<select bind:value={cash} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={cq.data?.accounts ?? []} /></select></label>
			<label class="text-sm">{t('inv.amount')}<input bind:value={amount} inputmode="decimal" required class="mt-1 block w-32 rounded border px-2 py-1 text-right" /></label>
			<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('inv.paySettlement')}</button>
		</form>
	{/if}
	<h2 class="mt-6 font-medium">{t('inv.settlements')}</h2>
	<table class="mt-2 w-full text-sm"><tbody>
		{#each pq.rows as p (p.id)}<tr class="border-t"><td class="py-1 font-mono text-xs">{p.number}</td><td>{p.date}</td><td>{p.partner}</td><td>{p.memo}</td><td class={cell}>{fmtMoney(p.amount)}</td></tr>
		{:else}<tr><td class="py-2 text-slate-500">{t('mst.none')}</td></tr>{/each}
	</tbody></table>
	<More q={pq} />
</div>
