<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney, toCents } from '#lib/money.ts';
	import { monthName, reportYears } from '#lib/dates.ts';
	import { downloadCsv, excelText } from '#lib/export.ts';

	type Slip = { number: string; date: string; period: string; partner_name: string; partner_npwp: string; pph_code: string; pph_rate: string; dpp: string; pph_amount: string; ntpn: string; paid_date: string };
	type Sum = { key: string; slips: number; dpp: string; withheld: string; deposited: string; outstanding: string };
	type Rep = { slips: Slip[]; months: Sum[]; codes: Sum[]; total: Sum; missing_count: number; missing_amount: string };

	const years = reportYears();
	let year = $state(years[0]);
	const q = createQuery(() => ({ queryKey: ['rpt-withholding', co.active, year], queryFn: () => api<Rep>(`/api/tax/withholding/report?year=${year}`) }));
	const v = $derived(q.data);
	const num = 'text-right font-mono';
	const rate = (r: string) => `${Number(r).toLocaleString('id-ID')}%`;
	const stats = $derived(v ? [
		{ label: t('ro.wh.withheld'), value: fmtMoney(v.total.withheld), note: `${v.total.slips} ${t('ro.wh.unit')}` },
		{ label: t('ro.wh.deposited'), value: fmtMoney(v.total.deposited) },
		{ label: t('ro.wh.outstanding'), value: fmtMoney(v.total.outstanding), warn: toCents(v.total.outstanding) > 0 },
		{ label: t('ro.wh.missing'), value: fmtMoney(v.missing_amount), note: `${v.missing_count} ${t('ro.wh.missingNote')}`, warn: v.missing_count > 0 }
	] : []);
	function csv() {
		if (!v) return;
		downloadCsv(`rekap-bukti-potong-${year}.csv`, [t('wh.number'), t('wh.date'), t('ro.month'), t('pu.supplier'), 'NPWP', t('ro.wh.code'), `${t('tax.rate')} %`, 'DPP', 'PPh', t('ct.status'), 'NTPN', t('ro.wh.paid')], [
			...v.slips.map((s) => [s.number, s.date, s.period, s.partner_name, excelText(s.partner_npwp), s.pph_code, Number(s.pph_rate), s.dpp, s.pph_amount, s.ntpn ? t('ro.wh.deposited') : t('ro.wh.outstanding'), excelText(s.ntpn), s.paid_date]),
			[t('ro.total'), '', '', '', '', '', '', v.total.dpp, v.total.withheld, '', '', '']
		]);
	}
</script>

{#snippet summary(title: string, head: string, rows: Sum[], total: Sum, label: (k: string) => string)}
	<h2 class="mt-6 font-medium">{title}</h2>
	<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm" data-nofilter>
		<thead><tr class="text-left"><th>{head}</th><th class="text-right">{t('ro.wh.slips')}</th><th class="text-right">DPP</th><th class="text-right">{t('ro.wh.withheld')}</th><th class="text-right">{t('ro.wh.deposited')}</th><th class="text-right">{t('ro.wh.outstanding')}</th></tr></thead>
		<tbody>{#each rows as r (r.key)}
			<tr><td>{label(r.key)}</td><td class={num}>{r.slips}</td><td class={num}>{fmtMoney(r.dpp)}</td><td class={num}>{fmtMoney(r.withheld)}</td><td class={num}>{fmtMoney(r.deposited)}</td><td class="{num} {toCents(r.outstanding) > 0 ? 'text-amber-700' : ''}">{fmtMoney(r.outstanding)}</td></tr>
		{/each}</tbody>
		<tfoot><tr><td>{t('ro.total')}</td><td class={num}>{total.slips}</td><td class={num}>{fmtMoney(total.dpp)}</td><td class={num}>{fmtMoney(total.withheld)}</td><td class={num}>{fmtMoney(total.deposited)}</td><td class={num}>{fmtMoney(total.outstanding)}</td></tr></tfoot>
	</table></div>
{/snippet}

<ReportPage title={t('nav.rptWithholding')} hint={t('ro.wh.hint')} period={`${t('ro.year')} ${year}`} error={q.error} loading={q.isPending} {stats} csv={v?.slips.length ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('ro.year')}<select bind:value={year} class="ml-1 rounded border px-2 py-1">{#each years as y (y)}<option value={y}>{y}</option>{/each}</select></label>
	{/snippet}
	{#if v}
		{#if !v.slips.length}<p class="mt-6 text-sm text-slate-500">{t('ro.empty')}</p>
		{:else}
			{@render summary(t('ro.wh.byMonth'), t('ro.month'), v.months, v.total, monthName)}
			{@render summary(t('ro.wh.byCode'), t('ro.wh.code'), v.codes, v.total, (k) => k)}
			<h2 class="mt-8 font-medium">{t('ro.wh.list')}</h2>
			<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm">
				<thead><tr class="text-left"><th>{t('spt.number')}</th><th>{t('spt.date')}</th><th>{t('pu.supplier')}</th><th>NPWP</th><th>{t('ro.wh.code')}</th><th class="text-right">{t('tax.rate')}</th><th class="text-right">DPP</th><th class="text-right">PPh</th><th>NTPN</th><th>{t('ro.wh.paid')}</th></tr></thead>
				<tbody>{#each v.slips as s (s.number)}
					<tr><td class="font-mono text-xs">{s.number}</td><td>{s.date}</td><td>{s.partner_name}</td><td class="font-mono text-xs">{s.partner_npwp || '—'}</td><td>{s.pph_code}</td><td class={num}>{rate(s.pph_rate)}</td><td class={num}>{fmtMoney(s.dpp)}</td><td class={num}>{fmtMoney(s.pph_amount)}</td>
						{#if s.ntpn}<td class="font-mono text-xs">{s.ntpn}</td><td>{s.paid_date}</td>{:else}<td class="text-amber-700">{t('ro.wh.outstanding')}</td><td>—</td>{/if}</tr>
				{/each}</tbody>
				<tfoot><tr><td colspan="6">{t('ro.total')}</td><td class={num}>{fmtMoney(v.total.dpp)}</td><td class={num}>{fmtMoney(v.total.withheld)}</td><td colspan="2"></td></tr></tfoot>
			</table></div>
		{/if}
	{/if}
</ReportPage>
