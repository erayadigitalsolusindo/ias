<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Loan = { id: string; number: string; kind: string; lender: string; principal: string; rate_bp: number; term_months: number; start_date: string; schedule: string; paid: number; outstanding: string };
	type Inst = { seq: number; due: string; principal: string; interest: string; total: string; balance: string; paid_on: string };
	type Acct = { id: string; code: string; name: string; is_cash_bank: boolean; is_group: boolean };
	type Holder = { id: string; name: string; active: boolean };

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	let kind = $state('bank'), lender = $state(''), holder = $state(''), principal = $state(''), rate = $state('0'), term = $state(12), start = $state(todayISO()), schedule = $state('annuity'), cash = $state('');
	let open = $state(''), payDate = $state(todayISO()), payCash = $state('');
	const loans = createQuery(() => ({ queryKey: ['loans', co.active], queryFn: () => api<Loan[]>('/api/financing/loans') }));
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const holders = createQuery(() => ({ queryKey: ['shareholders', co.active], queryFn: () => api<Holder[]>('/api/shareholders') }));
	const sched = createQuery(() => ({ queryKey: ['loans', co.active, 'schedule', open], enabled: !!open, queryFn: () => api<{ loan: Loan; schedule: Inst[] }>(`/api/financing/loans/${open}/schedule`) }));
	const cashAccts = $derived((accounts.data?.accounts ?? []).filter((a) => a.is_cash_bank && !a.is_group));
	const refresh = () => qc.invalidateQueries({ queryKey: ['loans'] });

	async function create(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			await api('/api/financing/loans', { kind, lender, shareholder_id: kind === 'shareholder' ? holder : null, principal, rate_bp: Math.round(Number(rate) * 100), term_months: Number(term), start_date: start, schedule, cash_account_id: cash });
			info = t('fn.created'); lender = ''; principal = ''; await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function pay() {
		error = ''; info = '';
		try { const r = await api<{ journal_number: string }>(`/api/financing/loans/${open}/pay`, { date: payDate, cash_account_id: payCash }); info = `${t('fn.paid')}: ${r.journal_number}`; await refresh(); } catch (x) { error = errKey(x); }
	}
	const num = 'text-right font-mono';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('fn.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('fn.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	{#if can('journal.financing', 'create')}
		<form class="mt-4 flex flex-wrap items-end gap-3 text-sm" onsubmit={create}>
			<label>{t('fn.kind')}<select bind:value={kind} class="mt-1 block rounded border px-2 py-1"><option value="bank">{t('fn.bank')}</option><option value="shareholder">{t('fn.shareholder')}</option><option value="other">{t('fn.other')}</option></select></label>
			<label>{t('fn.lender')}<input bind:value={lender} required maxlength="150" class="mt-1 block w-44 rounded border px-2 py-1" /></label>
			{#if kind === 'shareholder'}<label>{t('eq.holder')}<select bind:value={holder} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each (holders.data ?? []).filter((h) => h.active) as h (h.id)}<option value={h.id}>{h.name}</option>{/each}</select></label>{/if}
			<label>{t('fn.principal')}<input bind:value={principal} required inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
			<label>{t('fn.rate')}<input bind:value={rate} inputmode="decimal" class="mt-1 block w-20 rounded border px-2 py-1 text-right" /></label>
			<label>{t('fn.term')}<input type="number" min="1" max="600" bind:value={term} required class="mt-1 block w-20 rounded border px-2 py-1" /></label>
			<label>{t('fn.schedule')}<select bind:value={schedule} class="mt-1 block rounded border px-2 py-1"><option value="annuity">{t('fn.annuity')}</option><option value="flat">{t('fn.flat')}</option></select></label>
			<label>{t('fn.start')}<input type="date" bind:value={start} required class="mt-1 block rounded border px-2 py-1" /></label>
			<label>{t('fn.cash')}<select bind:value={cash} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={cashAccts} /></select></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('fn.create')}</button>
		</form>
	{/if}

	<table class="mt-6 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
		<thead><tr class="text-left text-slate-500"><th>{t('as.number')}</th><th>{t('fn.lender')}</th><th class="text-right">{t('fn.principal')}</th><th class="text-right">{t('fn.rate')}</th><th class="text-right">{t('fn.paidOf')}</th><th class="text-right">{t('fn.outstanding')}</th><th></th></tr></thead>
		<tbody>
			{#each loans.data ?? [] as l (l.id)}
				<tr class="border-t"><td class="py-1 font-mono">{l.number}</td><td>{l.lender} <span class="text-xs text-slate-500">· {t(`fn.${l.kind}` as Key)}</span></td><td class={num}>{fmtMoney(l.principal)}</td><td class={num}>{l.rate_bp / 100}%</td><td class={num}>{l.paid}/{l.term_months}</td><td class={num}>{fmtMoney(l.outstanding)}</td>
					<td class="text-right"><button class="text-orange-700 hover:underline" onclick={() => (open = open === l.id ? '' : l.id)}>{t('fn.schedule')}</button></td></tr>
			{/each}
		</tbody>
	</table>

	{#if open && sched.data}
		<section class="mt-6">
			<h2 class="font-medium">{sched.data.loan.number} — {t('fn.schedule')}</h2>
			{#if can('journal.financing', 'create') && sched.data.loan.paid < sched.data.loan.term_months}
				<div class="mt-2 flex items-end gap-3 text-sm">
					<label>{t('fn.payDate')}<input type="date" bind:value={payDate} class="mt-1 block rounded border px-2 py-1" /></label>
					<label>{t('fn.cash')}<select bind:value={payCash} class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={cashAccts} /></select></label>
					<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700 disabled:opacity-50" disabled={!payCash} onclick={pay}>{t('fn.payNext')}</button>
				</div>
			{/if}
			<table class="mt-3 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
				<thead><tr class="text-left text-slate-500"><th>#</th><th>{t('fn.due')}</th><th class="text-right">{t('fn.principalPart')}</th><th class="text-right">{t('fn.interest')}</th><th class="text-right">{t('sl.total')}</th><th class="text-right">{t('fn.balance')}</th><th>{t('as.status')}</th></tr></thead>
				<tbody>
					{#each sched.data.schedule as r (r.seq)}
						<tr class="border-t"><td class="py-1">{r.seq}</td><td>{r.due}</td><td class={num}>{fmtMoney(r.principal)}</td><td class={num}>{fmtMoney(r.interest)}</td><td class={num}>{fmtMoney(r.total)}</td><td class={num}>{fmtMoney(r.balance)}</td><td>{r.paid_on ? `${t('fn.paidOn')} ${r.paid_on}` : '-'}</td></tr>
					{/each}
				</tbody>
			</table>
		</section>
	{/if}
</div>
