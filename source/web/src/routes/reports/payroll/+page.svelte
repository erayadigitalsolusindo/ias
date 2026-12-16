<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { monthName, reportYears } from '#lib/dates.ts';
	import { downloadCsv, excelText } from '#lib/export.ts';

	type Sum = { gross: string; pph21: string; dtp_amount: string };
	type Emp = Sum & { employee_id: string; code: string; name: string; npwp: string; nik: string; ptkp_status: string; months: number; net: string };
	type Month = Sum & { period: string; employees: number; net: string; journal_status: '' | 'draft' | 'posted' };
	type Rep = Sum & { year: number; employees: Emp[]; months: Month[]; net: string };
	type Run = Sum & { period: string; lines: (Sum & { employee_id: string; code: string; name: string; ptkp_status: string; ter_category: string; rate: string })[] };

	const years = reportYears();
	let year = $state(years[0]), view = $state<'emp' | 'month' | 'detail'>('emp'), picked = $state('');
	const q = createQuery(() => ({ queryKey: ['rpt-payroll', co.active, year], queryFn: () => api<Rep>(`/api/payroll/report?year=${year}`) }));
	const v = $derived(q.data);
	// Masa pilihan hanya berlaku bila ada pada tahun ini; selain itu pakai masa terakhir.
	const period = $derived(v?.months.some((m) => m.period === picked) ? picked : (v?.months.at(-1)?.period ?? ''));
	const d = createQuery(() => ({ queryKey: ['rpt-payroll-run', co.active, period], enabled: view === 'detail' && !!period, queryFn: () => api<Run>(`/api/payroll/run?period=${period}`) }));
	const num = 'text-right font-mono';
	// Desember dihitung setahun penuh (Pasal 17), bukan dengan TER, sehingga tarif tersimpan 0.
	const rate = (r: string) => (period.endsWith('-12') && !Number(r) ? t('ro.pay.annual') : `${Number(r).toLocaleString('id-ID')}%`);
	const status = (s: Month['journal_status']) => (s === 'posted' ? t('ro.pay.j.posted') : s === 'draft' ? t('ro.pay.j.draft') : t('ro.pay.j.none'));
	const stats = $derived(v ? [
		{ label: t('ro.gross'), value: fmtMoney(v.gross), note: `${v.employees.length} ${t('ro.pay.emp').toLowerCase()} · ${v.months.length} ${t('ro.month').toLowerCase()}` },
		{ label: 'PPh 21', value: fmtMoney(v.pph21) },
		{ label: t('ro.dtp'), value: fmtMoney(v.dtp_amount) },
		{ label: t('ro.net'), value: fmtMoney(v.net) }
	] : []);
	function csv() {
		if (!v) return;
		if (view === 'month') return downloadCsv(`rekap-gaji-bulanan-${year}.csv`, [t('ro.month'), t('ro.pay.emp'), t('ro.gross'), 'PPh 21', t('ro.dtp'), t('ro.net'), t('ro.pay.journal')],
			[...v.months.map((m) => [m.period, m.employees, m.gross, m.pph21, m.dtp_amount, m.net, status(m.journal_status)]), [t('ro.total'), '', v.gross, v.pph21, v.dtp_amount, v.net, '']]);
		if (view === 'detail') {
			if (d.data) downloadCsv(`rincian-gaji-${period}.csv`, [t('mst.code'), t('mst.name'), 'PTKP', t('pr.category'), t('tax.rate'), t('ro.gross'), 'PPh 21', t('ro.dtp')],
				[...d.data.lines.map((l) => [l.code, l.name, l.ptkp_status, l.ter_category, rate(l.rate), l.gross, l.pph21, l.dtp_amount]), [t('ro.total'), '', '', '', '', d.data.gross, d.data.pph21, d.data.dtp_amount]]);
			return;
		}
		downloadCsv(`rekap-gaji-karyawan-${year}.csv`, [t('mst.code'), t('mst.name'), 'NPWP', 'NIK', 'PTKP', t('ro.pay.months'), t('ro.gross'), 'PPh 21', t('ro.dtp'), t('ro.net')],
			[...v.employees.map((e) => [e.code, e.name, excelText(e.npwp), excelText(e.nik), e.ptkp_status, e.months, e.gross, e.pph21, e.dtp_amount, e.net]), [t('ro.total'), '', '', '', '', '', v.gross, v.pph21, v.dtp_amount, v.net]]);
	}
</script>

