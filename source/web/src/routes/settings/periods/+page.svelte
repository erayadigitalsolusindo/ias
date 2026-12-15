<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { goto } from '$app/navigation';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type P = { id: string; fiscal_year: number; month_no: number; start_date: string; end_date: string; status: string };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['periods', co.active], queryFn: () => api<{ periods: P[] }>('/api/periods') }));
	const years = $derived([...new Set((q.data?.periods ?? []).map((p) => p.fiscal_year))]);
	let year = $state(new Date().getFullYear() + 1), error = $state('');
	async function act(p: P) {
		error = '';
		let body: { reason: string } | undefined;
		if (p.status === 'closed') {
			const reason = prompt(t('per.reason'));
			if (!reason?.trim()) return;
			body = { reason };
		} else if (!(await ask(t('per.confirmClose')))) return;
		try {
			await api(`/api/periods/${p.id}/${p.status === 'open' ? 'close' : 'reopen'}`, body ?? {});
			qc.invalidateQueries({ queryKey: ['periods'] });
		} catch (x) { error = errKey(x); }
	}
	async function closeYear(y: number) {
		error = '';
		try {
			const r = await api<{ id: string }>(`/api/closing/${y}`, {});
			goto(`/journals/${r.id}`);
		} catch (x) { error = errKey(x); }
	}
	async function generate() {
		error = '';
		try {
			await api('/api/periods', { fiscal_year: year });
			qc.invalidateQueries({ queryKey: ['periods'] });
			qc.invalidateQueries({ queryKey: ['company'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-3xl p-8">
	<h1 class="text-2xl font-semibold">{t('per.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('per.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if q.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if can('settings', 'create')}
		<div class="mt-4 flex items-end gap-2">
			<label class="text-sm">{t('per.year')}<input type="number" min="2000" max="2100" bind:value={year} class="mt-1 block w-28 rounded border bg-white px-3 py-2" /></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={generate}>{t('per.generate')}</button>
		</div>
	{/if}
	{#each years as y}
		<div class="mt-6 flex items-center justify-between"><h2 class="font-medium">{t('per.year')} {y}</h2>{#if can('journal', 'create')}<button class="text-sm text-orange-700 hover:underline" onclick={() => closeYear(y)}>{t('per.closeYear')}</button>{/if}</div>
		<table class="mt-2 w-full bg-white text-sm">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('per.month')}</th><th>{t('per.range')}</th><th>{t('per.status')}</th><th></th></tr></thead>
			<tbody>
				{#each (q.data?.periods ?? []).filter((p) => p.fiscal_year === y) as p}
					<tr class="border-t"><td class="py-1">{p.month_no}</td><td>{p.start_date} → {p.end_date}</td>
						<td class={p.status === 'open' ? 'text-green-700' : 'text-slate-500'}>{p.status === 'open' ? t('per.open') : t('per.closed')}</td>
						<td class="text-right">{#if can('settings', 'approve')}<button class="text-orange-700 hover:underline" onclick={() => act(p)}>{p.status === 'open' ? t('per.close') : t('per.reopen')}</button>{/if}</td></tr>
				{/each}
			</tbody>
		</table>
	{/each}
</div>
