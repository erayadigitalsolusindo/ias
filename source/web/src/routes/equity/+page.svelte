<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney, toCents } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type Sh = { id: string; name: string; shares: number; active: boolean };
	type Row = { shareholder_id: string; name: string; shares: number; paid_in: string; draws: string; dividends: string; owner_loan: string };
	type Cash = { id: string; code: string; name: string };
	const kinds = ['capital', 'draw', 'dividend', 'loan_in', 'loan_repay'] as const;

	const qc = useQueryClient();
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const ledger = createQuery(() => ({ queryKey: ['equity-ledger', co.active], queryFn: () => api<{ rows: Row[] }>('/api/equity/ledger') }));
	const shs = createQuery(() => ({ queryKey: ['shareholders', co.active], queryFn: () => api<{ shareholders: Sh[] }>('/api/shareholders') }));
	const cash = createQuery(() => ({ queryKey: ['banking-cash', co.active], queryFn: () => api<{ accounts: Cash[] }>('/api/banking/accounts') }));

	let name = $state(''), shares = $state('0');
	let kind = $state<(typeof kinds)[number]>('capital');
	let shId = $state(''), cashId = $state(''), amount = $state(''), memo = $state(''), date = $state(todayISO());
	let error = $state(''), saved = $state(''), busy = $state(false);

	async function addSh(e: Event) {
		e.preventDefault();
		error = saved = '';
		const n = Number(shares);
		if (!name.trim() || !Number.isInteger(n) || n < 0) return (error = 'err.invalid_input');
		try {
			await api('/api/shareholders', { name, shares: n });
			name = '';
			shares = '0';
			await qc.invalidateQueries({ queryKey: ['shareholders'] });
			await qc.invalidateQueries({ queryKey: ['equity-ledger'] });
		} catch (x) { error = errKey(x); }
	}
	async function toggleSh(s: Sh) {
		error = '';
		try {
			await api(`/api/shareholders/${s.id}`, { name: s.name, shares: s.shares, active: !s.active }, 'PUT');
		} catch (x) { error = errKey(x); }
		await qc.invalidateQueries({ queryKey: ['shareholders'] });
	}
	async function delSh(s: Sh) {
		if (!(await ask(t('eq.confirmDelete'), 'danger'))) return;
		error = '';
		try {
			await api(`/api/shareholders/${s.id}`, undefined, 'DELETE');
		} catch (x) { error = errKey(x); }
		for (const k of ['shareholders', 'equity-ledger']) await qc.invalidateQueries({ queryKey: [k] });
	}
	async function addEntry(e: Event) {
		e.preventDefault();
		error = saved = '';
		const c = toCents(amount);
		if (!shId || !cashId || Number.isNaN(c) || c <= 0) return (error = 'err.invalid_input');
		busy = true;
		try {
			const r = await api<{ number: string }>('/api/equity/entries', { kind, shareholder_id: shId, cash_account_id: cashId, date, amount, memo });
			saved = r.number;
			amount = memo = '';
			await qc.invalidateQueries({ queryKey: ['equity-ledger'] });
			await qc.invalidateQueries({ queryKey: ['banking-cash'] });
			await qc.invalidateQueries({ queryKey: ['journals'] });
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('eq.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('eq.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if ledger.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(ledger.error))}</p>{/if}

	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('eq.name')}</th><th class="text-right">{t('eq.shares')}</th><th class="text-right">{t('eq.paidIn')}</th><th class="text-right">{t('eq.draws')}</th><th class="text-right">{t('eq.dividends')}</th><th class="text-right">{t('eq.ownerLoan')}</th></tr></thead>
		<tbody>
			{#each ledger.data?.rows ?? [] as r (r.shareholder_id)}
				<tr class="border-t"><td class="py-1">{r.name}</td><td class="text-right">{r.shares.toLocaleString(loc)}</td>
					<td class="text-right">{fmtMoney(r.paid_in, loc)}</td><td class="text-right">{fmtMoney(r.draws, loc)}</td>
					<td class="text-right">{fmtMoney(r.dividends, loc)}</td><td class="text-right">{fmtMoney(r.owner_loan, loc)}</td></tr>
			{:else}
				<tr><td colspan="6" class="py-3 text-slate-500">{t('eq.none')}</td></tr>
			{/each}
		</tbody>
	</table>

	{#if can('settings', 'edit') && (shs.data?.shareholders.length ?? 0) > 0}
		<ul class="mt-4 space-y-1 text-sm">
			{#each shs.data?.shareholders ?? [] as s (s.id)}
				<li class="flex items-center gap-3 {s.active ? '' : 'text-slate-400'}">
					<span>{s.name}{#if !s.active} ({t('eq.inactive')}){/if}</span>
					<button class="text-orange-700 hover:underline" onclick={() => toggleSh(s)}>{s.active ? t('eq.deactivate') : t('eq.activate')}</button>
					{#if can('settings', 'delete')}<button class="text-red-600 hover:underline" onclick={() => delSh(s)}>{t('eq.delete')}</button>{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if can('settings', 'create')}
		<form class="mt-6 flex flex-wrap items-end gap-2 rounded border bg-white p-4" onsubmit={addSh}>
			<label class="text-sm">{t('eq.name')}<input bind:value={name} maxlength="150" required class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('eq.shares')}<input bind:value={shares} inputmode="numeric" class="mt-1 block w-28 rounded border px-2 py-1" /></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('eq.addHolder')}</button>
		</form>
	{/if}

	{#if can('journal', 'create')}
		<form class="mt-6 space-y-3 rounded border bg-white p-4" onsubmit={addEntry}>
			<div class="flex flex-wrap gap-2 text-sm">
				{#each kinds as k (k)}
					<button type="button" class="rounded px-3 py-1.5 {kind === k ? 'bg-orange-600 text-white' : 'border hover:bg-slate-100'}" onclick={() => { kind = k; saved = ''; }}>{t(`eq.kind.${k}`)}</button>
				{/each}
			</div>
			<div class="grid gap-3 sm:grid-cols-2">
				<label class="text-sm">{t('eq.holder')}
					<select bind:value={shId} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('bank.choose')}</option>
						{#each (shs.data?.shareholders ?? []).filter((s) => s.active) as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
					</select>
				</label>
				<label class="text-sm">{t('bank.cash')}
					<select bind:value={cashId} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('bank.choose')}</option>
						{#each cash.data?.accounts ?? [] as a (a.id)}<option value={a.id}>{a.code} — {a.name}</option>{/each}
					</select>
				</label>
				<label class="text-sm">{t('bank.date')}<input type="date" bind:value={date} required class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('bank.amount')}<input bind:value={amount} inputmode="decimal" placeholder="0.00" required class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm sm:col-span-2">{t('bank.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			</div>
			{#if saved}<p class="text-sm text-green-700">{t('bank.saved')} {saved}</p>{/if}
			<button disabled={busy} class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700 disabled:opacity-50">{t('bank.submit')}</button>
		</form>
	{/if}
</div>
