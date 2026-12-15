<script lang="ts">
	import { createInfiniteQuery, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';

	type J = { id: string; number: string | null; date: string; memo: string; status: string; kind: string; total: string };
	type Res = { id: string; number?: string; error?: string };
	type Page = { journals: J[]; next_cursor: string };
	let status = $state('');
	const q = createInfiniteQuery(() => ({
		queryKey: ['journals', co.active, status],
		initialPageParam: '',
		queryFn: ({ pageParam }) => api<Page>(`/api/journals?limit=25&status=${status}&cursor=${encodeURIComponent(pageParam)}`),
		getNextPageParam: (last: Page) => last.next_cursor || undefined
	}));
	const rows = $derived(q.data?.pages.flatMap((p) => p.journals) ?? []);
	const qc = useQueryClient();
	let picked = $state<string[]>([]), results = $state<Res[]>([]), error = $state(''), busy = $state(false);
	const toggle = (id: string) => (picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id].slice(0, 100));
	async function postSelected() {
		if (!(await ask(t('jr.confirmPost')))) return;
		busy = true; error = '';
		try {
			results = (await api<{ results: Res[] }>('/api/journals/post-bulk', { ids: picked })).results;
			picked = [];
			qc.invalidateQueries({ queryKey: ['journals'] });
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
	const prefixQ = createQuery(() => ({ queryKey: ['jprefix', co.active], queryFn: () => api<{ prefix: string }>('/api/settings/journal-prefix') }));
	let prefix = $state(''), prefixMsg = $state('');
	$effect(() => { if (prefixQ.data) prefix = prefixQ.data.prefix; });
	async function savePrefix() {
		prefixMsg = '';
		try { await api('/api/settings/journal-prefix', { prefix }, 'PUT'); prefixMsg = t('common.saved'); qc.invalidateQueries({ queryKey: ['jprefix'] }); } catch (x) { prefixMsg = te(errKey(x)); }
	}
	const label = (id: string) => rows.find((r) => r.id === id)?.memo || rows.find((r) => r.id === id)?.date || id;
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
</script>

<div class="mx-auto max-w-5xl p-8">
	<div class="flex items-center justify-between">
		<h1 class="text-2xl font-semibold">{t('jr.title')}</h1>
		{#if can('journal.entries', 'create')}<a href="/journals/new" class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('jr.new')}</a>{/if}
	</div>
	<div class="mt-4 flex gap-2 text-sm">
		{#each [['', 'jr.all'], ['draft', 'jr.draft'], ['posted', 'jr.posted']] as [v, k]}
			<button class="rounded px-3 py-1 {status === v ? 'bg-slate-800 text-white' : 'border bg-white hover:bg-slate-100'}" onclick={() => (status = v)}>{te(k)}</button>
		{/each}
	</div>
	{#if can('journal.entries', 'approve') && picked.length}
		<div class="mt-3 flex items-center gap-3 text-sm">
			<button disabled={busy} class="rounded bg-orange-600 px-3 py-1.5 text-white hover:bg-orange-700 disabled:opacity-50" onclick={postSelected}>{t('jr.postSelected')} ({picked.length})</button>
		</div>
	{/if}
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if results.length}
		<div class="mt-3 rounded border bg-white p-3 text-sm">
			<div class="font-medium">{t('jr.bulkDone')}: {results.filter((r) => !r.error).length}/{results.length} {t('jr.bulkOk')}
				<button class="ml-2 font-normal text-slate-400 hover:underline" onclick={() => (results = [])}>×</button></div>
			<ul class="mt-1">
				{#each results as r}<li class={r.error ? 'text-red-600' : 'text-green-700'}><a class="hover:underline" href="/journals/{r.id}">{label(r.id)}</a> — {r.error ? te('err.' + r.error) : r.number}</li>{/each}
			</ul>
		</div>
	{/if}
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="w-8"></th><th class="py-2">{t('jr.date')}</th><th>{t('jr.number')}</th><th>{t('jr.memo')}</th><th class="text-right">{t('jr.total')}</th><th>{t('jr.status')}</th></tr></thead>
		<tbody>
			{#each rows as j (j.id)}
				<tr class="border-t hover:bg-slate-50">
					<td>{#if j.status === 'draft' && can('journal.entries', 'approve')}<input type="checkbox" checked={picked.includes(j.id)} onchange={() => toggle(j.id)} />{/if}</td>
					<td class="py-1.5"><a class="text-orange-700 hover:underline" href="/journals/{j.id}">{j.date}</a></td>
					<td class="font-mono text-xs">{j.number ?? '—'}</td>
					<td>{j.memo}{#if j.kind !== 'general'} <span class="ml-1 rounded bg-blue-100 px-1.5 py-0.5 text-xs text-blue-700">{te('jr.kind.' + j.kind)}</span>{/if}</td>
					<td class="text-right">{fmtMoney(j.total, loc)}</td>
					<td><span class="rounded px-2 py-0.5 text-xs {j.status === 'posted' ? 'bg-green-100 text-green-700' : 'bg-slate-100 text-slate-600'}">{j.status === 'posted' ? t('jr.posted') : t('jr.draft')}</span></td>
				</tr>
			{/each}
		</tbody>
	</table>
	{#if q.data && !rows.length}<p class="mt-4 text-slate-500">{t('jr.empty')}</p>{/if}
	{#if q.hasNextPage}<button class="mt-4 rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" disabled={q.isFetchingNextPage} onclick={() => q.fetchNextPage()}>{t('jr.more')}</button>{/if}
	{#if can('settings', 'edit')}
		<div class="mt-8 flex items-end gap-2 border-t pt-4 text-sm">
			<label>{t('jr.prefix')}<input bind:value={prefix} maxlength="10" class="mt-1 block w-32 rounded border bg-white px-3 py-2" /></label>
			<button class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={savePrefix}>{t('common.save')}</button>
			<span class="text-slate-500">{prefixMsg || t('jr.prefixHint')}</span>
		</div>
	{/if}
</div>
