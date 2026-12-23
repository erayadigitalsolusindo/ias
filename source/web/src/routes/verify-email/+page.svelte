<script lang="ts">
	import { page } from '$app/state';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';

	const result = api('/api/auth/verify-email', { token: page.url.searchParams.get('token') ?? '' }).then(() => true, () => false);
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('verify.title')}</h1>
	{#await result}<p class="mt-4">{t('common.loading')}</p>{:then ok}
		<p class="mt-4">{ok ? t('verify.ok') : t('verify.fail')}</p>
	{/await}
	<a class="mt-4 inline-block text-sm underline" href="/login?lokal=1">{t('login.title')}</a>
</div>
