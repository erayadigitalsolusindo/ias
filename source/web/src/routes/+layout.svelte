<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { QueryClient, QueryClientProvider } from '@tanstack/svelte-query';
	import { i18n, setLocale, t } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { auth, initAuth, logout } from '#lib/auth.svelte.ts';
	import { co, loadCompanies, resetCompanies, switchCompany } from '#lib/company.svelte.ts';
	import { can, loadPerms, perms, resetPerms } from '#lib/permissions.svelte.ts';

	let { children } = $props();
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	const publicPaths = ['/login', '/register', '/verify-email', '/forgot-password', '/reset-password'];

	// Menu per modul: item tersembunyi bila pengguna tidak punya izin `view` modulnya.
	const menu: { label: Key; items: { href: string; label: Key; module?: string; operator?: boolean }[] }[] = [
		{ label: 'nav.dashboard', items: [{ href: '/', label: 'nav.dashboard' }] },
		{
			label: 'nav.accounting',
			items: [
				{ href: '/accounts', label: 'nav.accounts', module: 'coa' },
				{ href: '/import', label: 'nav.import', module: 'coa' },
				{ href: '/master/items', label: 'nav.items', module: 'company' },
				{ href: '/master/partners', label: 'nav.customers', module: 'sales' },
				{ href: '/master/partners?kind=supplier', label: 'nav.suppliers', module: 'purchase' },
				{ href: '/journals', label: 'nav.journals', module: 'journal' },
				{ href: '/opening', label: 'nav.opening', module: 'journal' },
				{ href: '/banking', label: 'nav.bank', module: 'banking' },
				{ href: '/banking/accounts', label: 'nav.bankAccounts', module: 'banking' },
					{ href: '/equity', label: 'nav.equity', module: 'journal' },
					{ href: '/financing', label: 'nav.financing', module: 'journal' },
					{ href: '/group', label: 'nav.group', module: 'reports' },
				{ href: '/settings/periods', label: 'nav.periods', module: 'journal' }
			]
		},
		{
			label: 'nav.sales',
			items: [
				{ href: '/sales/quotes', label: 'nav.salesQuotes', module: 'sales' },
				{ href: '/sales/invoices', label: 'nav.salesInvoices', module: 'sales' },
				{ href: '/sales/receipts', label: 'nav.salesReceipts', module: 'sales' },
				{ href: '/tax/out', label: 'nav.taxOut', module: 'sales' },
				{ href: '/sales/settings', label: 'nav.salesSettings', module: 'sales' }
			]
		},
		{
			label: 'nav.purchase',
			items: [
				{ href: '/purchase/orders', label: 'nav.purchaseOrders', module: 'purchase' },
				{ href: '/purchase/bills', label: 'nav.purchaseBills', module: 'purchase' },
				{ href: '/purchase/payments', label: 'nav.purchasePayments', module: 'purchase' },
				{ href: '/purchase/expenses', label: 'nav.purchaseExpenses', module: 'purchase' },
				{ href: '/tax/in', label: 'nav.taxIn', module: 'purchase' },
				{ href: '/tax/withholding', label: 'nav.withholding', module: 'purchase' },
				{ href: '/payroll', label: 'nav.payroll', module: 'purchase' },
				{ href: '/purchase/assets', label: 'nav.assets', module: 'purchase' },
				{ href: '/purchase/prepayments', label: 'nav.prepayments', module: 'purchase' },
				{ href: '/purchase/assets/fiscal', label: 'nav.assetsFiscal', module: 'purchase' },
				{ href: '/tax/spt', label: 'nav.spt', module: 'sales' },
				{ href: '/tax/coretax', label: 'nav.coretax', module: 'sales' },
				{ href: '/tax/calendar', label: 'nav.calendar', module: 'sales' },
				{ href: '/purchase/settings', label: 'nav.purchaseSettings', module: 'purchase' }
			]
		},
		{
			label: 'nav.inventory',
			items: [
				{ href: '/inventory/warehouses', label: 'nav.warehouses', module: 'company' },
				{ href: '/inventory/docs', label: 'nav.stockDocs', module: 'purchase' },
				{ href: '/inventory/consignment', label: 'nav.consignment', module: 'purchase' },
				{ href: '/inventory/settings', label: 'nav.inventorySettings', module: 'settings' },
				{ href: '/reports/stock-card', label: 'inv.stockCard', module: 'reports' },
				{ href: '/reports/inventory-value', label: 'inv.valueReport', module: 'reports' }
			]
		},
		{
			label: 'nav.reports',
			items: [
				{ href: '/reports/journal', label: 'rpt.journal', module: 'reports' },
				{ href: '/reports/trial-balance', label: 'rpt.trial', module: 'reports' },
				{ href: '/reports/income', label: 'rpt.income', module: 'reports' },
				{ href: '/reports/balance-sheet', label: 'rpt.bs', module: 'reports' },
				{ href: '/reports/cash-flow', label: 'rpt.cashflow', module: 'reports' },
				{ href: '/reports/ledger', label: 'rpt.ledger', module: 'reports' },
				{ href: '/reports/receivables', label: 'rpt.receivables', module: 'reports' },
				{ href: '/reports/payables', label: 'rpt.payables', module: 'reports' },
				{ href: '/reports/reconciliation', label: 'nav.recon', module: 'reports' },
				{ href: '/reports/tax-recap', label: 'nav.taxRecap', module: 'reports' },
				{ href: '/reports/fx', label: 'fx.balancesTitle', module: 'reports' },
				{ href: '/reports/budget', label: 'nav.budget', module: 'reports' },
				{ href: '/reports/equity-changes', label: 'nav.equityChanges', module: 'reports' },
				{ href: '/reports/custom', label: 'nav.customReports', module: 'reports' }
			]
		},
		{ label: 'nav.operator', items: [{ href: '/operator', label: 'nav.operator', operator: true }] },
		{
			label: 'nav.settings',
			items: [
				{ href: '/settings/tax', label: 'nav.tax', module: 'settings' },
				{ href: '/settings/currency', label: 'nav.currency', module: 'settings' },
				{ href: '/settings/cost-centers', label: 'nav.costCenters', module: 'coa' },
				{ href: '/settings/numbering', label: 'nav.numbering', module: 'settings' },
				{ href: '/settings/billing', label: 'nav.billing', module: 'settings' },
				{ href: '/settings/api', label: 'nav.api', module: 'settings' },
				{ href: '/settings/members', label: 'nav.members', module: 'members' },
				{ href: '/settings/activity', label: 'nav.activity', module: 'audit' }
			]
		}
	];

	onMount(() => {
		document.documentElement.lang = i18n.locale;
		initAuth();
	});

	const isPublic = $derived(publicPaths.includes(page.url.pathname));
	const shell = $derived(!!auth.account && co.ready && co.list.length > 0 && !isPublic && page.url.pathname !== '/accept-invite' && page.url.pathname !== '/company/new');
	const active = (href: string) => {
		const [path, query] = href.split('?');
		if (path === '/') return page.url.pathname === '/';
		if (!page.url.pathname.startsWith(path)) return false;
		// pelanggan dan pemasok memakai satu rute; dibedakan lewat ?kind=
		return path !== '/master/partners' || (page.url.searchParams.get('kind') === 'supplier') === (query === 'kind=supplier');
	};

	$effect(() => {
		const path = page.url.pathname;
		if (!auth.ready) return;
		if (!auth.account) {
			// Undangan: simpan token, lanjutkan setelah login.
			if (path === '/accept-invite') sessionStorage.setItem('pendingInvite', page.url.searchParams.get('token') ?? '');
			if (!isPublic) goto('/login');
			return;
		}
		if (!co.ready) { loadCompanies(); return; }
		const pending = sessionStorage.getItem('pendingInvite');
		if (pending && path !== '/accept-invite') goto(`/accept-invite?token=${encodeURIComponent(pending)}`);
		else if (!co.list.length && path !== '/company/new' && path !== '/accept-invite' && !isPublic) goto('/company/new');
	});
	// Izin dimuat ulang tiap perusahaan aktif berganti.
	// Bergantung pada id akun (bukan objeknya): loadMe() mengganti objek dan memicu muat ulang izin -> halaman remount -> loop.
	const accountId = $derived(auth.account?.id);
	$effect(() => {
		if (accountId && co.active) { perms.ready = false; loadPerms().catch(() => resetPerms()); }
	});
	async function change(e: Event) {
		await switchCompany((e.target as HTMLSelectElement).value);
		client.clear();
		goto('/');
	}
	async function out() {
		await logout();
		client.clear();
		resetCompanies();
		resetPerms();
		goto('/login');
	}
	const langs = ['id', 'en'] as const;
