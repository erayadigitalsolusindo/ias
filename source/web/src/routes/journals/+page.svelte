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
	type Res = { id: string; number?: string; error?: string; label: string };
	type Page = { journals: J[]; next_cursor: string };
	let status = $state(''), search = $state(''), term = $state(''), from = $state(''), to = $state('');
	$effect(() => { const s = search.trim(); const h = setTimeout(() => (term = s), 300); return () => clearTimeout(h); });
	$effect(() => { status; term; from; to; picked = []; whole = false; }); // jangan memposting draf yang sudah tidak tampil
	const filtered = $derived(!!(search || from || to));
	const q = createInfiniteQuery(() => ({
		queryKey: ['journals', co.active, status, term, from, to],
		initialPageParam: '',
		queryFn: ({ pageParam }) => api<Page>(`/api/journals?limit=25&${new URLSearchParams({ status, q: term, from, to, cursor: pageParam })}`),
		getNextPageParam: (last: Page) => last.next_cursor || undefined
	}));
	const rows = $derived(q.data?.pages.flatMap((p) => p.journals) ?? []);
	const qc = useQueryClient();
	let picked = $state<J[]>([]), whole = $state(false), results = $state<Res[]>([]), error = $state(''), busy = $state(false);
	const mayPost = $derived(can('journal.entries', 'approve'));
	const drafts = $derived(mayPost ? rows.filter((r) => r.status === 'draft') : []);
	const ids = $derived(new Set(picked.map((j) => j.id)));
	const allShown = $derived(drafts.length > 0 && drafts.every((j) => ids.has(j.id)));
	const toggle = (j: J) => (picked = ids.has(j.id) ? picked.filter((x) => x.id !== j.id) : [...picked, j]);
	// Draf di halaman yang belum dimuat ikut dipilih; dibuang bila filter/perusahaan berganti selagi mengambil.
	async function pickRest() {
		const key = () => [co.active, status, term, from, to].join('|'), was = key();
		busy = true; error = '';
		try {
			const all: J[] = [];
			let cursor = '';
			do {
				const p = await api<Page>(`/api/journals?limit=100&${new URLSearchParams({ status: 'draft', q: term, from, to, cursor })}`);
				all.push(...p.journals);
				cursor = p.next_cursor;
			} while (cursor && key() === was);
			if (key() === was) { picked = all; whole = true; }
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
	function rowClick(e: MouseEvent, j: J) {
		if (mayPost && !busy && j.status === 'draft' && !(e.target as Element).closest('a, button, input')) toggle(j);
	}
	async function post(list: J[]) {
		if (busy || !(await ask(list.length === 1 ? t('jr.confirmPost') : t('jr.confirmPostN').replace('{n}', String(list.length))))) return;
		busy = true; error = ''; results = []; whole = false;
		const todo = list.toSorted((a, b) => a.date.localeCompare(b.date)); // dari yang terlama supaya nomor urut tanggal
		try {
			for (let i = 0; i < todo.length; i += 100) { // batas server 100 per permintaan
				const part = todo.slice(i, i + 100);
				const res = (await api<{ results: Omit<Res, 'label'>[] }>('/api/journals/post-bulk', { ids: part.map((j) => j.id) })).results;
				results = [...results, ...res.map((r) => { const j = part.find((x) => x.id === r.id); return { ...r, label: j?.memo || j?.date || r.id }; })];
				picked = picked.filter((x) => !part.some((j) => j.id === x.id));
			}
		} catch (x) { error = errKey(x); } finally {
			busy = false;
			qc.invalidateQueries({ queryKey: ['journals'] });
			qc.invalidateQueries({ queryKey: ['journal'] });
		}
	}
	const prefixQ = createQuery(() => ({ queryKey: ['jprefix', co.active], queryFn: () => api<{ prefix: string }>('/api/settings/journal-prefix') }));
	let prefix = $state(''), prefixMsg = $state('');
	$effect(() => { if (prefixQ.data) prefix = prefixQ.data.prefix; });
	async function savePrefix() {
		prefixMsg = '';
		try { await api('/api/settings/journal-prefix', { prefix }, 'PUT'); prefixMsg = t('common.saved'); qc.invalidateQueries({ queryKey: ['jprefix'] }); } catch (x) { prefixMsg = te(errKey(x)); }
	}
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
</script>

<div class="mx-auto max-w-6xl space-y-4 p-6">
	<div class="flex flex-wrap items-center justify-between gap-3">
		<h1 class="text-2xl font-semibold capitalize">{t('jr.title')}</h1>
		{#if can('journal.entries', 'create')}<a href="/journals/new" class="rounded-lg bg-orange-600 px-4 py-2 text-sm font-medium capitalize text-white shadow-sm hover:bg-orange-700"><i class="icon-plus mr-1"></i>{t('jr.new')}</a>{/if}
	</div>

	<div class="flex flex-wrap items-center justify-between gap-3">
		<div class="inline-flex rounded-lg border border-slate-200 bg-white p-1 text-sm">
			{#each [['', 'jr.all'], ['draft', 'jr.draft'], ['posted', 'jr.posted']] as [v, k]}
				<button class="rounded-md px-4 py-1.5 font-medium capitalize transition {status === v ? 'bg-orange-600 text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100'}" onclick={() => (status = v)}>{te(k)}</button>
			{/each}
		</div>
		<div class="flex flex-1 flex-wrap items-center gap-2 text-sm">
			<div class="relative min-w-56 flex-1">
				<i class="icon-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400"></i>
				<input type="search" bind:value={search} data-nofl placeholder={t('jr.search')} aria-label={t('jr.search')} class="h-9 w-full border pl-9 pr-3" />
			</div>
			<label>{t('rpt.from')}<input type="date" bind:value={from} max={to || undefined} class="h-9 w-40 border px-3" /></label>
			<label>{t('rpt.to')}<input type="date" bind:value={to} min={from || undefined} class="h-9 w-40 border px-3" /></label>
			{#if filtered}<button class="h-9 rounded-lg px-3 text-slate-600 hover:bg-slate-100" onclick={() => (search = from = to = '')}><i class="icon-x mr-1"></i>{t('tf.reset')}</button>{/if}
		</div>
		{#if picked.length}
			<button disabled={busy} class="rounded-lg bg-orange-600 px-4 py-2 text-sm font-medium capitalize text-white hover:bg-orange-700 disabled:opacity-50" onclick={() => post(picked)}><i class="icon-check mr-1.5"></i>{t('jr.postSelected').replace('{n}', String(picked.length))}</button>
		{/if}
	</div>

	{#if error}<p class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-600">{te(error)}</p>{/if}
	{#if results.length}
		<div class="rounded-xl border border-slate-200 bg-white p-4 text-sm shadow-sm">
			<div class="flex items-center justify-between font-medium capitalize">
				<span>{t('jr.bulkDone')}: {results.filter((r) => !r.error).length}/{results.length} {t('jr.bulkOk')}</span>
				<button class="text-slate-400 hover:text-slate-700" onclick={() => (results = [])}>×</button>
			</div>
			<ul class="mt-2 max-h-60 space-y-0.5 overflow-y-auto">
				{#each results as r}<li class={r.error ? 'text-red-600' : 'text-green-700'}><a class="hover:underline" href="/journals/{r.id}">{r.label}</a> — {r.error ? te('err.' + r.error) : r.number}</li>{/each}
			</ul>
		</div>
	{/if}
	{#if q.isError}<p class="text-red-600">{te(errKey(q.error))}</p>{/if}

	{#if allShown && q.hasNextPage && !whole}<button disabled={busy} class="text-sm text-orange-700 hover:underline disabled:opacity-50" onclick={pickRest}>{t('jr.selectRest')}</button>{/if}

	<div class="overflow-x-auto rounded-xl border border-slate-200 bg-white shadow-sm">
		<table class="w-full text-sm" data-nofilter>
			<thead class="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
				<tr>
					<th class="w-10 px-4 py-3">{#if drafts.length}<input type="checkbox" class="size-4 accent-orange-600" title={t('jr.selectAll')} aria-label={t('jr.selectAll')} disabled={busy} checked={allShown} indeterminate={picked.length > 0 && !allShown} onchange={(e) => { picked = e.currentTarget.checked ? [...drafts] : []; whole = false; }} />{/if}</th>
					<th class="px-3 py-3 capitalize">{t('jr.date')}</th>
					<th class="px-3 py-3 capitalize">{t('jr.number')}</th>
					<th class="px-3 py-3 capitalize">{t('jr.memo')}</th>
					<th class="px-3 py-3 text-right capitalize">{t('jr.total')}</th>
					<th class="px-4 py-3 capitalize">{t('jr.status')}</th>
					<th class="w-24 px-4 py-3"></th>
				</tr>
			</thead>
			<tbody class="divide-y">
				{#each rows as j (j.id)}
					<!-- Klik baris = jalan pintas mouse; keyboard memakai kotak centangnya. -->
					<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
					<tr class="transition hover:bg-orange-50/50 {mayPost && j.status === 'draft' ? 'cursor-pointer' : ''} {ids.has(j.id) ? 'bg-orange-50' : ''}" onclick={(e) => rowClick(e, j)}>
						<td class="px-4 py-3">{#if mayPost && j.status === 'draft'}<input type="checkbox" class="size-4 accent-orange-600" aria-label="{t('jr.post')} {j.memo || j.date}" disabled={busy} checked={ids.has(j.id)} onchange={() => toggle(j)} />{/if}</td>
						<td class="whitespace-nowrap px-3 py-3"><a class="font-medium text-orange-700 hover:underline" href="/journals/{j.id}">{j.date}</a></td>
						<td class="whitespace-nowrap px-3 py-3 font-mono text-xs text-slate-600">{j.number ?? '—'}</td>
						<td class="px-3 py-3">{j.memo}{#if j.kind !== 'general'} <span class="ml-1 rounded-full bg-blue-50 px-2 py-0.5 text-xs font-medium capitalize text-blue-700">{te('jr.kind.' + j.kind)}</span>{/if}</td>
						<td class="whitespace-nowrap px-3 py-3 text-right font-medium tabular-nums">{fmtMoney(j.total, loc)}</td>
						<td class="px-4 py-3"><span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium capitalize {j.status === 'posted' ? 'bg-green-50 text-green-700' : 'bg-slate-100 text-slate-600'}"><span class="size-1.5 rounded-full {j.status === 'posted' ? 'bg-green-500' : 'bg-slate-400'}"></span>{j.status === 'posted' ? t('jr.posted') : t('jr.draft')}</span></td>
						<td class="whitespace-nowrap px-4 py-3 text-right">
							{#if mayPost && j.status === 'draft'}<button class="ic-btn" title={t('jr.post')} aria-label="{t('jr.post')} {j.memo || j.date}" disabled={busy} onclick={() => post([j])}><i class="icon-check"></i></button>{/if}
							<a class="ic-btn" href="/journals/{j.id}" title={t('jr.view')} aria-label="{t('jr.view')} {j.number ?? (j.memo || j.date)}"><i class="icon-eye"></i></a>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
		{#if q.data && !rows.length}<p class="p-10 text-center text-slate-500">{t(filtered ? 'jr.noMatch' : 'jr.empty')}</p>{/if}
	</div>
	{#if q.hasNextPage}<div class="text-center"><button class="rounded-lg border border-slate-200 bg-white px-4 py-2 text-sm font-medium capitalize hover:bg-slate-100" disabled={q.isFetchingNextPage} onclick={() => q.fetchNextPage()}>{t('jr.more')}</button></div>{/if}

	{#if can('settings', 'edit')}
		<div class="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4 text-sm shadow-sm">
			<label class="font-medium capitalize">{t('jr.prefix')}<input bind:value={prefix} maxlength="10" class="mt-1 block w-36 rounded-lg border border-slate-200 bg-white px-3 py-2 font-normal normal-case" /></label>
			<button class="rounded-lg border border-slate-200 bg-white px-4 py-2 font-medium capitalize hover:bg-slate-100" onclick={savePrefix}>{t('common.save')}</button>
			<span class="pb-2 text-slate-500">{prefixMsg || t('jr.prefixHint')}</span>
		</div>
	{/if}
</div>
