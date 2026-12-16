<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import MasterSelect from '#lib/MasterSelect.svelte';
	import Search from '#lib/Search.svelte';
	import { paged } from '#lib/paged.svelte.ts';
	import More from '#lib/More.svelte';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type R = { id: string; customer_id: string | null; kind: string; number: string; customer_name: string | null; date: string; amount: string; memo: string; unapplied: string };
	type I = { id: string; kind: string; number: string; customer_id: string; outstanding: string; currency: string };
	type A = { id: string; code: string; name: string; is_group: boolean; active: boolean; is_cash_bank: boolean };
	const qc = useQueryClient();
	const q = paged<R>(() => ({ key: ['receipts', co.active], path: '/api/sales/receipts', field: 'receipts' }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts') }));
	const ledger = $derived((aq.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	const cash = $derived(ledger.filter((a) => a.is_cash_bank)), counters = $derived(ledger.filter((a) => !a.is_cash_bank));
	const fq = createQuery(() => ({ queryKey: ['fx-cur', co.active], queryFn: () => api<{ currencies: { code: string; active: boolean }[] }>('/api/fx/currencies') }));
	const currencies = $derived((fq.data?.currencies ?? []).filter((c) => c.active));

	let error = $state(''), kind = $state<'payment' | 'no_invoice'>('payment'), date = $state(todayISO()), customer = $state(''), cashAcc = $state(''), counter = $state(''), amount = $state(''), memo = $state('');
	let cur = $state('IDR'), fxRate = $state(''), fxNote = $state('');
	let alloc = $state<Record<string, string>>({});
	// Dokumen belum lunas disaring server per mitra, jadi yang lama tetap bisa dipilih.
	const openOf = (id: string | null | undefined) => ({ key: ['invoices', co.active], path: `/api/sales/invoices?only=open&customer_id=${id}`, field: 'invoices', limit: 500, enabled: !!id });
	const openQ = paged<I>(() => openOf(customer));
	const open = $derived(openQ.rows.filter((i) => i.currency === cur));
	let apply = $state<{ receipt: string; invoice: string; amount: string } | null>(null);
	const applyQ = paged<I>(() => openOf(q.rows.find((x) => x.id === apply?.receipt)?.customer_id));

	async function run(fn: () => Promise<unknown>) {
		error = '';
		try { await fn(); await qc.invalidateQueries(); return true; } catch (x) { error = errKey(x); return false; }
	}
	async function save(e: Event) {
		e.preventDefault();
		const allocations = Object.entries(alloc).filter(([, v]) => v && v !== '0')
			.map(([invoice_id, a]) => (cur === 'IDR' ? { invoice_id, amount: a } : { invoice_id, amount_foreign: a }));
		const money = cur === 'IDR' ? { amount } : { amount_foreign: amount };
		const body = kind === 'payment'
			? { kind, date, customer_id: customer, cash_account_id: cashAcc, memo, allocations, currency: cur, fx_rate: fxRate, fx_note: fxNote, ...money }
			: { kind, date, customer_id: customer || null, cash_account_id: cashAcc, counter_account_id: counter, memo, currency: cur, fx_rate: fxRate, fx_note: fxNote, ...money };
		if (await run(() => api('/api/sales/receipts', body))) { alloc = {}; amount = ''; memo = ''; }
	}
	async function doApply(e: Event) {
		e.preventDefault();
		if (apply && (await run(() => api(`/api/sales/receipts/${apply!.receipt}/apply`, { invoice_id: apply!.invoice, amount: apply!.amount, date: todayISO() })))) apply = null;
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('sl.receiptsTitle')}</h1>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<Search {q} />
	<table data-nofilter={q.partial || undefined} class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('jr.date')}</th><th>{t('sl.customer')}</th><th>{t('sl.kind')}</th><th class="text-right">{t('sl.amount')}</th><th class="text-right">{t('sl.advance')}</th><th></th></tr></thead>
		<tbody>
			{#each q.rows as r (r.id)}
				<tr class="border-t">
					<td class="py-1 font-mono text-xs">{r.number}</td><td>{r.date}</td><td>{r.customer_name ?? '—'}</td><td>{r.kind === 'payment' ? t('sl.rkPayment') : t('sl.rkNoInvoice')}</td>
					<td class="text-right font-mono">{fmtMoney(r.amount)}</td><td class="text-right font-mono">{r.unapplied !== '0.00' ? fmtMoney(r.unapplied) : '—'}</td>
					<td class="text-right">{#if r.unapplied !== '0.00' && can('sales.receipts', 'create')}<button class="text-orange-700 hover:underline" onclick={() => (apply = { receipt: r.id, invoice: '', amount: r.unapplied })}>{t('sl.applyAdvance')}</button>{/if}</td>
				</tr>
			{:else}
				<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	<More q={q} />
	{#if apply}
		{@const r = q.rows.find((x) => x.id === apply!.receipt)}
		<form class="mt-4 flex items-end gap-2 rounded border bg-white p-4" onsubmit={doApply}>
			<label class="text-sm">{t('sl.invoice')}<select bind:value={apply.invoice} required class="mt-1 block w-64 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each applyQ.rows as i (i.id)}<option value={i.id}>{i.number} · {fmtMoney(i.outstanding)}</option>{/each}</select></label>
			<More q={applyQ} />
			<label class="text-sm">{t('sl.amount')}<input bind:value={apply.amount} inputmode="decimal" class="mt-1 block w-32 rounded border px-2 py-1 text-right" /></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white">{t('sl.applyAdvance')}</button>
			<button type="button" class="rounded border px-3 py-2 text-sm" onclick={() => (apply = null)}>{t('common.cancel')}</button>
			<span class="text-xs text-slate-500">{r?.number}</span>
		</form>
	{/if}
	{#if can('sales.receipts', 'create')}
		<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
			<div class="flex flex-wrap items-end gap-3">
				<label class="text-sm">{t('sl.kind')}<select bind:value={kind} class="mt-1 block rounded border px-2 py-1"><option value="payment">{t('sl.rkPayment')}</option><option value="no_invoice">{t('sl.rkNoInvoice')}</option></select></label>
				<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('sl.customer')}<MasterSelect bind:value={customer} src="customer" required={kind === 'payment'} class="mt-1 block w-56 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('sl.cashAccount')}<select bind:value={cashAcc} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={cash} /></select></label>
				{#if kind === 'no_invoice'}<label class="text-sm">{t('sl.counterAccount')}<select bind:value={counter} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={counters} /></select></label>{/if}
				<label class="text-sm">{t('fx.currency')}<select bind:value={cur} class="mt-1 block rounded border px-2 py-1"><option value="IDR">IDR</option>{#each currencies.filter((c) => c.code !== 'IDR') as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select></label>
				{#if cur !== 'IDR'}
					<label class="text-sm">{t('fx.rate')}<input bind:value={fxRate} inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
					<label class="text-sm">{t('fx.note')}<input bind:value={fxNote} maxlength="300" class="mt-1 block w-40 rounded border px-2 py-1" /></label>
				{/if}
				<label class="text-sm">{cur === 'IDR' ? t('sl.amount') : t('fx.amountForeign')}<input bind:value={amount} required inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right" /></label>
				<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			</div>
			{#if cur !== 'IDR'}<p class="text-xs text-slate-500">{t('fx.rateHint')}</p>{/if}
			{#if kind === 'payment' && customer}
				<table class="w-full text-sm">
					<thead><tr class="text-left text-slate-500"><th>{t('sl.invoice')}</th><th class="text-right">{t('sl.outstanding')}</th><th class="w-40 text-right">{cur === 'IDR' ? t('sl.allocate') : t('fx.amountForeign')}</th></tr></thead>
					<tbody>
						{#each open as i (i.id)}
							<tr class="border-t"><td class="py-1 font-mono text-xs">{i.number}</td><td class="text-right font-mono">{fmtMoney(i.outstanding)}</td>
								<td><input bind:value={alloc[i.id]} inputmode="decimal" class="w-full rounded border px-2 py-1 text-right" /></td></tr>
						{:else}<tr><td colspan="3" class="py-2 text-slate-500">{t('sl.noOpenInvoice')}</td></tr>{/each}
					</tbody>
				</table>
				<More q={openQ} />
				<p class="text-xs text-slate-500">{t('sl.advanceHint')}</p>
			{/if}
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('sl.saveReceipt')}</button>
		</form>
	{/if}
</div>
