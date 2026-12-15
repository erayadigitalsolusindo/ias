<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type S = { ar_account_id: string | null; revenue_account_id: string | null; tax_account_id: string | null; advance_account_id: string | null; term_days: number };
	type A = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean };
	const qc = useQueryClient();
	const sq = createQuery(() => ({ queryKey: ['sales-settings', co.active], queryFn: () => api<S>('/api/sales/settings') }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts') }));
	const accts = $derived((aq.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	const of = (...cls: string[]) => accts.filter((a) => cls.includes(a.class));

	let ar = $state(''), rev = $state(''), tax = $state(''), adv = $state(''), term = $state(30), error = $state(''), saved = $state(false), loaded = $state('');
	$effect(() => {
		const d = sq.data;
		if (d && loaded !== co.active) {
			ar = d.ar_account_id ?? ''; rev = d.revenue_account_id ?? ''; tax = d.tax_account_id ?? ''; adv = d.advance_account_id ?? ''; term = d.term_days;
			loaded = co.active ?? '';
		}
	});
	async function save(e: Event) {
		e.preventDefault();
		error = ''; saved = false;
		try {
			await api('/api/sales/settings', { ar_account_id: ar || null, revenue_account_id: rev || null, tax_account_id: tax || null, advance_account_id: adv || null, term_days: Number(term) }, 'PUT');
			await qc.invalidateQueries({ queryKey: ['sales-settings'] });
			saved = true;
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-xl p-8">
	<h1 class="text-2xl font-semibold">{t('sl.settingsTitle')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('sl.settingsHint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if saved}<p class="mt-3 text-sm text-green-700">{t('common.saved')}</p>{/if}
	<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
		<label class="block text-sm">{t('sl.arAccount')}<select bind:value={ar} required class="mt-1 block w-full rounded border px-2 py-1"><option value="">—</option>{#each of('asset') as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
		<label class="block text-sm">{t('sl.revAccount')}<select bind:value={rev} required class="mt-1 block w-full rounded border px-2 py-1"><option value="">—</option>{#each of('revenue', 'other_revenue') as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
		<label class="block text-sm">{t('sl.taxAccount')}<select bind:value={tax} class="mt-1 block w-full rounded border px-2 py-1"><option value="">—</option>{#each of('liability') as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
		<label class="block text-sm">{t('sl.advAccount')}<select bind:value={adv} class="mt-1 block w-full rounded border px-2 py-1"><option value="">—</option>{#each of('liability') as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
		<label class="block text-sm">{t('sl.termDays')}<input type="number" min="0" max="365" bind:value={term} class="mt-1 block w-32 rounded border px-2 py-1" /></label>
		{#if can('settings', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
	</form>
</div>
