<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import BankRecon from '#lib/BankRecon.svelte';
	import { createQuery } from '@tanstack/svelte-query';
	import { t, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Cash = { id: string; code: string; name: string; balance: string };
	type Statement = { id: string; as_of: string; closing_balance: string; note: string; created_at: string };

	const cash = createQuery(() => ({
		queryKey: ['banking-cash', co.active],
		queryFn: () => api<{ accounts: Cash[] }>('/api/banking/accounts')
	}));
	let accountId = $state('');
	let asOf = $state(todayISO());
	let applied = $state({ account: '', asOf: todayISO() });
	const history = createQuery(() => ({
		queryKey: ['banking-statements', co.active, applied.account],
		queryFn: () => api<{ statements: Statement[] }>(`/api/banking/statements?account_id=${applied.account}`),
		enabled: !!applied.account
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	// Pilih akun kas/bank pertama supaya halaman langsung terisi.
	$effect(() => {
		const first = cash.data?.accounts[0];
		if (first && !accountId) {
			accountId = first.id;
			applied = { account: first.id, asOf };
		}
	});
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('recon.title')}</h1>
	<form
		class="mt-4 flex flex-wrap items-end gap-2 text-sm"
		onsubmit={(e) => {
			e.preventDefault();
			applied = { account: accountId, asOf };
		}}
	>
		<label>{t('recon.account')}
			<select bind:value={accountId} class="mt-1 block rounded border bg-white px-2 py-1">
				<option value="">{t('bank.choose')}</option>
				<AcctOptions ok={cash.data?.accounts ?? []} />
			</select>
		</label>
		<label>{t('recon.asOf')}<input type="date" bind:value={asOf} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('rpt.show')}</button>
	</form>

	{#if applied.account}
		<BankRecon account={applied.account} asOf={applied.asOf} />

		<h2 class="mt-8 font-medium">{t('recon.history')}</h2>
		{#if history.data && history.data.statements.length}
			<table class="mt-2 w-full bg-white text-sm">
				<thead>
					<tr class="text-left text-slate-500"><th class="py-2 pl-2">{t('recon.asOf')}</th><th class="text-right">{t('recon.statement')}</th><th>{t('recon.note')}</th></tr>
				</thead>
				<tbody>
					{#each history.data.statements as s (s.id)}
						<tr class="border-t"><td class="py-1.5 pl-2">{s.as_of}</td><td class="text-right">{fmtMoney(s.closing_balance, loc)}</td><td>{s.note}</td></tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<p class="mt-2 text-sm text-slate-500">{t('recon.noHistory')}</p>
		{/if}
	{/if}
</div>
