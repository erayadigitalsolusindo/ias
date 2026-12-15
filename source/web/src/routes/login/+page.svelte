<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { z } from 'zod';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { auth, errKey, login } from '#lib/auth.svelte.ts';
	import { api } from '#lib/api.ts';

	let email = $state(''), password = $state(''), code = $state('');
	let mfa = $state(false), error = $state(page.url.searchParams.get('error') ? `err.${page.url.searchParams.get('error')}` : ''), busy = $state(false);
	const eraya = api<{ eraya: boolean }>('/api/auth/config').then((c) => c.eraya, () => false);

	$effect(() => { if (auth.account) goto('/'); });

	async function submit(e: Event) {
		e.preventDefault();
		if (!z.email().safeParse(email).success || !password) return (error = 'err.invalid_input');
		busy = true; error = '';
		try { mfa = (await login(email, password, code)).mfa; } catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('login.title')}</h1>
	{#await eraya then on}
		{#if on}
			<a href="/auth/eraya/start" data-sveltekit-reload class="mt-6 block w-full rounded bg-slate-800 px-3 py-2 text-center text-white">{t('login.eraya')}</a>
			<p class="my-3 text-center text-sm text-slate-500">{t('login.or')}</p>
		{/if}
	{/await}
	<form class="mt-3 space-y-3" onsubmit={submit}>
		<input bind:value={email} type="email" autocomplete="username" placeholder={t('login.email')} class="w-full rounded border px-3 py-2" />
		<input bind:value={password} type="password" autocomplete="current-password" placeholder={t('login.password')} class="w-full rounded border px-3 py-2" />
		{#if mfa}<input bind:value={code} autocomplete="one-time-code" placeholder={t('login.code')} class="w-full rounded border px-3 py-2" />{/if}
		{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
		<button disabled={busy} class="w-full rounded border px-3 py-2 disabled:opacity-50">{t('login.submit')}</button>
	</form>
	<p class="mt-4 flex justify-between text-sm"><a class="underline" href="/forgot-password">{t('login.forgot')}</a><a class="underline" href="/register">{t('login.register')}</a></p>
</div>
