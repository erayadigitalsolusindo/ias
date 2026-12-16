<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney, toCents } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Row = { item_id: string | null; code: string; name: string; unit: string; docs: number; qty: number; revenue: string; costed: boolean; cost: string; margin: string };
	type Rep = { rows: Row[]; revenue: string; costed_revenue: string; cost: string; margin: string };

	let from = $state(fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(todayISO());
	const q = createQuery(() => ({ queryKey: ['rpt-item-sales', co.active, from, to], enabled: !!from && !!to, queryFn: () => api<Rep>(`/api/reports/item-sales?from=${from}&to=${to}`) }));
	const v = $derived(q.data);
	const num = 'text-right font-mono';
	const qty = (n: number) => n.toLocaleString('id-ID', { maximumFractionDigits: 4 });
	const ratio = (part: string, whole: string) => (toCents(whole) > 0 ? (toCents(part) / toCents(whole)) * 100 : null);
	const pct = (n: number | null) => (n === null ? '—' : `${n.toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%`);
	const name = (r: Row) => r.name || t('ro.item.none');
	const uncosted = $derived(v ? v.rows.filter((r) => !r.costed).length : 0);
	const stats = $derived(v ? [
		{ label: t('ro.item.revenue'), value: fmtMoney(v.revenue) },
		{ label: t('ro.item.cost'), value: fmtMoney(v.cost) },
		{ label: t('ro.item.margin'), value: fmtMoney(v.margin), note: uncosted ? `${uncosted} ${t('ro.item.uncosted')}` : undefined, warn: toCents(v.margin) < 0 },
		{ label: t('ro.item.pct'), value: pct(ratio(v.margin, v.costed_revenue)) }
	] : []);
	function csv() {
		if (!v) return;
		const p = (n: number | null) => (n === null ? '' : n.toFixed(2));
		downloadCsv(`laba-per-barang-${from}-${to}.csv`, [t('mst.code'), t('sl.item'), t('mst.unit'), t('ro.item.docs'), t('ro.item.qty'), t('ro.item.revenue'), `${t('ro.share')} %`, t('ro.item.cost'), t('ro.item.margin'), `${t('ro.item.pct')} %`], [
			...v.rows.map((r) => [r.code, name(r), r.unit, r.docs, r.qty, r.revenue, p(ratio(r.revenue, v.revenue)), r.costed ? r.cost : '', r.costed ? r.margin : '', r.costed ? p(ratio(r.margin, r.revenue)) : '']),
			[t('ro.total'), '', '', '', '', v.revenue, '', v.cost, v.margin, p(ratio(v.margin, v.costed_revenue))]
		]);
	}
</script>

<ReportPage title={t('nav.rptItemSales')} hint={t('ro.item.hint')} period={`${from} – ${to}`} error={q.error} loading={q.isPending} {stats} csv={v?.rows.length ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
	{/snippet}
	{#if v}
		<div class="mt-6 overflow-x-auto"><table class="w-full bg-white text-sm">
			<thead><tr class="text-left"><th>{t('mst.code')}</th><th>{t('sl.item')}</th><th class="text-right">{t('ro.item.docs')}</th><th class="text-right">{t('ro.item.qty')}</th><th class="text-right">{t('ro.item.revenue')}</th><th class="text-right">{t('ro.share')}</th><th class="text-right">{t('ro.item.cost')}</th><th class="text-right">{t('ro.item.margin')}</th><th class="text-right">{t('ro.item.pct')}</th></tr></thead>
			<tbody>{#each v.rows as r (r.item_id)}
				<tr><td class="font-mono text-xs">{r.code || '—'}</td><td>{name(r)}</td><td class={num}>{r.docs}</td><td class={num}>{qty(r.qty)} <span class="text-xs text-slate-500">{r.unit}</span></td><td class={num}>{fmtMoney(r.revenue)}</td><td class={num}>{pct(ratio(r.revenue, v.revenue))}</td>
					{#if r.costed}<td class={num}>{fmtMoney(r.cost)}</td><td class="{num} {toCents(r.margin) < 0 ? 'text-red-600' : ''}">{fmtMoney(r.margin)}</td><td class="{num} {toCents(r.margin) < 0 ? 'text-red-600' : ''}">{pct(ratio(r.margin, r.revenue))}</td>
					{:else}<td class={num}>—</td><td class={num}>—</td><td class={num}>—</td>{/if}</tr>
			{:else}<tr><td colspan="9" class="py-3 text-slate-500">{t('ro.empty')}</td></tr>{/each}</tbody>
			<tfoot><tr><td colspan="4">{t('ro.total')}</td><td class={num}>{fmtMoney(v.revenue)}</td><td></td><td class={num}>{fmtMoney(v.cost)}</td><td class={num}>{fmtMoney(v.margin)}</td><td class={num}>{pct(ratio(v.margin, v.costed_revenue))}</td></tr></tfoot>
		</table></div>
		{#if uncosted}<p class="mt-2 text-xs text-slate-500">{t('ro.item.note')}</p>{/if}
	{/if}
</ReportPage>
