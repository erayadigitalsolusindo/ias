<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney, toCents } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Cash = { id: string; code: string; name: string; currency: string; balance: string };
	type Acct = { id: string; code: string; name: string; is_group: boolean; active: boolean; is_cash_bank: boolean };
	type Mode = 'receipt' | 'payment' | 'transfer';

	const qc = useQueryClient();
	const cash = createQuery(() => ({
		queryKey: ['banking-cash', co.active],
		queryFn: () => api<{ accounts: Cash[] }>('/api/banking/accounts')
	}));
	const accounts = createQuery(() => ({
		queryKey: ['accounts', co.active],
		queryFn: () => api<{ accounts: Acct[] }>('/api/accounts')
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const ledger = $derived((accounts.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	const counters = $derived(ledger.filter((a) => !a.is_cash_bank));

	let mode = $state<Mode>('receipt');
	let cashId = $state('');
	let counterId = $state('');
	let fromId = $state('');
	let toId = $state('');
	let amount = $state(''), amountForeign = $state(''), fxRate = $state('');
	let memo = $state('');
	let date = $state(todayISO());
	let busy = $state(false);
	let error = $state('');
	let saved = $state('');

	const selected = $derived((cash.data?.accounts ?? []).find((a) => a.id === (mode === 'transfer' ? fromId : cashId)));
	const cur = $derived(selected?.currency ?? 'IDR');
	async function submit(e: Event) {
		e.preventDefault();
		error = '';
		saved = '';
		if (mode === 'transfer' ? !fromId || !toId || fromId === toId : !cashId || !counterId) return (error = 'err.invalid_input');
		const money = cur === 'IDR' ? { amount } : { amount_foreign: amountForeign, fx_rate: fxRate };
		if (cur === 'IDR' && !(toCents(amount) > 0)) return (error = 'err.invalid_input');
		if (cur !== 'IDR' && !(toCents(amountForeign) > 0)) return (error = 'err.invalid_input');
		busy = true;
		try {
			const path = `/api/banking/${mode}`;
			const payload =
				mode === 'transfer'
					? { date, memo, from_account_id: fromId, to_account_id: toId, currency: cur, ...money }
					: { date, memo, cash_account_id: cashId, account_id: counterId, currency: cur, ...money };
			const r = await api<{ number: string }>(path, payload);
			saved = r.number;
			amount = '';
			amountForeign = '';
			fxRate = '';
			memo = '';
			await qc.invalidateQueries({ queryKey: ['banking-cash'] });
			await qc.invalidateQueries({ queryKey: ['journals'] });
		} catch (x) {
			error = errKey(x);
		} finally {
			busy = false;
		}
	}
</script>

<div class="mx-auto max-w-3xl p-8">
	<div class="flex items-center justify-between">
		<h1 class="text-2xl font-semibold">{t('bank.title')}</h1>
		<a href="/banking/reconcile" class="text-sm text-orange-700 hover:underline">{t('bank.reconcile')}</a>
	</div>

	<section class="mt-4 grid gap-3 sm:grid-cols-2">
		{#each cash.data?.accounts ?? [] as a (a.id)}
			<div class="rounded border bg-white p-4">
				<p class="text-sm text-slate-500"><span class="font-mono text-xs">{a.code}</span> {a.name}{#if a.currency !== 'IDR'} <span class="rounded bg-sky-100 px-1 text-xs text-sky-700">{a.currency}</span>{/if}</p>
				<p class="mt-1 text-xl font-semibold">{fmtMoney(a.balance, loc)}</p>
			</div>
		{/each}
	</section>
	{#if cash.data && cash.data.accounts.length === 0}<p class="mt-4 text-sm text-slate-500">{t('bank.none')}</p>{/if}

	<form class="mt-6 space-y-3 rounded border bg-white p-4" onsubmit={submit}>
		<div class="flex gap-2 text-sm">
			{#each [{ m: 'receipt', k: 'bank.receipt' }, { m: 'payment', k: 'bank.payment' }, { m: 'transfer', k: 'bank.transfer' }] as const as tab (tab.m)}
				<button
					type="button"
					class="rounded px-3 py-1.5 {mode === tab.m ? 'bg-orange-600 text-white' : 'border hover:bg-slate-100'}"
					onclick={() => {
						mode = tab.m as Mode;
						saved = '';
						error = '';
					}}>{t(tab.k)}</button
				>
			{/each}
		</div>
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="text-sm">{t('bank.date')}<input type="date" bind:value={date} required class="mt-1 block w-full rounded border px-2 py-1" /></label>
			{#if cur === 'IDR'}
				<label class="text-sm">{t('bank.amount')}<input bind:value={amount} inputmode="decimal" placeholder="0.00" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			{:else}
				<label class="text-sm">{t('fx.amountForeign')} ({cur})<input bind:value={amountForeign} inputmode="decimal" placeholder="0.00" class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('fx.rate')}<input bind:value={fxRate} inputmode="decimal" class="mt-1 block w-full rounded border px-2 py-1 text-right font-mono" /></label>
			{/if}
			{#if mode === 'transfer'}
				<label class="text-sm">{t('bank.from')}
					<select bind:value={fromId} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('bank.choose')}</option>
						{#each ledger.filter((a) => a.is_cash_bank) as a (a.id)}<option value={a.id}>{a.code} — {a.name}</option>{/each}
					</select>
				</label>
				<label class="text-sm">{t('bank.to')}
					<select bind:value={toId} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('bank.choose')}</option>
						{#each ledger.filter((a) => a.is_cash_bank) as a (a.id)}<option value={a.id}>{a.code} — {a.name}</option>{/each}
					</select>
				</label>
			{:else}
				<label class="text-sm">{t('bank.cash')}
					<select bind:value={cashId} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('bank.choose')}</option>
						{#each cash.data?.accounts ?? [] as a (a.id)}<option value={a.id}>{a.code} — {a.name}</option>{/each}
					</select>
				</label>
				<label class="text-sm">{mode === 'receipt' ? t('bank.fromAccount') : t('bank.toAccount')}
					<select bind:value={counterId} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('bank.choose')}</option>
						{#each counters as a (a.id)}<option value={a.id}>{a.code} — {a.name}</option>{/each}
					</select>
				</label>
			{/if}
			<label class="text-sm sm:col-span-2">{t('bank.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
		</div>
		{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
		{#if saved}<p class="text-sm text-green-700">{t('bank.saved')} {saved}</p>{/if}
		<button disabled={busy} class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700 disabled:opacity-50">{t('bank.submit')}</button>
	</form>
	<p class="mt-3 text-xs text-slate-500">{t('bank.hint')}</p>
</div>
