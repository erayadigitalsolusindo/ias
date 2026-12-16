<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { ask, notify } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type Acct = { id: string; code: string; name: string; class: string; parent_id: string | null; is_group: boolean; is_cash_bank: boolean; currency: string; active: boolean; normal_balance: string; in_use: boolean; pl_section: string | null; must_have: boolean; locked: boolean; noncurrent: boolean };
	// Enam kartu pilihan di formulir; cogs & expense sama-sama kelas "expense" di server.
	const picks = ['asset', 'liability', 'equity', 'revenue', 'cogs', 'expense'] as const;
	type Pick = (typeof picks)[number];
	const pickStyle: Record<Pick, string> = { asset: 'bg-sky-500', liability: 'bg-rose-500', equity: 'bg-violet-500', revenue: 'bg-emerald-500', cogs: 'bg-amber-500', expense: 'bg-orange-500' };
	const pickOf = (cls: string, section: string | null): Pick => (cls === 'expense' && section === 'cogs' ? 'cogs' : (cls as Pick));
	const classOf = (p: Pick) => (p === 'cogs' ? 'expense' : p);
	const debitNormal = (p: Pick) => p === 'asset' || p === 'cogs' || p === 'expense';

	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const list = $derived(q.data?.accounts ?? []);
	const byId = $derived(new Map(list.map((a) => [a.id, a])));
	const groups = $derived(list.filter((a) => a.is_group));

	// ---- filter & pohon ----
	let search = $state(''), fClass = $state(''), fStatus = $state(''), fKind = $state('');
	let folded = $state(new Set<string>());
	const filtering = $derived(!!(search.trim() || fClass || fStatus || fKind));
	// Akun yang cocok + semua induknya tetap tampil agar pohon utuh.
	const shown = $derived.by(() => {
		if (!filtering) return null;
		const s = search.trim().toLowerCase();
		const ids = new Set<string>();
		for (const a of list) {
			if (s && !`${a.code} ${a.name}`.toLowerCase().includes(s)) continue;
			if (fClass && pickOf(a.class, a.pl_section) !== fClass && a.class !== fClass) continue;
			if (fStatus && a.active !== (fStatus === 'active')) continue;
			if (fKind && a.is_group !== (fKind === 'group')) continue;
			for (let p: Acct | undefined = a; p && !ids.has(p.id); p = p.parent_id ? byId.get(p.parent_id) : undefined) ids.add(p.id);
		}
		return ids;
	});
	const kids = (id: string | null) => list.filter((a) => a.parent_id === id && (!shown || shown.has(a.id)));
	const toggle = (id: string) => { const n = new Set(folded); n.has(id) ? n.delete(id) : n.add(id); folded = n; };
	const resetFilters = () => (search = fClass = fStatus = fKind = '');

	// ---- formulir (id kosong = tambah) ----
	type Form = { id: string; pick: Pick; is_group: boolean; name: string; code: string; parent_id: string; is_cash_bank: boolean; currency: string; other: boolean; active: boolean; noncurrent: boolean };
	let form = $state<Form | null>(null);
	let codeTouched = false;
	let error = $state(''), info = $state(''), formError = $state('');
	const editing = $derived(form?.id ? byId.get(form.id) : undefined);
	const parentOptions = $derived(groups.filter((g) => g.class === classOf(form?.pick ?? 'asset') && g.id !== form?.id));

	const bases: Record<Pick, number> = { asset: 1000, liability: 2000, equity: 3000, revenue: 4000, cogs: 5000, expense: 6000 };
	// Saran kode: kode angka terbesar di folder yang sama (atau sekelas) + 10; kosong → kode induk + 10 / angka dasar kelas.
	function suggest(f: Form): string {
		const num = (c: string) => (/^\d+$/.test(c) ? Number(c) : NaN);
		const pool = list.filter((a) => (f.parent_id ? a.parent_id === f.parent_id : pickOf(a.class, a.pl_section) === f.pick)).map((a) => num(a.code)).filter((n) => !isNaN(n));
		const parent = f.parent_id ? num(byId.get(f.parent_id)?.code ?? '') : NaN;
		let n = pool.length ? Math.max(...pool) + 10 : !isNaN(parent) ? parent + 10 : bases[f.pick];
		const used = new Set(list.map((a) => a.code));
		while (used.has(String(n))) n += 10;
		return String(n);
	}
	function refit() { if (form && !form.id && !codeTouched) form.code = suggest(form); }

	function openNew(parent?: Acct) {
		codeTouched = false; formError = '';
		const f: Form = { id: '', pick: parent ? pickOf(parent.class, parent.pl_section) : 'asset', is_group: false, name: '', code: '', parent_id: parent?.id ?? '', is_cash_bank: false, currency: '', other: !!parent?.pl_section?.startsWith('other'), active: true, noncurrent: false };
		f.code = suggest(f);
		form = f;
	}
	function openEdit(a: Acct) {
		codeTouched = true; formError = '';
		form = { id: a.id, pick: pickOf(a.class, a.pl_section), is_group: a.is_group, name: a.name, code: a.code, parent_id: a.parent_id ?? '', is_cash_bank: a.is_cash_bank, currency: a.currency && a.currency !== 'IDR' ? a.currency : '', other: !!a.pl_section?.startsWith('other'), active: a.active, noncurrent: a.noncurrent };
	}
	function choose(p: Pick) {
		if (!form || form.id) return;
		form.pick = p; form.parent_id = '';
		if (p !== 'asset') form.is_cash_bank = false;
		if (p !== 'asset' && p !== 'liability') form.noncurrent = false;
		refit();
	}

	async function run(fn: () => Promise<unknown>, msg = '') {
		error = info = '';
		try { await fn(); info = msg; qc.invalidateQueries({ queryKey: ['accounts'] }); qc.invalidateQueries({ queryKey: ['company'] }); return true; } catch (x) { error = errKey(x); return false; }
	}
	async function save() {
		const f = form!;
		const parent = f.parent_id ? byId.get(f.parent_id) : undefined;
		// Bagian laba rugi: ikut induk bila induk punya; kalau tidak, dari pilihan kartu.
		const section = parent?.pl_section ?? (f.pick === 'cogs' ? 'cogs' : f.pick === 'expense' ? (f.other ? 'other_expense' : 'opex') : f.pick === 'revenue' ? (f.other ? 'other_revenue' : 'revenue') : '');
		const body = { code: f.code.trim(), name: f.name.trim(), class: classOf(f.pick), parent_id: f.parent_id || null, is_group: f.is_group, is_cash_bank: f.is_cash_bank, currency: f.is_cash_bank ? f.currency.trim().toUpperCase() || 'IDR' : 'IDR', active: f.active, pl_section: section, noncurrent: f.noncurrent };
		error = info = '';
		try {
			if (f.id) await api(`/api/accounts/${f.id}`, body, 'PUT'); else await api('/api/accounts', body);
			info = 'common.saved'; form = null;
			qc.invalidateQueries({ queryKey: ['accounts'] }); qc.invalidateQueries({ queryKey: ['company'] });
		} catch (x) { formError = errKey(x); }
	}
	const remove = async (a: Acct) => (await ask(t('coa.confirmDelete'), 'danger')) && run(() => api(`/api/accounts/${a.id}`, undefined, 'DELETE'));
	// ---- templat: bawaan (jasa/dagang) dan simpanan perusahaan; keduanya hanya untuk COA kosong ----
	type Tpl = { id: string; name: string; accounts: number; created_at: string; company_id: string; company_name: string };
	const tq = createQuery(() => ({ queryKey: ['coa-templates', co.active], queryFn: () => api<{ templates: Tpl[] }>('/api/accounts/templates') }));
	const templates = $derived(tq.data?.templates ?? []);
	const grouped = $derived(co.list.find((c) => c.id === co.active)?.company_type === 'group');
	let tplDlg = $state<HTMLDialogElement>(), tplName = $state(''), tplError = $state('');
	const confirmApply = (name: string) => ask(`${t('coa.tpl.ask')} "${name}"? ${t('coa.tpl.askHint')}${grouped ? ` ${t('coa.tpl.askGroup')}` : ''}`);
	const template = async (key: 'jasa' | 'dagang') => (await confirmApply(t(`coa.template.${key}`))) && run(() => api('/api/accounts/template', { template: key }), 'coa.tpl.applied');
	const applyTpl = async (x: Tpl) => (await confirmApply(x.name)) && run(() => api(`/api/accounts/templates/${x.id}/apply`, {}), 'coa.tpl.applied');
	async function tplDo(fn: () => Promise<unknown>) {
		tplError = '';
		try { await fn(); qc.invalidateQueries({ queryKey: ['coa-templates'] }); return true; } catch (x) { tplError = errKey(x) === 'err.conflict' ? 'coa.tpl.dup' : errKey(x); return false; }
	}
	async function saveTpl(e: Event) {
		e.preventDefault();
		if (await tplDo(() => api('/api/accounts/templates', { name: tplName }))) { tplName = ''; notify('success', t('coa.tpl.saved')); }
	}
	const removeTpl = async (x: Tpl) => (await ask(`${t('coa.tpl.del')} "${x.name}"?`, 'danger')) && tplDo(() => api(`/api/accounts/templates/${x.id}`, undefined, 'DELETE'));
	const lock = $derived(!!(editing?.in_use || editing?.must_have));
	const ph = (p: Pick) => ({ t: t(`coa.c.${p}.t` as Key), d: t(`coa.c.${p}.d` as Key), e: t(`coa.c.${p}.e` as Key) });
