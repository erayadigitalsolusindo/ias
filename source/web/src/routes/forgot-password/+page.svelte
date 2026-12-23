<script lang="ts">
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey, isHr, loadSso } from '#lib/auth.svelte.ts';

	let email = $state(''), error = $state(''), done = $state(false);
	loadSso();
	async function submit(e: Event) {
		e.preventDefault();
		error = '';
		try { await api('/api/auth/forgot-password', { email }); done = true; } catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('forgot.title')}</h1>
	{#if isHr()}<p class="mt-2 text-sm text-slate-500">{t('forgot.hr')}</p>{/if}
	{#if done}
		<p class="mt-4">{t('forgot.done')}</p>
	{:else}
		<form class="mt-6 space-y-3" onsubmit={submit}>
			<input bind:value={email} type="email" placeholder={t('login.email')} class="w-full rounded border px-3 py-2" />
			{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
			<button class="w-full rounded border px-3 py-2">{t('forgot.submit')}</button>
		</form>
	{/if}
	<a class="mt-4 inline-block text-sm underline" href="/login?lokal=1">{t('common.back')}</a>
</div>
