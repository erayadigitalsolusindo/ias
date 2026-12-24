// Referensi API. Kontrak (parameter, badan, respons, izin, galat) dibaca dari kode backend ke apidocs.gen.json lewat
// `go run ./cmd/apidocs` di source/backend; penjelasannya di apidocs.text.ts. Berkas ini menggabungkan keduanya + contoh JSON.
import gen from './apidocs.gen.json';
import { FIELDS } from './apidocs.text.ts';

export type Field = { name: string; type: string; opt?: boolean; note?: string };
export type Auth = 'key' | 'bearer' | 'operator' | 'public';
export type Response = { status: number; type?: string; fields?: Field[] };
export type Endpoint = {
	method: string; path: string; auth: Auth; scope?: string; perms?: string[]; query?: Field[]; body?: string; fields?: Field[];
	responses: Response[]; errors?: { status: number; code: string }[];
};
export const ENDPOINTS = gen.endpoints as Endpoint[];
/** Yang tampil di halaman: endpoint khusus server Eraya HR hanya bila instalasi ini memakai HR. */
export const endpointsFor = (hr: boolean) => (hr ? ENDPOINTS : ENDPOINTS.filter((e) => !e.path.startsWith('/api/v1/hr/')));
/** Penjelasan tanpa kalimat yang menyebut Eraya HR, untuk IAS yang dipakai sendiri. */
export const withoutHr = (s: string) => s.split(/(?<=\.) /).filter((x) => !x.includes('Eraya HR')).join(' ');
export const TYPES = gen.types as Record<string, Field[]>;
export const keyOf = (e: { method: string; path: string }) => `${e.method} ${e.path}`;

/** Nama tipe di balik "{Nama}", "{Nama}[]", atau "map:{Nama}". */
export const typeName = (t: string) => /\{([^}]+)\}/.exec(t)?.[1];

