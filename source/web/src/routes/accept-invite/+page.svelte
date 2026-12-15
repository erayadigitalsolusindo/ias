<script lang="ts">
	import { page } from '$app/state';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api, setToken } from '#lib/api.ts';
	import { loadCompanies } from '#lib/company.svelte.ts';

	const qc = useQueryClient();
	const token = page.url.searchParams.get('token') ?? '';
	const result = api<{ access_token: string }>('/api/invitations/accept', { token }).then(
		async (r) => { setToken(r.access_token); qc.clear(); await loadCompanies(); return true; },
		() => false
	).finally(() => sessionStorage.removeItem('pendingInvite'));
</script>

<div class="mx-auto max-w-sm p-8">
	<h1 class="text-xl font-semibold">{t('invite.title')}</h1>
	{#await result}<p class="mt-4">{t('common.loading')}</p>{:then ok}
		<p class="mt-4">{ok ? t('invite.ok') : t('invite.fail')}</p>
	{/await}
	<a class="mt-4 inline-block text-sm underline" href="/">{t('nav.dashboard')}</a>
</div>
