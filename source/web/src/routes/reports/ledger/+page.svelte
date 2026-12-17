<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { page } from '$app/state';
	import { createInfiniteQuery, createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import ReportSheet from '#lib/ReportSheet.svelte';
	import { t, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { fiscalStartISO, longDate, shortDate, todayISO } from '#lib/dates.ts';
	import { downloadCsv, loadAll } from '#lib/export.ts';
	import type { TrialRow } from '#lib/trial.ts';

	type Account = { id: string; code: string; name: string; is_group: boolean; active: boolean };
	type Row = { journal_id: string; date: string; number: string; memo: string; contra: string[]; debit: string; credit: string; balance: string };
	type Ledger = { account: { code: string; name: string }; opening: string; rows: Row[]; total_debit: string; total_credit: string; closing: string; next_cursor: string };

	// Tautan dari neraca saldo membawa akun dan rentang tanggalnya. Tanpa itu: awal tahun buku s/d hari ini, tanggal lokal.
	const link = page.url.searchParams;
	let from = $state(link.get('from') ?? fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(link.get('to') ?? todayISO());
	let accountId = $state(link.get('account') ?? '');
	const ready = $derived(!!from && !!to && from <= to);
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Account[] }>('/api/accounts') }));
	const choices = $derived((accounts.data?.accounts ?? []).filter((a) => !a.is_group));
	const q = createInfiniteQuery(() => ({
		queryKey: ['rpt-ledger', co.active, accountId, from, to],
		enabled: !!accountId && ready,
		initialPageParam: '',
		queryFn: ({ pageParam }) => api<Ledger>(`/api/reports/ledger?account_id=${accountId}&from=${from}&to=${to}&cursor=${encodeURIComponent(pageParam)}`),
		getNextPageParam: (last: Ledger) => last.next_cursor || undefined
	}));
	// Tanpa akun terpilih: ringkasan semua akun, dari neraca saldo.
	const all = createQuery(() => ({ queryKey: ['rpt-tb', co.active, from, to], enabled: !accountId && ready, queryFn: () => api<{ rows: TrialRow[]; total_debit: string; total_credit: string }>(`/api/reports/trial-balance?from=${from}&to=${to}`) }));
	const rows = $derived(q.data?.pages.flatMap((p) => p.rows) ?? []);
	const head = $derived(accountId ? q.data?.pages[0] : undefined);
	const index = $derived(accountId ? undefined : all.data);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const period = $derived(ready ? `${t('st.forPeriod')} ${longDate(from)} – ${longDate(to)}` : '');
	const money = (s: string, zero = '–') => (toCents(s) ? fmtCents(toCents(s), loc) : zero);
	// Saldo ditulis positif dengan sisi D/K di belakangnya.
	const bal = (s: string) => { const c = toCents(s); return c ? `${fmtCents(Math.abs(c), loc)} ${c > 0 ? t('lr.dr') : t('lr.cr')}` : '–'; };
	const stats = $derived(head ? [
		{ label: t('rpt.opening'), value: bal(head.opening) },
		{ label: t('jr.sumDebit'), value: money(head.total_debit) },
		{ label: t('jr.sumCredit'), value: money(head.total_credit) },
		{ label: t('rpt.closing'), value: bal(head.closing) }
	] : []);
	const csv = () => {
		if (head) downloadCsv(`buku-besar-${head.account.code}-${from}-${to}.csv`, [t('jr.date'), t('jr.number'), t('jr.memo'), t('lr.contra'), t('jr.debit'), t('jr.credit'), t('rpt.balance')],
			[[from, '', t('rpt.opening'), '', '', '', head.opening], ...rows.map((r) => [r.date, r.number, r.memo, r.contra.join('; '), r.debit, r.credit, r.balance]), [to, '', t('rpt.closing'), '', head.total_debit, head.total_credit, head.closing]]);
		else if (index) downloadCsv(`buku-besar-${from}-${to}.csv`, [t('coa.code'), t('coa.name'), t('rpt.opening'), t('jr.debit'), t('jr.credit'), t('rpt.closing')], index.rows.map((r) => [r.code, r.name, r.opening, r.debit, r.credit, r.closing]));
	};