// Isian badan yang wajib. Kunci = nama tipe, atau "METODE /path" untuk badan tanpa tipe bernama.
export const REQUIRED: Record<string, string> = {
	APICompanyInput: 'issuer owner company', APIOwner: 'sub email', APIMemberInput: 'issuer email role', APILogoutInput: 'issuer', APIPermissionsInput: 'permissions',
	JournalInput: 'date lines', Line: 'account_id', ExtJournalInput: 'source ref date lines', ExtJournalUpdate: 'date lines', ExtLine: 'account_code', TemplateInput: 'name lines', TplLine: 'account_id side',
	InvoiceInput: 'customer_id date lines', SalesLineIn: 'description qty price', ReceiptInput: 'kind date cash_account_id amount', AllocInput: 'invoice_id amount', QuoteInput: 'customer_id date lines',
	OrderInput: 'supplier_id date lines', BillInput: 'supplier_id date lines', PaymentInput: 'kind date cash_account_id amount', ExpenseInput: 'date expense_account_id cash_account_id amount',
	PartnerInput: 'kind code name', AccountInput: 'code name class', CostCenterInput: 'code name kind', ImportInput: 'type content',
	AssetInput: 'name acquired_on cost life_months method', AssetSettings: 'asset_account_id accum_account_id depr_expense_account_id gain_loss_account_id', DisposeInput: 'date', FiscalGroupRow: 'code life_years',
	AccessInput: 'email level', SupportInput: 'company_id reason', PrepaymentInput: 'name start_on months amount prepaid_account_id expense_account_id', BankEntryInput: 'date amount cash_account_id account_id', TransferInput: 'date amount from_account_id to_account_id',
	ReconInput: 'account_id as_of statement_balance', OpeningCashInput: 'date amount', SubscribeInput: 'plan_id months', CompanyInput: 'name', KeyInput: 'name scopes', EndpointInput: 'url events',
	SalesSettings: 'ar_account_id revenue_account_id', PurchaseSettings: 'ap_account_id expense_account_id', InventorySettings: 'valuation', PayrollSettings: 'salary_account_id pph21_account_id cash_account_id',
	TERInput: 'category min rate', PayrollLineInput: 'employee_id gross', EmployeeInput: 'code name ptkp_status', HonorariumInput: 'date kind recipient gross', PPh26Input: 'date recipient gross', A1Input: 'year issue_date signer_name',
	PlanInput: 'key name price period_months', ItemUnit: 'unit_id factor', BOMLine: 'component_id qty', ItemInput: 'code name kind', UnitInput: 'code name', WarehouseInput: 'code name',
	StockDocInput: 'date warehouse_id lines', StockLineIn: 'item_id qty', SettlementInput: 'date partner_id cash_account_id amount', ShareholderInput: 'name', EquityEntryInput: 'kind shareholder_id date amount cash_account_id',
	LoanInput: 'kind lender principal rate_bp term_months start_date schedule cash_account_id', MapInput: 'company_id account_id', 'group.AccountInput': 'code name class', Perm2: 'module action', BudgetRowIn: 'account_id months',
	ReportConfig: 'from to group_by', TaxOutInput: 'sales_invoice_id date buyer_name', TaxInInput: 'purchase_bill_id nsfp', DepositInput: 'tax_kind period amount billing_code ntpn paid_date',
	WithholdingInInput: 'number kind date dpp pph_amount', TaxSerialsInput: 'year numbers', CoretaxRow: 'number status', StatementFormat: 'delimiter date_format date_col desc_col',
	'POST /api/auth/register': 'email name password', 'POST /api/auth/verify-email': 'token', 'POST /api/auth/login': 'email password', 'POST /api/auth/forgot-password': 'email', 'POST /api/auth/reset-password': 'token password',
	'POST /api/session/company': 'company_id', 'DELETE /api/company': 'confirm_name', 'POST /api/company/clear/{module}': 'confirm_name', 'POST /api/accounts/templates': 'name', 'POST /api/invitations/accept': 'token', 'PATCH /api/me': 'name', 'PUT /api/me/avatar': 'image', 'POST /api/me/password': 'old new', 'DELETE /api/me/password': 'password', 'POST /api/me/mfa/enable': 'code', 'POST /api/me/mfa/disable': 'password code',
	'POST /api/company/invitations': 'email role_id', 'PATCH /api/company/members/{id}': 'role_id', 'PUT /api/company/members/{id}/platforms': 'platforms', 'PUT /api/company/roles/{id}/permissions': 'permissions', 'POST /api/accounts/template': 'template',
	'POST /api/journals/{id}/reverse': 'date', 'POST /api/journals/post-bulk': 'ids', 'POST /api/periods/{id}/reopen': 'reason', 'POST /api/periods/{id}/review': 'step', 'POST /api/financing/loans/{id}/pay': 'date cash_account_id',
	'POST /api/sales/quotes/{id}/status': 'status', 'POST /api/sales/quotes/{id}/invoice': 'date', 'POST /api/sales/receipts/{id}/apply': 'invoice_id amount date', 'POST /api/purchase/orders/{id}/status': 'status',
	'POST /api/purchase/orders/{id}/bill': 'date', 'POST /api/purchase/payments/{id}/apply': 'bill_id amount date', 'POST /api/item-categories': 'name', 'PUT /api/item-categories/{id}': 'name', 'PUT /api/items/{id}/units': 'units',
	'PUT /api/items/{id}/bom': 'lines', 'POST /api/assets/depreciation': 'through', 'POST /api/assets/fiscal-groups/import': 'source rows', 'POST /api/prepayments/amortization': 'through', 'POST /api/payroll/runs': 'period lines',
	'POST /api/payroll/ter/import': 'rows', 'POST /api/tax/out/{id}/issue': 'serial_id', 'POST /api/tax/out/{id}/replace': 'date', 'POST /api/tax/returns': 'sales_invoice_id', 'POST /api/tax/coretax/import': 'kind rows',
	'POST /api/tax/withholding/slips': 'purchase_payment_id', 'POST /api/tax/withholding/slips/generate': 'period', 'POST /api/tax/withholding/deposits/{id}/slips': 'slip_ids', 'PUT /api/fx/currencies/{code}': 'active',
	'POST /api/fx/rates': 'currency date rate', 'POST /api/fx/rates/import': 'content', 'POST /api/fx/revalue': 'date', 'PUT /api/budgets': 'year rows', 'POST /api/reports/saved': 'name config', 'PUT /api/settings/numbering': 'doc_type prefix',
	'PUT /api/settings/journal-prefix': 'prefix', 'POST /api/operator/companies/{id}/suspend': 'reason', 'POST /api/operator/tax/{table}/{id}/verification': 'verification', 'POST /api/operator/fx/tax/import': 'content'
};

