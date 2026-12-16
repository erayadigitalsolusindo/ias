<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, fmtMoney, toCents } from '#lib/money.ts';
	import { reportYears } from '#lib/dates.ts';
	import { downloadCsv, excelText } from '#lib/export.ts';

	type Honor = { id: string; date: string; kind: string; recipient: string; npwp: string; gross: string; dpp: string; pph21: string; note: string };
	type Foreign = { id: string; date: string; recipient: string; country: string; gross: string; rate: string; pph26: string; note: string };
	type Rep = { honoraria: Honor[]; foreign: Foreign[]; honor_gross: string; honor_pph21: string; foreign_gross: string; foreign_pph26: string };

	const years = reportYears();
	let year = $state(years[0]);
	const q = createQuery(() => ({ queryKey: ['rpt-honorarium', co.active, year], queryFn: () => api<Rep>(`/api/payroll/honorarium-report?year=${year}`) }));
	const v = $derived(q.data);
	const num = 'text-right font-mono';
	const paid = (gross: string, tax: string) => fmtCents(toCents(gross) - toCents(tax));
	const kind = (k: string) => (k === 'harian' ? t('ro.hon.daily') : t('ro.hon.nonEmp'));
	const stats = $derived(v ? [
		{ label: `${t('ro.hon.local')} — ${t('ro.gross')}`, value: fmtMoney(v.honor_gross), note: `${v.honoraria.length} ${t('ro.hon.count')}` },
		{ label: 'PPh 21', value: fmtMoney(v.honor_pph21) },
		{ label: `${t('ro.hon.foreign')} — ${t('ro.gross')}`, value: fmtMoney(v.foreign_gross), note: `${v.foreign.length} ${t('ro.hon.count')}` },
		{ label: 'PPh 26', value: fmtMoney(v.foreign_pph26) }
	] : []);
	function csv() {
		if (!v) return;
		downloadCsv(`honorarium-pph26-${year}.csv`, [t('ui.part'), t('pr.date'), t('ro.hon.recipient'), `${t('ro.hon.kind')}/${t('ro.hon.country')}`, 'NPWP', t('ro.gross'), 'DPP', `${t('tax.rate')} %`, t('company.new.tax'), t('ro.hon.note')], [
			...v.honoraria.map((h) => ['PPh 21', h.date, h.recipient, kind(h.kind), excelText(h.npwp), h.gross, h.dpp, '', h.pph21, h.note]),
			[`PPh 21 - ${t('ro.total')}`, '', '', '', '', v.honor_gross, '', '', v.honor_pph21, ''],
			...v.foreign.map((f) => ['PPh 26', f.date, f.recipient, f.country, '', f.gross, f.gross, f.rate, f.pph26, f.note]),
			[`PPh 26 - ${t('ro.total')}`, '', '', '', '', v.foreign_gross, '', '', v.foreign_pph26, '']
		]);
	}
</script>

<ReportPage title={t('nav.rptHonorarium')} hint={t('ro.hon.hint')} period={`${t('ro.year')} ${year}`} error={q.error} loading={q.isPending} {stats} csv={v && v.honoraria.length + v.foreign.length ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('ro.year')}<select bind:value={year} class="ml-1 rounded border px-2 py-1">{#each years as y (y)}<option value={y}>{y}</option>{/each}</select></label>
	{/snippet}
	{#if v}
		<h2 class="mt-6 font-medium">{t('ro.hon.local')}</h2>
		<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm">
			<thead><tr class="text-left"><th>{t('spt.date')}</th><th>{t('ro.hon.recipient')}</th><th>{t('ro.hon.kind')}</th><th>NPWP</th><th>{t('ro.hon.note')}</th><th class="text-right">{t('ro.gross')}</th><th class="text-right">DPP</th><th class="text-right">PPh 21</th><th class="text-right">{t('ro.hon.paid')}</th></tr></thead>
			<tbody>{#each v.honoraria as h (h.id)}
				<tr><td>{h.date}</td><td>{h.recipient}</td><td>{kind(h.kind)}</td><td class="font-mono text-xs">{h.npwp || '—'}</td><td>{h.note || '—'}</td><td class={num}>{fmtMoney(h.gross)}</td><td class={num}>{fmtMoney(h.dpp)}</td><td class={num}>{fmtMoney(h.pph21)}</td><td class={num}>{paid(h.gross, h.pph21)}</td></tr>
			{:else}<tr><td colspan="9" class="py-3 text-slate-500">{t('ro.empty')}</td></tr>{/each}</tbody>
			<tfoot><tr><td colspan="5">{t('ro.total')}</td><td class={num}>{fmtMoney(v.honor_gross)}</td><td></td><td class={num}>{fmtMoney(v.honor_pph21)}</td><td class={num}>{paid(v.honor_gross, v.honor_pph21)}</td></tr></tfoot>
		</table></div>
		<h2 class="mt-8 font-medium">{t('ro.hon.foreign')}</h2>
		<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm">
			<thead><tr class="text-left"><th>{t('spt.date')}</th><th>{t('ro.hon.recipient')}</th><th>{t('ro.hon.country')}</th><th>{t('ro.hon.note')}</th><th class="text-right">{t('ro.gross')}</th><th class="text-right">{t('tax.rate')}</th><th class="text-right">PPh 26</th><th class="text-right">{t('ro.hon.paid')}</th></tr></thead>
			<tbody>{#each v.foreign as f (f.id)}
				<tr><td>{f.date}</td><td>{f.recipient}</td><td>{f.country || '—'}</td><td>{f.note || '—'}</td><td class={num}>{fmtMoney(f.gross)}</td><td class={num}>{Number(f.rate).toLocaleString('id-ID')}%</td><td class={num}>{fmtMoney(f.pph26)}</td><td class={num}>{paid(f.gross, f.pph26)}</td></tr>
			{:else}<tr><td colspan="8" class="py-3 text-slate-500">{t('ro.empty')}</td></tr>{/each}</tbody>
			<tfoot><tr><td colspan="4">{t('ro.total')}</td><td class={num}>{fmtMoney(v.foreign_gross)}</td><td></td><td class={num}>{fmtMoney(v.foreign_pph26)}</td><td class={num}>{paid(v.foreign_gross, v.foreign_pph26)}</td></tr></tfoot>
		</table></div>
	{/if}
</ReportPage>
