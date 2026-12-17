<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import ReportSheet from '#lib/ReportSheet.svelte';
	import { t, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents } from '#lib/money.ts';
	import { fiscalStartISO, longDate, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';
	import { addSix, byClass, type Six, type TrialRow } from '#lib/trial.ts';

	type TB = { rows: TrialRow[]; balanced: boolean };

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	let from = $state(fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(todayISO());
	let brief = $state(false);
	const ready = $derived(!!from && !!to && from <= to);
	const q = createQuery(() => ({ queryKey: ['rpt-tb', co.active, from, to], enabled: ready, queryFn: () => api<TB>(`/api/reports/trial-balance?from=${from}&to=${to}`) }));
	const v = $derived(q.data);
	const groups = $derived(byClass(v?.rows ?? []));
	const total = $derived(addSix(groups.map((g) => g.sum)));
	const names = $derived<Record<string, string>>({ asset: t('rpt.assets'), liability: t('rpt.liabilities'), equity: t('rpt.equity'), revenue: t('lr.revenue'), expense: t('lr.expense') });
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const money = (c: number) => (c ? fmtCents(c, loc) : '–');
	const pairs = $derived([t('rpt.opening'), t('lr.movement'), t('rpt.closing')]);
	const stats = $derived(v ? [
		{ label: t('jr.sumDebit'), value: fmtCents(total[2], loc), note: t('lr.movementNote') },
		{ label: t('jr.sumCredit'), value: fmtCents(total[3], loc), note: t('lr.movementNote') },
		{ label: t('jr.diff'), value: fmtCents(total[4] - total[5], loc), note: v.balanced ? t('rpt.balanced') : t('rpt.unbalanced'), warn: !v.balanced },
		{ label: t('lr.accounts'), value: String(v.rows.length), note: t('lr.accountsNote') }
	] : []);
	const csv = () => downloadCsv(`neraca-saldo-${from}-${to}.csv`, [t('coa.class'), t('coa.code'), t('coa.name'), ...pairs.flatMap((p) => [`${p} (${t('jr.debit')})`, `${p} (${t('jr.credit')})`])],
		[...groups.flatMap((g) => g.rows.map((r) => [names[g.cls], r.code, r.name, ...r.six.map((c) => (c / 100).toFixed(2))])), ['', '', t('rpt.total'), ...total.map((c) => (c / 100).toFixed(2))]]);
</script>

{#snippet cells(s: Six)}{#each s as c, i (i)}<td class="num {i % 2 ? '' : 'edge'}">{money(c)}</td>{/each}{/snippet}

<ReportPage title={t('rpt.trial')} hint={t('lr.tbHint')} period="" sheet wide error={q.error} loading={ready && q.isPending} {stats} csv={v ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('ro.view')}<select bind:value={brief} class="ml-1 rounded border px-2 py-1"><option value={false}>{t('st.detail')}</option><option value={true}>{t('lr.briefClass')}</option></select></label>
	{/snippet}
	{#if v}
		{#if !v.balanced}<p class="mt-4 rounded border border-red-300 bg-red-50 p-3 text-sm text-red-700" role="alert">{t('lr.tbBad')}</p>{/if}
		<ReportSheet title={t('rpt.trial')} period={`${t('st.forPeriod')} ${longDate(from)} – ${longDate(to)}`} sign>
			<div class="overflow-x-auto">
				<table class="rt" data-nofilter>
					<thead>
						<tr><th rowspan="2">{t('rpt.code')}</th><th rowspan="2">{t('rpt.name')}</th>{#each pairs as p (p)}<th colspan="2" class="mid edge">{p}</th>{/each}</tr>
						<tr>{#each pairs as p (p)}<th class="num edge">{t('jr.debit')}</th><th class="num">{t('jr.credit')}</th>{/each}</tr>
					</thead>
					<tbody>
						{#each groups as g (g.cls)}
							{#if brief}
								<tr><td></td><td>{names[g.cls]}</td>{@render cells(g.sum)}</tr>
							{:else}
								<tr class="sec"><td colspan="8">{names[g.cls]}</td></tr>
								{#each g.rows as r (r.account_id)}
									<tr><td class="code">{r.code}</td><td><a class="hover:text-primary-900 hover:underline" href="/reports/ledger?account={r.account_id}&from={from}&to={to}">{r.name}</a></td>{@render cells(r.six)}</tr>
								{/each}
								<tr class="sub"><td></td><td>{t('st.totalOf')} {names[g.cls]}</td>{@render cells(g.sum)}</tr>
							{/if}
						{:else}<tr><td colspan="8" class="text-slate-500">{t('rpt.empty')}</td></tr>{/each}
					</tbody>
					{#if groups.length}<tfoot><tr class="tot"><td colspan="2">{t('rpt.total')}</td>{@render cells(total)}</tr></tfoot>{/if}
				</table>
			</div>
		</ReportSheet>
	{/if}
</ReportPage>