// Wajib karena endpoint-nya, bukan karena tipenya (satu tipe dipakai beberapa endpoint).
const EXTRA: Record<string, Record<string, string>> = {
	'POST /api/sales/credit-notes': { ref_invoice_id: '<uuid>' },
	'POST /api/purchase/debit-notes': { ref_bill_id: '<uuid>' },
	'POST /api/stock/adjustments': { offset_account_id: '<uuid>' },
	'POST /api/stock/opnames': { offset_account_id: '<uuid>' },
	'POST /api/stock/transfers': { to_warehouse_id: '<uuid>' },
	'POST /api/stock/consign-in': { partner_id: '<uuid>' },
	'POST /api/stock/consign-return': { partner_id: '<uuid>' },
	'POST /api/stock/owner-receipts': { partner_id: '<uuid>', offset_account_id: '<uuid>', treatment: 'debt' }
};

// Parameter query yang boleh kosong; selain ini wajib.
export const OPTIONAL_QUERY: Record<string, string> = {
	'GET /api/assets': 'status', 'GET /api/assets/schedule': 'asset', 'GET /api/company/activity': 'q user action entity limit before from to', 'GET /api/equity/ledger': 'as_of',
	'GET /api/fx/balances': 'as_of rates', 'GET /api/fx/rate': 'date', 'GET /api/fx/rates': 'from to', 'GET /api/fx/tax-rates': 'weeks currency', 'GET /api/group/reports': 'companies', 'GET /api/group/reports/owners': 'companies',
	'GET /api/journals': 'limit status q from to cursor', 'GET /api/periods/{id}/docs': 'draft limit cursor q', 'GET /api/banking/reconcile': 'from', 'GET /api/v1/journals': 'limit status q from to cursor', 'GET /api/partners': 'kind id active limit cursor q', 'GET /api/v1/partners': 'kind id active limit cursor q', 'GET /api/payroll/ter': 'category',
	'GET /api/purchase/bills': 'supplier_id kind limit cursor q only', 'GET /api/v1/purchase/bills': 'supplier_id kind limit cursor q only', 'GET /api/sales/invoices': 'customer_id kind limit cursor q only', 'GET /api/v1/invoices': 'customer_id kind limit cursor q only', 'GET /api/stock/docs': 'kind limit cursor q',
	'GET /api/reports/consignment': 'as_of', 'GET /api/reports/subledger-recon': 'as_of', 'GET /api/reports/inventory-value': 'as_of group_by', 'GET /api/reports/journal': 'cursor', 'GET /api/reports/ledger': 'cursor',
	'GET /api/reports/saved/{id}/run': 'from to', 'GET /api/reports/stock-card': 'warehouse_id scope limit cursor', 'GET /api/tax/out': 'status limit cursor q', 'GET /api/tax/serials': 'year limit cursor q status', 'GET /api/tax/withholding/slips': 'period limit cursor q',
	'GET /api/tax/withholding/payments': 'period limit cursor q', 'GET /api/tax/withholding/deposits': 'period limit cursor q', 'GET /api/tax/withholding/in': 'period limit cursor q', 'GET /auth/eraya/start': 'link metode', 'GET /auth/eraya/callback': 'error',
	'GET /api/sales/quotes': 'limit cursor q', 'GET /api/sales/receipts': 'limit cursor q', 'GET /api/purchase/orders': 'limit cursor q', 'GET /api/purchase/payments': 'limit cursor q', 'GET /api/purchase/expenses': 'limit cursor q',
	'GET /api/stock/consign-payments': 'limit cursor q', 'GET /api/tax/in': 'limit cursor q', 'GET /api/tax/returns': 'limit cursor q', 'GET /api/v1/receipts': 'limit cursor q', 'GET /api/v1/quotes': 'limit cursor q',
	'GET /api/v1/purchase/orders': 'limit cursor q',
	'GET /api/items': 'id active track limit cursor q', 'GET /api/v1/items': 'id active track limit cursor q'
};

