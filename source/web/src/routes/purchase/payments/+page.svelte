<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type R = { id: string; supplier_id: string | null; kind: string; number: string; supplier_name: string | null; date: string; amount: string; memo: string; unapplied: string; pph_code: string | null; pph_amount: string };
	type I = { id: string; kind: string; number: string; supplier_id: string; outstanding: string; currency: string };
	type A = { id: string; code: string; name: string; is_group: boolean; active: boolean; is_cash_bank: boolean };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['payments', co.active], queryFn: () => api<{ payments: R[] }>('/api/purchase/payments') }));
	const iq = createQuery(() => ({ queryKey: ['bills', co.active], queryFn: () => api<{ bills: I[] }>('/api/purchase/bills?kind=bill') }));
	const cq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], queryFn: () => api<{ partners: { id: string; name: string; active: boolean }[] }>('/api/partners?kind=supplier') }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts') }));
	const suppliers = $derived((cq.data?.partners ?? []).filter((c) => c.active));
	const ledger = $derived((aq.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	const cash = $derived(ledger.filter((a) => a.is_cash_bank)), counters = $derived(ledger.filter((a) => !a.is_cash_bank));
	const fq = createQuery(() => ({ queryKey: ['fx-cur', co.active], queryFn: () => api<{ currencies: { code: string; active: boolean }[] }>('/api/fx/currencies') }));
	const currencies = $derived((fq.data?.currencies ?? []).filter((c) => c.active));

	let error = $state(''), kind = $state<'payment' | 'no_bill'>('payment'), date = $state(todayISO()), supplier = $state(''), cashAcc = $state(''), counter = $state(''), amount = $state(''), memo = $state('');
	let cur = $state('IDR'), fxRate = $state(''), fxNote = $state(''), pphCode = $state(''), pphBase = $state('');
	let alloc = $state<Record<string, string>>({});
	const open = $derived((iq.data?.bills ?? []).filter((i) => i.supplier_id === supplier && i.currency === cur && i.outstanding !== '0.00'));
	let apply = $state<{ receipt: string; invoice: string; amount: string } | null>(null);

	async function run(fn: () => Promise<unknown>) {
		error = '';
		try { await fn(); await qc.invalidateQueries(); return true; } catch (x) { error = errKey(x); return false; }
	}
	async function save(e: Event) {
		e.preventDefault();
		const allocations = Object.entries(alloc).filter(([, v]) => v && v !== '0')
			.map(([invoice_id, a]) => (cur === 'IDR' ? { invoice_id, amount: a } : { invoice_id, amount_foreign: a }));
		const money = cur === 'IDR' ? { amount } : { amount_foreign: amount };
		const pph = kind === 'payment' && cur === 'IDR' && pphCode && pphBase ? { pph_code: pphCode, pph_base: pphBase } : {};
		const body = kind === 'payment'
			? { kind, date, supplier_id: supplier, cash_account_id: cashAcc, memo, allocations, currency: cur, fx_rate: fxRate, fx_note: fxNote, ...pph, ...money }
			: { kind, date, supplier_id: supplier || null, cash_account_id: cashAcc, counter_account_id: counter, memo, currency: cur, fx_rate: fxRate, fx_note: fxNote, ...money };
		if (await run(() => api('/api/purchase/payments', body))) { alloc = {}; amount = ''; memo = ''; pphCode = ''; pphBase = ''; }
	}
	async function doApply(e: Event) {
		e.preventDefault();
		if (apply && (await run(() => api(`/api/purchase/payments/${apply!.receipt}/apply`, { bill_id: apply!.invoice, amount: apply!.amount, date: todayISO() })))) apply = null;
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('pu.paymentsTitle')}</h1>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('jr.date')}</th><th>{t('pu.supplier')}</th><th>{t('sl.kind')}</th><th class="text-right">{t('sl.amount')}</th><th class="text-right">{t('txr.pph')}</th><th class="text-right">{t('pu.advance')}</th><th></th></tr></thead>
		<tbody>
			{#each q.data?.payments ?? [] as r (r.id)}
				<tr class="border-t">
					<td class="py-1 font-mono text-xs">{r.number}</td><td>{r.date}</td><td>{r.supplier_name ?? '—'}</td><td>{r.kind === 'payment' ? t('pu.rkPayment') : t('pu.rkNoBill')}</td>
					<td class="text-right font-mono">{fmtMoney(r.amount)}</td><td class="text-right font-mono">{r.pph_code ? fmtMoney(r.pph_amount) : '—'}</td><td class="text-right font-mono">{r.unapplied !== '0.00' ? fmtMoney(r.unapplied) : '—'}</td>
					<td class="text-right">{#if r.unapplied !== '0.00' && can('purchase.payments', 'create')}<button class="text-orange-700 hover:underline" onclick={() => (apply = { receipt: r.id, invoice: '', amount: r.unapplied })}>{t('pu.applyAdvance')}</button>{/if}</td>
				</tr>
			{:else}
				<tr><td colspan="8" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	{#if apply}
		{@const r = (q.data?.payments ?? []).find((x) => x.id === apply!.receipt)}
		<form class="mt-4 flex items-end gap-2 rounded border bg-white p-4" onsubmit={doApply}>
			<label class="text-sm">{t('pu.bill')}<select bind:value={apply.invoice} required class="mt-1 block w-64 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each (iq.data?.bills ?? []).filter((i) => i.supplier_id === (q.data?.payments ?? []).find((x) => x.id === apply!.receipt)?.supplier_id && i.outstanding !== '0.00') as i (i.id)}<option value={i.id}>{i.number} · {fmtMoney(i.outstanding)}</option>{/each}</select></label>
			<label class="text-sm">{t('sl.amount')}<input bind:value={apply.amount} inputmode="decimal" class="mt-1 block w-32 rounded border px-2 py-1 text-right" /></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white">{t('pu.applyAdvance')}</button>
			<button type="button" class="rounded border px-3 py-2 text-sm" onclick={() => (apply = null)}>{t('common.cancel')}</button>
			<span class="text-xs text-slate-500">{r?.number}</span>
		</form>
	{/if}
	{#if can('purchase.payments', 'create')}
		<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
			<div class="flex flex-wrap items-end gap-3">
				<label class="text-sm">{t('sl.kind')}<select bind:value={kind} class="mt-1 block rounded border px-2 py-1"><option value="payment">{t('pu.rkPayment')}</option><option value="no_bill">{t('pu.rkNoBill')}</option></select></label>
				<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('pu.supplier')}<select bind:value={supplier} required={kind === 'payment'} class="mt-1 block w-56 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each suppliers as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></label>
				<label class="text-sm">{t('sl.cashAccount')}<select bind:value={cashAcc} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={cash} /></select></label>
				{#if kind === 'no_bill'}<label class="text-sm">{t('sl.counterAccount')}<select bind:value={counter} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={counters} /></select></label>{/if}
				<label class="text-sm">{t('fx.currency')}<select bind:value={cur} class="mt-1 block rounded border px-2 py-1"><option value="IDR">IDR</option>{#each currencies.filter((c) => c.code !== 'IDR') as c (c.code)}<option value={c.code}>{c.code}</option>{/each}</select></label>
				{#if cur !== 'IDR'}
					<label class="text-sm">{t('fx.rate')}<input bind:value={fxRate} inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
					<label class="text-sm">{t('fx.note')}<input bind:value={fxNote} maxlength="300" class="mt-1 block w-40 rounded border px-2 py-1" /></label>
				{/if}
				<label class="text-sm">{cur === 'IDR' ? t('sl.amount') : t('fx.amountForeign')}<input bind:value={amount} required inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right" /></label>
				<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			</div>
			{#if kind === 'payment' && cur === 'IDR'}
				<div class="flex flex-wrap items-end gap-3">
					<label class="text-sm">{t('pu.pphCode')}<input bind:value={pphCode} placeholder="PPH23_JASA" maxlength="20" class="mt-1 block w-40 rounded border px-2 py-1 font-mono" /></label>
					<label class="text-sm">{t('pu.pphBase')}<input bind:value={pphBase} inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right" /></label>
				</div>
				<p class="text-xs text-slate-500">{t('pu.pphHint')}</p>
			{/if}
			{#if cur !== 'IDR'}<p class="text-xs text-slate-500">{t('fx.rateHint')}</p>{/if}
			{#if kind === 'payment' && supplier}
				<table class="w-full text-sm">
					<thead><tr class="text-left text-slate-500"><th>{t('pu.bill')}</th><th class="text-right">{t('pu.outstanding')}</th><th class="w-40 text-right">{cur === 'IDR' ? t('sl.allocate') : t('fx.amountForeign')}</th></tr></thead>
					<tbody>
						{#each open as i (i.id)}
							<tr class="border-t"><td class="py-1 font-mono text-xs">{i.number}</td><td class="text-right font-mono">{fmtMoney(i.outstanding)}</td>
								<td><input bind:value={alloc[i.id]} inputmode="decimal" class="w-full rounded border px-2 py-1 text-right" /></td></tr>
						{:else}<tr><td colspan="3" class="py-2 text-slate-500">{t('pu.noOpenBill')}</td></tr>{/each}
					</tbody>
				</table>
				<p class="text-xs text-slate-500">{t('pu.advanceHint')}</p>
			{/if}
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pu.savePayment')}</button>
		</form>
	{/if}
</div>
