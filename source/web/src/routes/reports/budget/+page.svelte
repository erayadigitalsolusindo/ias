<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Acct = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean };
	type BRow = { account_id: string; code: string; name: string; class: string; months: string[] };
	type VRow = { account_id: string; code: string; name: string; class: string; budget: string; actual: string; variance: string; annual_budget: string };
	type Var = { year: number; through: number; rows: VRow[]; budget_profit: string; actual_profit: string };
	const pnl = ['revenue', 'cogs', 'expense', 'other_revenue', 'other_expense'];

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	let year = $state(Number(todayISO().slice(0, 4))), through = $state(Number(todayISO().slice(5, 7)));
	let rows = $state<BRow[]>([]), loaded = $state(''), add = $state('');
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const budget = createQuery(() => ({ queryKey: ['budget', co.active, year], queryFn: () => api<BRow[]>(`/api/budgets?year=${year}`) }));
	const variance = createQuery(() => ({ queryKey: ['budget-var', co.active, year, through], queryFn: () => api<Var>(`/api/reports/budget?year=${year}&through=${through}`) }));
	const candidates = $derived((accounts.data?.accounts ?? []).filter((a) => !a.is_group && a.active && pnl.includes(a.class) && !rows.some((r) => r.account_id === a.id)));
	$effect(() => {
		const key = `${co.active}|${year}`;
		if (budget.data && loaded !== key) { rows = budget.data.map((r) => ({ ...r, months: [...r.months] })); loaded = key; }
	});
	function addRow() {
		const a = accounts.data?.accounts.find((x) => x.id === add);
		if (a) rows = [...rows, { account_id: a.id, code: a.code, name: a.name, class: a.class, months: Array(12).fill('0') }];
		add = '';
	}
	const spread = (r: BRow, total: string) => { const v = (Number(total) || 0) / 12; r.months = Array(12).fill(v.toFixed(2)); };
	async function save() {
		error = ''; info = '';
		try {
			await api('/api/budgets', { year, rows: rows.map((r) => ({ account_id: r.account_id, months: r.months.map((m) => m || '0') })) }, 'PUT');
			info = t('bd.saved'); await qc.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith('budget') });
		} catch (x) { error = errKey(x); }
	}
	function exportCsv() {
		downloadCsv(`anggaran-${year}-${through}.csv`, ['code', 'name', 'budget', 'actual', 'variance', 'annual_budget'],
			(variance.data?.rows ?? []).map((r) => [r.code, r.name, r.budget, r.actual, r.variance, r.annual_budget]));
	}
	const num = 'text-right font-mono';
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('bd.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('bd.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}
	<label class="mt-4 block text-sm">{t('as.year')}<input type="number" bind:value={year} min="2000" max="2100" class="mt-1 block w-24 rounded border px-2 py-1" /></label>

	<section class="mt-6">
		<h2 class="font-medium">{t('bd.edit')}</h2>
		<div class="overflow-x-auto">
			<table class="mt-2 text-sm">
				<thead><tr class="text-left text-slate-500"><th class="pr-3">{t('jr.account')}</th><th class="pr-2">{t('bd.annual')}</th>{#each Array(12) as _, m}<th class="pr-1 text-right">{m + 1}</th>{/each}<th></th></tr></thead>
				<tbody>
					{#each rows as r, i (r.account_id)}
						<tr class="border-t">
							<td class="whitespace-nowrap py-1 pr-3">{r.code} {r.name}</td>
							<td class="pr-2"><input class="w-28 rounded border px-1 py-0.5 text-right" inputmode="decimal" placeholder="÷12" disabled={!can('settings', 'edit')} onchange={(e) => spread(r, e.currentTarget.value)} /></td>
							{#each r.months as _, m}<td class="pr-1"><input class="w-20 rounded border px-1 py-0.5 text-right" inputmode="decimal" disabled={!can('settings', 'edit')} bind:value={r.months[m]} /></td>{/each}
							<td>{#if can('settings', 'edit')}<button class="text-red-600" aria-label={t('common.delete')} onclick={() => (rows = rows.filter((_, k) => k !== i))}>×</button>{/if}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		{#if can('settings', 'edit')}
			<div class="mt-3 flex items-end gap-3 text-sm">
				<select bind:value={add} class="rounded border px-2 py-1"><option value="">{t('bd.addAccount')}</option>{#each candidates as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select>
				<button class="rounded border px-3 py-1" disabled={!add} onclick={addRow}>+</button>
				<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700" onclick={save}>{t('common.save')}</button>
			</div>
		{/if}
	</section>

	<section class="mt-8">
		<div class="flex items-end justify-between">
			<h2 class="font-medium">{t('bd.vs')}</h2>
			<span class="flex items-end gap-3 text-sm">
				<label>{t('bd.through')}<select bind:value={through} class="mt-1 block rounded border px-2 py-1">{#each Array(12) as _, m}<option value={m + 1}>{m + 1}</option>{/each}</select></label>
				<button class="rounded border px-3 py-1" onclick={exportCsv}>CSV</button>
			</span>
		</div>
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('jr.account')}</th><th class="text-right">{t('bd.budget')}</th><th class="text-right">{t('bd.actual')}</th><th class="text-right">{t('bd.variance')}</th><th class="text-right">{t('bd.annualBudget')}</th></tr></thead>
			<tbody>
				{#each variance.data?.rows ?? [] as r (r.account_id)}
					<tr class="border-t"><td class="py-1">{r.code} {r.name}</td><td class={num}>{fmtMoney(r.budget)}</td><td class={num}>{fmtMoney(r.actual)}</td><td class={num}>{fmtMoney(r.variance)}</td><td class={num}>{fmtMoney(r.annual_budget)}</td></tr>
				{/each}
			</tbody>
			{#if variance.data}<tfoot class="border-t font-semibold"><tr><td class="py-1">{t('bd.profit')}</td><td class={num}>{fmtMoney(variance.data.budget_profit)}</td><td class={num}>{fmtMoney(variance.data.actual_profit)}</td><td></td><td></td></tr></tfoot>{/if}
		</table>
		<p class="mt-2 text-xs text-slate-500">{t('bd.signHint')}</p>
	</section>
</div>
