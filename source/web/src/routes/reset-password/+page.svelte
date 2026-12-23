<script lang="ts">
	import { page } from '$app/state';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';

	let password = $state(''), error = $state(''), done = $state(false);
	async function submit(e: Event) {
		e.preventDefault();
		error = '';
		try { await api('/api/auth/reset-password', { token: page.url.searchParams.get('token') ?? '', password }); done = true; } catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('reset.title')}</h1>
	{#if done}
		<p class="mt-4">{t('reset.ok')}</p>
		<a class="mt-4 inline-block text-sm underline" href="/login?lokal=1">{t('login.title')}</a>
	{:else}
		<form class="mt-6 space-y-3" onsubmit={submit}>
			<input bind:value={password} type="password" autocomplete="new-password" placeholder={t('reset.new')} class="w-full rounded border px-3 py-2" />
			<p class="text-xs text-slate-500">{t('register.hint')}</p>
			{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
			<button class="w-full rounded border px-3 py-2">{t('reset.submit')}</button>
		</form>
	{/if}
</div>
