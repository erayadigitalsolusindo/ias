<script lang="ts">
	import { goto } from '$app/navigation';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api, setToken } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co, loadCompanies } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	const me = $derived(co.list.find((c) => c.id === co.active));
	let code = $state(''), loaded = '', error = $state(''), saved = $state(false), busy = $state(false);
	$effect(() => { if (me && loaded !== me.id) { code = me.code ?? ''; loaded = me.id; } });

	async function save(e: Event) {
		e.preventDefault();
		error = ''; saved = false; busy = true;
		try {
			await loadCompanies(); // data lain dibawa apa adanya, jadi ambil yang terbaru dulu
			const c = me!;
			code = (await api<{ code: string }>('/api/company', { name: c.name, code, npwp: c.npwp, is_pkp: c.is_pkp, fiscal_year_start_month: c.fiscal_year_start_month }, 'PATCH')).code;
			await loadCompanies();
			saved = true;
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}

	let confirmName = $state(''), delError = $state(''), delBusy = $state(false), canForce = $state(false), force = $state(false);
	async function remove(e: Event) {
		e.preventDefault();
		delError = ''; delBusy = true;
		try {
			const r = await api<{ access_token: string }>('/api/company', { confirm_name: confirmName, force }, 'DELETE');
			if (r.access_token) setToken(r.access_token);
			await loadCompanies();
			goto(co.list.length ? '/' : '/company/new');
		} catch (x) {
			delError = errKey(x);
			canForce = delError === 'err.WEBHOOK_UNDELIVERED';
		} finally { delBusy = false; }
	}
</script>

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<h1 class="text-2xl font-semibold">{t('nav.companyProfile')}</h1>
	<form class="max-w-xl space-y-4 rounded border bg-white p-4" onsubmit={save}>
		<label class="block text-sm">{t('company.name')}<input value={me?.name ?? ''} disabled class="h-10 w-full border px-3" /></label>
		<label class="block text-sm">{t('company.codeLabel')}<input bind:value={code} disabled={!can('company.profile', 'edit')} required maxlength="10" pattern="[A-Za-z0-9\-]+" title={t('company.codeRule')} oninput={() => (saved = false)} class="h-10 w-full border px-3 uppercase" /></label>
		<p class="text-xs text-slate-500">{t('company.codeRule')}</p>
		{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
		{#if saved}<p class="text-sm text-green-700" role="status">{t('common.saved')}</p>{/if}
		{#if can('company.profile', 'edit')}<button disabled={busy} class="h-9 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>{/if}
	</form>
	{#if me?.role === 'owner'}
		<form class="max-w-xl space-y-3 rounded border border-red-300 bg-white p-4" onsubmit={remove}>
			<h2 class="font-semibold text-red-700">{t('company.delete.title')}</h2>
			<p class="text-sm text-slate-600">{t('company.delete.warn')}</p>
			<label class="block text-sm">{t('company.delete.confirm')}: <b>{me.name}</b><input bind:value={confirmName} autocomplete="off" class="mt-1.5 h-10 w-full border px-3" /></label>
			{#if delError}<p class="text-sm text-red-600" role="alert">{te(delError)}</p>{/if}
			{#if canForce}<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={force} />{t('company.delete.force')}</label>{/if}
			<button disabled={delBusy || confirmName.trim() !== me.name} class="h-9 rounded bg-red-600 px-4 text-sm text-white hover:bg-red-700 disabled:opacity-50">{t('company.delete.button')}</button>
		</form>
	{/if}
</div>
