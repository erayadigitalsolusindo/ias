// Data contoh lengkap untuk satu perusahaan (plus cabang untuk laporan grup), dibuat lewat API
// supaya jurnal, stok, dan pajaknya mengikuti aturan aplikasi.
//
//   SEED_EMAIL=... SEED_PASSWORD=... bun scripts/seed-demo.mjs
//
// Aman diulang: berhenti bila perusahaan contoh sudah ada. Data perusahaan lain tidak disentuh.
//
// Perusahaan yang SUDAH ADA (boleh server https): SEED_API=https://... SEED_COMPANY='<nama>'. Tanpa SEED_CONFIRM=ya hanya memeriksa.
// Ditolak bila perusahaan itu sudah berisi data. Yang berdampak ke luar perusahaan dilewati: kurs (tabel bersama semua
// tenant), undangan email, tagihan paket, cabang baru. Periode dibiarkan terbuka supaya bisa dibersihkan lewat Danger Zone.
const BASE = process.env.SEED_API ?? 'http://localhost:8083', TARGET = process.env.SEED_COMPANY?.trim();
const LOCAL = ['localhost', '127.0.0.1', '[::1]'].includes(new URL(BASE).hostname);
if (!LOCAL && !(TARGET && BASE.startsWith('https://'))) throw new Error('Selain localhost wajib https dan SEED_COMPANY.');
const { SEED_EMAIL: email, SEED_PASSWORD: password } = process.env;
if (!email || !password) throw new Error('Isi SEED_EMAIL dan SEED_PASSWORD.');

const NAME = 'PT Nusantara Niaga Sejahtera', BRANCH = 'PT Nusantara Niaga Cabang Bandung', Y = 2026, LAST = 12, TODAY = `${Y}-12-15`;
let token = '';
const problems = [];

async function call(method, path, body) {
	const r = await fetch(BASE + path, { method, headers: { 'Content-Type': 'application/json', ...(token && { Authorization: `Bearer ${token}` }) }, body: body && JSON.stringify(body) });
	const text = await r.text();
	let j = {};
	try { j = text ? JSON.parse(text) : {}; } catch { /* bukan JSON: teksnya dipakai di pesan galat */ }
	if (!r.ok) throw new Error(`${method} ${path} → ${r.status} ${j.error ?? text}`);
	return j;
}
// Satu langkah gagal tidak menghentikan sisanya; semua kegagalan dilaporkan di akhir.
async function attempt(method, path, body) {
	try { return await call(method, path, body); } catch (e) { problems.push(`${e.message}  ${JSON.stringify(body ?? {}).slice(0, 220)}`); return null; }
}
const post = (p, b) => attempt('POST', p, b), put = (p, b) => attempt('PUT', p, b), get = (p) => call('GET', p);

// Acak berbenih tetap: hasilnya sama setiap kali dijalankan.
let s = 20261215;
const rnd = () => (s = (s * 16807) % 2147483647) / 2147483647;
const int = (a, b) => a + Math.floor(rnd() * (b - a + 1));
const pick = (l) => l[int(0, l.length - 1)];
const pad = (n, w = 2) => String(n).padStart(w, '0');
const day = (m, d) => { const x = `${Y}-${pad(m)}-${pad(d)}`; return x > TODAY ? TODAY : x; };
const addDays = (d, n) => { const x = new Date(`${d}T00:00:00Z`); x.setUTCDate(x.getUTCDate() + n); return x.toISOString().slice(0, 10); };
const rp = (n) => String(Math.round(n));

async function login() {
	const r = await call('POST', '/api/auth/login', { email, password });
	if (!r.access_token) throw new Error('Login gagal (akun memakai MFA?).');
	token = r.access_token;
}

async function makeCompany(body) {
	try {
		token = (await call('POST', '/api/companies', body)).access_token;
	} catch (e) {
		if (!/PLAN_LIMIT/.test(e.message)) throw e;
		// Batas paket uji coba: naik ke paket Konsultan lewat penyedia pembayaran sandbox.
		const { plans } = await get('/api/billing');
		const inv = await call('POST', '/api/billing/subscribe', { plan_id: plans.find((p) => p.key === 'konsultan').id, months: 12 });
		await call('POST', `/api/billing/invoices/${inv.id}/pay`);
		await call('POST', `/api/billing/invoices/${inv.id}/simulate-paid`);
		token = (await call('POST', '/api/companies', body)).access_token;
	}
}

// Akun templat dagang yang dipakai skrip ini; digit pertama menentukan golongannya.
const BASE_CODES = '1101 1201 1301 1401 1402 1403 1413 1501 1502 1503 2101 2201 2301 2302 3101 3103 4101 4102 4201 5101 5102 5105 5201 5202 5203 5204 5205 5206 5207 5301'.split(' ');
const CLASS = { 1: 'asset', 2: 'liability', 3: 'equity', 4: 'revenue', 5: 'expense' };

const EXTRA = [
	['1103', 'Bank BCA', 'asset', '1100', { is_cash_bank: true }], ['1104', 'Bank Mandiri', 'asset', '1100', { is_cash_bank: true }],
	['1105', 'Bank BCA USD', 'asset', '1100', { is_cash_bank: true, currency: 'USD' }],
	['1404', 'Kendaraan', 'asset', '1400'], ['1414', 'Akumulasi Penyusutan Kendaraan', 'asset', '1400', { is_contra: true }],
	['2203', 'Utang PPh 21', 'liability', '2200'], ['2204', 'Utang PPh 23 & 4(2)', 'liability', '2200'], ['2305', 'Utang Konsinyasi', 'liability', '2300'],
	['4203', 'Laba Selisih Kurs', 'revenue', '4200'], ['4204', 'Laba Penjualan Aset', 'revenue', '4200'],
	['5208', 'Beban Transportasi & Pengiriman', 'expense', '5200'], ['5209', 'Beban Jasa Profesional', 'expense', '5200'], ['5303', 'Rugi Selisih Kurs', 'expense', '5300']
];

