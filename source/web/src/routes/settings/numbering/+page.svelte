<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';

	type N = { doc_type: string; prefix: string; last_no: number };
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['numbering', co.active], queryFn: () => api<{ numbering: N[] }>('/api/settings/numbering') }));
	const year = new Date().getFullYear();
	let draft = $state<Record<string, string>>({}), error = $state(''), saved = $state('');
	const val = (n: N) => draft[n.doc_type] ?? n.prefix;
	const next = (n: N) => `${val(n)}/${year}/${String(n.last_no + 1).padStart(4, '0')}`;
	async function save(n: N) {
		error = saved = '';
		try {
			await api('/api/settings/numbering', { doc_type: n.doc_type, prefix: val(n).trim() }, 'PUT');
			saved = n.doc_type;
			delete draft[n.doc_type];
			await qc.invalidateQueries({ queryKey: ['numbering'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-3xl p-8">
	<h1 class="text-2xl font-semibold">{t('num.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('num.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if q.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('num.docType')}</th><th>{t('num.prefix')}</th><th class="text-right">{t('num.last')}</th><th class="pl-4">{t('num.next')}</th><th></th></tr></thead>
		<tbody>
			{#each q.data?.numbering ?? [] as n (n.doc_type)}
				<tr class="border-t">
					<td class="py-1.5">{t(`num.doc.${n.doc_type}` as Key)}</td>
					<td><input value={val(n)} oninput={(e) => (draft[n.doc_type] = e.currentTarget.value)} maxlength="10" class="w-24 rounded border px-2 py-1 font-mono" disabled={!can('settings', 'edit')} /></td>
					<td class="text-right">{n.last_no}</td><td class="pl-4 font-mono text-xs">{next(n)}</td>
					<td class="text-right">{#if can('settings', 'edit')}<button class="text-orange-700 hover:underline disabled:opacity-40" disabled={val(n).trim() === n.prefix} onclick={() => save(n)}>{t('common.save')}</button>{/if}{#if saved === n.doc_type} <span class="text-green-700">✓</span>{/if}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>
