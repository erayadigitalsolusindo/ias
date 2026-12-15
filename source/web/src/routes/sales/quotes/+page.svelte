<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { goto } from '$app/navigation';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import WarehouseSelect from '#lib/WarehouseSelect.svelte';
	import SalesLines, { blankLine, linesPayload, type Line, type ItemOpt } from '#lib/SalesLines.svelte';

	type Q = { id: string; number: string; customer_name: string; date: string; valid_until: string | null; status: string; net: string; invoice_id: string | null };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['quotes', co.active], queryFn: () => api<{ quotes: Q[] }>('/api/sales/quotes') }));
	const cq = createQuery(() => ({ queryKey: ['partners', co.active, 'customer'], queryFn: () => api<{ partners: { id: string; name: string; active: boolean }[] }>('/api/partners?kind=customer') }));
	const iq = createQuery(() => ({ queryKey: ['items', co.active], queryFn: () => api<{ items: ItemOpt[] }>('/api/items') }));
	const customers = $derived((cq.data?.partners ?? []).filter((c) => c.active));
	const items = $derived(iq.data?.items ?? []);

	let error = $state(''), customer = $state(''), date = $state(todayISO()), valid = $state(''), withTax = $state(false), memo = $state('');
	let lines = $state<Line[]>([blankLine()]);
	async function run(fn: () => Promise<unknown>) {
		error = '';
		try { await fn(); await qc.invalidateQueries({ queryKey: ['quotes'] }); return true; } catch (x) { error = errKey(x); return false; }
	}
	const save = async (e: Event) => {
		e.preventDefault();
		if (await run(() => api('/api/sales/quotes', { customer_id: customer, date, valid_until: valid, with_tax: withTax, memo, lines: linesPayload(lines) }))) {
			lines = [blankLine()]; memo = '';
		}
	};
	const status = (id: string, s: string) => run(() => api(`/api/sales/quotes/${id}/status`, { status: s }));
	let wh = $state('');
	async function toInvoice(id: string) {
		error = '';
		try {
			const r = await api<{ id: string }>(`/api/sales/quotes/${id}/invoice`, { date: todayISO(), warehouse_id: wh || null });
			await qc.invalidateQueries({ queryKey: ['quotes'] });
			goto(`/sales/invoices/${r.id}`);
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('sl.quotesTitle')}</h1>
	<div class="mt-2 print:hidden"><WarehouseSelect bind:value={wh} /></div>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('jr.date')}</th><th>{t('sl.customer')}</th><th class="text-right">{t('sl.net')}</th><th>{t('sl.status')}</th><th></th></tr></thead>
		<tbody>
			{#each q.data?.quotes ?? [] as r (r.id)}
				<tr class="border-t">
					<td class="py-1 font-mono text-xs">{r.number}</td><td>{r.date}</td><td>{r.customer_name}</td><td class="text-right font-mono">{fmtMoney(r.net)}</td>
					<td>{t(`sl.qs.${r.status}` as Key)}</td>
					<td class="text-right whitespace-nowrap">
						{#if r.invoice_id}<a class="text-orange-700 hover:underline" href="/sales/invoices/{r.invoice_id}">{t('sl.openInvoice')}</a>
						{:else if can('sales.quotes', 'edit')}
							{#if r.status === 'draft'}<button class="text-orange-700 hover:underline" onclick={() => status(r.id, 'sent')}>{t('sl.markSent')}</button>{/if}
							{#if r.status === 'draft' || r.status === 'sent'}<button class="ml-2 text-orange-700 hover:underline" onclick={() => status(r.id, 'accepted')}>{t('sl.markAccepted')}</button><button class="ml-2 text-slate-600 hover:underline" onclick={() => status(r.id, 'rejected')}>{t('sl.markRejected')}</button>{/if}
							{#if r.status !== 'rejected' && can('sales.quotes', 'create')}<button class="ml-2 text-orange-700 hover:underline" onclick={() => toInvoice(r.id)}>{t('sl.toInvoice')}</button>{/if}
						{/if}
					</td>
				</tr>
			{:else}
				<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	{#if can('sales.quotes', 'create')}
		<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
			<div class="flex flex-wrap items-end gap-3">
				<label class="text-sm">{t('sl.customer')}<select bind:value={customer} required class="mt-1 block w-56 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each customers as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></label>
				<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('sl.validUntil')}<input type="date" bind:value={valid} class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={withTax} />{t('sl.withTax')}</label>
				<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-64 rounded border px-2 py-1" /></label>
			</div>
			<SalesLines bind:lines {items} />
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.add')}</button>
		</form>
	{/if}
</div>
