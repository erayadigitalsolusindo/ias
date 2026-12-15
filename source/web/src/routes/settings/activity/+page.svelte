<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Row = { id: number; account: string | null; action: string; entity: string; entity_id: string; detail: Record<string, unknown> | null; at: string };
	type Facet = { name: string; count: number };
	type Facets = { actions: Facet[]; entities: Facet[]; users: Facet[] };
	const PAGE = 100;

	let q = $state(''), user = $state(''), entity = $state(''), from = $state(''), to = $state('');
	let actions = $state<string[]>([]);
	let live = $state(false), wrap = $state(false), actFilter = $state('');
	let more = $state<Row[]>([]), exhausted = $state(false), loadingMore = $state(false);
	let open = $state<Set<number>>(new Set());

	const qs = $derived.by(() => {
		const p = new URLSearchParams({ limit: String(PAGE) });
		if (q.trim()) p.set('q', q.trim());
		if (user) p.set('user', user);
		if (entity) p.append('entity', entity);
		if (from) p.set('from', from);
		if (to) p.set('to', to);
		for (const a of actions) p.append('action', a);
		return p;
	});
	const first = createQuery(() => ({
		queryKey: ['activity', co.active, qs.toString()],
		queryFn: () => api<{ activity: Row[] }>(`/api/company/activity?${qs}`),
		refetchInterval: live ? 3000 : false
	}));
	const facets = createQuery(() => ({ queryKey: ['activity-facets', co.active], queryFn: () => api<Facets>('/api/company/activity/facets') }));

	$effect(() => { qs.toString(); more = []; exhausted = false; });
	const rows = $derived.by(() => {
		const seen = new Set<number>(), out: Row[] = [];
		for (const r of [...(first.data?.activity ?? []), ...more]) if (!seen.has(r.id)) { seen.add(r.id); out.push(r); }
		return out;
	});
	async function loadMore() {
		const last = rows.at(-1);
		if (!last) return;
		loadingMore = true;
		try {
			const p = new URLSearchParams(qs); p.set('before', String(last.id));
			const r = await api<{ activity: Row[] }>(`/api/company/activity?${p}`);
			more = [...more, ...r.activity];
			exhausted = r.activity.length < PAGE;
		} finally { loadingMore = false; }
	}

	// Aksi dikelompokkan menurut awalan ("journal.") agar satu klik memilih seluruh kelompok.
	const groups = $derived.by(() => {
		const m = new Map<string, Facet[]>();
		for (const f of facets.data?.actions ?? []) {
			if (actFilter && !f.name.includes(actFilter.toLowerCase())) continue;
			const g = f.name.includes('.') ? f.name.split('.')[0] + '.' : f.name;
			m.set(g, [...(m.get(g) ?? []), f]);
		}
		return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
	});
	const toggleAct = (a: string) => (actions = actions.includes(a) ? actions.filter((x) => x !== a) : [...actions, a]);
	const active = $derived(!!(q || user || entity || from || to || actions.length));
	const reset = () => { q = user = entity = from = to = ''; actions = []; };

	const iso = (d: Date) => d.toISOString().slice(0, 10);
	function range(days: number) { const d = new Date(); to = iso(d); d.setDate(d.getDate() - days); from = iso(d); }

	const tone = (a: string) => {
		const v = a.split('.').pop() ?? a;
		if (/delete|remove|revoke|void|reverse|cancel|fail/.test(v)) return 'text-rose-400';
		if (/create|add|invite|accept|import|register|subscribe/.test(v)) return 'text-emerald-400';
		if (/post|close|approve|pay|reconcile|lock/.test(v)) return 'text-sky-400';
		if (/update|edit|change|permissions|rename|set|save|revalue/.test(v)) return 'text-amber-300';
		return 'text-cyan-300';
	};
	const stamp = (s: string) => { const d = new Date(s); return `${iso(d)} ${d.toTimeString().slice(0, 8)}`; };
	const short = (d: Row['detail']) => { const s = d && Object.keys(d).length ? JSON.stringify(d) : ''; return s.length > 140 && !wrap ? s.slice(0, 140) + '…' : s; };
	const cmd = $derived(['tail -n', String(PAGE), ...(live ? ['-f'] : []), ...(q ? [`--grep="${q}"`] : []), ...(user ? [`--user=${user}`] : []), ...(actions.length ? [`--action=${actions.map((a) => a + (a.endsWith('.') ? '*' : '')).join(',')}`] : []), ...(entity ? [`--entity=${entity}`] : []), ...(from ? [`--since=${from}`] : []), ...(to ? [`--until=${to}`] : [])].join(' '));
	const company = $derived((co.list.find((c) => c.id === co.active)?.name ?? 'company').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, ''));

	const line = (r: Row) => `${stamp(r.at)}  ${(r.account ?? 'system').padEnd(24)} ${r.action.padEnd(24)} ${r.entity}#${r.entity_id}  ${r.detail ? JSON.stringify(r.detail) : ''}`;
	const copyLog = () => navigator.clipboard?.writeText(rows.map(line).join('\n'));
	const exportCsv = () => downloadCsv(`activity-${iso(new Date())}.csv`, ['id', 'time', 'user', 'action', 'entity', 'entity_id', 'detail'], rows.map((r) => [r.id, r.at, r.account ?? '', r.action, r.entity, r.entity_id, r.detail ? JSON.stringify(r.detail) : '']));