</script>

<ReportPage title={t('rpt.ledger')} hint={t('lr.glHint')} period="" sheet wide={!!accountId} error={accountId ? q.error : all.error} loading={ready && (accountId ? q.isPending : all.isPending)} {stats} csv={head || index ? csv : undefined} before={async () => !accountId || loadAll(q)}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.account')}<select bind:value={accountId} class="ml-1 w-72 rounded border px-2 py-1"><option value="">{t('lr.glAll')}</option><AcctOptions ok={choices} /></select></label>
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
	{/snippet}
	{#if head}
		<ReportSheet title={t('rpt.ledger')} {period} sign>
			<h3>{head.account.code} · {head.account.name}</h3>
			<div class="overflow-x-auto">
				<table class="rt">
					<thead>
						<tr><th>{t('jr.date')}</th><th>{t('lr.voucher')}</th><th>{t('jr.memo')}</th><th>{t('lr.contra')}</th><th class="num">{t('jr.debit')}</th><th class="num">{t('jr.credit')}</th><th class="num">{t('rpt.balance')}</th></tr>
					</thead>
					<tbody>
						<tr class="font-semibold"><td colspan="6">{t('rpt.opening')}</td><td class="num">{bal(head.opening)}</td></tr>
						{#each rows as r, i (i)}
							<tr>
								<td class="whitespace-nowrap">{shortDate(r.date)}</td>
								<td class="whitespace-nowrap"><a class="text-primary-900 hover:underline" href="/journals/{r.journal_id}">{r.number}</a></td>
								<td>{r.memo}</td>
								<td class="text-slate-500" title={r.contra.join('\n')}>{r.contra[0] ?? '–'}{#if r.contra.length > 1}<span class="ml-1 whitespace-nowrap">+{r.contra.length - 1}</span>{/if}</td>
								<td class="num">{money(r.debit, '')}</td>
								<td class="num">{money(r.credit, '')}</td>
								<td class="num">{bal(r.balance)}</td>
							</tr>
						{:else}<tr><td colspan="7" class="text-slate-500">{t('rpt.empty')}</td></tr>{/each}
					</tbody>
					<tfoot><tr class="tot"><td colspan="4">{t('lr.totalClosing')}</td><td class="num">{money(head.total_debit)}</td><td class="num">{money(head.total_credit)}</td><td class="num">{bal(head.closing)}</td></tr></tfoot>
				</table>
			</div>
		</ReportSheet>
		{#if q.hasNextPage}
			<div class="mt-4 text-center print:hidden"><button class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" disabled={q.isFetchingNextPage} onclick={() => q.fetchNextPage()}>{t('jr.more')}</button></div>
		{/if}
	{:else if index}
		<ReportSheet title={t('lr.glSummary')} {period} sign>
			<div class="overflow-x-auto">
				<table class="rt">
					<thead><tr><th>{t('rpt.code')}</th><th>{t('rpt.name')}</th><th class="num">{t('rpt.opening')}</th><th class="num">{t('jr.debit')}</th><th class="num">{t('jr.credit')}</th><th class="num">{t('rpt.closing')}</th></tr></thead>
					<tbody>
						{#each index.rows as r (r.account_id)}
							<tr>
								<td class="code">{r.code}</td>
								<td><button class="text-left normal-case text-primary-900 hover:underline" data-noicon onclick={() => (accountId = r.account_id)}>{r.name}</button></td>
								<td class="num">{bal(r.opening)}</td><td class="num">{money(r.debit)}</td><td class="num">{money(r.credit)}</td><td class="num">{bal(r.closing)}</td>
							</tr>
						{:else}<tr><td colspan="6" class="text-slate-500">{t('rpt.empty')}</td></tr>{/each}
					</tbody>
					<tfoot><tr class="tot"><td colspan="3">{t('lr.periodTotal')}</td><td class="num">{money(index.total_debit)}</td><td class="num">{money(index.total_credit)}</td><td></td></tr></tfoot>
				</table>
			</div>
		</ReportSheet>
	{/if}
</ReportPage>