// Pindah ke perusahaan yang sudah ada dan pastikan masih kosong. Mengembalikan null bila belum dikonfirmasi.
async function useCompany(companies, extra) {
	const hit = companies.filter((c) => c.name.toLowerCase().includes(TARGET.toLowerCase()));
	if (hit.length !== 1) throw new Error(`"${TARGET}" cocok dengan ${hit.length} perusahaan. Yang ada: ${companies.map((c) => c.name).join(', ')}`);
	const co = hit[0];
	token = (await call('POST', '/api/session/company', { company_id: co.id })).access_token;
	const stop = [];
	if (co.role !== 'owner') stop.push('akun ini bukan pemilik');
	if (!co.npwp || !co.is_pkp) stop.push('NPWP dan status PKP belum diisi (laporan pajak akan kosong)');
	if (co.fiscal_year_start_month !== 1) stop.push('tahun buku tidak mulai Januari');
	const rows = (r) => (Array.isArray(r) ? r : Object.values(r ?? {}).find(Array.isArray)) ?? [];
	for (const p of ['journals', 'partners', 'items', 'assets', 'warehouses', 'payroll/employees', 'sales/quotes', 'purchase/orders', 'financing/loans', 'cost-centers', 'units', 'item-categories']) {
		const n = rows(await get(`/api/${p}`)).length;
		if (n) stop.push(`/api/${p} sudah berisi ${n}+ baris`);
	}
	const accounts = (await get('/api/accounts')).accounts;
	if (accounts.length) for (const code of [...BASE_CODES, ...extra.map((e) => e[0])]) {
		const a = accounts.find((x) => x.code === code);
		if (!a) { if (BASE_CODES.includes(code)) stop.push(`akun ${code} tidak ada di COA`); }
		else if (a.is_group || a.class !== CLASS[code[0]]) stop.push(`akun ${code} ${a.name} bukan akun ${CLASS[code[0]]} biasa`);
		else console.log(`  ${code} ${a.name}`);
	}
	console.log(`Perusahaan: ${co.name} (${accounts.length ? 'COA yang ada, periksa nama akun di atas' : 'COA kosong, diisi templat dagang'})`);
	if (stop.length) throw new Error(`Tidak ada yang ditulis:\n - ${stop.join('\n - ')}`);
	if (process.env.SEED_CONFIRM !== 'ya') { console.log('Pemeriksaan lolos, belum ada yang ditulis. Isi SEED_CONFIRM=ya untuk mengisi.'); return null; }
	return co;
}

// Akun per kode, dengan pembuatan akun tambahan.
async function chart(extra) {
	let list = (await get('/api/accounts')).accounts;
	if (!list.length) { await post('/api/accounts/template', { template: 'dagang' }); list = (await get('/api/accounts')).accounts; }
	const parent = (code) => list.find((a) => a.code === code)?.id;
	for (const [code, name, cls, up, more] of extra) if (!parent(code)) await post('/api/accounts', { code, name, class: cls, parent_id: parent(up), ...more });
	list = (await get('/api/accounts')).accounts;
	return (code) => { const a = list.find((x) => x.code === code); if (!a) throw new Error(`Akun ${code} tidak ada`); return a.id; };
}

async function postDrafts() {
	for (;;) {
		const ids = (await get('/api/journals?status=draft&limit=100')).journals.map((j) => j.id);
		if (!ids.length) return;
		const failed = ((await post('/api/journals/post-bulk', { ids }))?.results ?? [{ error: 'gagal' }]).filter((x) => x.error);
		for (const x of failed) problems.push(`posting jurnal: ${x.error}`);
		if (failed.length) return;
	}
}

async function groupAccounts() {
	const gl = (await get('/api/accounts')).accounts.filter((a) => !a.is_group);
	for (const a of gl) await post('/api/group/accounts', { code: a.code, name: a.name, class: a.class, pl_section: a.pl_section ?? '' });
	return gl;
}

// Laporan grup: hanya akun perusahaan ini yang dipetakan (auto-map menyentuh semua perusahaan seorganisasi).
async function finishTarget(co) {
	const accounts = (await get('/api/group/accounts')).accounts ?? [];
	if (accounts.length) console.log('Akun grup sudah ada: pemetaan laporan grup dilewati.');
	else {
		const gl = await groupAccounts(), by = Object.fromEntries((await get('/api/group/accounts')).accounts.map((a) => [a.code, a.id]));
		for (const a of gl) await put('/api/group/map', { company_id: co.id, account_id: a.id, group_account_id: by[a.code] });
	}
	console.log(`\nSelesai: "${co.name}".`);
}