<ReportPage title={t('nav.rptPayroll')} hint={t('ro.pay.hint')} period={view === 'detail' && period ? monthName(period) : `${t('ro.year')} ${year}`} error={q.error ?? (view === 'detail' ? d.error : null)} loading={q.isPending} {stats} csv={v?.months.length ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('ro.year')}<select bind:value={year} class="ml-1 rounded border px-2 py-1">{#each years as y (y)}<option value={y}>{y}</option>{/each}</select></label>
		<label class="text-sm">{t('ro.view')}<select bind:value={view} class="ml-1 rounded border px-2 py-1"><option value="emp">{t('ro.pay.byEmp')}</option><option value="month">{t('ro.pay.byMonth')}</option><option value="detail">{t('ro.pay.detail')}</option></select></label>
		{#if view === 'detail' && v?.months.length}
			<label class="text-sm">{t('ro.month')}<select value={period} onchange={(e) => (picked = e.currentTarget.value)} class="ml-1 rounded border px-2 py-1">{#each v.months as m (m.period)}<option value={m.period}>{monthName(m.period)}</option>{/each}</select></label>
		{/if}
	{/snippet}
	{#if v}
		{#if !v.months.length}<p class="mt-6 text-sm text-slate-500">{t('ro.empty')}</p>
		{:else if view === 'emp'}
			<div class="mt-6 overflow-x-auto"><table class="w-full bg-white text-sm">
				<thead><tr class="text-left"><th>{t('mst.code')}</th><th>{t('mst.name')}</th><th>NPWP / NIK</th><th>PTKP</th><th class="text-right">{t('ro.pay.months')}</th><th class="text-right">{t('ro.gross')}</th><th class="text-right">PPh 21</th><th class="text-right">{t('ro.dtp')}</th><th class="text-right">{t('ro.net')}</th></tr></thead>
				<tbody>{#each v.employees as e (e.employee_id)}
					<tr><td class="font-mono text-xs">{e.code}</td><td>{e.name}</td><td class="font-mono text-xs">{e.npwp || e.nik || '—'}</td><td>{e.ptkp_status}</td><td class={num}>{e.months}</td><td class={num}>{fmtMoney(e.gross)}</td><td class={num}>{fmtMoney(e.pph21)}</td><td class={num}>{fmtMoney(e.dtp_amount)}</td><td class={num}>{fmtMoney(e.net)}</td></tr>
				{/each}</tbody>
				<tfoot><tr><td colspan="5">{t('ro.total')}</td><td class={num}>{fmtMoney(v.gross)}</td><td class={num}>{fmtMoney(v.pph21)}</td><td class={num}>{fmtMoney(v.dtp_amount)}</td><td class={num}>{fmtMoney(v.net)}</td></tr></tfoot>
			</table></div>
		{:else if view === 'month'}
			<div class="mt-6 overflow-x-auto"><table class="w-full bg-white text-sm" data-nofilter>
				<thead><tr class="text-left"><th>{t('ro.month')}</th><th class="text-right">{t('ro.pay.emp')}</th><th class="text-right">{t('ro.gross')}</th><th class="text-right">PPh 21</th><th class="text-right">{t('ro.dtp')}</th><th class="text-right">{t('ro.net')}</th><th>{t('ro.pay.journal')}</th></tr></thead>
				<tbody>{#each v.months as m (m.period)}
					<tr><td>{monthName(m.period)}</td><td class={num}>{m.employees}</td><td class={num}>{fmtMoney(m.gross)}</td><td class={num}>{fmtMoney(m.pph21)}</td><td class={num}>{fmtMoney(m.dtp_amount)}</td><td class={num}>{fmtMoney(m.net)}</td><td class={m.journal_status === 'posted' ? 'text-emerald-700' : 'text-amber-700'}>{status(m.journal_status)}</td></tr>
				{/each}</tbody>
				<tfoot><tr><td colspan="2">{t('ro.total')}</td><td class={num}>{fmtMoney(v.gross)}</td><td class={num}>{fmtMoney(v.pph21)}</td><td class={num}>{fmtMoney(v.dtp_amount)}</td><td class={num}>{fmtMoney(v.net)}</td><td></td></tr></tfoot>
			</table></div>
		{:else if d.data}
			<h2 class="mt-6 font-medium">{monthName(period)}</h2>
			<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm">
				<thead><tr class="text-left"><th>{t('mst.code')}</th><th>{t('mst.name')}</th><th>PTKP</th><th>TER</th><th class="text-right">{t('tax.rate')}</th><th class="text-right">{t('ro.gross')}</th><th class="text-right">PPh 21</th><th class="text-right">{t('ro.dtp')}</th></tr></thead>
				<tbody>{#each d.data.lines as l (l.employee_id)}
					<tr><td class="font-mono text-xs">{l.code}</td><td>{l.name}</td><td>{l.ptkp_status}</td><td>{l.ter_category}</td><td class={num}>{rate(l.rate)}</td><td class={num}>{fmtMoney(l.gross)}</td><td class={num}>{fmtMoney(l.pph21)}</td><td class={num}>{fmtMoney(l.dtp_amount)}</td></tr>
				{/each}</tbody>
				<tfoot><tr><td colspan="5">{t('ro.total')}</td><td class={num}>{fmtMoney(d.data.gross)}</td><td class={num}>{fmtMoney(d.data.pph21)}</td><td class={num}>{fmtMoney(d.data.dtp_amount)}</td></tr></tfoot>
			</table></div>
		{/if}
	{/if}
</ReportPage>
