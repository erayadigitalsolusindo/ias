<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Pre = { id: string; name: string; memo: string; start_on: string; months: number; amount: string; amortized: string; remaining: string };
	type Account = { id: string; code: string; name: string; class: string; is_cash_bank: boolean; is_group: boolean; subledger: string };

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	const list = createQuery(() => ({ queryKey: ['prepayments', co.active], queryFn: () => api<{ prepayments: Pre[] }>('/api/prepayments') }));
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Account[] }>('/api/accounts') }));
	const acct = $derived((accounts.data?.accounts ?? []).filter((a) => !a.is_group));
	const prepaid = $derived(acct.filter((a) => a.class === 'asset' && !a.is_cash_bank));
	const expense = $derived(acct.filter((a) => a.class === 'expense'));
	const refresh = () => qc.invalidateQueries({ queryKey: ['prepayments'] });

	let name = $state(''), memo = $state(''), startOn = $state(todayISO().slice(0, 8) + '01'), months = $state(12), amount = $state('');
	let prepaidId = $state(''), expenseId = $state(''), through = $state(todayISO().slice(0, 7));
	// default: akun must-have bertipe prepaid dan beban sewa pertama
	$effect(() => {
		if (!prepaidId) prepaidId = prepaid.find((a) => a.subledger === 'prepaid')?.id ?? '';
		if (!expenseId) expenseId = expense.find((a) => /sewa|rent/i.test(a.name))?.id ?? '';
	});

	async function create(ev: Event) {
		ev.preventDefault(); error = info = '';
		try {
			await api('/api/prepayments', { name, memo, start_on: startOn, months: Number(months), amount, prepaid_account_id: prepaidId, expense_account_id: expenseId });
			name = memo = amount = ''; await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function run(ev: Event) {
		ev.preventDefault(); error = info = '';
		try {
			const r = await api<{ periods: string[] }>('/api/prepayments/amortization', { through });
			info = r.periods.length ? `${r.periods.length} ${t('pp.ran')}` : t('pp.nothing');
			await refresh(); qc.invalidateQueries({ queryKey: ['journals'] });
		} catch (x) { error = errKey(x); }
	}
	async function remove(p: Pre) {
		if (!(await ask(t('pp.confirmDelete'), 'danger'))) return;
		error = info = '';
		try { await api(`/api/prepayments/${p.id}`, undefined, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
	const input = 'mt-1 block rounded border px-2 py-1';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('pp.title')}</h1>
	<p class="mt-1 text-sm text-slate-600">{t('pp.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	{#if can('purchase.prepayments', 'create')}
		<form class="mt-6 grid gap-3 rounded border bg-white p-4 sm:grid-cols-3" onsubmit={create}>
			<label class="text-sm sm:col-span-2">{t('pp.name')}<input required bind:value={name} maxlength="200" class="{input} w-full" /></label>
			<label class="text-sm">{t('pp.amount')}<input required bind:value={amount} inputmode="decimal" class="{input} w-full text-right" /></label>
			<label class="text-sm">{t('pp.start')}<input required type="date" bind:value={startOn} class={input} /></label>
			<label class="text-sm">{t('pp.months')}<input required type="number" min="1" max="600" bind:value={months} class="{input} w-24" /></label>
			<label class="text-sm">{t('pp.memo')}<input bind:value={memo} maxlength="500" class="{input} w-full" /></label>
			<label class="text-sm">{t('pp.prepaidAccount')}<select required bind:value={prepaidId} class="{input} w-full"><option value=""></option>{#each prepaid as a}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('pp.expenseAccount')}<select required bind:value={expenseId} class="{input} w-full"><option value=""></option>{#each expense as a}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<div class="flex items-end"><button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button></div>
		</form>
		<form class="mt-4 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={run}>
			<label class="text-sm">{t('pp.through')}<input type="month" required bind:value={through} class={input} /></label>
			<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100">{t('pp.run')}</button>
			<span class="text-xs text-slate-500">{t('pp.runHint')}</span>
		</form>
	{/if}

	{#if list.isError}<p class="mt-4 text-red-600">{te(errKey(list.error))}</p>{/if}
	<table class="mt-6 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-2">{t('pp.name')}</th><th>{t('pp.start')}</th><th class="text-right">{t('pp.months')}</th><th class="text-right">{t('pp.amount')}</th><th class="text-right">{t('pp.amortized')}</th><th class="text-right">{t('pp.remaining')}</th><th></th></tr></thead>
		<tbody>
			{#each list.data?.prepayments ?? [] as p (p.id)}
				<tr class="border-t">
					<td class="py-1.5">{p.name}{#if p.memo}<div class="text-xs text-slate-500">{p.memo}</div>{/if}</td>
					<td>{p.start_on}</td><td class="text-right">{p.months}</td>
					<td class="text-right">{fmtMoney(p.amount)}</td><td class="text-right">{fmtMoney(p.amortized)}</td><td class="text-right">{fmtMoney(p.remaining)}</td>
					<td class="text-right">{#if can('purchase.prepayments', 'delete') && p.amortized === '0.00'}<button class="text-red-600 hover:underline" onclick={() => remove(p)}>{t('common.delete')}</button>{/if}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>
