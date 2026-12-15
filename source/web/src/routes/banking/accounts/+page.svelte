<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO } from '#lib/dates.ts';

	type Fmt = { delimiter: string; header_rows: number; date_format: string; date_col: number; desc_col: number; debit_col: number | null; credit_col: number | null; amount_col: number | null; balance_col: number | null };
	type Bank = { account_id: string; code: string; name: string; bank_name: string; account_number: string; account_name: string; statement_format: Fmt | null; opening: string };

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	const q = createQuery(() => ({ queryKey: ['bank-accounts', co.active], queryFn: () => api<{ accounts: Bank[] }>('/api/bank-accounts') }));
	const refresh = () => qc.invalidateQueries({ queryKey: ['bank-accounts'] });

	let sel = $state<Bank | null>(null);
	let bankName = $state(''), number = $state(''), holder = $state(''), opening = $state(''), openDate = $state(fiscalStartISO());
	let useFmt = $state(false), delim = $state(','), header = $state(1), dateFmt = $state('iso'), dCol = $state(0), descCol = $state(1);
	let mode = $state<'split' | 'single'>('split'), debitCol = $state(2), creditCol = $state(3), amountCol = $state(2), balCol = $state('');

	function pick(b: Bank) {
		sel = b; bankName = b.bank_name; number = b.account_number; holder = b.account_name; opening = b.opening === '0.00' ? '' : b.opening;
		const f = b.statement_format; useFmt = !!f;
		if (f) {
			delim = f.delimiter; header = f.header_rows; dateFmt = f.date_format; dCol = f.date_col; descCol = f.desc_col;
			mode = f.amount_col !== null ? 'single' : 'split'; debitCol = f.debit_col ?? 2; creditCol = f.credit_col ?? 3; amountCol = f.amount_col ?? 2; balCol = f.balance_col === null ? '' : String(f.balance_col);
		}
	}
	const fmt = (): Fmt | null => useFmt ? { delimiter: delim, header_rows: Number(header), date_format: dateFmt, date_col: Number(dCol), desc_col: Number(descCol),
		debit_col: mode === 'split' ? Number(debitCol) : null, credit_col: mode === 'split' ? Number(creditCol) : null, amount_col: mode === 'single' ? Number(amountCol) : null,
		balance_col: balCol === '' ? null : Number(balCol) } : null;

	async function saveDetail(ev: Event) {
		ev.preventDefault(); error = info = '';
		try {
			await api(`/api/bank-accounts/${sel!.account_id}`, { bank_name: bankName, account_number: number, account_name: holder, statement_format: fmt() }, 'PUT');
			info = t('common.saved'); await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function saveOpening(ev: Event) {
		ev.preventDefault(); error = info = '';
		try {
			await api(`/api/bank-accounts/${sel!.account_id}/opening`, { date: openDate, amount: opening || '0' }, 'PUT');
			info = t('ba.openingSaved'); await refresh(); qc.invalidateQueries({ queryKey: ['opening'] });
		} catch (x) { error = errKey(x); }
	}
	const input = 'mt-1 block rounded border px-2 py-1';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('ba.title')}</h1>
	<p class="mt-1 text-sm text-slate-600">{t('ba.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}

	<table class="mt-6 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-2">{t('coa.name')}</th><th>{t('ba.bank')}</th><th>{t('ba.number')}</th><th class="text-right">{t('ba.opening')}</th><th></th></tr></thead>
		<tbody>
			{#each q.data?.accounts ?? [] as b (b.account_id)}
				<tr class="border-t {sel?.account_id === b.account_id ? 'bg-orange-50' : ''}">
					<td class="py-1.5"><span class="font-mono text-xs">{b.code}</span> {b.name}</td>
					<td>{b.bank_name}</td><td class="font-mono text-xs">{b.account_number}</td><td class="text-right">{fmtMoney(b.opening)}</td>
					<td class="text-right">{#if can('banking.accounts', 'create')}<button class="text-orange-700 hover:underline" onclick={() => pick(b)}>{t('common.edit')}</button>{/if}</td>
				</tr>
			{/each}
		</tbody>
	</table>

	{#if sel}
		<h2 class="mt-8 font-medium">{sel.code} {sel.name}</h2>
		<form class="mt-3 grid gap-3 rounded border bg-white p-4 sm:grid-cols-3" onsubmit={saveDetail}>
			<label class="text-sm">{t('ba.bank')}<input bind:value={bankName} maxlength="100" class="{input} w-full" /></label>
			<label class="text-sm">{t('ba.number')}<input bind:value={number} maxlength="40" class="{input} w-full font-mono" /></label>
			<label class="text-sm">{t('ba.holder')}<input bind:value={holder} maxlength="150" class="{input} w-full" /></label>
			<label class="flex items-center gap-2 text-sm sm:col-span-3"><input type="checkbox" bind:checked={useFmt} />{t('ba.saveFormat')}</label>
			{#if useFmt}
				<label class="text-sm">{t('ba.delimiter')}<select bind:value={delim} class={input}><option value=",">,</option><option value=";">;</option><option value="tab">Tab</option></select></label>
				<label class="text-sm">{t('ba.headerRows')}<input type="number" min="0" max="20" bind:value={header} class="{input} w-20" /></label>
				<label class="text-sm">{t('ba.dateFormat')}<select bind:value={dateFmt} class={input}><option value="iso">2026-01-31</option><option value="dmy">31/01/2026</option><option value="mdy">01/31/2026</option></select></label>
				<label class="text-sm">{t('ba.dateCol')}<input type="number" min="0" max="50" bind:value={dCol} class="{input} w-20" /></label>
				<label class="text-sm">{t('ba.descCol')}<input type="number" min="0" max="50" bind:value={descCol} class="{input} w-20" /></label>
				<label class="text-sm">{t('ba.balanceCol')}<input type="number" min="0" max="50" bind:value={balCol} class="{input} w-20" /></label>
				<label class="text-sm">{t('ba.amountMode')}<select bind:value={mode} class={input}><option value="split">{t('ba.split')}</option><option value="single">{t('ba.single')}</option></select></label>
				{#if mode === 'split'}
					<label class="text-sm">{t('ba.debitCol')}<input type="number" min="0" max="50" bind:value={debitCol} class="{input} w-20" /></label>
					<label class="text-sm">{t('ba.creditCol')}<input type="number" min="0" max="50" bind:value={creditCol} class="{input} w-20" /></label>
				{:else}
					<label class="text-sm">{t('ba.amountCol')}<input type="number" min="0" max="50" bind:value={amountCol} class="{input} w-20" /></label>
				{/if}
			{/if}
			<div class="sm:col-span-3"><button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button></div>
		</form>
		{#if can('journal', 'create')}
			<form class="mt-4 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveOpening}>
				<label class="text-sm">{t('ba.openingDate')}<input type="date" required bind:value={openDate} class={input} /></label>
				<label class="text-sm">{t('ba.opening')}<input bind:value={opening} inputmode="decimal" class="{input} w-40 text-right" /></label>
				<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100">{t('ba.saveOpening')}</button>
				<span class="text-xs text-slate-500">{t('ba.openingHint')}</span>
			</form>
		{/if}
	{/if}
</div>
