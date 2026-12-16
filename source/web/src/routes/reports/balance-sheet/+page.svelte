<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import StatementSheet from '#lib/StatementSheet.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { fiscalStartISO, longDate, shortDate, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';
	import { grouped, lastYear, lower, pair, prevPeriod, sum, type Acc, type Line } from '#lib/statement.ts';

	type Section = { rows: Acc[]; total: string };
	type Balance = { assets: Section; liabilities: Section; equity: Section; current_earnings: string; total_assets: string; total_liabilities: string; noncurrent_assets: string; noncurrent_liabilities: string; total_equity: string; total_liabilities_equity: string; balanced: boolean };

	let asOf = $state(todayISO()), versus = $state<'' | 'month' | 'fiscal' | 'year'>(''), brief = $state(false);
	const startMonth = $derived(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	// Hari terakhir sebelum suatu tanggal = akhir periode sebelumnya.
	const before = (d: string) => prevPeriod(d, d).to;
	const past = $derived(!asOf || !versus ? '' : versus === 'year' ? lastYear(asOf) : before(versus === 'month' ? `${asOf.slice(0, 7)}-01` : fiscalStartISO(startMonth, new Date(`${asOf}T00:00:00`))));
	const load = (d: string) => api<Balance>(`/api/reports/balance-sheet?as_of=${d}`);
	const q = createQuery(() => ({ queryKey: ['rpt-balance', co.active, asOf], enabled: !!asOf, queryFn: () => load(asOf) }));
	const p = createQuery(() => ({ queryKey: ['rpt-balance', co.active, past], enabled: !!past, queryFn: () => load(past) }));
	const v = $derived(q.data), w = $derived(past ? p.data : undefined);

	const long = (r: Acc) => toCents(r.noncurrent ?? '0');
	const short = (r: Acc) => toCents(r.amount) - long(r);
	const lines = $derived.by((): Line[] => {
		if (!v) return [];
		const T = t('st.totalOf');
		const ca = pair(v.assets.rows, w?.assets.rows, short), na = pair(v.assets.rows, w?.assets.rows, long);
		const cl = pair(v.liabilities.rows, w?.liabilities.rows, short), nl = pair(v.liabilities.rows, w?.liabilities.rows, long);
		const eq = pair(v.equity.rows, w?.equity.rows);
		// Pinjaman yang terbagi dua: beri keterangan bagian mana yang tampil.
		const longCodes = nl.map((r) => r.code), shortCodes = cl.map((r) => r.code);
		const current = cl.map((r) => (longCodes.includes(r.code) ? { ...r, note: t('st.dueYear') } : r));
		const later = nl.map((r) => (shortCodes.includes(r.code) ? { ...r, note: t('st.dueLater') } : r));
		const part = (title: string, rows: typeof ca): Line[] => (rows.length ? [{ kind: 'sub', label: title }, ...grouped(rows, brief, T), { kind: 'subtotal', label: `${T} ${lower(title)}`, ...sum(rows) }] : []);
		const both = (k: 'total_assets' | 'total_liabilities' | 'total_equity' | 'total_liabilities_equity' | 'current_earnings') => ({ amt: toCents(v[k]), prev: w ? toCents(w[k]) : 0 });
		const earnings = both('current_earnings');
		return [
			{ kind: 'head', label: t('rpt.assets') },
			...part(t('st.currentAssets'), ca), ...part(t('st.fixedAssets'), na),
			{ kind: 'grand', label: `${T} ${lower(t('rpt.assets'))}`, ...both('total_assets') },
			{ kind: 'head', label: t('st.liabEquity') },
			...part(t('st.currentLiab'), current), ...part(t('st.longLiab'), later),
			{ kind: 'total', label: `${T} ${lower(t('rpt.liabilities'))}`, ...both('total_liabilities') },
			{ kind: 'sub', label: t('rpt.equity') },
			...grouped(eq, brief, T),
			...(earnings.amt || earnings.prev ? [{ kind: 'row', label: t('rpt.currentEarnings'), ...earnings } as Line] : []),
			{ kind: 'subtotal', label: `${T} ${lower(t('rpt.equity'))}`, ...both('total_equity') },
			{ kind: 'grand', label: `${T} ${lower(t('st.liabEquity'))}`, ...both('total_liabilities_equity') }
		];
	});
	const ratio = (a: number, b: number) => (b > 0 ? (a / b).toLocaleString('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : '—');
	const stats = $derived.by(() => {
		if (!v) return [];
		const ca = toCents(v.total_assets) - toCents(v.noncurrent_assets), cl = toCents(v.total_liabilities) - toCents(v.noncurrent_liabilities);
		const debt = toCents(v.total_liabilities), eq = toCents(v.total_equity);
		return [
			{ label: `${t('st.totalOf')} ${lower(t('rpt.assets'))}`, value: fmtCents(toCents(v.total_assets)) },
			{ label: `${t('st.totalOf')} ${lower(t('rpt.liabilities'))}`, value: fmtCents(debt), note: `${t('st.der')} ${ratio(debt, eq)}` },
			{ label: `${t('st.totalOf')} ${lower(t('rpt.equity'))}`, value: fmtCents(eq), warn: eq < 0 },
			{ label: t('st.workingCapital'), value: fmtCents(ca - cl), note: `${t('st.currentRatio')} ${ratio(ca, cl)}`, warn: ca < cl }
		];
	});
	const plain = (c?: number) => (c === undefined ? '' : (c / 100).toFixed(2));
	const csv = () => downloadCsv(`neraca-${asOf}.csv`, [t('coa.code'), t('st.desc'), asOf, ...(past ? [past, t('st.change')] : [])],
		lines.map((l) => [l.code ?? '', l.note ? `${l.label} (${l.note})` : l.label, plain(l.amt), ...(past ? [plain(l.prev), l.amt === undefined ? '' : plain(l.amt - (l.prev ?? 0))] : [])]));
</script>

<ReportPage title={t('rpt.bs')} hint={t('st.balanceHint')} period="" sheet error={q.error ?? (past ? p.error : null)} loading={!!asOf && (q.isPending || (!!past && p.isPending))} {stats} csv={v ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('st.compare')}<select bind:value={versus} class="ml-1 rounded border px-2 py-1"><option value="">{t('st.noCompare')}</option><option value="month">{t('st.endLastMonth')}</option><option value="fiscal">{t('st.endLastFiscal')}</option><option value="year">{t('st.lastYear')}</option></select></label>
		<label class="text-sm">{t('ro.view')}<select bind:value={brief} class="ml-1 rounded border px-2 py-1"><option value={false}>{t('st.detail')}</option><option value={true}>{t('st.brief')}</option></select></label>
	{/snippet}
	{#if v}
		{#if !v.balanced}<p class="mt-4 rounded border border-red-300 bg-red-50 p-3 text-sm text-red-700" role="alert">{t('rpt.bsBad')}</p>{/if}
		<StatementSheet title={t('st.balanceTitle')} period={`${t('rpt.asOf')} ${longDate(asOf)}`} {lines} curLabel={shortDate(asOf)} prevLabel={past ? shortDate(past) : ''}
			base={toCents(v.total_assets)} basePrev={w ? toCents(w.total_assets) : 0} pctLabel={t('st.pctAssets')} />
		{#if v.balanced}<p class="mt-3 text-center text-sm text-green-700 print:hidden">{t('rpt.bsOk')}</p>{/if}
	{/if}
</ReportPage>
