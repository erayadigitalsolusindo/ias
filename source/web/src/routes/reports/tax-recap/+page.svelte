<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import ReportSheet from '#lib/ReportSheet.svelte';
	import { t, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { longDate, monthName, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Line = { code: string; name: string; rate: string; count: number; dpp: string; tax: string };
	type Section = { account_code: string; account_name: string; gl: string; sub: string; diff: string; dpp: string; tax: string; non_creditable: string; lines: Line[] };
	type Month = { month: string; output: string; input: string; payable: string; pph: string };
	type V = { output: Section; input: Section; pph_available: boolean; pph: Section; months: Month[] };
	let to = $state(todayISO());
	let from = $state(todayISO().slice(0, 4) + '-01-01');
	const ready = $derived(!!from && !!to && from <= to);
	const q = createQuery(() => ({ queryKey: ['r-tax-recap', co.active, from, to], enabled: ready, queryFn: () => api<V>(`/api/reports/tax-recap?from=${from}&to=${to}`) }));
	const v = $derived(q.data);
	const npwp = $derived(co.list.find((c) => c.id === co.active)?.npwp);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const cents = (c: number) => (c ? fmtCents(c, loc) : '–');
	const money = (s: string) => cents(toCents(s));
	const pct = (r: string) => (r ? Number(r).toLocaleString(loc) + '%' : '');
	const net = $derived(v ? toCents(v.output.tax) - toCents(v.input.tax) : 0); // negatif = lebih bayar
	const netLabel = $derived(net < 0 ? t('lr.vatOver') : t('lr.vatUnder'));
	const parts = $derived(v ? [
		{ title: t('txr.output'), s: v.output, tax: 'PPN', none: t('mst.none') },
		{ title: t('lr.creditable'), s: v.input, tax: 'PPN', none: t('mst.none') },
		{ title: t('txr.pph'), s: v.pph, tax: 'PPh', none: t('txr.pphMissing') }
	] : []);
	const books = $derived(parts.filter((x) => x.s.account_code)); // hanya pajak yang akunnya sudah diatur
	const off = $derived(books.filter((x) => toCents(x.s.diff)).length);
	const stats = $derived(v ? [
		{ label: t('txr.output'), value: cents(toCents(v.output.tax)), note: `DPP ${money(v.output.dpp)}` },
		{ label: t('lr.creditable'), value: cents(toCents(v.input.tax)), note: `DPP ${money(v.input.dpp)}` },
		{ label: netLabel, value: cents(Math.abs(net)), note: !books.length ? undefined : off ? t('lr.reconBad') : t('lr.reconOk'), warn: off > 0 },
		{ label: t('txr.pph'), value: cents(toCents(v.pph.tax)), note: `DPP ${money(v.pph.dpp)}` }
	] : []);
	function csv() {
		if (!v) return;
		const rows: (string | number)[][] = [];
		for (const x of parts) {
			for (const l of x.s.lines) rows.push([x.title, l.code, l.name, pct(l.rate), l.count, l.dpp, l.tax]);
			rows.push([x.title, '', t('rpt.total'), '', '', x.s.dpp, x.s.tax]);
		}
		rows.push([t('lr.vatCalc'), '', t('lr.vatNet'), '', '', '', (net / 100).toFixed(2)], [t('lr.vatCalc'), '', t('txr.nonCreditable'), '', '', '', v.input.non_creditable]);
		for (const m of v.months) for (const [k, n] of [[t('txr.output'), m.output], [t('lr.creditable'), m.input], [t('lr.vatNet'), m.payable], [t('txr.pph'), m.pph]]) rows.push([t('lr.byMonth'), m.month, k, '', '', '', n]);
		for (const x of books) for (const [k, n] of [[t('lr.byDocs'), x.s.sub], [t('rc.gl'), x.s.gl], [t('rc.diff'), x.s.diff]]) rows.push([`${t('lr.recon')}: ${x.title}`, x.s.account_code, k, '', '', '', n]);
		downloadCsv(`rekap-pajak-${from}-${to}.csv`, [t('ui.part'), t('rpt.code'), t('st.desc'), t('tax.rate'), t('txr.docs'), 'DPP', t('rpt.total')], rows);
	}
</script>

<ReportPage title={t('txr.title')} hint={t('txr.hint')} period="" sheet error={q.error} loading={ready && q.isPending} {stats} csv={v ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
	{/snippet}
	{#if v}
		<ReportSheet title={t('lr.taxTitle')} period={`${t('st.forPeriod')} ${longDate(from)} – ${longDate(to)}`} sub={npwp ? `NPWP ${npwp}` : ''} sign>
			<h3>{t('lr.vatCalc')}</h3>
			<table class="rt" data-nofilter>
				<tbody>
					<tr><td>{t('txr.output')}</td><td class="num">{money(v.output.tax)}</td></tr>
					<tr><td>{t('lr.creditable')}</td><td class="num">{cents(-toCents(v.input.tax))}</td></tr>
					<tr class="tot"><td>{netLabel}</td><td class="num">{cents(Math.abs(net))}</td></tr>
					{#if toCents(v.input.non_creditable)}<tr class="text-slate-500"><td>{t('txr.nonCreditable')}</td><td class="num">{money(v.input.non_creditable)}</td></tr>{/if}
				</tbody>
			</table>
			{#each parts as x (x.title)}
				<h3>{x.title}</h3>
				<div class="overflow-x-auto">
					<table class="rt fix" data-nofilter>
						<thead><tr><th>{t('txr.code')}</th><th>{t('st.desc')}</th><th class="num">{t('tax.rate')}</th><th class="num">{t('txr.docs')}</th><th class="num">DPP</th><th class="num">{x.tax}</th></tr></thead>
						<tbody>
							{#each x.s.lines as l (l.code + l.rate)}
								<tr><td class="code">{l.code || '–'}</td><td>{l.name || '–'}</td><td class="num">{pct(l.rate)}</td><td class="num">{l.count}</td><td class="num">{money(l.dpp)}</td><td class="num">{money(l.tax)}</td></tr>
							{:else}<tr><td colspan="6" class="text-slate-500">{x.none}</td></tr>{/each}
							{#if x.s.lines.length}<tr class="sub"><td colspan="3">{t('rpt.total')}</td><td class="num">{x.s.lines.reduce((n, l) => n + l.count, 0)}</td><td class="num">{money(x.s.dpp)}</td><td class="num">{money(x.s.tax)}</td></tr>{/if}
						</tbody>
					</table>
				</div>
			{/each}
			{#if v.months.length > 1}
				<h3>{t('lr.byMonth')}</h3>
				<div class="overflow-x-auto">
					<table class="rt" data-nofilter>
						<thead><tr><th>{t('ro.month')}</th><th class="num">{t('txr.output')}</th><th class="num">{t('txr.input')}</th><th class="num">{t('lr.vatNet')}</th><th class="num">{t('txr.pph')}</th></tr></thead>
						<tbody>
							{#each v.months as m (m.month)}<tr><td>{monthName(m.month)}</td><td class="num">{money(m.output)}</td><td class="num">{money(m.input)}</td><td class="num">{money(m.payable)}</td><td class="num">{money(m.pph)}</td></tr>{/each}
							<tr class="sub"><td>{t('rpt.total')}</td><td class="num">{money(v.output.tax)}</td><td class="num">{money(v.input.tax)}</td><td class="num">{cents(net)}</td><td class="num">{money(v.pph.tax)}</td></tr>
						</tbody>
					</table>
				</div>
			{/if}
			{#if books.length}
				<h3>{t('lr.recon')}</h3>
				<div class="overflow-x-auto">
					<table class="rt" data-nofilter>
						<thead><tr><th>{t('jr.account')}</th><th class="num">{t('lr.byDocs')}</th><th class="num">{t('rc.gl')}</th><th class="num">{t('rc.diff')}</th></tr></thead>
						<tbody>
							{#each books as x (x.title)}
								<tr><td><span class="code mr-2">{x.s.account_code}</span>{x.s.account_name}</td><td class="num">{money(x.s.sub)}</td><td class="num">{money(x.s.gl)}</td><td class="num font-semibold {toCents(x.s.diff) ? 'text-red-600' : 'text-green-700'}">{toCents(x.s.diff) ? money(x.s.diff) : t('lr.match')}</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
			<p class="mt-5 text-xs text-slate-500">{t('lr.taxNote')}</p>
		</ReportSheet>
	{/if}
</ReportPage>

<style>
	/* Lebar kolom tetap, supaya angka ketiga rincian pajak sejajar. */
	.fix { table-layout: fixed; min-width: 40rem; }
	.fix th:nth-child(1) { width: 17%; }
	.fix th:nth-child(3), .fix th:nth-child(4) { width: 11%; }
	.fix th:nth-child(5), .fix th:nth-child(6) { width: 18%; }
	.fix .code { overflow-wrap: anywhere; white-space: normal; }
	@media print { .fix { min-width: 0; } }
</style>
