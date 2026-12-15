<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type CC = { id: string; code: string; name: string; kind: string; active: boolean };
	const qc = useQueryClient();
	let error = $state('');
	let code = $state(''), name = $state(''), kind = $state('cost');
	const list = createQuery(() => ({ queryKey: ['cost-centers', co.active], queryFn: () => api<CC[]>('/api/cost-centers') }));
	const refresh = () => qc.invalidateQueries({ queryKey: ['cost-centers'] });
	async function add(ev: Event) {
		ev.preventDefault(); error = '';
		try { await api('/api/cost-centers', { code, name, kind }); code = ''; name = ''; await refresh(); } catch (x) { error = errKey(x); }
	}
	async function toggle(c: CC) {
		error = '';
		try { await api(`/api/cost-centers/${c.id}`, { code: c.code, name: c.name, kind: c.kind, active: !c.active }, 'PUT'); await refresh(); } catch (x) { error = errKey(x); }
	}
	async function remove(c: CC) {
		error = '';
		try { await api(`/api/cost-centers/${c.id}`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-3xl p-8">
	<h1 class="text-2xl font-semibold">{t('cc.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('cc.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if can('coa', 'create')}
		<form class="mt-4 flex flex-wrap items-end gap-3" onsubmit={add}>
			<label class="text-sm">{t('cc.code')}<input bind:value={code} required maxlength="20" class="mt-1 block w-28 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('cc.name')}<input bind:value={name} required maxlength="100" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('cc.kind')}<select bind:value={kind} class="mt-1 block rounded border px-2 py-1"><option value="cost">{t('cc.cost')}</option><option value="profit">{t('cc.profit')}</option></select></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>
		</form>
	{/if}
	<table class="mt-6 w-full text-sm">
		<thead><tr class="text-left text-slate-500"><th>{t('cc.code')}</th><th>{t('cc.name')}</th><th>{t('cc.kind')}</th><th></th></tr></thead>
		<tbody>
			{#each list.data ?? [] as c (c.id)}
				<tr class="border-t {c.active ? '' : 'text-slate-400'}">
					<td class="py-1 font-mono">{c.code}</td><td>{c.name}</td><td>{c.kind === 'profit' ? t('cc.profit') : t('cc.cost')}</td>
					<td class="space-x-3 text-right">
						{#if can('coa', 'edit')}<button class="text-orange-700 hover:underline" onclick={() => toggle(c)}>{c.active ? t('cc.deactivate') : t('cc.activate')}</button>{/if}
						{#if can('coa', 'delete')}<button class="text-red-600 hover:underline" onclick={() => remove(c)}>{t('common.delete')}</button>{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>