async function main() {
	await login();
	const { companies } = await get('/api/companies');
	const target = TARGET ? await useCompany(companies, EXTRA) : null;
	if (TARGET && !target) return;
	if (!target && companies.some((c) => c.name === NAME)) { console.log(`"${NAME}" sudah ada. Tidak ada yang diubah.`); return; }

	console.log('Perusahaan, akun, dan pengaturan…');
	if (!target) await makeCompany({ name: NAME, npwp: '0012345678901000', is_pkp: true, fiscal_year_start_month: 1, company_type: 'single', group_company_name: '' });
	const A = await chart(EXTRA);
	const bca = A('1103'), mandiri = A('1104'), kas = A('1101'), usd = A('1105');
	if (!target) await put('/api/tax/profile', { nitku: '0012345678901000000000', tax_address: 'Jl. Gatot Subroto Kav. 21, Jakarta Selatan', pkp_since: '2020-01-02' });
	await put('/api/sales/settings', { ar_account_id: A('1201'), revenue_account_id: A('4102'), tax_account_id: A('2201'), advance_account_id: A('2302'), term_days: 30 });
	await put('/api/purchase/settings', { ap_account_id: A('2101'), expense_account_id: A('5102'), tax_account_id: A('1503'), advance_account_id: A('1502'), cash_account_id: bca, pph_account_id: A('2204'), term_days: 30 });
	await put('/api/inventory/settings', { valuation: 'average', allow_negative: false, consign_account_id: A('2305') });
	await put('/api/assets/settings', { asset_account_id: A('1403'), accum_account_id: A('1413'), depr_expense_account_id: A('5205'), gain_loss_account_id: A('4204') });
	await put('/api/payroll/settings', { salary_account_id: A('5201'), pph21_account_id: A('2203'), cash_account_id: bca });
	for (const [c, bank, no] of [[bca, 'Bank Central Asia', '0351234567'], [mandiri, 'Bank Mandiri', '1270009876543'], [usd, 'Bank Central Asia', '0359876543']])
		await put(`/api/bank-accounts/${c}`, { bank_name: bank, account_number: no, account_name: target?.name ?? NAME });

	// Kurs contoh (angka karangan, bukan kurs resmi).
	const rate = (m) => 16100 + m * 35;
	await put('/api/fx/currencies/USD', { active: true });
	await put('/api/fx/settings', { gain_account_id: A('4203'), loss_account_id: A('5303'), auto_fetch: target ? (await get('/api/fx/settings')).auto_fetch : false });
	if (!target) for (let m = 1; m <= LAST; m++) for (const d of [1, 10, 15, 20, 28]) if (`${Y}-${pad(m)}-${pad(d)}` <= TODAY) await post('/api/fx/rates', { currency: 'USD', date: day(m, d), rate: String(rate(m) + d), note: 'Data contoh' });

	console.log('Data master…');
	const id = async (p, b) => (await post(p, b))?.id;
	const unit = {}; for (const [k, name] of [['pcs', 'Pcs'], ['box', 'Box'], ['rim', 'Rim'], ['jam', 'Jam'], ['paket', 'Paket']]) unit[k] = await id('/api/units', { code: k, name });
	const cat = {}; for (const c of ['Alat Tulis', 'Elektronik', 'Furnitur Kantor', 'Jasa', 'Barang Titipan']) cat[c] = await id('/api/item-categories', { name: c });
	const acc = { inventory_account_id: A('1301'), cogs_account_id: A('5101'), revenue_account_id: A('4102') };
	const item = {};
	for (const [code, name, u, c, buy, sale, min] of [
		['ATK-001', 'Kertas HVS A4 80 gsm', 'rim', 'Alat Tulis', 42000, 58000, 100], ['ATK-002', 'Pulpen Gel Hitam (isi 12)', 'box', 'Alat Tulis', 36000, 54000, 60],
		['ATK-003', 'Map Arsip Folio', 'pcs', 'Alat Tulis', 14000, 22000, 80], ['ELK-001', 'Printer Laser Mono', 'pcs', 'Elektronik', 1650000, 2250000, 8],
		['ELK-002', 'Monitor LED 24 inci', 'pcs', 'Elektronik', 1380000, 1890000, 10], ['ELK-003', 'Keyboard & Mouse Nirkabel', 'pcs', 'Elektronik', 185000, 289000, 25],
		['ELK-004', 'Tinta Toner Hitam', 'pcs', 'Elektronik', 310000, 465000, 20], ['FUR-001', 'Kursi Kantor Ergonomis', 'pcs', 'Furnitur Kantor', 890000, 1390000, 10],
		['FUR-002', 'Meja Kerja 120 cm', 'pcs', 'Furnitur Kantor', 1150000, 1790000, 6]
	]) item[code] = { id: await id('/api/items', { code, name, kind: 'goods', unit_id: unit[u], category_id: cat[c], buy_price: rp(buy), sale_price: rp(sale), track_stock: true, min_stock: min, tracking: 'none', ...acc }), name, buy, sale };
	for (const [code, name, u, buy, sale] of [['PKT-001', 'Paket Meja Kerja Lengkap', 'paket', 2040000, 3390000]])
		item[code] = { id: await id('/api/items', { code, name, kind: 'goods', unit_id: unit[u], category_id: cat['Furnitur Kantor'], buy_price: rp(buy), sale_price: rp(sale), track_stock: true, min_stock: 2, tracking: 'none', ...acc }), name, buy, sale };
	item['TTP-001'] = { id: await id('/api/items', { code: 'TTP-001', name: 'Lampu Meja Kayu (titipan)', kind: 'goods', unit_id: unit.pcs, category_id: cat['Barang Titipan'], buy_price: '175000', sale_price: '275000', track_stock: true, min_stock: 5, tracking: 'none', ...acc }), name: 'Lampu Meja Kayu (titipan)', buy: 175000, sale: 275000 };
	item['JSA-001'] = { id: await id('/api/items', { code: 'JSA-001', name: 'Jasa Instalasi & Pelatihan', kind: 'service', unit_id: unit.jam, category_id: cat.Jasa, buy_price: '0', sale_price: '350000', track_stock: false, revenue_account_id: A('4101') }), name: 'Jasa Instalasi & Pelatihan', buy: 0, sale: 350000 };
	await put(`/api/items/${item['ATK-001'].id}/units`, { units: [{ unit_id: unit.box, factor: 5 }] });
	await put(`/api/items/${item['PKT-001'].id}/bom`, { lines: [{ component_id: item['FUR-001'].id, qty: 1 }, { component_id: item['FUR-002'].id, qty: 1 }] });

	const partner = async (kind, code, name, n, city) => ({ id: await id('/api/partners', { kind, code, name, npwp: `00${pad(n, 2)}11122233${pad(n, 4)}`.slice(0, 16), email: `${code.toLowerCase()}@example.test`, phone: `021-5550${pad(n, 3)}`, address: city }), name, npwp: `00${pad(n, 2)}11122233${pad(n, 4)}`.slice(0, 16) });
	const cust = [], supp = [];
	for (const [i, [n, c]] of [['PT Cahaya Mandiri Abadi', 'Jakarta'], ['CV Karya Bersama', 'Bekasi'], ['PT Sinar Edukasi Indonesia', 'Depok'], ['Klinik Sehat Utama', 'Tangerang'], ['PT Bangun Persada Konstruksi', 'Bogor'], ['Koperasi Maju Jaya', 'Semarang'], ['PT Digital Kreasi Nusantara', 'Bandung'], ['Global Trade Pte Ltd', 'Singapore']].entries()) cust.push(await partner('customer', `C-${pad(i + 1, 3)}`, n, i + 1, c));
	for (const [i, [n, c]] of [['PT Kertas Prima', 'Karawang'], ['PT Elektronika Sentosa', 'Jakarta'], ['CV Furnitur Jati', 'Jepara'], ['PT Konsultan Andalan', 'Jakarta'], ['Pengrajin Kayu Lestari', 'Yogyakarta'], ['Shenzhen Office Supply Ltd', 'Shenzhen']].entries()) supp.push(await partner('supplier', `S-${pad(i + 1, 3)}`, n, i + 51, c));

	const pusat = await id('/api/warehouses', { code: 'GD-PST', name: 'Gudang Pusat Jakarta', manager: 'Budi Santoso' });
	const cabang = await id('/api/warehouses', { code: 'GD-SBY', name: 'Gudang Surabaya', manager: 'Rina Wulandari' });
	const cc = {}; for (const [code, name, kind] of [['OPS', 'Operasional', 'cost'], ['MKT', 'Pemasaran', 'cost'], ['JKT', 'Penjualan Jakarta', 'profit'], ['SBY', 'Penjualan Surabaya', 'profit']]) cc[code] = await id('/api/cost-centers', { code, name, kind });

	console.log('Modal, saldo awal, aset, dan pinjaman…');
	const holders = []; for (const [name, shares] of [['Andi Pratama', 6000], ['Siti Rahmawati', 4000]]) holders.push(await id('/api/shareholders', { name, shares }));
	const open = await put('/api/opening', { date: day(1, 1), memo: 'Saldo awal 2026 (data contoh)', lines: [
		{ account_id: kas, debit: '15000000' }, { account_id: bca, debit: '650000000' }, { account_id: mandiri, debit: '240000000' },
		{ account_id: A('1401'), debit: '500000000' }, { account_id: A('1402'), debit: '900000000' }, { account_id: A('1403'), debit: '264000000' },
		{ account_id: A('3101'), credit: '1500000000' }, { account_id: A('3103'), credit: '1069000000' }
	] });
	const oj = open?.id ?? (await get(`/api/opening/${Y}`)).journal?.id;
	if (oj) await post(`/api/journals/${oj}/post`);
	await post('/api/equity/entries', { kind: 'capital', shareholder_id: holders[0], date: day(1, 5), amount: '300000000', cash_account_id: bca, memo: 'Setoran modal tambahan' });
	await post('/api/equity/entries', { kind: 'capital', shareholder_id: holders[1], date: day(1, 5), amount: '200000000', cash_account_id: bca, memo: 'Setoran modal tambahan' });
	const loan = await id('/api/financing/loans', { kind: 'bank', lender: 'Bank Mandiri', principal: '360000000', rate_bp: 1050, term_months: 36, start_date: day(1, 10), schedule: 'annuity', cash_account_id: mandiri });
	const ownerLoan = await id('/api/financing/loans', { kind: 'shareholder', lender: 'Andi Pratama', shareholder_id: holders[0], principal: '60000000', rate_bp: 600, term_months: 12, start_date: day(3, 2), schedule: 'flat', cash_account_id: bca });
	const assets = [];
	for (const [name, category, cost, salvage, life, method] of [['Laptop Kerja (8 unit)', 'Peralatan Kantor', 120000000, 12000000, 48, 'straight_line'], ['Server & Jaringan', 'Peralatan Kantor', 84000000, 8400000, 48, 'double_declining'], ['Rak Gudang', 'Peralatan Gudang', 60000000, 6000000, 96, 'straight_line']])
		assets.push(await id('/api/assets', { name, category, memo: 'Data contoh', acquired_on: day(1, 1), in_service_on: day(1, 1), cost: rp(cost), salvage: rp(salvage), life_months: life, method, rate_bp: 0 }));
	await post('/api/assets/fiscal-groups/import', { source: 'UU PPh Pasal 11 (data contoh)', rows: [{ code: 'K1', name: 'Kelompok 1', life_years: 4, db_rate: '50' }, { code: 'K2', name: 'Kelompok 2', life_years: 8, db_rate: '25' }] });
	for (const [i, g] of ['K1', 'K1', 'K2'].entries()) if (assets[i]) await put(`/api/assets/${assets[i]}/fiscal`, { group: g, method: 'straight_line' });
	await post('/api/banking/payment', { date: day(1, 6), memo: 'Sewa ruko kantor 12 bulan', amount: '96000000', cash_account_id: bca, account_id: A('1501') });
	await post('/api/prepayments', { name: 'Sewa ruko kantor 2026', memo: 'Dibayar di muka 12 bulan', start_on: day(1, 1), months: 12, amount: '96000000', prepaid_account_id: A('1501'), expense_account_id: A('5202') });
	// Kira-kira kebutuhan sebulan per jenis barang; pembelian mengisi stok kembali ke 1,5 kali angka ini.
	const goods = Object.keys(item).filter((c) => /^(ATK|ELK|FUR)/.test(c));
	const need = (c) => (c.startsWith('ATK') ? 630 : c === 'ELK-003' || c === 'ELK-004' ? 80 : 34);
	const stock = Object.fromEntries(goods.map((c) => [c, Math.round(need(c) * 1.2)]));
	await post('/api/stock/adjustments', { date: day(1, 2), warehouse_id: pusat, offset_account_id: A('3103'), memo: 'Stok awal', lines: goods.map((c) => ({ item_id: item[c].id, qty: stock[c], unit_cost: rp(item[c].buy) })) });

	const staff = [];
	for (const [i, [name, ptkp, gross]] of [['Budi Santoso', 'K/1', 9500000], ['Rina Wulandari', 'TK/0', 8200000], ['Dewi Lestari', 'K/0', 12500000], ['Agus Setiawan', 'K/2', 7200000], ['Fajar Nugroho', 'TK/0', 6500000], ['Maya Kusuma', 'K/0', 18000000]].entries())
		staff.push({ id: await id('/api/payroll/employees', { code: `K-${pad(i + 1, 3)}`, name, npwp: `0077${pad(i + 1, 12)}`, nik: `3174${pad(i + 1, 12)}`, ptkp_status: ptkp, dtp: false, active: true }), gross });
	const ter = (await get('/api/payroll/ter/template')).content.trim().split('\n').slice(1).map((l) => l.trim().split(',')).map(([category, min, max, r]) => ({ category, min, max: max || null, rate: r }));
	await post('/api/payroll/ter/import', { rows: ter });
	await post('/api/payroll/ter/verify');
	await post('/api/tax/serials', { year: Y, numbers: Array.from({ length: 220 }, (_, i) => `0100${String(Y).slice(2)}${pad(i + 1, 11)}`) });

	console.log('Transaksi bulanan…');
	const line = (code, qty, price, more) => ({ item_id: item[code].id, description: item[code].name, qty, price: rp(price), discount_pct: 0, ...more });
	const openInv = [], openBill = [], taxed = [], bought = [];
	const detail = async (path, docId) => { const r = await get(`${path}/${docId}`); return r.invoice ?? r.bill ?? r; };

	for (let m = 1; m <= LAST; m++) {
		const season = [0.8, 0.85, 1, 0.95, 1.05, 1.1, 1.25, 1.1, 1.15, 1.2, 1.35, 1.1][m - 1];
		// Pembelian barang: tiga pemasok, awal bulan.
		for (const [k, codes] of [[0, ['ATK-001', 'ATK-002', 'ATK-003']], [1, ['ELK-001', 'ELK-002', 'ELK-003', 'ELK-004']], [2, ['FUR-001', 'FUR-002']]]) {
			const date = day(m, 2 + k);
			const lines = codes.map((c) => { const qty = Math.max(5, Math.round(need(c) * 1.5 * season) - stock[c]); stock[c] += qty; return line(c, qty, item[c].buy * (1 + m * 0.002)); });
			let bill;
			if (k === 1 && m % 2) {
				const po = await id('/api/purchase/orders', { supplier_id: supp[k].id, date: day(m, 1), expected_date: date, with_tax: true, memo: 'Stok elektronik', lines });
				if (po) { await post(`/api/purchase/orders/${po}/status`, { status: 'sent' }); bill = await id(`/api/purchase/orders/${po}/bill`, { date, supplier_ref: `INV/${pad(m)}/${k + 1}`, warehouse_id: pusat }); }
			} else bill = await id('/api/purchase/bills', { supplier_id: supp[k].id, supplier_ref: `INV/${pad(m)}/${k + 1}`, date, due_date: addDays(date, 30), with_tax: true, memo: 'Pembelian stok', warehouse_id: pusat, lines });
			if (bill) { openBill.push({ id: bill, s: k, date }); bought.push({ id: bill, date, n: bought.length + 1 }); }
		}
		// Jasa konsultan, dipotong PPh 23 saat dibayar.
		const svc = await id('/api/purchase/bills', { supplier_id: supp[3].id, supplier_ref: `KSL-${pad(m)}`, date: day(m, 5), due_date: day(m, 20), with_tax: true, memo: 'Jasa konsultasi manajemen', lines: [{ description: 'Jasa konsultasi manajemen', qty: 1, price: '7500000', discount_pct: 0 }] });
		if (svc) {
			const b = await detail('/api/purchase/bills', svc); bought.push({ id: svc, date: day(m, 5), n: bought.length + 1 });
			await post('/api/purchase/payments', { kind: 'payment', date: day(m, 12), supplier_id: supp[3].id, cash_account_id: bca, amount: b.total, memo: 'Pembayaran jasa konsultan', pph_code: 'PPH23_JASA', pph_base: b.net, pph_account_id: A('2204'), allocations: [{ invoice_id: svc, amount: b.total }] });
			await post('/api/tax/withholding/slips/generate', { period: `${Y}-${pad(m)}` });
			if (m < LAST) {
				const { slips } = await get(`/api/tax/withholding/slips?period=${Y}-${pad(m)}`);
				await post('/api/tax/withholding/deposits', { tax_kind: 'pph23', period: `${Y}-${pad(m)}`, amount: '150000', billing_code: `1262${pad(m, 11)}`, ntpn: `DEMO23${pad(m, 10)}`, paid_date: day(m + 1, 10), note: 'Data contoh', slip_ids: slips.map((x) => x.id) });
				await post('/api/banking/payment', { date: day(m + 1, 10), memo: `Setor PPh 23 masa ${pad(m)}/${Y}`, amount: '150000', cash_account_id: bca, account_id: A('2204') });
			}
		}
		// Gudang dan rakitan.
		if (m % 3 === 2) await post('/api/stock/transfers', { date: day(m, 6), warehouse_id: pusat, to_warehouse_id: cabang, memo: 'Pengisian gudang Surabaya', lines: [{ item_id: item['ATK-001'].id, qty: 40 }, { item_id: item['ELK-003'].id, qty: 6 }] }), stock['ATK-001'] -= 40, stock['ELK-003'] -= 6;
		if ([4, 8, 11].includes(m)) {
			stock['FUR-001'] -= 3; stock['FUR-002'] -= 3;
			await post('/api/stock/assemblies', { date: day(m, 6), warehouse_id: pusat, memo: 'Rakit paket meja', lines: [{ item_id: item['PKT-001'].id, qty: 3 }] });
			const inv = await id('/api/sales/invoices', { customer_id: cust[4].id, date: day(m, 24), due_date: day(m, 28), with_tax: true, memo: 'Paket meja kerja', warehouse_id: pusat, lines: [line('PKT-001', 2, item['PKT-001'].sale)] });
			if (inv) { openInv.push({ id: inv, c: cust[4], date: day(m, 24) }); taxed.push({ id: inv, c: cust[4], date: day(m, 24) }); }
		}
		// Penjualan: sepuluh faktur per bulan (Desember sampai tanggal 15).
		for (let k = 0; k < (m === LAST ? 5 : 10); k++) {
			const c = cust[(k + m) % 7], date = day(m, 6 + k * 2);
			const codes = [...new Set([pick(goods), pick(goods), pick(goods)])];
			const lines = codes.map((x) => { const qty = Math.max(1, Math.min(stock[x] - 5, Math.round(need(x) * (0.18 + rnd() * 0.22) * season))); stock[x] -= qty; return line(x, qty, item[x].sale, { discount_pct: rnd() < 0.25 ? 5 : 0 }); });
			if (k % 3 === 0) lines.push(line('JSA-001', int(4, 12), item['JSA-001'].sale));
			const inv = await id('/api/sales/invoices', { customer_id: c.id, date, due_date: addDays(date, 30), with_tax: true, memo: pick(['Pengadaan perlengkapan kantor', 'Pesanan rutin', 'Penggantian peralatan', 'Pembukaan cabang baru']), warehouse_id: pusat, lines });
			if (inv) { openInv.push({ id: inv, c, date }); taxed.push({ id: inv, c, date }); }
		}
		// Pelunasan: sebagian besar faktur berumur sekitar 25 hari; sisanya jadi piutang lewat jatuh tempo.
		const payable = (list, keep) => list.filter((x) => addDays(x.date, 26) <= day(m, 28) && !x.done && (x.done = true) && rnd() > keep);
		for (const x of payable(openInv, 0.12)) {
			const d = await detail('/api/sales/invoices', x.id), half = rnd() < 0.1;
			const amount = half ? String(Math.floor(Number(d.outstanding) / 2)) : d.outstanding;
			await post('/api/sales/receipts', { kind: 'payment', date: addDays(x.date, 26), customer_id: x.c.id, cash_account_id: rnd() < 0.2 ? mandiri : bca, amount, memo: half ? 'Cicilan pertama' : 'Pelunasan faktur', allocations: [{ invoice_id: x.id, amount }] });
		}
		for (const x of payable(openBill, 0.08)) {
			const d = await detail('/api/purchase/bills', x.id);
			await post('/api/purchase/payments', { kind: 'payment', date: addDays(x.date, 26), supplier_id: supp[x.s].id, cash_account_id: bca, amount: d.outstanding, memo: 'Pelunasan tagihan', allocations: [{ invoice_id: x.id, amount: d.outstanding }] });
		}
		// Biaya rutin, kas kecil, bank.
		for (const [d, code, amt, memo, from] of [[4, '5203', int(38, 52) * 100000, 'Listrik, air & internet', bca], [8, '5206', int(40, 90) * 100000, 'Iklan digital', bca], [11, '5208', int(25, 45) * 100000, 'Pengiriman barang', kas], [13, '5204', int(8, 16) * 100000, 'Perlengkapan kantor', kas], [14, '5207', int(10, 20) * 100000, 'Administrasi & umum', bca]])
			await post('/api/purchase/expenses', { date: day(m, d), expense_account_id: A(code), cash_account_id: from, amount: rp(amt), memo });
		await post('/api/banking/transfer', { date: day(m, 3), memo: 'Isi kas kecil', amount: '10000000', from_account_id: bca, to_account_id: kas });
		if (m > 2) await post('/api/banking/transfer', { date: day(m, 13), memo: 'Pemindahan saldo ke rekening operasional', amount: '110000000', from_account_id: mandiri, to_account_id: bca });
		await post('/api/banking/receipt', { date: day(m, 15), memo: 'Bunga jasa giro', amount: rp(int(180, 420) * 1000), cash_account_id: bca, account_id: A('4201') });
		await post('/api/banking/payment', { date: day(m, 15), memo: 'Biaya administrasi bank', amount: '35000', cash_account_id: mandiri, account_id: A('5301') });
		if (m > 1 && loan) await post(`/api/financing/loans/${loan}/pay`, { date: day(m, 10), cash_account_id: mandiri });
		if (m > 3 && ownerLoan) await post(`/api/financing/loans/${ownerLoan}/pay`, { date: day(m, 4), cash_account_id: bca });
		// Jurnal manual dengan pusat biaya.
		await post('/api/journals', { date: day(m, 14), memo: `Alokasi biaya pemasaran ${pad(m)}/${Y}`, lines: [{ account_id: A('5206'), debit: '2500000', cost_center_id: cc.MKT, memo: 'Kampanye' }, { account_id: A('5207'), debit: '1500000', cost_center_id: cc.OPS, memo: 'Operasional' }, { account_id: kas, credit: '4000000' }] });
		// Gaji: Januari–November diposting, Desember dibiarkan draf.
		const run = await post('/api/payroll/runs', { period: `${Y}-${pad(m)}`, lines: staff.map((e) => ({ employee_id: e.id, gross: rp(e.gross) })) });
		if (run && m < LAST && Number(run.pph21) > 0) await post('/api/banking/payment', { date: day(m + 1, 10), memo: `Setor PPh 21 masa ${pad(m)}/${Y}`, amount: run.pph21, cash_account_id: bca, account_id: A('2203') });
		if (m === LAST - 1) await postDrafts();
		process.stdout.write(`  ${pad(m)}/${Y}\n`);
	}

	console.log('Konsinyasi, valas, retur, dan penawaran…');
	const art = { item_id: item['TTP-001'].id };
	await post('/api/stock/consign-in', { date: day(8, 3), warehouse_id: pusat, partner_id: supp[4].id, memo: 'Titipan lampu kayu', lines: [{ ...art, qty: 40, unit_cost: '175000' }] });
	const ci = await id('/api/sales/invoices', { customer_id: cust[5].id, date: day(9, 9), due_date: day(10, 9), with_tax: true, memo: 'Penjualan barang titipan', warehouse_id: pusat, lines: [line('TTP-001', 14, 275000, { consignor_id: supp[4].id })] });
	if (ci) taxed.push({ id: ci, c: cust[5], date: day(9, 9) });
	await post('/api/stock/consign-payments', { date: day(10, 5), partner_id: supp[4].id, cash_account_id: bca, amount: '1500000', memo: 'Setoran hasil titipan' });
	await post('/api/stock/opnames', { date: day(12, 14), warehouse_id: cabang, offset_account_id: A('5105'), memo: 'Opname akhir tahun', lines: [{ item_id: item['ELK-003'].id, qty: 23 }] });

	// Harga baris selalu rupiah; nilai valasnya dihitung aplikasi dari kurs dokumen.
	const fx = async (m, usdAmt, qty) => {
		const r = String(rate(m) + 10), inv = await id('/api/sales/invoices', { customer_id: cust[7].id, date: day(m, 10), due_date: day(m + 1 > 12 ? 12 : m + 1, 10), with_tax: false, memo: 'Ekspor perlengkapan kantor', currency: 'USD', fx_rate: r, fx_note: 'Kurs contoh', lines: [{ description: 'Export office services', qty, price: rp(usdAmt * Number(r)), discount_pct: 0 }] });
		return inv;
	};
	const e1 = await fx(5, 420, 5), e2 = await fx(8, 380, 8); await fx(11, 450, 6);
	for (const [inv, m, amt] of [[e1, 6, '2100'], [e2, 9, '3040']]) if (inv) await post('/api/sales/receipts', { kind: 'payment', date: day(m, 15), customer_id: cust[7].id, cash_account_id: usd, currency: 'USD', fx_rate: String(rate(m) + 15), fx_note: 'Kurs contoh', amount_foreign: amt, memo: 'Pelunasan USD', allocations: [{ invoice_id: inv, amount_foreign: amt }] });
	await post('/api/purchase/bills', { supplier_id: supp[5].id, supplier_ref: 'SZ-8841', date: day(11, 10), due_date: day(12, 10), with_tax: false, memo: 'Impor aksesori', currency: 'USD', fx_rate: String(rate(11) + 10), fx_note: 'Kurs contoh', lines: [{ description: 'Office accessories', qty: 100, price: rp(9.5 * (rate(11) + 10)), discount_pct: 0 }] });

	let cn;
	const ref = taxed.find((x) => x.date.startsWith(`${Y}-10`));
	if (ref) { const d = await detail('/api/sales/invoices', ref.id), l = d.lines[0]; cn = await id('/api/sales/credit-notes', { customer_id: ref.c.id, date: day(11, 18), with_tax: true, memo: 'Retur barang rusak', ref_invoice_id: ref.id, warehouse_id: pusat, lines: [{ item_id: l.item_id, description: l.description, qty: 1, price: l.price, discount_pct: l.discount_pct }] }); }
	await post('/api/sales/receipts', { kind: 'payment', date: day(12, 8), customer_id: cust[6].id, cash_account_id: bca, amount: '15000000', memo: 'Uang muka pesanan Januari', allocations: [] });
	await post('/api/purchase/payments', { kind: 'payment', date: day(12, 9), supplier_id: supp[2].id, cash_account_id: bca, amount: '10000000', memo: 'Uang muka furnitur', allocations: [] });
	for (const [i, st] of ['draft', 'sent', 'sent', 'accepted', 'rejected'].entries()) {
		const q = await id('/api/sales/quotes', { customer_id: cust[i].id, date: day(12, 2 + i * 2), valid_until: day(12, 31) > TODAY ? `${Y}-12-31` : day(12, 31), with_tax: true, memo: 'Penawaran perlengkapan kantor', lines: [line(pick(goods), int(5, 20), item['ELK-003'].sale), line('JSA-001', 6, 350000)] });
		if (q && st !== 'draft') await post(`/api/sales/quotes/${q}/status`, { status: st === 'sent' ? 'sent' : st });
	}
	for (const [i, st] of ['draft', 'sent', 'partial'].entries()) {
		const o = await id('/api/purchase/orders', { supplier_id: supp[i].id, date: day(12, 10 + i), expected_date: `${Y}-12-${22 + i}`, with_tax: true, memo: 'Persiapan stok Januari', lines: [line(['ATK-001', 'ELK-002', 'FUR-001'][i], [200, 12, 10][i], item[['ATK-001', 'ELK-002', 'FUR-001'][i]].buy)] });
		if (o && st !== 'draft') await post(`/api/purchase/orders/${o}/status`, { status: st });
	}
	const ret = openBill.filter((x) => x.s === 2 && !x.done).at(-1);
	if (ret) await post('/api/purchase/debit-notes', { supplier_id: supp[2].id, supplier_ref: 'RET-01', date: day(12, 11), with_tax: true, memo: 'Retur kursi cacat', ref_bill_id: ret.id, warehouse_id: pusat, lines: [line('FUR-001', 1, item['FUR-001'].buy)] });

	console.log('Pajak…');
	const { serials } = await get(`/api/tax/serials?year=${Y}&status=available`);
	taxed.sort((a, b) => a.date.localeCompare(b.date));
	for (const x of taxed) {
		const doc = await id('/api/tax/out', { sales_invoice_id: x.id, transaction_code: '01', date: x.date, buyer_name: x.c.name, buyer_npwp: x.c.npwp, buyer_address: 'Indonesia' });
		if (doc && x.date < `${Y}-12-01` && serials.length) await post(`/api/tax/out/${doc}/issue`, { serial_id: serials.shift().id });
	}
	for (const x of bought) if (x.date < `${Y}-12-01`) await post('/api/tax/in', { purchase_bill_id: x.id, nsfp: `0400${String(Y).slice(2)}${pad(x.n, 11)}`, date: x.date, period: x.date.slice(0, 7), creditable: true });
	if (cn) await post('/api/tax/returns', { sales_invoice_id: cn });
	for (const m of [3, 6, 9, 11]) await post('/api/tax/withholding/in', { partner_id: cust[m % 7].id, number: `BP-${Y}-${pad(m, 4)}`, kind: 'bppu', date: day(m, 20), period: `${Y}-${pad(m)}`, dpp: '4200000', pph_amount: '84000', pph_code: 'PPH23_JASA', note: 'Data contoh' });
	for (const [m, kind, who, amt] of [[4, 'bukan_pegawai', 'Hendra Wijaya', 5000000], [7, 'harian', 'Slamet Riyadi', 450000], [10, 'bukan_pegawai', 'Lina Marlina', 7500000]]) await post('/api/payroll/honoraria', { date: day(m, 15), kind, recipient: who, npwp: '', gross: rp(amt), note: 'Narasumber pelatihan' });
	await post('/api/payroll/pph26', { date: day(9, 18), recipient: 'John Carter', country: 'SG', gross: '12000000', rate: '20', note: 'Pelatihan produk' });

	console.log('Penyusutan, anggaran, laporan, dan penutupan…');
	await post('/api/assets/depreciation', { through: `${Y}-11` });
	await post('/api/prepayments/amortization', { through: `${Y}-11` });
	await post('/api/equity/entries', { kind: 'dividend', shareholder_id: holders[0], date: day(7, 15), amount: '24000000', cash_account_id: bca, memo: 'Dividen interim' });
	await post('/api/equity/entries', { kind: 'dividend', shareholder_id: holders[1], date: day(7, 15), amount: '16000000', cash_account_id: bca, memo: 'Dividen interim' });
	const months = (v) => Array.from({ length: 12 }, (_, i) => rp(v * (0.9 + i * 0.02)));
	await put('/api/budgets', { year: Y, rows: [['4102', 380e6], ['4101', 9e6], ['5101', 270e6], ['5201', 62e6], ['5202', 8e6], ['5203', 4.5e6], ['5204', 1.2e6], ['5206', 9e6], ['5207', 3e6], ['5208', 3.5e6]].map(([c, v]) => ({ account_id: A(c), months: months(v) })) });
	await post('/api/reports/saved', { name: 'Beban per bulan', config: { from: day(1, 1), to: `${Y}-12-31`, classes: ['expense'], group_by: 'month', cost_center_id: null, columns: [] } });
	await post('/api/reports/saved', { name: 'Biaya per pusat biaya', config: { from: day(1, 1), to: `${Y}-12-31`, classes: ['expense'], group_by: 'cost_center', cost_center_id: null, columns: ['debit', 'net'] } });
	await post('/api/journal-templates', { name: 'Biaya listrik bulanan', memo: 'Listrik & internet', lines: [{ account_id: A('5203'), side: 'debit', amount: '4500000', memo: '' }, { account_id: bca, side: 'credit', amount: '4500000', memo: '' }] });
	await postDrafts();
	// Desember: dua jurnal draf supaya alur posting terlihat.
	await post('/api/journals', { date: day(12, 15), memo: 'Koreksi biaya perlengkapan (menunggu persetujuan)', lines: [{ account_id: A('5204'), debit: '750000' }, { account_id: kas, credit: '750000' }] });
	await post('/api/journals', { date: day(12, 15), memo: 'Akrual bonus akhir tahun', lines: [{ account_id: A('5201'), debit: '18000000' }, { account_id: A('2301'), credit: '18000000' }] });
	for (const m of [9, 10, 11]) {
		const asOf = new Date(Date.UTC(Y, m, 0)).toISOString().slice(0, 10), r = await get(`/api/banking/reconcile?account_id=${bca}&as_of=${asOf}`), rows = r.lines;
		await post('/api/banking/reconcile', { account_id: bca, as_of: asOf, statement_balance: r.book_balance, note: `Rekening koran ${pad(m)}/${Y}`, marked: rows.filter((x) => !x.matched).map((x) => x.journal_id) });
	}
	if (target) return finishTarget(target);
	for (const p of (await get('/api/periods')).periods.filter((p) => (p.start_date ?? p.starts_on ?? p.start) < `${Y}-07-01`)) {
		for (const b of (await get(`/api/periods/${p.id}/banks`)).banks) if (!b.ok) await post('/api/banking/reconcile', { account_id: b.account_id, as_of: p.end_date, statement_balance: b.book.replace('-', ''), note: 'Data contoh', marked: [] });
		for (const step of [1, 2, 3]) await post(`/api/periods/${p.id}/review`, { step });
		await post(`/api/periods/${p.id}/submit`);
		await post(`/api/periods/${p.id}/close`, {});
	}
	const role = (await get('/api/company/roles')).roles?.find((r) => r.key === 'accountant' || r.key === 'staff' || r.key !== 'owner');
	if (role) for (const e of ['akuntan@example.test', 'kasir@example.test']) await post('/api/company/invitations', { email: e, role_id: role.id });
	const mainId = (await get('/api/companies')).active;

	console.log('Cabang untuk laporan grup…');
	await makeCompany({ name: BRANCH, npwp: '0012345678902000', is_pkp: false, fiscal_year_start_month: 1, company_type: 'single', group_company_name: '' });
	const B = await chart([]);
	const bo = await put('/api/opening', { date: day(1, 1), memo: 'Saldo awal cabang (data contoh)', lines: [{ account_id: B('1102'), debit: '250000000' }, { account_id: B('3101'), credit: '250000000' }] });
	if (bo?.id) await post(`/api/journals/${bo.id}/post`);
	for (let m = 1; m <= LAST; m++) {
		await post('/api/banking/receipt', { date: day(m, 12), memo: 'Penjualan tunai', amount: rp(int(38, 58) * 1e6), cash_account_id: B('1102'), account_id: B('4102') });
		await post('/api/banking/payment', { date: day(m, 13), memo: 'Pembelian barang', amount: rp(int(22, 30) * 1e6), cash_account_id: B('1102'), account_id: B('5102') });
		await post('/api/banking/payment', { date: day(m, 14), memo: 'Gaji & operasional', amount: rp(int(9, 13) * 1e6), cash_account_id: B('1102'), account_id: B('5201') });
	}
	await groupAccounts();
	await post('/api/group/auto-map', {});
	token = (await call('POST', '/api/session/company', { company_id: mainId })).access_token;

	console.log(`\nSelesai: "${NAME}".`);
}

await main();
if (problems.length) { console.log(`\n${problems.length} langkah gagal:`); for (const p of [...new Set(problems)].slice(0, 60)) console.log(' -', p); process.exitCode = 1; }