</script>

{#snippet node(a: Acct, depth: number)}
	{@const sub = kids(a.id)}
	<tr class="{a.is_group ? 'bg-slate-50/70' : ''} {a.active ? '' : 'text-slate-400'}">
		<td class="whitespace-nowrap font-mono text-xs {a.is_group ? 'font-bold text-slate-700' : 'text-slate-500'}">{a.code}</td>
		<td style="padding-left: {0.5 + depth * 1.2}rem">
			<span class="inline-flex items-center gap-1.5">
				{#if a.is_group}
					<button type="button" class="flex h-5 w-5 items-center justify-center rounded text-slate-500 hover:bg-slate-200" title={folded.has(a.id) && !filtering ? t('coa.expandAll') : t('coa.collapseAll')} onclick={() => toggle(a.id)}><i class="icon-chevron-down transition-transform {folded.has(a.id) && !filtering ? '-rotate-90' : ''}"></i></button>
				{:else}<span class="w-5"></span>{/if}
				<span class={a.is_group ? 'font-semibold' : ''}>{a.name}</span>
				{#if a.locked}<i class="icon-lock text-xs text-slate-400" title={t('coa.locked')}></i>{/if}
				{#if a.is_cash_bank}<span class="inline-flex items-center gap-1 rounded-full bg-sky-100 px-2 py-0.5 text-[10px] font-semibold text-sky-800"><i class="icon-wallet"></i>{t('coa.cashbank')}</span>{/if}
				{#if a.noncurrent}<span class="rounded-full bg-violet-100 px-2 py-0.5 text-[10px] font-semibold text-violet-800">{t(a.class === 'asset' ? 'coa.ncAsset' : 'coa.ncLiab')}</span>{/if}
				{#if a.must_have}<span class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-semibold text-amber-800">{t('coa.mustHave')}</span>{/if}
				{#if !a.active}<span class="rounded-full bg-slate-200 px-2 py-0.5 text-[10px] text-slate-600">{t('coa.inactive')}</span>{/if}
			</span>
		</td>
		<td class="whitespace-nowrap text-xs"><span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-full {pickStyle[pickOf(a.class, a.pl_section)]}"></span>{te(`cls.${a.class}`)}{#if a.pl_section && a.pl_section !== a.class}<span class="text-slate-500">· {te(`cls.${a.pl_section}`)}</span>{/if}</span></td>
		<td class="whitespace-nowrap text-xs text-slate-600">{a.normal_balance === 'debit' ? t('coa.debit') : t('coa.credit')}</td>
		<td class="whitespace-nowrap text-right">
			{#if a.is_group && can('coa.accounts', 'create')}<button class="ic text-primary-700" title="{t('common.add')}" onclick={() => openNew(a)}><i class="icon-circle-plus"></i></button>{/if}
			{#if can('coa.accounts', 'edit') && !a.locked}<button class="ic" title={t('common.edit')} onclick={() => openEdit(a)}><i class="icon-pencil"></i></button>{/if}
			{#if can('coa.accounts', 'delete') && !a.locked && !a.must_have}<button class="ic text-red-600" title={t('common.delete')} onclick={() => remove(a)}><i class="icon-trash-2"></i></button>{/if}
		</td>
	</tr>
	{#if !folded.has(a.id) || filtering}{#each sub as c (c.id)}{@render node(c, depth + 1)}{/each}{/if}
{/snippet}

{#snippet tplList()}
	<p class="text-sm font-semibold">{t('coa.tpl.mine')}</p>
	<ul class="mt-2 divide-y divide-slate-100 rounded-lg border border-slate-200">
		{#each templates as x (x.id)}
			<li class="flex flex-wrap items-center gap-2 px-3 py-2 text-sm">
				<i class="icon-bookmark text-primary-700" aria-hidden="true"></i>
				<span class="min-w-0 flex-1 break-words font-medium">{x.name} <span class="font-normal text-slate-500">· {x.accounts} {t('coa.count')}{#if x.company_id !== co.active} · {t('coa.tpl.from')} {x.company_name}{/if}</span></span>
				{#if can('coa.accounts', 'create') && !list.length}<button type="button" class="rounded border px-3 py-1.5 text-xs hover:bg-slate-100" onclick={() => applyTpl(x)}><i class="icon-clipboard-paste mr-1"></i>{t('coa.tpl.apply')}</button>{/if}
				{#if can('coa.accounts', 'delete') && x.company_id === co.active}<button type="button" class="ic text-red-600" title={t('common.delete')} aria-label="{t('common.delete')}: {x.name}" onclick={() => removeTpl(x)}><i class="icon-trash-2"></i></button>{/if}
			</li>
		{:else}<li class="px-3 py-3 text-sm text-slate-500">{t('coa.tpl.none')}</li>{/each}
	</ul>
{/snippet}

<dialog bind:this={tplDlg} aria-labelledby="tpl-title" class="m-auto w-[min(94vw,32rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/50">
	<div class="flex items-center justify-between border-b border-slate-200 px-5 py-3"><p id="tpl-title" class="font-semibold">{t('coa.tpl.title')}</p><button type="button" class="ic" title={t('win.close')} onclick={() => tplDlg?.close()}><i class="icon-x"></i></button></div>
	<div class="space-y-4 p-5">
		{#if can('coa.accounts', 'create')}
			<form class="flex gap-2" onsubmit={saveTpl}>
				<input bind:value={tplName} required maxlength="100" placeholder={t('coa.tpl.name')} aria-label={t('coa.tpl.name')} class="h-10 min-w-0 flex-1 border px-3 text-sm" />
				<button disabled={!tplName.trim()} class="h-10 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50"><i class="icon-save mr-1.5"></i>{t('coa.tpl.save')}</button>
			</form>
			<p class="text-xs text-slate-500">{t('coa.tpl.hint')}</p>
		{/if}
		{#if tplError}<p class="text-sm text-red-600" role="alert">{te(tplError)}</p>{/if}
		{@render tplList()}
		<p class="text-xs text-slate-500">{t('coa.tpl.needEmpty')}</p>
	</div>
</dialog>

<div class="mx-auto w-full p-4 sm:p-6">
	<div class="flex flex-wrap items-end justify-between gap-3">
		<div class="min-w-0">
			<h1 class="text-2xl font-semibold">{t('coa.title')}</h1>
			<p class="mt-1 text-sm text-slate-500">{t('coa.sub')}</p>
		</div>
		<div class="flex flex-wrap items-center gap-2">
			<div class="relative">
				<i class="icon-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400"></i>
				<input type="search" bind:value={search} placeholder={t('coa.search')} class="w-64 rounded-lg border bg-white py-2 pl-9 pr-3 text-sm" />
			</div>
			{#if list.length}<button class="inline-flex items-center gap-2 rounded-lg px-3 py-2 text-sm hover:bg-slate-100" onclick={() => { tplError = ''; tplDlg?.showModal(); }}><i class="icon-bookmark"></i>{t('coa.tpl.title')}</button>{/if}
			<a href="/opening" class="inline-flex items-center gap-2 rounded-lg px-3 py-2 text-sm hover:bg-slate-100"><i class="icon-scale"></i>{t('coa.opening')}</a>
			{#if can('coa.accounts', 'create')}<button class="inline-flex items-center gap-2 rounded-lg bg-orange-600 px-4 py-2 text-sm font-medium text-white shadow hover:bg-orange-700" onclick={() => openNew()}><i class="icon-plus"></i>{t('coa.add')}</button>{/if}
		</div>
	</div>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{te(info)}</p>{/if}
	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}

	{#if q.data && !list.length && can('coa.accounts', 'create')}
		<section class="mt-6 rounded-xl border bg-white p-4">
			<h2 class="font-medium">{t('coa.template.title')}</h2>
			<p class="mt-1 text-sm text-slate-600">{t('coa.template.hint')}</p>
			<div class="mt-3 flex flex-wrap gap-2">
				{#each ['jasa', 'dagang'] as const as k}<button class="inline-flex items-center gap-2 rounded-lg border px-3 py-2 text-sm hover:bg-slate-100" onclick={() => template(k)}><i class="icon-file-text"></i>{t(`coa.template.${k}`)}</button>{/each}
			</div>
			{#if templates.length}<div class="mt-4 border-t border-slate-100 pt-4">{@render tplList()}</div>{/if}
			{#if tplError}<p class="mt-3 text-sm text-red-600" role="alert">{te(tplError)}</p>{/if}
		</section>
	{/if}

	{#if list.length}
		<div class="mt-4 flex flex-wrap items-center gap-2 text-sm">
			<select bind:value={fClass} class="rounded-lg border bg-white px-3 py-1.5"><option value="">{t('coa.allClass')}</option>{#each picks as p}<option value={p}>{ph(p).t}</option>{/each}</select>
			<select bind:value={fKind} class="rounded-lg border bg-white px-3 py-1.5"><option value="">{t('coa.allKind')}</option><option value="group">{t('coa.kindFolder')}</option><option value="ledger">{t('coa.kindLedger')}</option></select>
			<select bind:value={fStatus} class="rounded-lg border bg-white px-3 py-1.5"><option value="">{t('coa.allStatus')}</option><option value="active">{t('coa.active')}</option><option value="inactive">{t('coa.inactive')}</option></select>
			{#if filtering}<button class="inline-flex items-center gap-1 rounded-lg px-2 py-1.5 text-slate-600 hover:bg-slate-100" onclick={resetFilters}><i class="icon-rotate-ccw"></i>{t('tf.reset')}</button>{/if}
			<span class="flex-1"></span>
			<span class="text-xs text-slate-500">{shown ? [...shown].filter((id) => !byId.get(id)?.is_group || kids(id).length === 0).length : list.length} {t('coa.count')}</span>
			<button class="inline-flex items-center gap-1 rounded-lg px-2 py-1.5 text-slate-600 hover:bg-slate-100" onclick={() => (folded = new Set())}><i class="icon-folder"></i>{t('coa.expandAll')}</button>
			<button class="inline-flex items-center gap-1 rounded-lg px-2 py-1.5 text-slate-600 hover:bg-slate-100" onclick={() => (folded = new Set(groups.map((g) => g.id)))}><i class="icon-minus"></i>{t('coa.collapseAll')}</button>
		</div>
		<div class="mt-3 overflow-x-auto rounded-xl border bg-white">
			<table class="w-full text-sm" data-nofilter>
				<thead><tr class="text-left"><th class="w-24">{t('coa.code')}</th><th>{t('coa.name')}</th><th>{t('coa.class')}</th><th>{t('coa.normal')}</th><th class="w-28"></th></tr></thead>
				<tbody>{#each kids(null) as a (a.id)}{@render node(a, 0)}{/each}</tbody>
			</table>
			{#if shown && !shown.size}<p class="p-4 text-center text-sm text-slate-500">{t('coa.noMatch')}</p>{/if}
		</div>
	{/if}
</div>

{#if form}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-slate-900/50 p-3 sm:p-6" onclick={(e) => e.target === e.currentTarget && (form = null)} onkeydown={(e) => e.key === 'Escape' && (form = null)}>
		<form class="w-full max-w-3xl overflow-hidden rounded-2xl border-t-4 border-primary-600 bg-white shadow-2xl" onsubmit={(e) => { e.preventDefault(); save(); }}>
			<div class="flex items-center justify-between px-6 py-4">
				<h2 class="text-lg font-semibold">{form.id ? t('coa.edit') : t('coa.add')}</h2>
				<button type="button" class="ic" title={t('common.cancel')} onclick={() => (form = null)}><i class="icon-x"></i></button>
			</div>
			<div class="space-y-6 px-6 pb-6">
				<p class="flex gap-2 rounded-lg bg-slate-100 p-3 text-sm text-slate-600"><i class="icon-info mt-0.5 shrink-0"></i><span>{t('coa.wiz.intro')}</span></p>
				{#if formError}<p class="rounded-lg bg-red-50 p-3 text-sm text-red-700">{te(formError)}</p>{/if}

				<section>
					<h3 class="flex items-center gap-2 font-semibold"><span class="step">1</span>{t('coa.wiz.q1')}</h3>
					<div class="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
						{#each picks as p}
							<button type="button" disabled={!!form.id} onclick={() => choose(p)} class="opt {form.pick === p ? 'on' : ''}">
								<span class="flex items-center gap-2 font-semibold"><span class="h-2.5 w-2.5 rounded-full {pickStyle[p]}"></span>{ph(p).t}</span>
								<span class="mt-1 block text-sm text-slate-600">{ph(p).d}</span>
								<span class="mt-2 block text-xs italic text-slate-500">{ph(p).e}</span>
							</button>
						{/each}
					</div>
					{#if form.id}<p class="mt-2 text-xs text-slate-500">{t('coa.f.fixed')}</p>{/if}
				</section>

				<section>
					<h3 class="flex items-center gap-2 font-semibold"><span class="step">2</span>{t('coa.wiz.q2')}</h3>
					<div class="mt-3 grid gap-3 sm:grid-cols-2">
						{#each [false, true] as g}
							<button type="button" disabled={lock} onclick={() => { form!.is_group = g; if (g) form!.is_cash_bank = false; }} class="opt {form.is_group === g ? 'on' : ''}">
								<span class="flex items-center gap-2 font-semibold"><i class={g ? 'icon-folder' : 'icon-file-text'}></i>{t(g ? 'coa.k.group.t' : 'coa.k.ledger.t')}</span>
								<span class="mt-1 block text-sm text-slate-600">{t(g ? 'coa.k.group.d' : 'coa.k.ledger.d')}</span>
							</button>
						{/each}
					</div>
				</section>

				<section>
					<h3 class="flex items-center gap-2 font-semibold"><span class="step">3</span>{t('coa.wiz.q3')}</h3>
					<div class="mt-3 grid gap-4 sm:grid-cols-2">
						<label class="text-sm font-medium sm:col-span-2">{t('coa.f.name')}
							<input required maxlength="150" bind:value={form.name} placeholder={t('coa.f.namePh')} class="mt-1 w-full rounded-lg border px-3 py-2 font-normal" />
							<span class="mt-1 block text-xs font-normal normal-case text-slate-500">{t('coa.f.nameHint')}</span></label>
						<label class="text-sm font-medium">{t('coa.f.parent')}
							<select bind:value={form.parent_id} onchange={refit} class="mt-1 w-full rounded-lg border px-3 py-2 font-normal">
								<option value="">{t('coa.root')}</option>
								{#each parentOptions as g}<option value={g.id}>{g.code} {g.name}</option>{/each}
							</select>
							<span class="mt-1 block text-xs font-normal normal-case text-slate-500">{t('coa.f.parentHint')}</span></label>
						<label class="text-sm font-medium">{t('coa.f.code')}
							<input required maxlength="20" bind:value={form.code} oninput={() => (codeTouched = true)} disabled={lock} class="mt-1 w-full rounded-lg border px-3 py-2 font-mono font-normal" />
							<span class="mt-1 block text-xs font-normal normal-case text-slate-500">{t('coa.f.codeHint')}</span></label>

						{#if form.pick === 'asset' && !form.is_group}
							<label class="flex gap-3 rounded-lg border p-3 text-sm sm:col-span-2 {form.is_cash_bank ? 'border-primary-600 bg-primary-50' : ''}">
								<input type="checkbox" bind:checked={form.is_cash_bank} disabled={editing?.must_have} class="mt-1" />
								<span><span class="font-medium">{t('coa.f.cash')}</span><span class="block text-xs font-normal normal-case text-slate-500">{t('coa.f.cashHint')}</span></span>
							</label>
							{#if form.is_cash_bank}
								<label class="text-sm font-medium">{t('coa.f.currency')}
									<input bind:value={form.currency} maxlength="3" placeholder="IDR" class="mt-1 w-full rounded-lg border px-3 py-2 font-mono font-normal uppercase" />
									<span class="mt-1 block text-xs font-normal normal-case text-slate-500">{t('coa.f.currencyHint')}</span></label>
							{/if}
						{/if}
						{#if form.pick === 'asset' || form.pick === 'liability'}
							<label class="flex gap-3 rounded-lg border p-3 text-sm sm:col-span-2 {form.noncurrent ? 'border-primary-600 bg-primary-50' : ''}">
								<input type="checkbox" bind:checked={form.noncurrent} class="mt-1" />
								<span><span class="font-medium">{t(form.pick === 'asset' ? 'coa.ncAsset' : 'coa.ncLiab')}</span><span class="block text-xs font-normal normal-case text-slate-500">{t(form.pick === 'asset' ? 'coa.ncAssetHint' : 'coa.ncLiabHint')}{#if form.is_group} {t('coa.ncGroup')}{/if}</span></span>
							</label>
						{/if}
						{#if (form.pick === 'revenue' || form.pick === 'expense') && !form.is_group}
							<label class="flex gap-3 rounded-lg border p-3 text-sm sm:col-span-2 {form.other ? 'border-primary-600 bg-primary-50' : ''}">
								<input type="checkbox" bind:checked={form.other} class="mt-1" />
								<span><span class="font-medium">{t('coa.f.other')}</span><span class="block text-xs font-normal normal-case text-slate-500">{t('coa.f.otherHint')}</span></span>
							</label>
						{/if}
						{#if form.id}
							<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.active} disabled={editing?.must_have} />{t('coa.f.active')}</label>
						{/if}
					</div>
				</section>

				<div class="flex flex-wrap items-center gap-2 rounded-lg bg-slate-50 p-3 text-sm">
					<span class="text-xs font-semibold uppercase text-slate-500">{t('coa.wiz.preview')}</span>
					<i class="{form.is_group ? 'icon-folder' : 'icon-file-text'} text-slate-500"></i>
					<span class="font-mono text-xs">{form.code || '—'}</span><span class="font-medium">{form.name || '…'}</span>
					<span class="inline-flex items-center gap-1.5 text-xs"><span class="h-2 w-2 rounded-full {pickStyle[form.pick]}"></span>{ph(form.pick).t} · {debitNormal(form.pick) ? t('coa.debit') : t('coa.credit')}</span>
				</div>
			</div>
			<div class="flex justify-end gap-2 border-t bg-slate-50 px-6 py-3">
				<button type="button" class="inline-flex items-center gap-2 rounded-lg border bg-white px-4 py-2 text-sm hover:bg-slate-100" onclick={() => (form = null)}><i class="icon-x"></i>{t('common.cancel')}</button>
				<button class="inline-flex items-center gap-2 rounded-lg bg-orange-600 px-4 py-2 text-sm font-medium text-white hover:bg-orange-700"><i class="icon-save"></i>{t('common.save')}</button>
			</div>
		</form>
	</div>
{/if}

<style>
	.ic { display: inline-flex; height: 1.75rem; width: 1.75rem; align-items: center; justify-content: center; border-radius: 0.4rem; color: var(--color-slate-600); }
	.ic:hover { background: var(--color-slate-200); }
	.step { display: inline-flex; height: 1.5rem; width: 1.5rem; align-items: center; justify-content: center; border-radius: 9999px; background: var(--color-primary-600); color: #fff; font-size: 0.8rem; }
	.opt { text-align: left; border: 1px solid var(--color-slate-200); border-radius: 0.75rem; padding: 0.75rem 1rem; background: var(--color-white); transition: border-color 0.15s, background 0.15s; text-transform: none; }
	.opt:hover:not(:disabled) { border-color: var(--color-primary-400); }
	.opt.on { border: 2px solid var(--color-primary-600); background: var(--color-primary-50); padding: calc(0.75rem - 1px) calc(1rem - 1px); }
	.opt:disabled { cursor: not-allowed; opacity: 0.65; }
</style>
