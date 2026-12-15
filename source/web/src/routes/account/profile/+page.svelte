<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { auth, errKey, loadMe } from '#lib/auth.svelte.ts';

	let eraya = $state(false), error = $state(''), info = $state(''), pw = $state(''), askPw = $state(false);
	onMount(async () => {
		eraya = (await api<{ eraya: boolean }>('/api/auth/config')).eraya;
		const q = page.url.searchParams;
		if (q.get('linked')) info = 'prof.linkedOk';
		if (q.get('error')) error = `err.${q.get('error')}`;
		await loadMe();
	});
	async function run(fn: () => Promise<void>) {
		error = info = '';
		try { await fn(); await loadMe(); } catch (x) { error = errKey(x); }
	}
	const link = () => run(async () => { location.href = (await api<{ url: string }>('/api/me/eraya/link', {})).url; });
	const unlink = () => run(() => api('/api/me/eraya', undefined, 'DELETE'));
	const removePw = () => run(async () => { await api('/api/me/password', { password: pw }, 'DELETE'); pw = ''; askPw = false; });
	const a = $derived(auth.account);
</script>

<div class="mx-auto max-w-xl space-y-6 p-8">
	<h1 class="text-2xl font-semibold">{t('prof.title')}</h1>
	{#if a}<p class="text-sm text-slate-600">{a.name} · {a.email}</p>{/if}
	{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="text-sm text-green-700">{te(info)}</p>{/if}

	<section class="space-y-2 rounded border bg-white p-4">
		<div class="flex items-center justify-between">
			<h2 class="font-medium">{t('prof.eraya')}</h2>
			<span class="text-sm {a?.eraya_linked ? 'text-green-700' : 'text-slate-500'}">{a?.eraya_linked ? t('prof.linked') : t('prof.notlinked')}</span>
		</div>
		{#if a?.eraya_linked}
			<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100 disabled:opacity-50" disabled={!a.has_password} onclick={unlink}>{t('prof.unlink')}</button>
			{#if !a.has_password}<p class="text-sm text-slate-500">{t('prof.setpw')}</p>{/if}
		{:else if eraya}
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={link}>{t('prof.link')}</button>
		{/if}
	</section>

	<section class="space-y-2 rounded border bg-white p-4">
		<div class="flex items-center justify-between">
			<h2 class="font-medium">{t('prof.password')}</h2>
			<span class="text-sm {a?.has_password ? 'text-green-700' : 'text-slate-500'}">{a?.has_password ? t('prof.linked') : t('prof.notlinked')}</span>
		</div>
		{#if a?.has_password}
			{#if askPw}
				<input type="password" bind:value={pw} placeholder={t('prof.confirmPw')} class="w-full rounded border px-3 py-2 text-sm" />
				<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100" onclick={removePw}>{t('prof.removepw')}</button>
			{:else}
				<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100 disabled:opacity-50" disabled={!a.eraya_linked} onclick={() => (askPw = true)}>{t('prof.removepw')}</button>
			{/if}
		{/if}
		<a href="/account/security" class="block text-sm text-orange-700 hover:underline">{t('prof.security')}</a>
	</section>
</div>