</script>

<div class="mx-auto max-w-7xl space-y-3 p-4 sm:p-6">
	<div class="flex flex-wrap items-end justify-between gap-2">
		<div>
			<h1 class="text-xl font-semibold">{t('activity.title')}</h1>
			<p class="text-sm text-slate-500">{t('activity.hint')}</p>
		</div>
		<div class="flex items-center gap-2 text-sm">
			<button class="rounded-lg border px-3 py-1.5 {live ? 'border-emerald-500 text-emerald-600' : ''}" data-noicon onclick={() => (live = !live)}>
				<span class="mr-1 inline-block h-2 w-2 rounded-full {live ? 'animate-pulse bg-emerald-500' : 'bg-slate-400'}"></span>{live ? t('activity.liveOn') : t('activity.live')}
			</button>
			<button class="rounded-lg border px-3 py-1.5" onclick={copyLog}>{t('activity.copy')}</button>
			<button class="rounded-lg border px-3 py-1.5" onclick={exportCsv}>CSV</button>
		</div>
	</div>

	<!-- Filter -->
	<div class="grid gap-2 rounded-xl border bg-white p-3 sm:grid-cols-2 lg:grid-cols-12" data-nofilter>
		<div class="relative lg:col-span-3"><i class="icon-search absolute left-2.5 top-2.5 text-slate-400"></i>
			<input type="search" bind:value={q} placeholder={t('activity.search')} class="w-full rounded-lg border py-2 pl-8 pr-2 text-sm" /></div>
		<select bind:value={user} class="rounded-lg border px-2 py-2 text-sm lg:col-span-2">
			<option value="">{t('activity.allUsers')}</option>
			{#each facets.data?.users ?? [] as u}<option value={u.name}>{u.name} ({u.count})</option>{/each}
		</select>
		<select bind:value={entity} class="rounded-lg border px-2 py-2 text-sm lg:col-span-2">
			<option value="">{t('activity.allEntities')}</option>
			{#each facets.data?.entities ?? [] as e}<option value={e.name}>{e.name} ({e.count})</option>{/each}
		</select>
		<details class="relative lg:col-span-2">
			<summary class="flex cursor-pointer list-none items-center justify-between rounded-lg border px-2 py-2 text-sm"><span>{actions.length ? `${actions.length} ${t('activity.actionsSel')}` : t('activity.allActions')}</span><i class="icon-chevron-down"></i></summary>
			<div class="absolute right-0 z-20 mt-1 w-72 rounded-xl border bg-white p-2 shadow-xl">
				<input type="search" bind:value={actFilter} placeholder={t('activity.filterActions')} class="mb-2 w-full rounded-lg border px-2 py-1.5 text-sm" />
				<div class="max-h-72 space-y-1 overflow-auto text-sm">
					{#each groups as [g, items] (g)}
						{#if g.endsWith('.')}
							<label class="flex items-center gap-2 font-medium"><input type="checkbox" checked={actions.includes(g)} onchange={() => toggleAct(g)} />{g}* <span class="text-xs text-slate-400">({items.reduce((n, i) => n + i.count, 0)})</span></label>
						{/if}
						{#each items as i (i.name)}
							<label class="flex items-center gap-2 {g.endsWith('.') ? 'pl-5' : ''} font-mono text-xs"><input type="checkbox" checked={actions.includes(i.name)} onchange={() => toggleAct(i.name)} />{i.name}<span class="ml-auto text-slate-400">{i.count}</span></label>
						{/each}
					{/each}
				</div>
				{#if actions.length}<button class="mt-2 text-xs text-primary-700 hover:underline" data-noicon onclick={() => (actions = [])}>{t('activity.clearActions')}</button>{/if}
			</div>
		</details>
		<div class="flex items-center gap-1 text-sm lg:col-span-3">
			<input type="date" bind:value={from} class="min-w-0 flex-1 rounded-lg border px-2 py-2" title={t('activity.from')} />
			<span class="text-slate-400">→</span>
			<input type="date" bind:value={to} class="min-w-0 flex-1 rounded-lg border px-2 py-2" title={t('activity.to')} />
		</div>
		<div class="flex flex-wrap items-center gap-1.5 text-xs sm:col-span-2 lg:col-span-12">
			<span class="text-slate-500">{t('activity.quick')}:</span>
			<button class="rounded-full border px-2.5 py-1 hover:bg-slate-100" data-noicon onclick={() => range(0)}>{t('activity.today')}</button>
			<button class="rounded-full border px-2.5 py-1 hover:bg-slate-100" data-noicon onclick={() => range(7)}>{t('activity.d7')}</button>
			<button class="rounded-full border px-2.5 py-1 hover:bg-slate-100" data-noicon onclick={() => range(30)}>{t('activity.d30')}</button>
			{#each ['journal.', 'sales_invoice.', 'period.', 'role.', 'api_key.'] as g}
				<button class="rounded-full border px-2.5 py-1 font-mono hover:bg-slate-100 {actions.includes(g) ? 'border-primary-600 text-primary-700' : ''}" data-noicon onclick={() => toggleAct(g)}>{g}*</button>
			{/each}
			{#if active}<button class="ml-auto text-primary-700 hover:underline" data-noicon onclick={reset}>{t('tf.reset')}</button>{/if}
		</div>
	</div>

	<!-- Terminal -->
	<div class="term overflow-hidden rounded-xl border border-slate-700 bg-[#0b1220] font-mono text-[12.5px] text-slate-300 shadow-lg">
		<div class="flex items-center gap-2 border-b border-slate-700 bg-[#111a2e] px-3 py-2">
			<span class="h-3 w-3 rounded-full bg-rose-500"></span><span class="h-3 w-3 rounded-full bg-amber-400"></span><span class="h-3 w-3 rounded-full bg-emerald-500"></span>
			<span class="ml-2 truncate text-slate-400">audit.log — {company}</span>
			<label class="ml-auto flex items-center gap-1.5 text-xs text-slate-400" data-nofl><input type="checkbox" bind:checked={wrap} />{t('activity.wrap')}</label>
		</div>
		<div class="max-h-[65vh] min-h-64 overflow-auto p-3 leading-relaxed">
			<p class="mb-2 break-all"><span class="text-emerald-400">siak@{company}</span><span class="text-slate-500">:</span><span class="text-sky-400">~/audit</span><span class="text-slate-500">$</span> <span class="text-slate-100">{cmd}</span></p>
			{#if first.isError}<p class="text-rose-400">error: {te(`err.${(first.error as { code?: string }).code}`)}</p>
			{:else if first.isPending}<p class="text-slate-500">…</p>
			{:else if !rows.length}<p class="text-slate-500">-- {t('activity.empty')} --</p>{/if}
			{#each rows as r (r.id)}
				{@const hasDetail = !!r.detail && Object.keys(r.detail).length > 0}
				<div class="group rounded px-1 hover:bg-white/5 {wrap ? 'whitespace-pre-wrap break-all' : 'whitespace-nowrap'}">
					<button class="inline text-left" data-noicon disabled={!hasDetail} onclick={() => { const s = new Set(open); s.has(r.id) ? s.delete(r.id) : s.add(r.id); open = s; }}>
						<span class="text-slate-500">{stamp(r.at)}</span>
						<span class="text-violet-300">{r.account ?? 'system'}</span>
						<span class="font-semibold {tone(r.action)}">{r.action}</span>
						<span class="text-slate-200">{r.entity}<span class="text-slate-500">#</span>{r.entity_id}</span>
						{#if !open.has(r.id)}<span class="text-slate-500"> {short(r.detail)}</span>{/if}
					</button>
					{#if open.has(r.id) && hasDetail}<pre class="my-1 ml-4 overflow-auto border-l-2 border-slate-600 pl-3 text-slate-400">{JSON.stringify(r.detail, null, 2)}</pre>{/if}
				</div>
			{/each}
			{#if rows.length}
				<p class="mt-2 text-slate-500">-- {rows.length} {t('activity.lines')}{live ? ' · live' : ''} --
					{#if !exhausted && rows.length >= PAGE}<button class="ml-2 text-sky-400 hover:underline" data-noicon disabled={loadingMore} onclick={loadMore}>{loadingMore ? '…' : t('activity.more')}</button>{/if}</p>
			{/if}
			<span class="inline-block h-4 w-2 animate-pulse bg-slate-400 align-middle"></span>
		</div>
	</div>
</div>
