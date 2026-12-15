<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';

	type Row = { id: number; account: string | null; action: string; entity: string; entity_id: string; at: string };
	const q = createQuery(() => ({ queryKey: ['activity', co.active], queryFn: () => api<{ activity: Row[] }>('/api/company/activity?limit=100') }));
	const fmt = (s: string) => new Date(s).toLocaleString(i18n.locale);
</script>

<div class="mx-auto max-w-3xl p-8">
	<h1 class="text-2xl font-semibold">{t('activity.title')}</h1>
	{#if q.isError}<p class="mt-4 text-red-600">{te(`err.${(q.error as { code?: string }).code}`)}</p>{/if}
	<table class="mt-4 w-full text-sm">
		<thead><tr class="text-left text-slate-500"><th>{t('activity.when')}</th><th>{t('activity.who')}</th><th>{t('activity.what')}</th></tr></thead>
		<tbody>
			{#each q.data?.activity ?? [] as r (r.id)}
				<tr class="border-t"><td class="py-1">{fmt(r.at)}</td><td>{r.account ?? '-'}</td><td>{r.action} · {r.entity_id}</td></tr>
			{/each}
		</tbody>
	</table>
</div>
