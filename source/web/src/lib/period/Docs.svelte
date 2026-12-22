<script lang="ts">
	// Langkah review: dokumen satu periode dalam tab, masing-masing dengan nomor jurnalnya.
	import { createQuery } from '@tanstack/svelte-query';
	import More from '#lib/More.svelte';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { paged } from '#lib/paged.svelte.ts';
	import type { Period } from './types.ts';

	type Doc = { id: string; date: string; number: string; partner: string; memo: string; amount: string; journal_id: string; journal_number: string };
	type Aging = { rows: { customer_id: string; customer_name: string; current: string; total: string }[]; totals: { current: string; total: string } };
	let { period, side }: { period: Period; side: 'revenue' | 'spending' } = $props();

	const TABS: Record<typeof side, [string, Key][]> = {
		revenue: [['invoices', 'nav.salesInvoices'], ['receipts', 'nav.salesReceipts'], ['receivables', 'pc.receivables'], ['revenue_journals', 'pc.revenueJournals']],
		spending: [['bills', 'nav.purchaseBills'], ['payments', 'nav.purchasePayments'], ['expenses', 'nav.purchaseExpenses'], ['payables', 'pc.payables'], ['other_journals', 'pc.otherJournals']]
	};
	const tabs = $derived(TABS[side]);
	let picked = $state('');
	const tab = $derived(tabs.some(([k]) => k === picked) ? picked : tabs[0][0]);
	const aged = $derived(tab === 'receivables' || tab === 'payables');
	const list = paged<Doc>(() => ({ key: ['period', period.id, 'docs', co.active], path: `/api/periods/${period.id}/docs?kind=${tab}`, field: 'docs', enabled: !aged }));
	const aging = createQuery(() => ({ queryKey: ['period', period.id, 'aging', co.active, tab], enabled: aged, queryFn: () => api<Aging>(`/api/reports/${tab}-aging?as_of=${period.end_date}`) }));
	const err = $derived(aged ? aging.error : list.error);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const href = (d: Doc) => (tab === 'invoices' ? `/sales/invoices/${d.id}` : tab === 'bills' ? `/purchase/bills/${d.id}` : `/journals/${d.journal_id}`);
</script>

<div class="flex flex-wrap gap-1 border-b border-slate-200" role="tablist">
	{#each tabs as [k, label] (k)}
		<button type="button" role="tab" aria-selected={tab === k} data-noicon class="-mb-px border-b-2 px-3 py-2 text-sm font-medium {tab === k ? 'border-orange-600 text-orange-700' : 'border-transparent text-slate-500 hover:text-slate-800'}" onclick={() => (picked = k)}>{t(label)}</button>
	{/each}
</div>
{#if err}<p class="mt-3 text-sm text-red-600" role="alert">{te(errKey(err))}</p>{/if}
{#if aged}
	{#if aging.data}
		<table class="mt-3 w-full bg-white text-sm" data-nofilter>
			<thead><tr class="text-left text-slate-500"><th class="px-2 py-2">{t(side === 'revenue' ? 'sl.customer' : 'pu.supplier')}</th><th class="px-2 text-right">{t('sl.notDue')}</th><th class="px-2 text-right">{t('pc.overdue')}</th><th class="px-2 text-right">{t('jr.total')}</th></tr></thead>
			<tbody>
				{#each aging.data.rows as r (r.customer_id)}<tr class="border-t"><td class="px-2 py-1.5">{r.customer_name}</td><td class="px-2 text-right tabular-nums">{fmtMoney(r.current, loc)}</td><td class="px-2 text-right tabular-nums">{fmtMoney((+r.total - +r.current).toFixed(2), loc)}</td><td class="px-2 text-right tabular-nums">{fmtMoney(r.total, loc)}</td></tr>
				{:else}<tr><td colspan="4" class="p-3 text-slate-500">{t('rpt.empty')}</td></tr>{/each}
			</tbody>
			{#if aging.data.rows.length}<tfoot><tr class="border-t-2 font-semibold"><td class="px-2 py-1.5" colspan="3">{t('jr.total')}</td><td class="px-2 text-right tabular-nums">{fmtMoney(aging.data.totals.total, loc)}</td></tr></tfoot>{/if}
		</table>
	{/if}
{:else}
	<input type="search" bind:value={list.search} data-nofl placeholder={t('jr.search')} aria-label={t('jr.search')} class="mt-3 h-9 w-full max-w-sm rounded border px-3 text-sm" />
	<table class="mt-2 w-full bg-white text-sm" data-nofilter>
		<thead><tr class="text-left text-slate-500"><th class="px-2 py-2">{t('jr.date')}</th><th class="px-2">{t('jr.number')}</th><th class="px-2">{t('jr.memo')}</th><th class="px-2 text-right">{t('jr.total')}</th><th class="px-2">{t('pc.journal')}</th></tr></thead>
		<tbody>
			{#each list.rows as d (d.id)}
				<tr class="border-t">
					<td class="whitespace-nowrap px-2 py-1.5">{d.date}</td>
					<td class="whitespace-nowrap px-2 font-mono text-xs"><a class="text-orange-700 hover:underline" href={href(d)}>{d.number || '—'}</a></td>
					<td class="px-2">{[d.partner, d.memo].filter(Boolean).join(' · ')}</td>
					<td class="px-2 text-right tabular-nums">{fmtMoney(d.amount, loc)}</td>
					<td class="whitespace-nowrap px-2">{#if d.journal_number}<span class="font-mono text-xs text-green-700">{d.journal_number}</span>{:else}<span class="rounded bg-amber-100 px-2 py-0.5 text-xs text-amber-800">{t('jr.draft')}</span>{/if}</td>
				</tr>
			{:else}<tr><td colspan="5" class="p-3 text-slate-500">{t('rpt.empty')}</td></tr>{/each}
		</tbody>
	</table>
	<More q={list} />
{/if}
