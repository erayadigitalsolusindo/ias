<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Ag = { customer_id: string; customer_name: string; current: string; d1_30: string; d31_60: string; d61_90: string; over90: string; total: string };
	type Card = { customer_name: string; opening: string; closing: string; entries: { date: string; ref: string; kind: string; debit: string; credit: string; balance: string }[] };
	type Sales = { rows: { date: string; number: string; kind: string; customer_name: string; net: string; tax: string; total: string }[]; net: string; tax: string; total: string; by_customer: { customer_name: string; net: string; tax: string; total: string }[] };

	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	let view = $state<'aging' | 'card' | 'report'>('aging'), asOf = $state(todayISO()), from = $state(start), to = $state(todayISO()), supplier = $state('');
	const cq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], queryFn: () => api<{ partners: { id: string; name: string }[] }>('/api/partners?kind=supplier') }));
	const aging = createQuery(() => ({ queryKey: ['r-aging', co.active, asOf], enabled: view === 'aging', queryFn: () => api<{ rows: Ag[]; totals: Ag }>(`/api/reports/payables-aging?as_of=${asOf}`) }));
	const card = createQuery(() => ({ queryKey: ['r-card', co.active, supplier, from, to], enabled: view === 'card' && !!supplier, queryFn: () => api<Card>(`/api/reports/payables-card?supplier_id=${supplier}&from=${from}&to=${to}`) }));
	const sales = createQuery(() => ({ queryKey: ['r-purchases', co.active, from, to], enabled: view === 'report', queryFn: () => api<Sales>(`/api/reports/purchases?from=${from}&to=${to}`) }));
	const err = $derived((view === 'aging' ? aging : view === 'card' ? card : sales).error);
	const ag = $derived(aging.data), cd = $derived(card.data), sl = $derived(sales.data);

	const kindName = (e: { kind: string }) => t(e.kind === 'bill' ? 'pu.bill' : e.kind === 'debit_note' ? 'pu.debitNote' : 'nav.purchasePayments');
	function csv() {
		if (view === 'aging' && ag) downloadCsv(`umur-hutang-${asOf}.csv`, [t('pu.supplier'), t('sl.notDue'), '1-30', '31-60', '61-90', '>90', t('sl.total')], [...ag.rows, ag.totals].map((r) => [r.customer_name || t('sl.total'), r.current, r.d1_30, r.d31_60, r.d61_90, r.over90, r.total]));
		if (view === 'card' && cd) downloadCsv(`kartu-hutang.csv`, [t('jr.date'), t('sl.ref'), t('sl.kind'), t('sl.debit'), t('sl.credit'), t('sl.balance')], cd.entries.map((e) => [e.date, e.ref, kindName(e), e.debit, e.credit, e.balance]));
		if (view === 'report' && sl) downloadCsv(`pembelian-${from}-${to}.csv`, [t('jr.date'), t('sl.number'), t('sl.kind'), t('pu.supplier'), 'DPP', t('sl.ppn'), t('sl.total')], sl.rows.map((r) => [r.date, r.number, kindName(r), r.customer_name, r.net, r.tax, r.total]));
	}
	const cell = 'text-right font-mono';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.payables')}</h1>
	<div class="mt-4 flex flex-wrap items-end gap-3 print:hidden">
		<select bind:value={view} class="rounded border px-2 py-1 text-sm"><option value="aging">{t('pu.aging')}</option><option value="card">{t('pu.card')}</option><option value="report">{t('pu.purchaseReport')}</option></select>
		{#if view === 'aging'}<label class="text-sm">{t('sl.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>{:else}
			<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>{/if}
		{#if view === 'card'}<select bind:value={supplier} class="rounded border px-2 py-1 text-sm"><option value="">{t('pu.supplier')}…</option>{#each cq.data?.partners ?? [] as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select>{/if}
		<button class="rounded border px-3 py-1 text-sm" onclick={csv}>CSV</button><button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if err}<p class="mt-3 text-sm text-red-600">{te(errKey(err))}</p>{/if}
	{#if view === 'aging' && ag}
		<table class="mt-4 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('pu.supplier')}</th><th class="text-right">{t('sl.notDue')}</th><th class="text-right">1–30</th><th class="text-right">31–60</th><th class="text-right">61–90</th><th class="text-right">&gt;90</th><th class="text-right">{t('sl.total')}</th></tr></thead>
			<tbody>
				{#each ag.rows as r (r.customer_id)}<tr class="border-t"><td class="py-1">{r.customer_name}</td><td class={cell}>{fmtMoney(r.current)}</td><td class={cell}>{fmtMoney(r.d1_30)}</td><td class={cell}>{fmtMoney(r.d31_60)}</td><td class={cell}>{fmtMoney(r.d61_90)}</td><td class={cell}>{fmtMoney(r.over90)}</td><td class={cell}>{fmtMoney(r.total)}</td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
			<tfoot><tr class="border-t font-semibold"><td class="py-1">{t('sl.total')}</td><td class={cell}>{fmtMoney(ag.totals.current)}</td><td class={cell}>{fmtMoney(ag.totals.d1_30)}</td><td class={cell}>{fmtMoney(ag.totals.d31_60)}</td><td class={cell}>{fmtMoney(ag.totals.d61_90)}</td><td class={cell}>{fmtMoney(ag.totals.over90)}</td><td class={cell}>{fmtMoney(ag.totals.total)}</td></tr></tfoot>
		</table>
	{:else if view === 'card' && cd}
		<h2 class="mt-4 font-medium">{cd.customer_name}</h2>
		<table class="mt-2 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('jr.date')}</th><th>{t('sl.ref')}</th><th class="text-right">{t('sl.debit')}</th><th class="text-right">{t('sl.credit')}</th><th class="text-right">{t('sl.balance')}</th></tr></thead>
			<tbody>
				<tr class="border-t"><td colspan="4" class="py-1">{t('sl.opening')}</td><td class={cell}>{fmtMoney(cd.opening)}</td></tr>
				{#each cd.entries as e, i (i)}<tr class="border-t"><td class="py-1">{e.date}</td><td class="font-mono text-xs">{e.ref}</td><td class={cell}>{e.debit !== '0.00' ? fmtMoney(e.debit) : ''}</td><td class={cell}>{e.credit !== '0.00' ? fmtMoney(e.credit) : ''}</td><td class={cell}>{fmtMoney(e.balance)}</td></tr>{/each}
			</tbody>
			<tfoot><tr class="border-t font-semibold"><td colspan="4" class="py-1">{t('sl.closing')}</td><td class={cell}>{fmtMoney(cd.closing)}</td></tr></tfoot>
		</table>
	{:else if view === 'report' && sl}
		<table class="mt-4 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('jr.date')}</th><th>{t('sl.number')}</th><th>{t('pu.supplier')}</th><th class="text-right">{t('sl.subtotal')}</th><th class="text-right">{t('pu.ppn')}</th><th class="text-right">{t('sl.total')}</th></tr></thead>
			<tbody>
				{#each sl.rows as r (r.number)}<tr class="border-t"><td class="py-1">{r.date}</td><td class="font-mono text-xs">{r.number}</td><td>{r.customer_name}</td><td class={cell}>{fmtMoney(r.net)}</td><td class={cell}>{fmtMoney(r.tax)}</td><td class={cell}>{fmtMoney(r.total)}</td></tr>
				{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
			<tfoot>
				{#each sl.by_customer as c (c.customer_name)}<tr class="border-t text-slate-600"><td colspan="3" class="py-1">{c.customer_name}</td><td class={cell}>{fmtMoney(c.net)}</td><td class={cell}>{fmtMoney(c.tax)}</td><td class={cell}>{fmtMoney(c.total)}</td></tr>{/each}
				<tr class="border-t font-semibold"><td colspan="3" class="py-1">{t('sl.total')}</td><td class={cell}>{fmtMoney(sl.net)}</td><td class={cell}>{fmtMoney(sl.tax)}</td><td class={cell}>{fmtMoney(sl.total)}</td></tr>
			</tfoot>
		</table>
	{/if}
</div>
