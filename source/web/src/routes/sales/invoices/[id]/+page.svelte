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
	import Letterhead from '#lib/Letterhead.svelte';
	import { letterheadQuery, png } from '#lib/letterhead.ts';
	import WarehouseSelect from '#lib/WarehouseSelect.svelte';
	import SalesLines, { blankLine, linesPayload, type Line } from '#lib/SalesLines.svelte';

	type L = { description: string; qty: number; price: string; discount_pct: number; net: string };
	type Snap = { code: string; rate: string; base_num: number; base_den: number; valid_from: string; verification: string };
	type I = { id: string; customer_id: string; kind: string; number: string; customer_name: string; date: string; due_date: string; memo: string; net: string; tax: string; total: string; outstanding: string; tax_snapshot: Snap | null; lines: L[] };
	const qc = useQueryClient();
	const id = $derived(page.params.id);
	const q = createQuery(() => ({ queryKey: ['invoice', co.active, id], queryFn: () => api<I>(`/api/sales/invoices/${id}`) }));
	const inv = $derived(q.data);
	const lh = letterheadQuery();
	const company = $derived(co.list.find((c) => c.id === co.active)?.name);

	let error = $state(''), cnLines = $state<Line[]>([blankLine()]), cnDate = $state(todayISO()), cnMemo = $state(''), wh = $state('');
	let sent = $state('');
	async function email() {
		const to = prompt(t('sl.emailTo'), '');
		if (to === null) return;
		error = ''; sent = '';
		try { await api(`/api/sales/invoices/${inv!.id}/email`, { to }); sent = t('sl.emailSent'); } catch (x) { error = errKey(x); }
	}
	async function creditNote(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api('/api/sales/credit-notes', { customer_id: inv!.customer_id, ref_invoice_id: inv!.id, date: cnDate, with_tax: !!inv!.tax_snapshot, memo: cnMemo, warehouse_id: wh || null, lines: linesPayload(cnLines) });
			cnLines = [blankLine()]; cnMemo = '';
			await qc.invalidateQueries({ queryKey: ['invoice'] });
			await qc.invalidateQueries({ queryKey: ['invoices'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-3xl p-8">
	{#if q.isError}<p class="text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if inv}
		<div class="flex items-center justify-between print:hidden">
			<a class="text-sm text-orange-700 hover:underline" href="/sales/invoices">← {t('sl.invoicesTitle')}</a>
			<span>{#if can('sales.invoices', 'edit')}<button class="mr-2 rounded border px-3 py-1 text-sm" onclick={email}>{t('sl.email')}</button>{/if}<button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button></span>
		</div>
		{#if error}<p class="mt-2 text-sm text-red-600 print:hidden">{te(error)}</p>{/if}
		{#if sent}<p class="mt-2 text-sm text-green-700 print:hidden">{sent}</p>{/if}
		<Letterhead class="mt-3 border-b-2 border-slate-700 pb-3" />
		<h1 class="mt-3 text-2xl font-semibold">{inv.kind === 'credit_note' ? t('sl.creditNote') : t('sl.invoice')} {inv.number}</h1>
		<p class="text-sm text-slate-600">{inv.customer_name} · {inv.date}{#if inv.kind === 'invoice'} · {t('sl.dueDate')} {inv.due_date}{/if}</p>
		{#if inv.memo}<p class="text-sm">{inv.memo}</p>{/if}
		{#if inv.tax_snapshot?.verification === 'needs_review'}
			<p class="mt-3 rounded border border-amber-400 bg-amber-50 p-2 text-sm text-amber-800 print:hidden">{t('sl.taxNeedsReview')}</p>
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
				{#if inv.tax_snapshot}<tr><td colspan="4" class="text-right">{t('sl.ppn')} {Number(inv.tax_snapshot.rate)}% × {inv.tax_snapshot.base_num}/{inv.tax_snapshot.base_den} <span class="text-xs text-slate-500">({inv.tax_snapshot.code} {inv.tax_snapshot.valid_from})</span></td><td class="text-right">{fmtMoney(inv.tax)}</td></tr>{/if}
				<tr class="font-semibold"><td colspan="4" class="text-right">{t('sl.total')}</td><td class="text-right">{fmtMoney(inv.total)}</td></tr>
				{#if inv.kind === 'invoice'}<tr><td colspan="4" class="text-right">{t('sl.outstanding')}</td><td class="text-right">{fmtMoney(inv.outstanding)}</td></tr>{/if}
			</tfoot>
		</table>
		{#if lh.data?.signer_name || lh.data?.signature}
			<div class="ml-auto mt-8 w-56 break-inside-avoid text-center text-sm">
				<p>{company}</p>
				<div class="flex h-20 items-center justify-center">{#if lh.data.signature}<img src={png(lh.data.signature)} alt={t('lh.signature')} class="logo max-h-full max-w-full" />{/if}</div>
				<p class="border-t border-slate-500 pt-1 font-semibold">{lh.data.signer_name}</p>
				<p class="text-xs text-slate-600">{lh.data.signer_title}</p>
			</div>
		{/if}
		{#if inv.kind === 'invoice' && can('sales.invoices', 'create') && inv.outstanding !== '0.00'}
			<form class="mt-6 space-y-3 rounded border bg-white p-4 print:hidden" onsubmit={creditNote}>
				<h2 class="font-medium">{t('sl.newCreditNote')}</h2>
				<div class="flex gap-3">
					<label class="text-sm">{t('jr.date')}<input type="date" bind:value={cnDate} required class="mt-1 block rounded border px-2 py-1" /></label>
					<WarehouseSelect bind:value={wh} />
					<label class="text-sm">{t('sl.memo')}<input bind:value={cnMemo} maxlength="500" class="mt-1 block w-64 rounded border px-2 py-1" /></label>
				</div>
				<SalesLines bind:lines={cnLines} mode="sale" />
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('sl.createCreditNote')}</button>
			</form>
		{/if}
	{/if}
</div>
