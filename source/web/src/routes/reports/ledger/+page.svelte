<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createInfiniteQuery, createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Account = { id: string; code: string; name: string; is_group: boolean; active: boolean };
	type Row = { date: string; number: string; memo: string; debit: string; credit: string; balance: string };
	type Ledger = { account: Account; opening: string; rows: Row[]; closing: string; next_cursor: string };

	// Default: awal tahun buku perusahaan aktif (bukan 1 Januari) s/d hari ini, tanggal lokal.
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	const today = todayISO();
	let from = $state(start);
	let to = $state(today);
	let applied = $state({ from: start, to: today });
	let accountId = $state('');
	const accounts = createQuery(() => ({
		queryKey: ['accounts', co.active],
		queryFn: () => api<{ accounts: Account[] }>('/api/accounts')
	}));
	const choices = $derived((accounts.data?.accounts ?? []).filter((a) => !a.is_group));
	const q = createInfiniteQuery(() => ({
		queryKey: ['rpt-ledger', co.active, accountId, applied.from, applied.to],
		initialPageParam: '',
		queryFn: ({ pageParam }) =>
			api<Ledger>(
				`/api/reports/ledger?account_id=${accountId}&from=${applied.from}&to=${applied.to}&cursor=${encodeURIComponent(pageParam)}`
			),
		getNextPageParam: (last: Ledger) => last.next_cursor || undefined,
		enabled: !!accountId
	}));
	const rows = $derived(q.data?.pages.flatMap((p) => p.rows) ?? []);
	const head = $derived(q.data?.pages[0]);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('rpt.ledger')}</h1>
	<form
		class="mt-4 flex flex-wrap items-end gap-2 text-sm"
		onsubmit={(e) => {
			e.preventDefault();
			applied = { from, to };
		}}
	>
		<label>{t('rpt.account')}
			<select bind:value={accountId} class="mt-1 block rounded border bg-white px-2 py-1">
				<option value="">{t('jr.pick')}</option>
				<AcctOptions ok={choices} />
			</select>
		</label>
		<label>{t('rpt.from')}<input type="date" bind:value={from} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<label>{t('rpt.to')}<input type="date" bind:value={to} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('rpt.show')}</button>
		<button
			type="button"
			class="rounded border bg-white px-3 py-2 hover:bg-slate-100"
			onclick={() =>
				downloadCsv(`buku-besar-${applied.from}-${applied.to}.csv`, [t('jr.date'), t('jr.number'), t('jr.memo'), t('jr.debit'), t('jr.credit'), t('rpt.balance')], rows.map((r) => [r.date, r.number ?? '', r.memo, r.debit, r.credit, r.balance]))}>{t('exp.csv')}</button
		>
		<button type="button" class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={printPage}>{t('exp.print')}</button>
	</form>
	{#if !accountId}<p class="mt-4 text-slate-500">{t('rpt.noaccount')}</p>{/if}
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if head}
		<h2 class="mt-6 font-medium">{head.account.code} — {head.account.name}</h2>
		<table class="mt-2 w-full bg-white text-sm">
			<thead>
				<tr class="text-left text-slate-500">
					<th class="py-2">{t('jr.date')}</th>
					<th>{t('jr.number')}</th>
					<th>{t('jr.memo')}</th>
					<th class="text-right">{t('jr.debit')}</th>
					<th class="text-right">{t('jr.credit')}</th>
					<th class="text-right">{t('rpt.balance')}</th>
				</tr>
			</thead>
			<tbody>
				<tr class="border-t bg-slate-50 text-slate-600">
					<td class="py-1.5" colspan="5">{t('rpt.opening')}</td>
					<td class="text-right">{fmtMoney(head.opening, loc)}</td>
				</tr>
				{#each rows as r, i (r.date + r.number + i)}
					<tr class="border-t hover:bg-slate-50">
						<td class="py-1.5">{r.date}</td>
						<td class="font-mono text-xs">{r.number}</td>
						<td>{r.memo}</td>
						<td class="text-right">{r.debit === '0.00' ? '' : fmtMoney(r.debit, loc)}</td>
						<td class="text-right">{r.credit === '0.00' ? '' : fmtMoney(r.credit, loc)}</td>
						<td class="text-right">{fmtMoney(r.balance, loc)}</td>
					</tr>
				{/each}
				<tr class="border-t-2 font-semibold">
					<td class="py-2" colspan="5">{t('rpt.closing')}</td>
					<td class="text-right">{fmtMoney(head.closing, loc)}</td>
				</tr>
			</tbody>
		</table>
		{#if !rows.length}<p class="mt-4 text-slate-500">{t('rpt.empty')}</p>{/if}
		{#if q.hasNextPage}
			<button class="mt-4 rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" disabled={q.isFetchingNextPage} onclick={() => q.fetchNextPage()}>
				{t('jr.more')}
			</button>
		{/if}
	{/if}
</div>
