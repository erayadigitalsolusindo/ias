<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import { t, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, fmtMoney, fmtWhole, toCents } from '#lib/money.ts';
	import { viewActive } from '#lib/viewCurrency.svelte.ts';
	import { reportYears } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Row = { account_id: string; code: string; name: string; section: string; months: string[]; total: string };
	type Rep = { rows: Row[]; months: string[]; total: string; suppliers: { supplier_id: string | null; name: string; docs: number; total: string }[] };

	const years = reportYears();
	let year = $state(years[0]);
	const q = createQuery(() => ({ queryKey: ['rpt-expenses', co.active, year], queryFn: () => api<Rep>(`/api/reports/expenses?year=${year}`) }));
	const v = $derived(q.data);
	const num = 'text-right font-mono whitespace-nowrap';
	const month = (i: number, style: 'short' | 'long' = 'short') => new Date(2026, i, 1).toLocaleDateString(i18n.locale, { month: style });
	const share = (s: string) => (v && toCents(v.total) > 0 ? (toCents(s) / toCents(v.total)) * 100 : 0);
	const pct = (n: number) => `${n.toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%`;
	const section = (s: string) => (s === 'other_expense' ? t('ro.ex.other') : t('ro.ex.opex'));
	const cell = (s: string) => (toCents(s) === 0 ? '–' : fmtWhole(s));
	const groups = $derived(['opex', 'other_expense'].map((key) => ({ key, rows: (v?.rows ?? []).filter((r) => r.section === key) })).filter((g) => g.rows.length));
	const stats = $derived.by(() => {
		if (!v?.rows.length) return [];
		const cents = v.months.map(toCents), used = cents.filter((c) => c !== 0).length;
		const peak = cents.indexOf(Math.max(...cents)), top = v.rows.reduce((a, b) => (toCents(b.total) > toCents(a.total) ? b : a));
		return [
			{ label: t('ro.total'), value: fmtMoney(v.total) },
			{ label: t('ro.ex.avg'), value: fmtCents(used ? Math.round(toCents(v.total) / used) : 0), note: t('ro.ex.avgNote') },
			{ label: t('ro.ex.peak'), value: fmtMoney(v.months[peak]), note: month(peak, 'long') },
			{ label: t('ro.ex.top'), value: fmtMoney(top.total), note: `${top.code} ${top.name}` }
		];
	});
	function csv() {
		if (!v) return;
		const names = v.months.map((_, i) => month(i));
		downloadCsv(`rekap-biaya-${year}.csv`, [t('ui.part'), t('coa.code'), t('mst.name'), ...names, t('ro.total'), `${t('ro.share')} %`], [
			...v.rows.map((r) => [section(r.section), r.code, r.name, ...r.months, r.total, share(r.total).toFixed(2)]),
			[t('ro.total'), '', '', ...v.months, v.total, ''],
			...v.suppliers.map((s) => [t('ro.ex.bySupplier'), '', s.name || t('ro.ex.noSupplier'), ...names.map(() => ''), s.total, share(s.total).toFixed(2)])
		]);
	}
</script>

<ReportPage title={t('nav.rptExpenses')} hint={t('ro.ex.hint')} period={`${t('ro.year')} ${year}`} error={q.error} loading={q.isPending} {stats} csv={v?.rows.length ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('ro.year')}<select bind:value={year} class="ml-1 rounded border px-2 py-1">{#each years as y (y)}<option value={y}>{y}</option>{/each}</select></label>
	{/snippet}
	{#if v}
		{#if !v.rows.length}<p class="mt-6 text-sm text-slate-500">{t('ro.empty')}</p>
		{:else}
			<h2 class="mt-6 font-medium">{t('ro.ex.byAccount')}</h2>
			<div class="mt-2 overflow-x-auto"><table class="wide w-full bg-white text-xs [&_td]:px-2 [&_th]:px-2" data-nofilter>
				<thead><tr class="text-left"><th>{t('rpt.account')}</th>{#each v.months as _, i (i)}<th class="text-right">{month(i)}</th>{/each}<th class="text-right">{t('ro.total')}</th><th class="text-right">{t('ro.share')}</th></tr></thead>
				<tbody>{#each groups as g (g.key)}
					<tr class="bg-slate-50 font-semibold"><td colspan="15">{section(g.key)}</td></tr>
					{#each g.rows as r (r.account_id)}
						<tr><td class="min-w-44"><span class="font-mono text-slate-500">{r.code}</span> {r.name}</td>{#each r.months as m, i (i)}<td class={num}>{cell(m)}</td>{/each}<td class="{num} font-semibold">{fmtWhole(r.total)}</td><td class={num}>{pct(share(r.total))}</td></tr>
					{/each}
				{/each}</tbody>
				<tfoot><tr><td>{t('ro.total')}</td>{#each v.months as m, i (i)}<td class={num}>{cell(m)}</td>{/each}<td class={num}>{fmtWhole(v.total)}</td><td></td></tr></tfoot>
			</table></div>
			{#if !viewActive()}<p class="mt-2 text-xs text-slate-500">{t('ro.ex.round')}</p>{/if}
			<h2 class="mt-8 font-medium">{t('ro.ex.bySupplier')}</h2>
			<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm">
				<thead><tr class="text-left"><th>{t('pu.supplier')}</th><th class="text-right">{t('ro.ex.docs')}</th><th class="text-right">{t('ro.total')}</th><th class="text-right">{t('ro.share')}</th></tr></thead>
				<tbody>{#each v.suppliers as s (s.supplier_id)}
					<tr><td class={s.supplier_id ? '' : 'text-slate-500'}>{s.name || t('ro.ex.noSupplier')}</td><td class={num}>{s.docs}</td><td class={num}>{fmtMoney(s.total)}</td><td class={num}>{pct(share(s.total))}</td></tr>
				{/each}</tbody>
				<tfoot><tr><td colspan="2">{t('ro.total')}</td><td class={num}>{fmtMoney(v.total)}</td><td></td></tr></tfoot>
			</table></div>
		{/if}
	{/if}
</ReportPage>
