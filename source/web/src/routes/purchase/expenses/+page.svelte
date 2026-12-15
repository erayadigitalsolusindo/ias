<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type E = { id: string; number: string; supplier_name: string | null; date: string; account_name: string; amount: string; memo: string };
	type A = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean; is_cash_bank: boolean };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['expenses', co.active], queryFn: () => api<{ expenses: E[] }>('/api/purchase/expenses') }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts') }));
	const sq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], queryFn: () => api<{ partners: { id: string; name: string; active: boolean }[] }>('/api/partners?kind=supplier') }));
	const ledger = $derived((aq.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	const cash = $derived(ledger.filter((a) => a.is_cash_bank));
	const expense = $derived(ledger.filter((a) => ['expense', 'cogs', 'other_expense'].includes(a.class)));
	const suppliers = $derived((sq.data?.partners ?? []).filter((s) => s.active));

	let error = $state(''), date = $state(todayISO()), supplier = $state(''), exp = $state(''), cashAcc = $state(''), amount = $state(''), memo = $state('');
	async function save(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api('/api/purchase/expenses', { date, supplier_id: supplier || null, expense_account_id: exp, cash_account_id: cashAcc, amount, memo });
			await qc.invalidateQueries();
			amount = ''; memo = '';
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('pu.expensesTitle')}</h1>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('jr.date')}</th><th>{t('pu.supplier')}</th><th>{t('pu.expAccount')}</th><th class="text-right">{t('sl.amount')}</th><th>{t('sl.memo')}</th></tr></thead>
		<tbody>
			{#each q.data?.expenses ?? [] as r (r.id)}
				<tr class="border-t"><td class="py-1 font-mono text-xs">{r.number}</td><td>{r.date}</td><td>{r.supplier_name ?? '—'}</td><td>{r.account_name}</td><td class="text-right font-mono">{fmtMoney(r.amount)}</td><td>{r.memo}</td></tr>
			{:else}
				<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	{#if can('purchase.expenses', 'create')}
		<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
			<div class="flex flex-wrap items-end gap-3">
				<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('pu.supplier')}<select bind:value={supplier} class="mt-1 block w-48 rounded border px-2 py-1"><option value="">—</option>{#each suppliers as s (s.id)}<option value={s.id}>{s.name}</option>{/each}</select></label>
				<label class="text-sm">{t('pu.expAccount')}<select bind:value={exp} required class="mt-1 block w-52 rounded border px-2 py-1"><option value="">—</option>{#each expense as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
				<label class="text-sm">{t('sl.cashAccount')}<select bind:value={cashAcc} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">—</option>{#each cash as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
				<label class="text-sm">{t('sl.amount')}<input bind:value={amount} required inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right" /></label>
				<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			</div>
			<p class="text-xs text-slate-500">{t('pu.expenseHint')}</p>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pu.saveExpense')}</button>
		</form>
	{/if}
</div>
