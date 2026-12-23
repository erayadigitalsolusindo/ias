<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type W = { id: string; code: string; name: string; manager: string; active: boolean };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['warehouses', co.active], queryFn: () => api<{ warehouses: W[] }>('/api/warehouses') }));
	const w = $derived(can('company.warehouses', 'create')), ed = $derived(can('company.warehouses', 'edit'));
	let error = $state(''), edit = $state<string | null>(null), code = $state(''), name = $state(''), manager = $state(''), active = $state(true);
	const reset = () => ((edit = null), (code = name = manager = ''), (active = true));
	async function run(fn: () => Promise<unknown>) {
		error = '';
		try {
			await fn();
			await qc.invalidateQueries({ queryKey: ['warehouses'] });
			return true;
		} catch (x) {
			error = errKey(x);
			return false;
		}
	}
	async function save(e: Event) {
		e.preventDefault();
		if (await run(() => api(edit ? `/api/warehouses/${edit}` : '/api/warehouses', { code, name, manager, active }, edit ? 'PUT' : 'POST'))) reset();
	}
	const del = async (id: string) => (await ask(t('mst.confirmDelete'), 'danger')) && run(() => api(`/api/warehouses/${id}`, undefined, 'DELETE'));
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('inv.warehouses')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('inv.warehousesHint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('mst.code')}</th><th>{t('mst.name')}</th><th>{t('inv.manager')}</th><th></th></tr></thead>
		<tbody>
			{#each q.data?.warehouses ?? [] as r (r.id)}
				<tr class="border-t {r.active ? '' : 'text-slate-400'}">
					<td class="py-1 font-mono text-xs">{r.code}</td><td>{r.name}{#if !r.active} <span class="text-xs">({t('mst.inactive')})</span>{/if}</td><td>{r.manager}</td>
					<td class="text-right whitespace-nowrap">
						{#if ed}<button class="text-orange-700 hover:underline" onclick={() => { edit = r.id; code = r.code; name = r.name; manager = r.manager; active = r.active; }}>{t('common.edit')}</button>{/if}
						{#if can('company.warehouses', 'delete')}<button class="ml-2 text-red-600 hover:underline" onclick={() => del(r.id)}>{t('common.delete')}</button>{/if}
					</td>
				</tr>
			{:else}
				<tr><td colspan="4" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	{#if w || edit}
		<form class="mt-3 flex flex-wrap items-end gap-2 rounded border bg-white p-4" onsubmit={save}>
			<label class="text-sm">{t('mst.code')}<input bind:value={code} maxlength="20" required class="mt-1 block w-24 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.name')}<input bind:value={name} maxlength="100" required class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('inv.manager')}<input bind:value={manager} maxlength="100" class="mt-1 block w-44 rounded border px-2 py-1" /></label>
			<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={active} />{t('coa.active')}</label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{edit ? t('common.save') : t('common.add')}</button>
			{#if edit}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={reset}>{t('common.cancel')}</button>{/if}
		</form>
	{/if}
</div>