</script>

{#snippet langSwitch()}
	{#each langs as l}
		<button class="rounded px-2 py-1 text-xs {i18n.locale === l ? 'bg-slate-800 text-white' : 'hover:bg-slate-100'}" onclick={() => setLocale(l)}>{t(`lang.${l}`)}</button>
	{/each}
{/snippet}

<QueryClientProvider {client}>
	<div class="min-h-screen bg-slate-50 text-slate-800">
		{#if shell}
			<div class="flex min-h-screen">
				<aside class="hidden w-60 shrink-0 flex-col border-r border-slate-200 bg-white md:flex">
					<a href="/" class="px-5 py-4 text-lg font-semibold text-orange-600">{t('app.name')}</a>
					<nav class="flex-1 space-y-4 overflow-y-auto px-3 pb-4">
						{#each menu as g}
							{@const items = g.items.filter((i) => (i.operator ? perms.operator : !i.module || can(i.module)))}
							{#if items.length && (g.items.length > 1 || g.items[0].href !== '/')}
								<p class="px-2 text-xs font-medium uppercase tracking-wide text-slate-400">{t(g.label)}</p>
							{/if}
							<ul class="space-y-1">
								{#each items as i}
									<li>
										<a href={i.href} class="block rounded px-3 py-2 text-sm {active(i.href) ? 'bg-orange-50 font-medium text-orange-700' : 'text-slate-700 hover:bg-slate-100'}">{t(i.label)}</a>
									</li>
								{/each}
							</ul>
						{/each}
					</nav>
				</aside>
				<div class="flex min-w-0 flex-1 flex-col">
					<header class="flex items-center justify-between gap-3 border-b border-slate-200 bg-white px-6 py-3">
						<div class="flex items-center gap-2">
							<select class="rounded border px-2 py-1 text-sm" value={co.active} onchange={change}>
								{#each co.list as c}<option value={c.id}>{c.name}</option>{/each}
							</select>
							<a href="/company/new" class="text-sm text-slate-500 hover:underline" title={t('company.new.title')}>+</a>
						</div>
						<div class="flex items-center gap-2 text-sm">
							{@render langSwitch()}
							<details class="relative">
								<summary class="cursor-pointer rounded px-2 py-1 hover:bg-slate-100">{auth.account?.name}</summary>
								<div class="absolute right-0 z-10 mt-1 w-52 rounded border bg-white py-1 shadow">
									<a href="/account/profile" class="block px-3 py-2 hover:bg-slate-100">{t('nav.profile')}</a>
									<a href="/account/security" class="block px-3 py-2 hover:bg-slate-100">{t('nav.security')}</a>
									<button class="block w-full px-3 py-2 text-left hover:bg-slate-100" onclick={out}>{t('nav.logout')}</button>
								</div>
							</details>
						</div>
					</header>
					<main class="flex-1">{#if perms.ready}{@render children()}{:else}<p class="p-8">{t('common.loading')}</p>{/if}</main>
				</div>
			</div>
		{:else}
			<header class="flex items-center justify-between border-b border-slate-200 bg-white px-6 py-3">
				<a href="/" class="font-semibold text-orange-600">{t('app.name')}</a>
				<div class="flex items-center gap-3 text-sm">
					{#if auth.account}
						<a href="/account/profile" class="hover:underline">{t('nav.profile')}</a>
						<button class="hover:underline" onclick={out}>{t('nav.logout')}</button>
					{/if}
					{@render langSwitch()}
				</div>
			</header>
			<main>
				{#if auth.ready && (isPublic || (auth.account && co.ready))}{@render children()}{:else}<p class="p-8">{t('common.loading')}</p>{/if}
			</main>
		{/if}
	</div>
</QueryClientProvider>
