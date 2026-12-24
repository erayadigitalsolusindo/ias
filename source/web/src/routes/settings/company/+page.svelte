<script lang="ts">
	import { goto } from '$app/navigation';
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api, setToken } from '#lib/api.ts';
	import { errKey, hrCompanies, loadSso } from '#lib/auth.svelte.ts';
	import { co, loadCompanies } from '#lib/company.svelte.ts';
	import LetterheadForm from '#lib/LetterheadForm.svelte';
	import { can } from '#lib/permissions.svelte.ts';

	loadSso();
	const me = $derived(co.list.find((c) => c.id === co.active));
	let code = $state(''), loaded = '', error = $state(''), saved = $state(false), busy = $state(false);
	$effect(() => { if (me && loaded !== me.id) { code = me.code ?? ''; loaded = me.id; } });

	const cq = createQuery(() => ({ queryKey: ['company', co.active], queryFn: () => api<{ company: { created_at: string; books_start: string | null; fiscal_year_start_month: number } }>('/api/company') }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: { locked: boolean }[] }>('/api/accounts'), enabled: can('coa.accounts') }));
	// Tahun buku dinamai menurut tahun mulainya, jadi tahun pertama = tahun dari tanggal mulai akuntansi.
	const firstYear = $derived(cq.data?.company.books_start?.slice(0, 4));
	const oq = createQuery(() => ({ queryKey: ['opening', co.active, Number(firstYear)], queryFn: () => api<{ journal: { status: string } | null }>(`/api/opening/${firstYear}`), enabled: !!firstYear && can('journal.opening') }));
	const fmt = (d: Date, o: Intl.DateTimeFormatOptions = { dateStyle: 'long' }) => new Intl.DateTimeFormat(i18n.locale, o).format(d);
	const setup = $derived.by(() => {
		const c = cq.data?.company;
		if (!c) return [];
		return [
			{ icon: 'calendar-check', label: t('company.registered'), value: fmt(new Date(c.created_at)) },
			{ icon: 'calendar-days', label: t('company.booksStart'), value: c.books_start ? fmt(new Date(`${c.books_start}T00:00`)) : '—' },
			{ icon: 'calendar-range', label: t('company.fy'), value: fmt(new Date(2000, c.fiscal_year_start_month - 1, 1), { month: 'long' }) },
			{ icon: 'coins', label: t('company.new.currency'), value: 'IDR (Rupiah)' } // mata uang fungsional selalu IDR
		];
	});
	const nAcc = $derived(aq.data?.accounts.length);
	const coaLocked = $derived(!!aq.data?.accounts.some((a) => a.locked));
	const opening = $derived(oq.data ? (oq.data.journal?.status ?? 'none') : '');

	async function save(e: Event) {
		e.preventDefault();
		error = ''; saved = false; busy = true;
		try {
			await loadCompanies(); // data lain dibawa apa adanya, jadi ambil yang terbaru dulu
			const c = me!;
			code = (await api<{ code: string }>('/api/company', { name: c.name, code, npwp: c.npwp, is_pkp: c.is_pkp, fiscal_year_start_month: c.fiscal_year_start_month }, 'PATCH')).code;
			await loadCompanies();
			saved = true;
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}

	let confirmName = $state(''), delError = $state(''), delBusy = $state(false), canForce = $state(false), force = $state(false);
	async function remove(e: Event) {
		e.preventDefault();
		delError = ''; delBusy = true;
		try {
			const r = await api<{ access_token: string }>('/api/company', { confirm_name: confirmName, force }, 'DELETE');
			if (r.access_token) setToken(r.access_token);
			await loadCompanies();
			goto(co.list.length ? '/' : '/company/new');
		} catch (x) {
			delError = errKey(x);
			canForce = delError === 'err.WEBHOOK_UNDELIVERED';
		} finally { delBusy = false; }
	}
</script>

{#snippet link(href: string, icon: string, title: string, sub: string, state: string)}
	<a {href} data-noicon class="flex items-center gap-3 rounded-xl border border-slate-200 p-3.5 hover:border-primary-400 hover:bg-primary-50">
		<span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary-100 text-lg text-primary-900"><i class="icon-{icon}" aria-hidden="true"></i></span>
		<span class="min-w-0 flex-1"><span class="block text-sm font-semibold">{title}</span><span class="block text-xs text-slate-500">{sub}</span></span>
		{#if state === 'posted'}<span class="inline-flex items-center gap-1 rounded-full bg-green-100 px-2 py-0.5 text-xs font-semibold text-green-700"><i class="icon-lock"></i>{t('op.locked')}</span>
		{:else if state === 'draft'}<span class="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-semibold text-amber-800">{t('jr.draft')}</span>
		{:else if state === 'none'}<span class="rounded-full bg-slate-100 px-2 py-0.5 text-xs font-semibold text-slate-600">{t('op.none')}</span>{/if}
		<i class="icon-chevron-right text-slate-400" aria-hidden="true"></i>
	</a>
{/snippet}

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<h1 class="text-2xl font-semibold">{t('nav.companyProfile')}</h1>
	<div class="grid items-start gap-4 lg:grid-cols-2">
	<form class="space-y-4 rounded border bg-white p-4" onsubmit={save}>
		<label class="block text-sm">{t('company.name')}<input value={me?.name ?? ''} disabled class="h-10 w-full border px-3" /></label>
		<label class="block text-sm">{t('company.codeLabel')}<input bind:value={code} disabled={me?.hr_managed || !can('company.profile', 'edit')} required maxlength="10" pattern="[A-Za-z0-9\-]+" title={t('company.codeRule')} oninput={() => (saved = false)} class="h-10 w-full border px-3 uppercase" /></label>
		<p class="text-xs text-slate-500">{t('company.codeRule')}</p>
		{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
		{#if saved}<p class="text-sm text-green-700" role="status">{t('common.saved')}</p>{/if}
		{#if me?.hr_managed}<p class="text-sm">{t('err.MANAGED_BY_HR')} {#if hrCompanies()}<a href={hrCompanies()} target="_top" class="font-semibold text-primary-900 underline">{t('company.hrEdit')}</a>{/if}</p>
		{:else if can('company.profile', 'edit')}<button disabled={busy} class="h-9 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>{/if}
	</form>
	<section class="rounded border bg-white p-4">
		<h2 class="font-semibold">{t('company.setup')}</h2>
		<p class="text-xs text-slate-500">{t('company.setupHint')}</p>
		{#if cq.error}<p class="mt-3 text-sm text-red-600" role="alert">{te(errKey(cq.error))}</p>{/if}
		<dl class="mt-3 divide-y divide-slate-100 text-sm">
			{#each setup as s}
				<div class="flex items-center gap-3 py-2.5"><i class="icon-{s.icon} text-base text-primary-900" aria-hidden="true"></i><dt class="flex-1 text-slate-500">{s.label}</dt><dd class="text-right font-semibold">{s.value}</dd></div>
			{/each}
		</dl>
	</section>
	</div>
	<LetterheadForm />
	{#if can('coa.accounts') || can('journal.opening')}
		<section class="rounded border bg-white p-4">
			<h2 class="font-semibold">{t('company.books')}</h2>
			<div class="mt-3 grid gap-3 sm:grid-cols-2">
				{#if can('coa.accounts')}{@render link('/accounts', 'list-tree', t('nav.accounts'), nAcc ? `${nAcc} ${t('company.accts')}` : t('d.nav.accounts'), nAcc === undefined ? '' : !nAcc ? 'none' : coaLocked ? 'posted' : 'ok')}{/if}
				{#if can('journal.opening')}{@render link('/opening', 'flag', t('op.title'), firstYear ? `${t('op.year')} ${firstYear}` : '', opening)}{/if}
			</div>
		</section>
	{/if}
	{#if me?.role === 'owner'}
		<form class="max-w-xl space-y-3 rounded border border-red-300 bg-white p-4" onsubmit={remove}>
			<h2 class="font-semibold text-red-700">{t('company.delete.title')}</h2>
			<p class="text-sm text-slate-600">{t('company.delete.warn')}</p>
			<label class="block text-sm">{t('company.delete.confirm')}: <b>{me.name}</b><input bind:value={confirmName} autocomplete="off" class="mt-1.5 h-10 w-full border px-3" /></label>
			{#if delError}<p class="text-sm text-red-600" role="alert">{te(delError)}</p>{/if}
			{#if canForce}<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={force} />{t('company.delete.force')}</label>{/if}
			<button disabled={delBusy || confirmName.trim() !== me.name} class="h-9 rounded bg-red-600 px-4 text-sm text-white hover:bg-red-700 disabled:opacity-50">{t('company.delete.button')}</button>
		</form>
	{/if}
</div>
