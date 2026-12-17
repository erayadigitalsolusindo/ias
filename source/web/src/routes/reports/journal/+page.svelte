<script lang="ts">
	import { createInfiniteQuery, createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import ReportSheet from '#lib/ReportSheet.svelte';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { fiscalStartISO, longDate, shortDate, todayISO } from '#lib/dates.ts';
	import { downloadCsv, loadAll } from '#lib/export.ts';

	type Line = { account_code: string; account_name: string; debit: string; credit: string; memo: string };
	type J = { id: string; number: string; date: string; memo: string; kind: string; total: string; lines: Line[] };
	type Page = { journals: J[]; next_cursor: string };

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	let from = $state(fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(todayISO());
	const ready = $derived(!!from && !!to && from <= to);
	const q = createInfiniteQuery(() => ({
		queryKey: ['rpt-journal', co.active, from, to],
		enabled: ready,
		initialPageParam: '',
		queryFn: ({ pageParam }) => api<Page>(`/api/reports/journal?from=${from}&to=${to}&cursor=${encodeURIComponent(pageParam)}`),
		getNextPageParam: (last: Page) => last.next_cursor || undefined
	}));
	// Daftar jurnal berhalaman, jadi jumlah seluruh periode diambil dari neraca saldo (jurnal yang sama).
	const tb = createQuery(() => ({ queryKey: ['rpt-tb', co.active, from, to], enabled: ready, queryFn: () => api<{ total_debit: string; total_credit: string }>(`/api/reports/trial-balance?from=${from}&to=${to}`) }));
	const rows = $derived(q.data?.pages.flatMap((p) => p.journals ?? []) ?? []);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const money = (s: string) => fmtCents(toCents(s), loc);
	const side = (s: string) => (toCents(s) ? money(s) : '');
	const debit = $derived(toCents(tb.data?.total_debit ?? '0')), credit = $derived(toCents(tb.data?.total_credit ?? '0'));
	const stats = $derived([
		{ label: t('jr.sumDebit'), value: fmtCents(debit, loc) },
		{ label: t('jr.sumCredit'), value: fmtCents(credit, loc) },
		{ label: t('jr.diff'), value: fmtCents(debit - credit, loc), note: debit === credit ? t('rpt.balanced') : t('rpt.unbalanced'), warn: debit !== credit },
		{ label: t('lr.shown'), value: rows.length.toLocaleString(loc), note: q.hasNextPage ? t('lr.partial') : t('lr.complete') }
	]);
	// Semua isPending dibaca setiap kali (bukan ||): TanStack hanya mengabari properti yang pernah dibaca, jadi query yang selesai lebih dulu bisa terlewat dan halaman macet memuat.
	const waiting = $derived([q.isPending, tb.isPending].includes(true));
	const csv = () => downloadCsv(`jurnal-umum-${from}-${to}.csv`, [t('jr.date'), t('jr.number'), t('jr.memo'), t('coa.code'), t('jr.account'), t('lr.lineMemo'), t('jr.debit'), t('jr.credit')],
		rows.flatMap((j) => j.lines.map((l) => [j.date, j.number, j.memo, l.account_code, l.account_name, l.memo, l.debit, l.credit])));
</script>

<ReportPage title={t('rpt.journal')} hint={t('lr.jrHint')} period="" sheet error={q.error ?? tb.error} loading={ready && waiting} {stats} csv={rows.length ? csv : undefined} before={() => loadAll(q)}>
	{#snippet filters()}
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
	{/snippet}
	{#if q.data}
		<ReportSheet title={t('rpt.journal')} period={`${t('st.forPeriod')} ${longDate(from)} – ${longDate(to)}`} sign>
			<div class="overflow-x-auto">
				<table class="rt jr" data-nofilter>
					<thead>
						<tr><th>{t('jr.date')}</th><th>{t('lr.voucher')}</th><th>{t('rpt.code')}</th><th>{t('lr.entry')}</th><th class="num">{t('jr.debit')}</th><th class="num">{t('jr.credit')}</th></tr>
					</thead>
					{#each rows as j (j.id)}
						<tbody>
							<tr class="top">
								<td class="whitespace-nowrap">{shortDate(j.date)}</td>
								<td class="whitespace-nowrap"><a class="text-primary-900 hover:underline" href="/journals/{j.id}">{j.number}</a></td>
								<td colspan="4">{j.memo || '–'}{#if j.kind !== 'general'}<span class="ml-2 rounded bg-primary-100 px-2 text-xs text-primary-900">{te('jr.kind.' + j.kind)}</span>{/if}</td>
							</tr>
							{#each j.lines as l, i (i)}
								<tr>
									<td colspan="2"></td>
									<td class="code">{l.account_code}</td>
									<td class={toCents(l.credit) ? 'cr' : ''}>{l.account_name}{#if l.memo && l.memo !== j.memo}<span class="block text-xs text-slate-500">{l.memo}</span>{/if}</td>
									<td class="num">{side(l.debit)}</td>
									<td class="num">{side(l.credit)}</td>
								</tr>
							{/each}
							<tr class="sum"><td colspan="4"></td><td class="num">{money(j.total)}</td><td class="num">{money(j.total)}</td></tr>
						</tbody>
					{:else}<tbody><tr><td colspan="6" class="text-slate-500">{t('rpt.empty')}</td></tr></tbody>{/each}
					{#if rows.length}<tfoot><tr class="tot"><td colspan="4">{t('lr.periodTotal')}</td><td class="num">{fmtCents(debit, loc)}</td><td class="num">{fmtCents(credit, loc)}</td></tr></tfoot>{/if}
				</table>
			</div>
		</ReportSheet>
		{#if q.hasNextPage}
			<div class="mt-4 text-center print:hidden"><button class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" disabled={q.isFetchingNextPage} onclick={() => q.fetchNextPage()}>{t('jr.more')}</button></div>
		{/if}
	{/if}
</ReportPage>

<style>
	.jr tbody { border-bottom: 1px solid var(--color-slate-300); break-inside: avoid; }
	.jr tbody tr { border-bottom: 0; }
	.jr tbody .top td { padding-top: 0.5rem; font-weight: 600; }
	.jr tbody td.cr { padding-left: 2.25rem; } /* akun kredit menjorok, seperti penulisan jurnal */
	.jr tbody .sum td { padding-bottom: 0.5rem; }
	.jr tbody .sum td.num { border-top: 1px solid var(--color-slate-400); font-weight: 600; }
	@media print { .jr tbody td.cr { padding-left: 18px; } }
</style>