const has = (list: string | undefined, name: string) => (list ?? '').split(' ').includes(name);
export const isRequired = (owner: string, f: Field, endpoint = '') => has(REQUIRED[owner], f.name) || f.name in (EXTRA[endpoint] ?? {});
export const queryRequired = (e: Endpoint, f: Field) => !has(OPTIONAL_QUERY[keyOf(e)], f.name);

/** Pemilik isian badan: nama tipe, atau "METODE /path" untuk badan tanpa tipe. */
export const bodyOwner = (e: Endpoint) => (e.body && typeName(e.body)) || keyOf(e);
export const bodyFields = (e: Endpoint) => (e.body ? TYPES[typeName(e.body)!] : e.fields);

export function fieldText(owner: string, f: Field, lang: 0 | 1, endpoint = ''): string {
	const t = FIELDS[`${endpoint}#${f.name}`] ?? FIELDS[`${owner}.${f.name}`];
	// Komentar di kode Go (bahasa Indonesia) lebih khusus daripada arti umum nama isian.
	return t?.[lang] ?? (lang === 0 ? f.note : undefined) ?? FIELDS[f.name]?.[lang] ?? f.note ?? '';
}

// ---- Contoh JSON ----
const U = '<uuid>', M = '1500000.00';
const SAMPLE: Record<string, unknown> = {
	'PartnerInput.kind': 'customer', 'PartnerInput.code': 'C-001', 'PartnerInput.name': 'PT Contoh',
	'ReceiptInput.kind': 'payment', 'ReceiptInput.customer_id': U, 'ReceiptInput.allocations': [{ invoice_id: U, amount: M }],
	'PaymentInput.kind': 'payment', 'PaymentInput.supplier_id': U, 'PaymentInput.allocations': [{ invoice_id: U, amount: M }],
	'JournalInput.lines': [{ account_id: U, debit: M, memo: 'Kas' }, { account_id: U, credit: M, memo: 'Penjualan' }],
	'ExtJournalInput.source': 'pos', 'ExtJournalInput.ref': 'INV-001',
	'ExtJournalInput.lines': [{ account_code: '1101', debit: M, memo: 'Kas' }, { account_code: '4101', credit: M, memo: 'Penjualan' }],
	'ExtJournalUpdate.lines': [{ account_code: '1101', debit: M, memo: 'Kas' }, { account_code: '4101', credit: M, memo: 'Penjualan' }],
	'CostCenterInput.kind': 'cost', 'ImportInput.type': 'customers', 'ImportInput.content': 'code;name;npwp;email;phone;address\r\nC-001;Toko Sinar Jaya;;;;',
	'ItemInput.kind': 'goods', 'TplLine.side': 'debit', 'LoanInput.kind': 'bank', 'LoanInput.schedule': 'annuity', 'LoanInput.rate_bp': 1200, 'LoanInput.term_months': 12,
	'EquityEntryInput.kind': 'capital', 'HonorariumInput.kind': 'bukan_pegawai', 'WithholdingInInput.kind': 'bppu', 'WithholdingInInput.pph_amount': '30000.00',
	'AssetInput.method': 'straight_line', 'AssetInput.life_months': 48, 'AssetInput.acquired_on': '2026-01-31', 'PrepaymentInput.start_on': '2026-01-01', 'PrepaymentInput.months': 12,
	'ReportConfig.group_by': 'account', 'ReportConfig.from': '2026-01-01', 'InventorySettings.valuation': 'average', 'EmployeeInput.ptkp_status': 'TK/0',
	'TERInput.category': 'A', 'TERInput.min': '0.00', 'TERInput.rate': '0', 'TaxOutInput.buyer_npwp': '<16 digit>', 'TaxInInput.nsfp': '<17 digit>', 'TaxSerialsInput.numbers': ['<17 digit>'],
	'DepositInput.tax_kind': 'pph23', 'DepositInput.billing_code': '<15 digit>', 'DepositInput.ntpn': '<16 karakter>', 'CoretaxRow.status': 'accepted',
	'StatementFormat.delimiter': ';', 'StatementFormat.date_format': 'iso', 'KeyInput.scopes': ['journal:write'], 'EndpointInput.url': 'https://contoh.id/webhook', 'EndpointInput.events': ['journal.posted'],
	'Perm2.module': 'sales.invoices', 'Perm2.action': 'view', 'BudgetRowIn.months': Array(12).fill('1000000.00'), 'PlanInput.key': 'starter',
	'POST /api/accounts/template.template': 'jasa', 'POST /api/sales/quotes/{id}/status.status': 'sent', 'POST /api/purchase/orders/{id}/status.status': 'sent', 'POST /api/tax/coretax/import.kind': 'faktur',
	'POST /api/operator/tax/{table}/{id}/verification.verification': 'verified', 'POST /api/fx/rates.rate': '16250', 'POST /api/fx/rates/import.content': '2026-01-31;USD;16250',
	'POST /api/operator/fx/tax/import.content': 'USD;16250,00', 'PUT /api/settings/numbering.doc_type': 'sales_invoice', 'PUT /api/settings/journal-prefix.prefix': 'JU', 'POST /api/me/mfa/enable.code': '123456', 'POST /api/me/mfa/disable.code': '123456',
	class: 'asset', name: 'Contoh', description: 'Jasa konsultasi', code: 'K-001', email: 'nama@contoh.id', password: '<kata sandi>', old: '<kata sandi lama>', new: '<kata sandi baru>', token: '<token>', image: '<JPEG base64>', avatar: '<JPEG base64>',
	currency: 'IDR', year: 2026, reason: 'Koreksi', lender: 'Bank Contoh', recipient: 'Budi', signer_name: 'Siti', source: 'PMK 72/2023', prefix: 'INV'
};
const BY_TYPE: Record<string, unknown> = { uuid: U, money: M, integer: 1, number: 1, boolean: true, date: '2026-01-31', month: '2026-01', datetime: '2026-01-31T09:00:00Z', object: {}, any: null, string: '…' };

