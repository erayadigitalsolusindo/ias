import type { Key } from '#lib/i18n/index.svelte.ts';

// Keterangan tiap menu ada di kamus dengan kunci `d.<label>`.
// Menu per modul: item tersembunyi bila pengguna tidak punya izin `view` modulnya.
export type MenuItem = { href: string; icon: string; label: Key; module?: string; operator?: boolean };
export const menu: { icon: string; label: Key; items: MenuItem[] }[] = [
	{ icon: 'house', label: 'nav.dashboard', items: [{ href: '/', icon: 'house', label: 'nav.dashboard' }] },
	{
		icon: 'calculator',
		label: 'nav.accounting',
		items: [
			{ href: '/accounts', icon: 'list-tree', label: 'nav.accounts', module: 'coa' },
			{ href: '/import', icon: 'upload', label: 'nav.import', module: 'coa' },
			{ href: '/master/items', icon: 'boxes', label: 'nav.items', module: 'company' },
			{ href: '/master/partners', icon: 'users', label: 'nav.customers', module: 'sales' },
			{ href: '/master/partners?kind=supplier', icon: 'truck', label: 'nav.suppliers', module: 'purchase' },
			{ href: '/journals', icon: 'notebook-pen', label: 'nav.journals', module: 'journal' },
			{ href: '/opening', icon: 'flag', label: 'nav.opening', module: 'journal' },
			{ href: '/banking', icon: 'wallet', label: 'nav.bank', module: 'banking' },
			{ href: '/banking/accounts', icon: 'landmark', label: 'nav.bankAccounts', module: 'banking' },
			{ href: '/equity', icon: 'gem', label: 'nav.equity', module: 'journal' },
			{ href: '/financing', icon: 'hand-coins', label: 'nav.financing', module: 'journal' },
			{ href: '/group', icon: 'network', label: 'nav.group', module: 'reports' },
			{ href: '/settings/periods', icon: 'calendar-range', label: 'nav.periods', module: 'journal' }
		]
	},
	{
		icon: 'receipt',
		label: 'nav.sales',
		items: [
			{ href: '/sales/quotes', icon: 'file-text', label: 'nav.salesQuotes', module: 'sales' },
			{ href: '/sales/invoices', icon: 'receipt', label: 'nav.salesInvoices', module: 'sales' },
			{ href: '/sales/receipts', icon: 'arrow-down-left', label: 'nav.salesReceipts', module: 'sales' },
			{ href: '/tax/out', icon: 'file-output', label: 'nav.taxOut', module: 'sales' },
			{ href: '/sales/settings', icon: 'sliders-horizontal', label: 'nav.salesSettings', module: 'sales' }
		]
	},
	{
		icon: 'shopping-cart',
		label: 'nav.purchase',
		items: [
			{ href: '/purchase/orders', icon: 'shopping-bag', label: 'nav.purchaseOrders', module: 'purchase' },
			{ href: '/purchase/bills', icon: 'receipt-text', label: 'nav.purchaseBills', module: 'purchase' },
			{ href: '/purchase/payments', icon: 'arrow-up-right', label: 'nav.purchasePayments', module: 'purchase' },
			{ href: '/purchase/expenses', icon: 'credit-card', label: 'nav.purchaseExpenses', module: 'purchase' },
			{ href: '/tax/in', icon: 'file-input', label: 'nav.taxIn', module: 'purchase' },
			{ href: '/tax/withholding', icon: 'scissors', label: 'nav.withholding', module: 'purchase' },
			{ href: '/payroll', icon: 'id-card', label: 'nav.payroll', module: 'purchase' },
			{ href: '/purchase/assets', icon: 'monitor', label: 'nav.assets', module: 'purchase' },
			{ href: '/purchase/prepayments', icon: 'hourglass', label: 'nav.prepayments', module: 'purchase' },
			{ href: '/purchase/assets/fiscal', icon: 'calculator', label: 'nav.assetsFiscal', module: 'purchase' },
			{ href: '/tax/spt', icon: 'file-spreadsheet', label: 'nav.spt', module: 'sales' },
			{ href: '/tax/coretax', icon: 'cloud-upload', label: 'nav.coretax', module: 'sales' },
			{ href: '/tax/calendar', icon: 'calendar-days', label: 'nav.calendar', module: 'sales' },
			{ href: '/purchase/settings', icon: 'sliders-horizontal', label: 'nav.purchaseSettings', module: 'purchase' }
		]
	},
	{
		icon: 'package',
		label: 'nav.inventory',
		items: [
			{ href: '/inventory/warehouses', icon: 'warehouse', label: 'nav.warehouses', module: 'company' },
			{ href: '/inventory/docs', icon: 'arrow-left-right', label: 'nav.stockDocs', module: 'purchase' },
			{ href: '/inventory/consignment', icon: 'handshake', label: 'nav.consignment', module: 'purchase' },
			{ href: '/inventory/settings', icon: 'sliders-horizontal', label: 'nav.inventorySettings', module: 'settings' },
			{ href: '/reports/stock-card', icon: 'clipboard-list', label: 'inv.stockCard', module: 'reports' },
			{ href: '/reports/inventory-value', icon: 'tags', label: 'inv.valueReport', module: 'reports' }
		]
	},
	{
		icon: 'chart-column',
		label: 'nav.reports',
		items: [
			{ href: '/reports/journal', icon: 'book-text', label: 'rpt.journal', module: 'reports' },
			{ href: '/reports/trial-balance', icon: 'scale', label: 'rpt.trial', module: 'reports' },
			{ href: '/reports/income', icon: 'trending-up', label: 'rpt.income', module: 'reports' },
			{ href: '/reports/balance-sheet', icon: 'chart-pie', label: 'rpt.bs', module: 'reports' },
			{ href: '/reports/cash-flow', icon: 'activity', label: 'rpt.cashflow', module: 'reports' },
			{ href: '/reports/ledger', icon: 'book-open', label: 'rpt.ledger', module: 'reports' },
			{ href: '/reports/receivables', icon: 'arrow-down-left', label: 'rpt.receivables', module: 'reports' },
			{ href: '/reports/payables', icon: 'arrow-up-right', label: 'rpt.payables', module: 'reports' },
			{ href: '/reports/reconciliation', icon: 'git-compare-arrows', label: 'nav.recon', module: 'reports' },
			{ href: '/reports/tax-recap', icon: 'percent', label: 'nav.taxRecap', module: 'reports' },
			{ href: '/reports/fx', icon: 'coins', label: 'fx.balancesTitle', module: 'reports' },
			{ href: '/reports/budget', icon: 'target', label: 'nav.budget', module: 'reports' },
			{ href: '/reports/equity-changes', icon: 'chart-line', label: 'nav.equityChanges', module: 'reports' },
			{ href: '/reports/custom', icon: 'layout-template', label: 'nav.customReports', module: 'reports' }
		]
	},
	{ icon: 'building-2', label: 'nav.operator', items: [{ href: '/operator', icon: 'building-2', label: 'nav.operator', operator: true }] },
	{
		icon: 'settings',
		label: 'nav.settings',
		items: [
			{ href: '/settings/tax', icon: 'badge-percent', label: 'nav.tax', module: 'settings' },
			{ href: '/settings/currency', icon: 'currency', label: 'nav.currency', module: 'settings' },
			{ href: '/settings/cost-centers', icon: 'split', label: 'nav.costCenters', module: 'coa' },
			{ href: '/settings/numbering', icon: 'hash', label: 'nav.numbering', module: 'settings' },
			{ href: '/settings/billing', icon: 'wallet-cards', label: 'nav.billing', module: 'settings' },
			{ href: '/settings/api', icon: 'key-round', label: 'nav.api', module: 'settings' },
			{ href: '/settings/members', icon: 'user-cog', label: 'nav.members', module: 'members' },
			{ href: '/settings/activity', icon: 'history', label: 'nav.activity', module: 'audit' }
		]
	}
];
