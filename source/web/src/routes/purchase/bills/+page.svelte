<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { goto } from '$app/navigation';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import WarehouseSelect from '#lib/WarehouseSelect.svelte';
	import SalesLines, { blankLine, linesPayload, type Line, type ItemOpt } from '#lib/SalesLines.svelte';

	type I = { id: string; kind: string; number: string; supplier_name: string; date: string; due_date: string; total: string; outstanding: string; currency: string; total_foreign: string };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['bills', co.active], queryFn: () => api<{ bills: I[] }>('/api/purchase/bills') }));
	const cq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], queryFn: () => api<{ partners: { id: string; name: string; active: boolean }[] }>('/api/partners?kind=supplier') }));
	const iq = createQuery(() => ({ queryKey: ['items', co.active], queryFn: () => api<{ items: ItemOpt[] }>('/api/items') }));
	const suppliers = $derived((cq.data?.partners ?? []).filter((c) => c.active));
	const items = $derived(iq.data?.items ?? []);
	const taxOn = $derived(co.list.find((c) => c.id === co.active)?.is_pkp ?? false);
	const fq = createQuery(() => ({ queryKey: ['fx-cur', co.active], queryFn: () => api<{ currencies: { code: string; name: string; active: boolean }[] }>('/api/fx/currencies') }));
	const currencies = $derived((fq.data?.currencies ?? []).filter((c) => c.active));

	let error = $state(''), supplier = $state(''), date = $state(todayISO()), due = $state(''), withTax = $state(false), nonCred = $state(false), ref = $state(''), memo = $state(''), wh = $state('');
	let cur = $state('IDR'), fxRate = $state(''), fxNote = $state('');
	let lines = $state<Line[]>([blankLine()]);
	async function save(e: Event) {
		e.preventDefault();
		error = '';
		try {
			const r = await api<{ id: string }>('/api/purchase/bills', { supplier_id: supplier, date, due_date: due, with_tax: withTax, non_creditable: nonCred, supplier_ref: ref, memo, warehouse_id: wh || null, currency: cur, fx_rate: cur === 'IDR' ? '' : fxRate, fx_note: fxNote, lines: linesPayload(lines) });
			await qc.invalidateQueries({ queryKey: ['bills'] });
			goto(`/purchase/bills/${r.id}`);
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('pu.billsTitle')}</h1>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('jr.date')}</th><th>{t('pu.supplier')}</th><th>{t('sl.dueDate')}</th><th class="text-right">{t('sl.total')}</th><th class="text-right">{t('pu.outstanding')}</th></tr></thead>
		<tbody>
			{#each q.data?.bills ?? [] as r (r.id)}
				<tr class="border-t">
					<td class="py-1 font-mono text-xs"><a class="text-orange-700 hover:underline" href="/purchase/bills/{r.id}">{r.number}</a>{#if r.kind === 'debit_note'} <span class="text-xs text-slate-500">({t('pu.debitNote')})</span>{/if}</td>
					<td>{r.date}</td><td>{r.supplier_name}</td><td>{r.due_date}</td><td class="text-right font-mono">{fmtMoney(r.total)}{#if r.currency !== 'IDR'}<span class="ml-1 text-xs text-slate-500">{r.currency} {fmtMoney(r.total_foreign)}</span>{/if}</td>
					<td class="text-right font-mono">{r.kind === 'bill' ? fmtMoney(r.outstanding) : '—'}</td>
				</tr>
			{:else}
				<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	{#if can('purchase.bills', 'create')}
		<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
			<div class="flex flex-wrap items-end gap-3">
				<label class="text-sm">{t('pu.supplier')}<select bind:value={supplier} required class="mt-1 block w-56 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each suppliers as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></label>
				<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('sl.dueDate')}<input type="date" bind:value={due} class="mt-1 block rounded border px-2 py-1" /></label>
				{#if taxOn}<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={withTax} />{t('sl.withTax')}</label>{#if withTax}<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={nonCred} />{t('pu.nonCreditable')}</label>{/if}{/if}
				<label class="text-sm">{t('pu.supplierRef')}<input bind:value={ref} maxlength="100" class="mt-1 block w-40 rounded border px-2 py-1" /></label>
				<WarehouseSelect bind:value={wh} />
				<label class="text-sm">{t('fx.currency')}<select bind:value={cur} class="mt-1 block rounded border px-2 py-1"><option value="IDR">IDR</option>{#each currencies.filter((c) => c.code !== 'IDR') as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select></label>
				{#if cur !== 'IDR'}
					<label class="text-sm">{t('fx.rate')}<input bind:value={fxRate} inputmode="decimal" class="mt-1 block w-40 rounded border px-2 py-1 text-right font-mono" /></label>
					<label class="text-sm">{t('fx.note')}<input bind:value={fxNote} maxlength="300" class="mt-1 block w-52 rounded border px-2 py-1" /></label>
				{/if}
				<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-64 rounded border px-2 py-1" /></label>
			</div>
			{#if cur !== 'IDR'}<p class="text-xs text-slate-500">{t('fx.rateHint')}</p>{/if}
			<SalesLines bind:lines {items} mode="purchase" />
			<p class="text-xs text-slate-500">{t('pu.postsNow')}</p>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pu.createBill')}</button>
		</form>
	{/if}
</div>
