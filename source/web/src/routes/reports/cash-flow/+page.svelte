<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import StatementSheet from '#lib/StatementSheet.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { fiscalStartISO, longDate, shortDate, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';
	import { lastYear, pair, prevPeriod, sum, type Acc, type Line } from '#lib/statement.ts';
	import type { TrialRow } from '#lib/trial.ts';

	type Section = { rows: Acc[]; total: string };
	type CashFlow = { opening_cash: string; operating: Section; investing: Section; financing: Section; net_change: string; closing_cash: string };
	type Range = { from: string; to: string };

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	let from = $state(fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(todayISO());
	let versus = $state<'' | 'prev' | 'year'>('');
	const ready = $derived(!!from && !!to && from <= to);
	const past = $derived(!ready || !versus ? null : versus === 'prev' ? prevPeriod(from, to) : { from: lastYear(from), to: lastYear(to) });
	const load = (r: Range) => api<CashFlow>(`/api/reports/cash-flow?from=${r.from}&to=${r.to}`);
	const q = createQuery(() => ({ queryKey: ['rpt-cashflow', co.active, from, to], enabled: ready, queryFn: () => load({ from, to }) }));
	const p = createQuery(() => ({ queryKey: ['rpt-cashflow', co.active, past?.from, past?.to], enabled: !!past, queryFn: () => load(past!) }));
	const v = $derived(q.data), w = $derived(past ? p.data : undefined);

	// Rincian kas akhir per rekening: saldo akhir neraca saldo untuk akun bertanda kas/bank.
	const coa = $derived(can('coa'));
	const trial = (r: Range) => api<{ rows: TrialRow[] }>(`/api/reports/trial-balance?from=${r.from}&to=${r.to}`);
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], enabled: coa, queryFn: () => api<{ accounts: { id: string; is_cash_bank: boolean }[] }>('/api/accounts') }));
	const tb = createQuery(() => ({ queryKey: ['rpt-tb', co.active, from, to], enabled: ready && coa, queryFn: () => trial({ from, to }) }));
	const tbPast = createQuery(() => ({ queryKey: ['rpt-tb', co.active, past?.from, past?.to], enabled: !!past && coa, queryFn: () => trial(past!) }));
	const cash = $derived.by(() => {
		const ids = (accounts.data?.accounts ?? []).filter((a) => a.is_cash_bank).map((a) => a.id);
		const pick = (rows: TrialRow[] = []) => rows.filter((r) => ids.includes(r.account_id)).map((r): Acc => ({ ...r, group_code: '', group_name: '', amount: r.closing }));
		return pair(pick(tb.data?.rows), past ? pick(tbPast.data?.rows) : undefined);
	});

	const lines = $derived.by((): Line[] => {
		if (!v) return [];
		type Rows = ReturnType<typeof pair>;
		const both = (k: 'opening_cash' | 'net_change' | 'closing_cash') => ({ amt: toCents(v[k]), prev: w ? toCents(w[k]) : 0 });
		const flat = (rows: Rows) => rows.map((r): Line => ({ kind: 'row', label: r.name, code: r.code, amt: r.amt, prev: r.prev }));
		const list = (label: string, rows: Rows): Line[] => (rows.length ? [{ kind: 'sub', label }, ...flat(rows)] : []);
		const isIn = (r: Rows[number]) => (r.amt || r.prev) > 0;
		const part = (k: 'operating' | 'investing' | 'financing', title: string, net: string): Line[] => {
			const rows = pair(v[k].rows, w?.[k].rows);
			return [{ kind: 'head', label: title }, ...list(t('lr.cashIn'), rows.filter(isIn)), ...list(t('lr.cashOut'), rows.filter((r) => !isIn(r))), { kind: 'total', label: net, ...sum(rows) }];
		};
		return [
			...part('operating', t('lr.cfOp'), t('lr.netOp')),
			...part('investing', t('lr.cfInv'), t('lr.netInv')),
			...part('financing', t('lr.cfFin'), t('lr.netFin')),
			{ kind: 'subtotal', label: t('lr.netCash'), ...both('net_change') },
			{ kind: 'subtotal', label: t('lr.cashBegin'), ...both('opening_cash') },
			{ kind: 'grand', label: t('lr.cashEnd'), ...both('closing_cash') },
			...(cash.length ? [{ kind: 'head', label: t('lr.cashParts') } as Line, ...flat(cash), { kind: 'grand', label: t('rpt.total'), ...sum(cash) } as Line] : [])
		];
	});
	const stats = $derived(v ? [
		{ label: t('lr.cashBegin'), value: fmtCents(toCents(v.opening_cash)) },
		{ label: t('lr.netOp'), value: fmtCents(toCents(v.operating.total)), warn: toCents(v.operating.total) < 0 },
		{ label: t('lr.netCash'), value: fmtCents(toCents(v.net_change)), warn: toCents(v.net_change) < 0 },
		{ label: t('lr.cashEnd'), value: fmtCents(toCents(v.closing_cash)), warn: toCents(v.closing_cash) < 0 }
	] : []);
	const span = (r: Range) => `${shortDate(r.from)} – ${shortDate(r.to)}`;
	const plain = (c?: number) => (c === undefined ? '' : (c / 100).toFixed(2));
	const csv = () => downloadCsv(`arus-kas-${from}-${to}.csv`, [t('coa.code'), t('st.desc'), `${from} – ${to}`, ...(past ? [`${past.from} – ${past.to}`, t('st.change')] : [])],
		lines.map((l) => [l.code ?? '', l.label, plain(l.amt), ...(past ? [plain(l.prev), l.amt === undefined ? '' : plain(l.amt - (l.prev ?? 0))] : [])]));
	// Semua isPending dibaca setiap kali (bukan ||): TanStack hanya mengabari properti yang pernah dibaca, jadi query yang selesai lebih dulu bisa terlewat dan halaman macet memuat.
	const waiting = $derived([q.isPending, !!past && p.isPending, coa && accounts.isPending, coa && tb.isPending, coa && !!past && tbPast.isPending].includes(true));
</script>

<ReportPage title={t('rpt.cashflow')} hint={t('rpt.cashflowHint')} period="" sheet error={q.error ?? accounts.error ?? tb.error ?? (past ? (p.error ?? tbPast.error) : null)} loading={ready && waiting} {stats} csv={v ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('st.compare')}<select bind:value={versus} class="ml-1 rounded border px-2 py-1"><option value="">{t('st.noCompare')}</option><option value="prev">{t('st.prevPeriod')}</option><option value="year">{t('st.lastYear')}</option></select></label>
	{/snippet}
	{#if v}
		<StatementSheet title={t('lr.cfTitle')} period={`${t('st.forPeriod')} ${longDate(from)} – ${longDate(to)}`} {lines} curLabel={span({ from, to })} prevLabel={past ? span(past) : ''} sign />
	{/if}
</ReportPage>
