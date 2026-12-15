<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { auth } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { api } from '#lib/api.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { i18n } from '#lib/i18n/index.svelte.ts';

	type Step = { step: string; done_at: string | null; available: boolean };
	// Kunci mencakup perusahaan aktif: berpindah perusahaan memuat ulang data.
	const q = createQuery(() => ({
		queryKey: ['company', co.active],
		queryFn: () => api<{ company: { name: string }; onboarding: Step[] }>('/api/company'),
		enabled: !!co.active && can('company')
	}));
	const target: Record<string, string> = { coa: '/accounts', bank: '/banking', period: '/settings/periods' };
	const cashQ = createQuery(() => ({
		queryKey: ['banking-cash', co.active],
		queryFn: () => api<{ accounts: { balance: string }[] }>('/api/banking/accounts'),
		enabled: !!co.active && can('banking')
	}));
	const today = todayISO();
	const profitQ = createQuery(() => ({
		queryKey: ['rpt-income', co.active, 'home', today],
		queryFn: () => api<{ net_profit: string }>(`/api/reports/income?from=${today.slice(0, 7)}-01&to=${today}`),
		enabled: !!co.active && can('reports')
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const cashTotal = $derived((cashQ.data?.accounts ?? []).reduce((s, a) => s + toCents(a.balance), 0));
</script>

<div class="mx-auto max-w-3xl p-8">
	<h1 class="text-2xl font-semibold">{t('home.welcome')}, {auth.account?.name}</h1>
	{#if q.data}
		<p class="mt-1 text-slate-600">{q.data.company.name}</p>
		{#if can('banking') || can('reports')}
			<div class="mt-4 grid gap-3 sm:grid-cols-2">
				{#if can('banking')}
					<a href="/banking" class="rounded border bg-white p-4 hover:bg-slate-50">
						<p class="text-sm text-slate-500">{t('dash.cash')}</p>
						<p class="mt-1 text-xl font-semibold">{fmtCents(cashTotal, loc)}</p>
					</a>
				{/if}
				{#if can('reports')}
					<a href="/reports/income" class="rounded border bg-white p-4 hover:bg-slate-50">
						<p class="text-sm text-slate-500">{t('dash.profitMonth')}</p>
						<p class="mt-1 text-xl font-semibold">{profitQ.data ? fmtCents(toCents(profitQ.data.net_profit), loc) : '—'}</p>
					</a>
				{/if}
			</div>
		{/if}
		<h2 class="mt-6 font-medium">{t('onboarding.title')}</h2>
		<ul class="mt-2 space-y-1">
			{#each q.data.onboarding as s}
				<li class="flex items-center justify-between rounded border bg-white px-3 py-2">
					<span>{te(`step.${s.step}`)}</span>
					{#if s.done_at}
						<span class="text-sm text-green-700">{t('step.done')}</span>
					{:else if s.available && target[s.step]}
						<a href={target[s.step]} class="rounded bg-orange-600 px-3 py-1 text-sm text-white hover:bg-orange-700">{t('step.open')}</a>
					{:else}
						<span class="text-sm text-slate-500">{s.available ? t('step.todo') : t('step.soon')}</span>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if q.isError}
		<p class="mt-4 text-red-600">{te(`err.${(q.error as { code?: string }).code ?? 'server_error'}`)}</p>
	{/if}
	<h2 class="mt-8 font-medium">{t('dash.quick')}</h2>
	<div class="mt-2 flex flex-wrap gap-2">
		{#if can('journal', 'create')}<a href="/journals/new" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100">{t('jr.new')}</a>{/if}
		{#if can('journal')}<a href="/journals" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100">{t('nav.journals')}</a>{/if}
		{#if can('coa')}<a href="/accounts" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100">{t('nav.accounts')}</a>{/if}
	</div>
</div>
