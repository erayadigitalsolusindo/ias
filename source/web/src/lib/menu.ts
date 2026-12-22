import type { Key } from '#lib/i18n/index.svelte.ts';

// Keterangan tiap menu ada di kamus dengan kunci `d.<label>`.
// operator: 'any' = semua tingkat akses platform, 'whole' = super dan platform saja.
// Menu per modul: item tersembunyi bila pengguna tidak punya izin `view` modulnya.
export type MenuItem = { href: string; icon: string; label: Key; module?: string; operator?: 'any' | 'whole'; owner?: boolean };
export const menu: { icon: string; label: Key; items: MenuItem[] }[] = [
	{ icon: 'house', label: 'nav.dashboard', items: [{ href: '/', icon: 'house', label: 'nav.dashboard' }] },
	{
		icon: 'calculator',
		label: 'nav.accounting',
		items: [
			{ href: '/accounts', icon: 'list-tree', label: 'nav.accounts', module: 'coa.accounts' },
			{ href: '/import', icon: 'upload', label: 'nav.import', module: 'coa.accounts' },
			{ href: '/master/items', icon: 'boxes', label: 'nav.items', module: 'company.items' },
			{ href: '/master/partners', icon: 'users', label: 'nav.customers', module: 'sales.customers' },
			{ href: '/master/partners?kind=supplier', icon: 'truck', label: 'nav.suppliers', module: 'purchase.suppliers' },
			{ href: '/journals', icon: 'notebook-pen', label: 'nav.journals', module: 'journal.entries' },
			{ href: '/banking', icon: 'wallet', label: 'nav.bank', module: 'banking.transactions' },
			{ href: '/banking/accounts', icon: 'landmark', label: 'nav.bankAccounts', module: 'banking.accounts' },
			{ href: '/equity', icon: 'gem', label: 'nav.equity', module: 'journal.equity' },
			{ href: '/financing', icon: 'hand-coins', label: 'nav.financing', module: 'journal.financing' },
			{ href: '/group', icon: 'network', label: 'nav.group', module: 'reports.group' },
			{ href: '/settings/periods', icon: 'calendar-range', label: 'nav.periods', module: 'journal.periods' }
		]
	},
	{
		icon: 'receipt',
		label: 'nav.sales',
		items: [
			{ href: '/sales/quotes', icon: 'file-text', label: 'nav.salesQuotes', module: 'sales.quotes' },
			{ href: '/sales/invoices', icon: 'receipt', label: 'nav.salesInvoices', module: 'sales.invoices' },
			{ href: '/sales/receipts', icon: 'arrow-down-left', label: 'nav.salesReceipts', module: 'sales.receipts' },
			{ href: '/tax/out', icon: 'file-output', label: 'nav.taxOut', module: 'sales.tax' },
			{ href: '/sales/settings', icon: 'sliders-horizontal', label: 'nav.salesSettings', module: 'sales.settings' }
		]
	},
	{
		icon: 'shopping-cart',
		label: 'nav.purchase',
		items: [
			{ href: '/purchase/orders', icon: 'shopping-bag', label: 'nav.purchaseOrders', module: 'purchase.orders' },
			{ href: '/purchase/bills', icon: 'receipt-text', label: 'nav.purchaseBills', module: 'purchase.bills' },
			{ href: '/purchase/payments', icon: 'arrow-up-right', label: 'nav.purchasePayments', module: 'purchase.payments' },
			{ href: '/purchase/expenses', icon: 'credit-card', label: 'nav.purchaseExpenses', module: 'purchase.expenses' },
			{ href: '/tax/in', icon: 'file-input', label: 'nav.taxIn', module: 'purchase.tax' },
			{ href: '/tax/withholding', icon: 'scissors', label: 'nav.withholding', module: 'purchase.tax' },
			{ href: '/payroll', icon: 'id-card', label: 'nav.payroll', module: 'purchase.payroll' },
			{ href: '/purchase/assets', icon: 'monitor', label: 'nav.assets', module: 'purchase.assets' },
			{ href: '/purchase/prepayments', icon: 'hourglass', label: 'nav.prepayments', module: 'purchase.prepayments' },
			{ href: '/tax/coretax', icon: 'cloud-upload', label: 'nav.coretax', module: 'sales.tax' },
			{ href: '/purchase/settings', icon: 'sliders-horizontal', label: 'nav.purchaseSettings', module: 'purchase.settings' }
		]
	},
	{
		icon: 'package',
		label: 'nav.inventory',
		items: [
			{ href: '/inventory/warehouses', icon: 'warehouse', label: 'nav.warehouses', module: 'company.warehouses' },
			{ href: '/inventory/docs', icon: 'arrow-left-right', label: 'nav.stockDocs', module: 'purchase.stock' },
			{ href: '/inventory/consignment', icon: 'handshake', label: 'nav.consignment', module: 'purchase.stock' },
			{ href: '/inventory/settings', icon: 'sliders-horizontal', label: 'nav.inventorySettings', module: 'settings.inventory' },
			{ href: '/reports/stock-card', icon: 'clipboard-list', label: 'inv.stockCard', module: 'reports.inventory' },
			{ href: '/reports/inventory-value', icon: 'tags', label: 'inv.valueReport', module: 'reports.inventory' }
		]
	},
	{
		icon: 'chart-column',
		label: 'nav.reports',
		items: [
			{ href: '/reports/journal', icon: 'book-text', label: 'rpt.journal', module: 'reports.financial' },
			{ href: '/reports/trial-balance', icon: 'scale', label: 'rpt.trial', module: 'reports.financial' },
			{ href: '/reports/income', icon: 'trending-up', label: 'rpt.income', module: 'reports.financial' },
			{ href: '/reports/balance-sheet', icon: 'chart-pie', label: 'rpt.bs', module: 'reports.financial' },
			{ href: '/reports/cash-flow', icon: 'activity', label: 'rpt.cashflow', module: 'reports.financial' },
			{ href: '/reports/ledger', icon: 'book-open', label: 'rpt.ledger', module: 'reports.financial' },
			{ href: '/reports/receivables', icon: 'arrow-down-left', label: 'rpt.receivables', module: 'reports.subledger' },
			{ href: '/reports/payables', icon: 'arrow-up-right', label: 'rpt.payables', module: 'reports.subledger' },
			{ href: '/reports/reconciliation', icon: 'git-compare-arrows', label: 'nav.recon', module: 'reports.subledger' },
			{ href: '/reports/tax-recap', icon: 'percent', label: 'nav.taxRecap', module: 'reports.subledger' },
			{ href: '/tax/spt', icon: 'file-spreadsheet', label: 'nav.spt', module: 'sales.tax' },
			{ href: '/tax/calendar', icon: 'calendar-days', label: 'nav.calendar', module: 'sales.tax' },
			{ href: '/purchase/assets/fiscal', icon: 'calculator', label: 'nav.assetsFiscal', module: 'purchase.assets' },
			{ href: '/reports/withholding', icon: 'scissors', label: 'nav.rptWithholding', module: 'purchase.tax' },
			{ href: '/reports/payroll', icon: 'id-card', label: 'nav.rptPayroll', module: 'purchase.payroll' },
			{ href: '/reports/honorarium', icon: 'briefcase', label: 'nav.rptHonorarium', module: 'purchase.payroll' },
			{ href: '/reports/item-sales', icon: 'package-search', label: 'nav.rptItemSales', module: 'reports.subledger' },
			{ href: '/reports/expenses', icon: 'trending-down', label: 'nav.rptExpenses', module: 'reports.financial' },
			{ href: '/reports/assets', icon: 'monitor', label: 'nav.rptAssets', module: 'purchase.assets' },
			{ href: '/reports/fx', icon: 'coins', label: 'fx.balancesTitle', module: 'reports.financial' },
			{ href: '/reports/budget', icon: 'target', label: 'nav.budget', module: 'reports.financial' },
			{ href: '/reports/equity-changes', icon: 'chart-line', label: 'nav.equityChanges', module: 'reports.financial' },
			{ href: '/reports/custom', icon: 'layout-template', label: 'nav.customReports', module: 'reports.financial' }
		]
	},
	{ icon: 'building-2', label: 'nav.operator', items: [{ href: '/operator', icon: 'building-2', label: 'nav.operator', operator: 'any' }] },
	{
		icon: 'settings',
		label: 'nav.settings',
		items: [
			{ href: '/settings/company', icon: 'building-2', label: 'nav.companyProfile', module: 'company.profile' },
			{ href: '/company/new', icon: 'circle-plus', label: 'win.addCompany' },
			{ href: '/settings/tax', icon: 'badge-percent', label: 'nav.tax', module: 'settings.tax' },
			{ href: '/settings/currency', icon: 'currency', label: 'nav.currency', module: 'settings.currency' },
			{ href: '/settings/cost-centers', icon: 'split', label: 'nav.costCenters', module: 'coa.costcenters' },
			{ href: '/settings/numbering', icon: 'hash', label: 'nav.numbering', module: 'settings.numbering' },
			{ href: '/settings/billing', icon: 'wallet-cards', label: 'nav.billing', module: 'settings.billing' },
			{ href: '/settings/api', icon: 'key-round', label: 'nav.api', module: 'settings.api' },
			{ href: '/settings/members', icon: 'user-cog', label: 'nav.members', module: 'members.users' },
			{ href: '/settings/activity', icon: 'history', label: 'nav.activity', module: 'audit' },
			{ href: '/settings/whitelabel', icon: 'palette', label: 'nav.whitelabel', operator: 'whole' },
			{ href: '/settings/danger', icon: 'triangle-alert', label: 'nav.danger', owner: true }
		]
	}
];
