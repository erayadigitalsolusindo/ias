<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type S = { valuation: 'average' | 'fifo'; allow_negative: boolean; consign_account_id: string | null };
	type A = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean };
	const qc = useQueryClient();
	const sq = createQuery(() => ({ queryKey: ['inventory-settings', co.active], queryFn: () => api<S>('/api/inventory/settings') }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts') }));
	const liab = $derived((aq.data?.accounts ?? []).filter((a) => a.class === 'liability' && !a.is_group && a.active));
	let valuation = $state<'average' | 'fifo'>('average'), neg = $state(false), consign = $state(''), error = $state(''), saved = $state(false), loaded = $state('');
	$effect(() => {
		const d = sq.data;
		if (d && loaded !== co.active) {
			valuation = d.valuation; neg = d.allow_negative; consign = d.consign_account_id ?? '';
			loaded = co.active ?? '';
		}
	});
	async function save(e: Event) {
		e.preventDefault();
		error = ''; saved = false;
		try {
			await api('/api/inventory/settings', { valuation, allow_negative: neg && valuation === 'average', consign_account_id: consign || null }, 'PUT');
			await qc.invalidateQueries({ queryKey: ['inventory-settings'] });
			saved = true;
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-2xl p-8">
	<h1 class="text-2xl font-semibold">{t('inv.settings')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('inv.settingsHint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if saved}<p class="mt-3 text-sm text-green-700">{t('common.saved')}</p>{/if}
	<form class="mt-4 space-y-4 rounded border bg-white p-4" onsubmit={save}>
		<label class="block text-sm">{t('inv.valuation')}
			<select bind:value={valuation} disabled={!can('settings', 'edit')} class="mt-1 block rounded border px-2 py-1"><option value="average">{t('inv.valAvg')}</option><option value="fifo">FIFO</option></select>
			<span class="text-xs text-slate-500">{t('inv.valuationHint')}</span>
		</label>
		<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={neg} disabled={valuation !== 'average' || !can('settings', 'edit')} />{t('inv.allowNegative')}</label>
		<label class="block text-sm">{t('inv.consignAccount')}
			<select bind:value={consign} disabled={!can('settings', 'edit')} class="mt-1 block w-72 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={liab} /></select>
		</label>
		{#if can('settings', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
	</form>
</div>
