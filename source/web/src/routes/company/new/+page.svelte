<script lang="ts">
	import { goto } from '$app/navigation';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api, setToken } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co, loadCompanies } from '#lib/company.svelte.ts';

	const qc = useQueryClient();
	let name = $state(''), code = $state(''), isGroup = $state(false), groupName = $state(''), npwp = $state(''), pkp = $state(false), month = $state(1), error = $state(''), busy = $state(false);
	const months = $derived(Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat(i18n.locale, { month: 'long' }).format(new Date(2000, i, 1))));

	async function submit(e: Event) {
		e.preventDefault();
		error = '';
		if (!name.trim() || (isGroup && !groupName.trim())) return (error = 'err.invalid_input');
		busy = true;
		try {
			const r = await api<{ access_token: string }>('/api/companies', { name, code, npwp: npwp.trim() || null, is_pkp: pkp, fiscal_year_start_month: month, company_type: isGroup ? 'group' : 'single', group_company_name: isGroup ? groupName.trim() : '' });
			setToken(r.access_token);
			qc.clear();
			await loadCompanies();
			goto('/');
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('company.new.title')}</h1>
	{#if !co.list.length}<p class="mt-2 text-sm text-slate-600">{t('company.none')}</p>{/if}
	<form class="mt-6 space-y-3" onsubmit={submit}>
		<input bind:value={name} placeholder={t('company.name')} class="w-full rounded border px-3 py-2" />
		<input bind:value={code} placeholder={t('company.code')} maxlength="10" pattern="[A-Za-z0-9\-]*" title={t('company.codeHint')} class="w-full rounded border px-3 py-2 uppercase" />
		<p class="text-xs text-slate-500">{t('company.codeHint')}</p>
		<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={isGroup} /> {t('company.isGroup')}</label>
		{#if isGroup}
			<input bind:value={groupName} placeholder={t('company.groupName')} maxlength="150" class="w-full rounded border px-3 py-2" />
			<p class="text-xs text-slate-500">{t('company.groupHint')}</p>
		{/if}
		<input bind:value={npwp} inputmode="numeric" placeholder={t('company.npwp')} class="w-full rounded border px-3 py-2" />
		<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={pkp} /> {t('company.pkp')}</label>
		<label class="block text-sm">{t('company.fy')}
			<select bind:value={month} class="mt-1 w-full rounded border px-3 py-2">
				{#each months as m, i}<option value={i + 1}>{m}</option>{/each}
			</select>
		</label>
		{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
		<button disabled={busy} class="w-full rounded border px-3 py-2 disabled:opacity-50">{t('company.create')}</button>
	</form>
</div>