/** full = semua isian (respons); selain itu hanya yang wajib (badan permintaan minimal). */
function sample(owner: string, f: Field, full: boolean, depth: number): unknown {
	const s = SAMPLE[`${owner}.${f.name}`] ?? (f.type === 'string' || f.type === 'integer' ? SAMPLE[f.name] : undefined);
	if (s !== undefined) return s;
	if (f.type.endsWith('[]')) return depth > 3 ? [] : [sample(owner, { name: f.name, type: f.type.slice(0, -2) }, full, depth)];
	if (f.type.startsWith('map:')) return { '…': sample('', { name: '', type: f.type.slice(4) }, full, depth) };
	const t = typeName(f.type);
	if (t) return depth > 3 ? {} : sampleFields(t, TYPES[t], full, depth + 1);
	return BY_TYPE[f.type];
}
const sampleFields = (owner: string, fields: Field[], full: boolean, depth = 0) =>
	Object.fromEntries(fields.filter((f) => full || isRequired(owner, f) || `${owner}.${f.name}` in SAMPLE).map((f) => [f.name, sample(owner, f, full, depth)]));

export function bodySample(e: Endpoint): string {
	const f = bodyFields(e);
	return f ? JSON.stringify({ ...sampleFields(bodyOwner(e), f, false), ...EXTRA[keyOf(e)] }) : '';
}
export function responseSample(r: Response): string {
	if (!r.type && !r.fields) return '';
	return JSON.stringify(r.fields ? sampleFields('', r.fields, true) : sample('', { name: '', type: r.type! }, true, 0), null, 2);
}
/** Path siap pakai: parameter path diisi contoh, parameter query wajib ditambahkan. */
export function uriSample(e: Endpoint): string {
	const p: Record<string, string> = { year: '2026', period: '2026-01', code: 'USD', source: 'pos', ref: 'INV-001', table: 'rules' };
	const q: Record<string, string> = { from: '2026-01-01', to: '2026-01-31', as_of: '2026-01-31', year: '2026', period: '2026-01', currency: 'USD', through: '12', type: 'customers', kind: 'faktur' };
	const need = (e.query ?? []).filter((f) => queryRequired(e, f)).map((f) => `${f.name}=${q[f.name] ?? `<${f.type}>`}`);
	return e.path.replace(/\{(\w+)\}/g, (_, n) => p[n] ?? U) + (need.length ? `?${need.join('&')}` : '');
}
