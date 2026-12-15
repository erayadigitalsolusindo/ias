<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { page } from '$app/state';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { printPage } from '#lib/export.ts';
	import WarehouseSelect from '#lib/WarehouseSelect.svelte';
	import SalesLines, { blankLine, linesPayload, type Line, type ItemOpt } from '#lib/SalesLines.svelte';

	type L = { description: string; qty: number; price: string; discount_pct: number; net: string };
	type Snap = { code: string; rate: string; base_num: number; base_den: number; valid_from: string; verification: string };
	type I = { id: string; supplier_ref: string; tax_creditable: boolean; supplier_id: string; kind: string; number: string; supplier_name: string; date: string; due_date: string; memo: string; net: string; tax: string; total: string; outstanding: string; tax_snapshot: Snap | null; lines: L[] };
	const qc = useQueryClient();
	const id = $derived(page.params.id);
	const q = createQuery(() => ({ queryKey: ['bill', co.active, id], queryFn: () => api<I>(`/api/purchase/bills/${id}`) }));
	const iq = createQuery(() => ({ queryKey: ['items', co.active], queryFn: () => api<{ items: ItemOpt[] }>('/api/items') }));
	const inv = $derived(q.data);
	const items = $derived(iq.data?.items ?? []);

	type Cap = { capitalizable: string };
	const cap = createQuery(() => ({ queryKey: ['asset-bill-cap', co.active, id], queryFn: () => api<Cap>(`/api/assets/from-bill/${id}`), enabled: inv?.kind === 'bill' }));
	let aName = $state(''), aCat = $state(''), aCost = $state(''), aSalv = $state('0'), aLife = $state(60), aMethod = $state('straight_line'), aRate = $state('25'), aInfo = $state('');
	async function capitalize(e: Event) {
		e.preventDefault();
		error = ''; aInfo = '';
		try {
			await api(`/api/assets/from-bill/${id}`, { name: aName, category: aCat, cost: aCost, salvage: aSalv || '0', life_months: Number(aLife), method: aMethod,
				rate_bp: aMethod === 'declining_balance' ? Math.round(Number(aRate) * 100) : 0, acquired_on: inv!.date }, 'POST');
			aName = ''; aCost = ''; aInfo = t('as.fromBillDone');
			await qc.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith('asset') });
		} catch (x) { error = errKey(x); }
	}

	let error = $state(''), cnLines = $state<Line[]>([blankLine()]), cnDate = $state(todayISO()), cnMemo = $state(''), wh = $state('');
	async function creditNote(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api('/api/purchase/debit-notes', { supplier_id: inv!.supplier_id, ref_bill_id: inv!.id, date: cnDate, with_tax: !!inv!.tax_snapshot, memo: cnMemo, warehouse_id: wh || null, lines: linesPayload(cnLines) });
			cnLines = [blankLine()]; cnMemo = '';
			await qc.invalidateQueries({ queryKey: ['bill'] });
			await qc.invalidateQueries({ queryKey: ['bills'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-3xl p-8">
	{#if q.isError}<p class="text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if inv}
		<div class="flex items-center justify-between print:hidden">
			<a class="text-sm text-orange-700 hover:underline" href="/purchase/bills">← {t('pu.billsTitle')}</a>
			<span><button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button></span>
		</div>
		{#if error}<p class="mt-2 text-sm text-red-600 print:hidden">{te(error)}</p>{/if}
		<h1 class="mt-2 text-2xl font-semibold">{inv.kind === 'debit_note' ? t('pu.debitNote') : t('pu.bill')} {inv.number}</h1>
		<p class="text-sm text-slate-600">{co.list.find((c) => c.id === co.active)?.name} · {inv.supplier_name} · {inv.date}{#if inv.kind === 'bill'} · {t('sl.dueDate')} {inv.due_date}{/if}{#if inv.supplier_ref} · {t('pu.supplierRef')} {inv.supplier_ref}{/if}</p>
		{#if inv.memo}<p class="text-sm">{inv.memo}</p>{/if}
		{#if inv.tax_snapshot?.verification === 'needs_review'}
			<p class="mt-3 rounded border border-amber-400 bg-amber-50 p-2 text-sm text-amber-800">{t('pu.taxNeedsReview')}</p>
		{/if}
		<table class="mt-4 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('sl.desc')}</th><th class="text-right">{t('sl.qty')}</th><th class="text-right">{t('sl.price')}</th><th class="text-right">{t('sl.disc')}</th><th class="text-right">{t('sl.net')}</th></tr></thead>
			<tbody>
				{#each inv.lines as l, i (i)}
					<tr class="border-t"><td class="py-1">{l.description}</td><td class="text-right">{l.qty}</td><td class="text-right font-mono">{fmtMoney(l.price)}</td><td class="text-right">{l.discount_pct}%</td><td class="text-right font-mono">{fmtMoney(l.net)}</td></tr>
				{/each}
			</tbody>
			<tfoot class="border-t font-mono">
				<tr><td colspan="4" class="py-1 text-right">{t('sl.subtotal')}</td><td class="text-right">{fmtMoney(inv.net)}</td></tr>
				{#if inv.tax_snapshot}<tr><td colspan="4" class="text-right">{t('pu.ppn')} {Number(inv.tax_snapshot.rate)}% × {inv.tax_snapshot.base_num}/{inv.tax_snapshot.base_den} <span class="text-xs text-slate-500">({inv.tax_snapshot.code} {inv.tax_snapshot.valid_from}; {inv.tax_creditable ? t('pu.creditable') : t('pu.nonCreditable')})</span></td><td class="text-right">{fmtMoney(inv.tax)}</td></tr>{/if}
				<tr class="font-semibold"><td colspan="4" class="text-right">{t('sl.total')}</td><td class="text-right">{fmtMoney(inv.total)}</td></tr>
				{#if inv.kind === 'bill'}<tr><td colspan="4" class="text-right">{t('pu.outstanding')}</td><td class="text-right">{fmtMoney(inv.outstanding)}</td></tr>{/if}
			</tfoot>
		</table>
		{#if inv.kind === 'bill' && can('purchase.bills', 'create') && inv.outstanding !== '0.00'}
			<form class="mt-6 space-y-3 rounded border bg-white p-4 print:hidden" onsubmit={creditNote}>
				<h2 class="font-medium">{t('pu.newDebitNote')}</h2>
				<div class="flex gap-3">
					<label class="text-sm">{t('jr.date')}<input type="date" bind:value={cnDate} required class="mt-1 block rounded border px-2 py-1" /></label>
					<WarehouseSelect bind:value={wh} />
					<label class="text-sm">{t('sl.memo')}<input bind:value={cnMemo} maxlength="500" class="mt-1 block w-64 rounded border px-2 py-1" /></label>
				</div>
				<SalesLines bind:lines={cnLines} {items} mode="purchase" />
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pu.createDebitNote')}</button>
			</form>
		{/if}
		{#if inv.kind === 'bill' && can('purchase.bills', 'create') && cap.data && cap.data.capitalizable !== '0.00'}
			<form class="mt-6 space-y-3 rounded border bg-white p-4 print:hidden" onsubmit={capitalize}>
				<h2 class="font-medium">{t('as.fromBill')}</h2>
				<p class="text-xs text-slate-500">{t('as.fromBillCap')}: <span class="font-mono">{fmtMoney(cap.data.capitalizable)}</span></p>
				<div class="flex flex-wrap items-end gap-3">
					<label class="text-sm">{t('as.name')}<input bind:value={aName} required maxlength="200" class="mt-1 block w-48 rounded border px-2 py-1" /></label>
					<label class="text-sm">{t('as.category')}<input bind:value={aCat} maxlength="100" class="mt-1 block w-32 rounded border px-2 py-1" /></label>
					<label class="text-sm">{t('as.cost')}<input bind:value={aCost} required inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
					<label class="text-sm">{t('as.salvage')}<input bind:value={aSalv} inputmode="decimal" class="mt-1 block w-28 rounded border px-2 py-1 text-right font-mono" /></label>
					<label class="text-sm">{t('as.life')}<input type="number" min="1" max="600" bind:value={aLife} required class="mt-1 block w-24 rounded border px-2 py-1" /></label>
					<label class="text-sm">{t('as.method')}<select bind:value={aMethod} class="mt-1 block rounded border px-2 py-1"><option value="straight_line">{t('as.straight')}</option><option value="declining_balance">{t('as.declining')}</option></select></label>
					{#if aMethod === 'declining_balance'}<label class="text-sm">{t('as.rate')}<input bind:value={aRate} inputmode="decimal" class="mt-1 block w-20 rounded border px-2 py-1 text-right" /></label>{/if}
					<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('as.fromBill')}</button>
				</div>
				{#if aInfo}<p class="text-sm text-green-700">{aInfo} <a class="text-orange-700 hover:underline" href="/purchase/assets">{t('as.title')}</a></p>{/if}
			</form>
		{/if}
	{/if}
</div>
