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

	type Income = { revenue: Acc[]; cogs: Acc[]; expense: Acc[]; other_revenue: Acc[]; other_expense: Acc[]; total_revenue: string; gross_profit: string; operating_profit: string; net_profit: string };

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	let from = $state(fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(todayISO());
	let versus = $state<'' | 'prev' | 'year'>(''), brief = $state(false);
	const ready = $derived(!!from && !!to && from <= to);
	const past = $derived(!ready || !versus ? null : versus === 'prev' ? prevPeriod(from, to) : { from: lastYear(from), to: lastYear(to) });
	const load = (r: { from: string; to: string }) => api<Income>(`/api/reports/income?from=${r.from}&to=${r.to}`);
	const q = createQuery(() => ({ queryKey: ['rpt-income', co.active, from, to], enabled: ready, queryFn: () => load({ from, to }) }));
	const p = createQuery(() => ({ queryKey: ['rpt-income', co.active, past?.from, past?.to], enabled: !!past, queryFn: () => load(past!) }));
	const v = $derived(q.data), w = $derived(past ? p.data : undefined);

	const both = (k: 'total_revenue' | 'gross_profit' | 'operating_profit' | 'net_profit') => ({ amt: toCents(v![k]), prev: w ? toCents(w[k]) : 0 });
	const lines = $derived.by((): Line[] => {
		if (!v) return [];
		const T = t('st.totalOf');
		const rev = pair(v.revenue, w?.revenue), cogs = pair(v.cogs, w?.cogs), exp = pair(v.expense, w?.expense);
		const orev = pair(v.other_revenue, w?.other_revenue);
		// Beban lain ditulis sebagai pengurang, supaya satu bagian bisa langsung dijumlahkan.
		const oexp = pair(v.other_expense, w?.other_expense, (r) => -toCents(r.amount));
		const part = (title: string, rows: typeof rev, total: string): Line[] => [{ kind: 'head', label: title }, ...flat(rows), { kind: 'subtotal', label: total, ...sum(rows) }];
		const flat = (rows: typeof rev) => (brief ? grouped(rows, true, T) : rows.map((r): Line => ({ kind: 'row', label: r.name, code: r.code, amt: r.amt, prev: r.prev })));
		return [
			...part(t('st.revenue'), rev, t('st.netRevenue')),
			...(cogs.length ? [...part(t('rpt.cogs'), cogs, `${T} ${lower(t('rpt.cogs'))}`), { kind: 'total', label: t('rpt.gross'), ...both('gross_profit') } as Line] : []),
			...part(t('st.opex'), exp, `${T} ${lower(t('st.opex'))}`),
			{ kind: 'total', label: t('st.operating'), ...both('operating_profit') },
			...(orev.length + oexp.length ? [{ kind: 'head', label: t('st.other') } as Line, ...flat(orev), ...flat(oexp), { kind: 'subtotal', label: t('st.otherNet'), ...sum([...orev, ...oexp]) } as Line] : []),
			{ kind: 'grand', label: t('rpt.netProfit'), ...both('net_profit') }
		];
	});
	const margin = (c: string) => (v && toCents(v.total_revenue) > 0 ? `${((toCents(c) / toCents(v.total_revenue)) * 100).toLocaleString('id-ID', { maximumFractionDigits: 1 })}% ${t('st.ofRevenue')}` : undefined);
	const stats = $derived(v ? [
		{ label: t('st.netRevenue'), value: fmtCents(toCents(v.total_revenue)) },
		{ label: t('rpt.gross'), value: fmtCents(toCents(v.gross_profit)), note: margin(v.gross_profit), warn: toCents(v.gross_profit) < 0 },
		{ label: t('st.operating'), value: fmtCents(toCents(v.operating_profit)), note: margin(v.operating_profit), warn: toCents(v.operating_profit) < 0 },
		{ label: t('rpt.netProfit'), value: fmtCents(toCents(v.net_profit)), note: margin(v.net_profit), warn: toCents(v.net_profit) < 0 }
	] : []);
	const span = (r: { from: string; to: string }) => `${shortDate(r.from)} – ${shortDate(r.to)}`;
	const plain = (c?: number) => (c === undefined ? '' : (c / 100).toFixed(2));
	const csv = () => downloadCsv(`laba-rugi-${from}-${to}.csv`, [t('coa.code'), t('st.desc'), `${from} – ${to}`, ...(past ? [`${past.from} – ${past.to}`, t('st.change')] : [])],
		lines.map((l) => [l.code ?? '', l.label, plain(l.amt), ...(past ? [plain(l.prev), l.amt === undefined ? '' : plain(l.amt - (l.prev ?? 0))] : [])]));
</script>

<ReportPage title={t('rpt.income')} hint={t('st.incomeHint')} period="" sheet error={q.error ?? (past ? p.error : null)} loading={ready && (q.isPending || (!!past && p.isPending))} {stats} csv={v ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('st.compare')}<select bind:value={versus} class="ml-1 rounded border px-2 py-1"><option value="">{t('st.noCompare')}</option><option value="prev">{t('st.prevPeriod')}</option><option value="year">{t('st.lastYear')}</option></select></label>
		<label class="text-sm">{t('ro.view')}<select bind:value={brief} class="ml-1 rounded border px-2 py-1"><option value={false}>{t('st.detail')}</option><option value={true}>{t('st.brief')}</option></select></label>
	{/snippet}
	{#if v}
		<StatementSheet title={t('st.incomeTitle')} period={`${t('st.forPeriod')} ${longDate(from)} – ${longDate(to)}`} {lines} curLabel={span({ from, to })} prevLabel={past ? span(past) : ''}
			base={toCents(v.total_revenue)} basePrev={w ? toCents(w.total_revenue) : 0} pctLabel={t('st.pctRevenue')} />
	{/if}
</ReportPage>
