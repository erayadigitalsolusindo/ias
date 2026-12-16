<script lang="ts">
	import { createInfiniteQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Line = { account_code: string; account_name: string; debit: string; credit: string; memo: string };
	type J = { id: string; number: string; date: string; memo: string; kind: string; total: string; lines: Line[] };
	type Page = { journals: J[]; next_cursor: string };

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	const today = todayISO();
	let from = $state(start);
	let to = $state(today);
	let applied = $state({ from: start, to: today });
	const q = createInfiniteQuery(() => ({
		queryKey: ['rpt-journal', co.active, applied.from, applied.to],
		initialPageParam: '',
		queryFn: ({ pageParam }) =>
			api<Page>(`/api/reports/journal?from=${applied.from}&to=${applied.to}&cursor=${encodeURIComponent(pageParam)}`),
		getNextPageParam: (last: Page) => last.next_cursor || undefined
	}));
	const rows = $derived(q.data?.pages.flatMap((p) => p.journals) ?? []);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.journal')}</h1>
	<form
		class="mt-4 flex flex-wrap items-end gap-2 text-sm"
		onsubmit={(e) => {
			e.preventDefault();
			applied = { from, to };
		}}
	>
		<label>{t('rpt.from')}<input type="date" bind:value={from} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<label>{t('rpt.to')}<input type="date" bind:value={to} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('rpt.show')}</button>
		<button
			type="button"
			class="rounded border bg-white px-3 py-2 hover:bg-slate-100"
							onclick={() => {
				const out: (string | number)[][] = [];
				for (const j of rows) for (const l of j.lines) out.push([j.date, j.number ?? '', j.memo, l.account_code, l.account_name, l.debit, l.credit]);
				downloadCsv(`jurnal-umum-${applied.from}-${applied.to}.csv`, [t('jr.date'), t('jr.number'), t('jr.memo'), t('coa.code'), t('jr.account'), t('jr.debit'), t('jr.credit')], out);
			}}>{t('exp.csv')}</button
		>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={printPage}>{t('exp.print')}</button>
		<span class="text-slate-500">{t('rpt.postedOnly')}</span>
	</form>
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead>
			<tr class="text-left text-slate-500">
				<th class="py-2">{t('jr.date')}</th>
				<th>{t('jr.number')}</th>
				<th>{t('rpt.code')}</th>
				<th>{t('rpt.name')}</th>
				<th>{t('jr.memo')}</th>
				<th class="text-right">{t('jr.debit')}</th>
				<th class="text-right">{t('jr.credit')}</th>
			</tr>
		</thead>
		<tbody>
			{#each rows as j (j.id)}
				{#each j.lines as l, i}
					<tr class="border-t align-top">
						<td class="py-1.5">{i === 0 ? j.date : ''}</td>
						<td class="font-mono text-xs">{i === 0 ? j.number : ''}</td>
						<td class="font-mono text-xs">{l.account_code}</td>
						<td>{l.account_name}</td>
						<td>{l.memo || (i === 0 ? j.memo : '')}</td>
						<td class="text-right">{l.debit === '0.00' ? '' : fmtMoney(l.debit, loc)}</td>
						<td class="text-right">{l.credit === '0.00' ? '' : fmtMoney(l.credit, loc)}</td>
					</tr>
				{/each}
				<tr class="border-t bg-slate-50 text-xs text-slate-500">
					<td colspan="5" class="py-1 pl-2">{j.number} — {j.memo} {#if j.kind !== 'general'}({te('jr.kind.' + j.kind)}){/if}</td>
					<td class="text-right">{t('jr.total')} {fmtMoney(j.total, loc)}</td>
					<td></td>
				</tr>
			{/each}
		</tbody>
	</table>
	{#if q.data && !rows.length}<p class="mt-4 text-slate-500">{t('rpt.empty')}</p>{/if}
	{#if q.hasNextPage}
		<button class="mt-4 rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" disabled={q.isFetchingNextPage} onclick={() => q.fetchNextPage()}>
			{t('jr.more')}
		</button>
	{/if}
</div>
