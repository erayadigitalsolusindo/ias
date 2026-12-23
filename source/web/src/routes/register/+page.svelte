<script lang="ts">
	import { z } from 'zod';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';

	let name = $state(''), email = $state(''), password = $state('');
	let error = $state(''), done = $state(false);
	const schema = z.object({ name: z.string().trim().min(1).max(120), email: z.email(), password: z.string().min(10).max(128) });

	async function submit(e: Event) {
		e.preventDefault();
		error = '';
		if (!schema.safeParse({ name, email, password }).success) return (error = 'err.invalid_input');
		try { await api('/api/auth/register', { name, email, password }); done = true; } catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('register.title')}</h1>
	{#if done}
		<p class="mt-4">{t('register.done')}</p>
	{:else}
		<form class="mt-6 space-y-3" onsubmit={submit}>
			<input bind:value={name} placeholder={t('register.name')} class="w-full rounded border px-3 py-2" />
			<input bind:value={email} type="email" autocomplete="username" placeholder={t('login.email')} class="w-full rounded border px-3 py-2" />
			<input bind:value={password} type="password" autocomplete="new-password" placeholder={t('login.password')} class="w-full rounded border px-3 py-2" />
			<p class="text-xs text-slate-500">{t('register.hint')}</p>
			{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
			<button class="w-full rounded border px-3 py-2">{t('register.submit')}</button>
		</form>
	{/if}
	<a class="mt-4 inline-block text-sm underline" href="/login?lokal=1">{t('common.back')}</a>
</div>
