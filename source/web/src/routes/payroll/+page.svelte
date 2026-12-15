<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Employee = { id: string; code: string; name: string; npwp: string; nik: string; ptkp_status: string; ter_category: string; dtp: boolean; active: boolean };
	type TER = { id: string; category: string; min: string; max: string | null; rate: string };
	type Line = { employee_id: string; code: string; name: string; ptkp_status: string; ter_category: string; gross: string; rate: string; pph21: string; dtp_amount: string;
		annual_gross?: string; biaya_jabatan?: string; ptkp_amount?: string; pkp?: string; annual_tax?: string; withheld?: string };
	type Run = { period: string; method: string; lines: Line[]; gross: string; pph21: string; dtp_amount: string; journal_id: string | null };
	type TERStatus = { verified: boolean; rows: number; verified_at: string; source: string };
	type Verify = { match: boolean; rows: number; expected: number; differences: string[]; source: string };
	type Account = { id: string; code: string; name: string; class: string; is_cash_bank: boolean; is_group: boolean };
	type Settings = { salary_account_id: string | null; pph21_account_id: string | null; cash_account_id: string | null };
	type Honorarium = { id: string; date: string; kind: string; recipient: string; npwp: string; gross: string; dpp: string; pph21: string; note: string; journal_id: string | null };
	type PPH26 = { id: string; date: string; recipient: string; country: string; gross: string; rate: string; pph26: string; note: string; journal_id: string | null };

	type A1Slip = { id: string; year: number; number: string; issue_date: string; name: string; npwp: string; nik: string; ptkp_status: string; first_period: string; last_period: string;
		gross_total: string; biaya_jabatan: string; ptkp_amount: string; pkp: string; annual_tax: string; withheld_jan_nov: string; pph21_december: string; dtp_total: string;
		signer_name: string; months: { period: string; gross: string; pph21: string }[] };
	type A1List = { company_name: string; company_npwp: string; slips: A1Slip[]; pending: { employee_id: string; code: string; name: string; ready: boolean }[] };

	let period = $state(todayISO().slice(0, 7));
	let year = $state(Number(todayISO().slice(0, 4)));
	const qc = useQueryClient();
	const employees = createQuery(() => ({ queryKey: ['payroll-emps', co.active], queryFn: () => api<Employee[]>('/api/payroll/employees') }));
	const ter = createQuery(() => ({ queryKey: ['payroll-ter', co.active], queryFn: () => api<TER[]>('/api/payroll/ter') }));
	const run = createQuery(() => ({ queryKey: ['payroll-run', co.active, period], queryFn: () => api<Run>(`/api/payroll/run?period=${period}`), retry: false }));
	const runs = createQuery(() => ({ queryKey: ['payroll-runs', co.active, year], queryFn: () => api<Run[]>(`/api/payroll/runs?year=${year}`) }));
	const terStatus = createQuery(() => ({ queryKey: ['payroll-ter-status', co.active], queryFn: () => api<TERStatus>('/api/payroll/ter/status') }));
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Account[] }>('/api/accounts') }));
	const acctList = $derived(accounts.data?.accounts ?? []);
	const psettings = createQuery(() => ({ queryKey: ['payroll-settings', co.active], queryFn: () => api<Settings>('/api/payroll/settings') }));
	const honoraria = createQuery(() => ({ queryKey: ['payroll-honoraria', co.active], queryFn: () => api<Honorarium[]>('/api/payroll/honoraria') }));
	const pph26 = createQuery(() => ({ queryKey: ['payroll-pph26', co.active], queryFn: () => api<PPH26[]>('/api/payroll/pph26') }));

	const a1 = createQuery(() => ({ queryKey: ['payroll-a1', co.active, year], queryFn: () => api<A1List>(`/api/payroll/a1?year=${year}`) }));
	let a1Date = $state(todayISO()), a1Signer = $state(''), a1Sheet = $state<A1Slip | null>(null);
	async function issueA1(employeeID?: string) {
		error = ''; info = '';
		try {
			const r = await api<{ issued: number }>('/api/payroll/a1', { year, employee_id: employeeID ?? null, issue_date: a1Date, signer_name: a1Signer }, 'POST');
			info = `${t('pr.a1Issued')} (${r.issued})`;
			await qc.invalidateQueries({ queryKey: ['payroll-a1'] });
		} catch (x) { error = errKey(x); }
	}
	async function removeA1(s: A1Slip) {
		error = ''; if (a1Sheet?.id === s.id) a1Sheet = null;
		try { await api(`/api/payroll/a1/${s.id}`, {}, 'DELETE'); await qc.invalidateQueries({ queryKey: ['payroll-a1'] }); } catch (x) { error = errKey(x); }
	}
	function printA1(s: A1Slip) {
		a1Sheet = s;
		document.body.classList.add('a1-printing');
		window.addEventListener('afterprint', () => document.body.classList.remove('a1-printing'), { once: true });
		setTimeout(printPage, 50);
	}
	function exportA1() {
		downloadCsv(`1721-A1-${year}.csv`,
			['number', 'issue_date', 'name', 'npwp', 'nik', 'ptkp_status', 'first_period', 'last_period', 'gross_total', 'biaya_jabatan', 'ptkp_amount', 'pkp', 'annual_tax', 'withheld_jan_nov', 'pph21_december', 'dtp_total'],
			(a1.data?.slips ?? []).map((s) => [s.number, s.issue_date, s.name, s.npwp, s.nik, s.ptkp_status, s.first_period, s.last_period, s.gross_total, s.biaya_jabatan, s.ptkp_amount, s.pkp, s.annual_tax, s.withheld_jan_nov, s.pph21_december, s.dtp_total]));
	}

	let error = $state(''), info = $state('');
	const ptkp = ['TK/0', 'TK/1', 'TK/2', 'TK/3', 'K/0', 'K/1', 'K/2', 'K/3'];
	let fCode = $state(''), fName = $state(''), fNPWP = $state(''), fNIK = $state(''), fPTKP = $state('TK/0'), fDTP = $state(false), editID = $state('');
	function resetForm() {
		fCode = ''; fName = ''; fNPWP = ''; fNIK = ''; fPTKP = 'TK/0'; fDTP = false; editID = '';
	}
	function edit(e: Employee) {
		editID = e.id; fCode = e.code; fName = e.name; fNPWP = e.npwp; fNIK = e.nik; fPTKP = e.ptkp_status; fDTP = e.dtp;
	}
	async function saveEmployee(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		const body = { code: fCode, name: fName, npwp: fNPWP, nik: fNIK, ptkp_status: fPTKP, dtp: fDTP, active: true };
		try {
			if (editID) await api(`/api/payroll/employees/${editID}`, body, 'PUT');
			else await api('/api/payroll/employees', body, 'POST');
			resetForm();
			await qc.invalidateQueries({ queryKey: ['payroll-emps'] });
		} catch (x) { error = errKey(x); }
	}
	async function removeEmployee(e: Employee) {
		error = '';
		try { await api(`/api/payroll/employees/${e.id}`, {}, 'DELETE'); await qc.invalidateQueries({ queryKey: ['payroll-emps'] }); } catch (x) { error = errKey(x); }
	}

	let terCSV = $state('');
	async function importTER(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		const rows = terCSV.split('\n').map((l) => l.trim()).filter(Boolean).map((l) => {
			const [category, min, max, rate] = l.split(',').map((s) => s.trim());
			return { category, min, max: max ? max : null, rate };
		});
		try {
			const r = await api<{ rows: number }>('/api/payroll/ter/import', { rows }, 'POST');
			info = `${t('pr.terImported')} ${r.rows}`;
			terCSV = '';
			await qc.invalidateQueries({ queryKey: ['payroll-ter'] });
		} catch (x) { error = errKey(x); }
	}

	let verify = $state<Verify | null>(null);
	async function downloadTemplate() {
		error = '';
		try {
			const r = await api<{ filename: string; content: string }>('/api/payroll/ter/template');
			const url = URL.createObjectURL(new Blob([r.content], { type: 'text/csv;charset=utf-8' }));
			const a = document.createElement('a');
			a.href = url;
			a.download = r.filename;
			a.click();
			URL.revokeObjectURL(url);
		} catch (x) { error = errKey(x); }
	}
	async function verifyTER() {
		error = ''; verify = null;
		try {
			verify = await api<Verify>('/api/payroll/ter/verify', {}, 'POST');
			await qc.invalidateQueries({ queryKey: ['payroll-ter-status'] });
		} catch (x) { error = errKey(x); }
	}

	let sSalary = $state(''), sPPH = $state(''), sCash = $state('');
	let sInit = $state(false);
	$effect(() => {
		if (psettings.data && !sInit) {
			sSalary = psettings.data.salary_account_id ?? '';
			sPPH = psettings.data.pph21_account_id ?? '';
			sCash = psettings.data.cash_account_id ?? '';
			sInit = true;
		}
	});
	async function saveSettings(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			await api('/api/payroll/settings', { salary_account_id: sSalary, pph21_account_id: sPPH, cash_account_id: sCash }, 'PUT');
			info = t('pr.settingsSaved');
			await qc.invalidateQueries({ queryKey: ['payroll-settings'] });
		} catch (x) { error = errKey(x); }
	}

	let hDate = $state(todayISO()), hKind = $state('bukan_pegawai'), hRecipient = $state(''), hNPWP = $state(''), hGross = $state(''), hNote = $state('');
	async function saveHonorarium(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			await api('/api/payroll/honoraria', { date: hDate, kind: hKind, recipient: hRecipient, npwp: hNPWP, gross: hGross, note: hNote }, 'POST');
			info = t('pr.saved');
			hRecipient = ''; hNPWP = ''; hGross = ''; hNote = '';
			await qc.invalidateQueries({ queryKey: ['payroll-honoraria'] });
		} catch (x) { error = errKey(x); }
	}
	async function removeHonorarium(h: Honorarium) {
		error = '';
		try { await api(`/api/payroll/honoraria/${h.id}`, {}, 'DELETE'); await qc.invalidateQueries({ queryKey: ['payroll-honoraria'] }); } catch (x) { error = errKey(x); }
	}
	let pDate = $state(todayISO()), pRecipient = $state(''), pCountry = $state(''), pGross = $state(''), pRate = $state('20'), pNote = $state('');
	async function savePPH26(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			await api('/api/payroll/pph26', { date: pDate, recipient: pRecipient, country: pCountry, gross: pGross, rate: pRate, note: pNote }, 'POST');
			info = t('pr.saved');
			pRecipient = ''; pCountry = ''; pGross = ''; pRate = '20'; pNote = '';
			await qc.invalidateQueries({ queryKey: ['payroll-pph26'] });
		} catch (x) { error = errKey(x); }
	}
	async function removePPH26(p: PPH26) {
		error = '';
		try { await api(`/api/payroll/pph26/${p.id}`, {}, 'DELETE'); await qc.invalidateQueries({ queryKey: ['payroll-pph26'] }); } catch (x) { error = errKey(x); }
	}
	const expenseAccts = (a: Account[]) => a.filter((x) => !x.is_group && ['expense', 'cogs', 'other_expense'].includes(x.class));
	const liabAccts = (a: Account[]) => a.filter((x) => !x.is_group && x.class === 'liability');
	const cashAccts = (a: Account[]) => a.filter((x) => !x.is_group && x.is_cash_bank);

	let gross = $state<Record<string, string>>({});
	async function calculate(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		const lines = Object.entries(gross).filter(([, v]) => Number(v) > 0).map(([employee_id, v]) => ({ employee_id, gross: v }));
		try {
			await api('/api/payroll/runs', { period, lines }, 'POST');
			info = t('pr.saved');
			gross = {};
			await qc.invalidateQueries({ queryKey: ['payroll-run'] });
			await qc.invalidateQueries({ queryKey: ['payroll-runs'] });
		} catch (x) { error = errKey(x); }
	}
	const cell = 'text-right font-mono';
</script>

<div class="a1-root mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('pr.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('pr.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	<section class="mt-6">
		<h2 class="font-medium">{t('pr.employees')}</h2>
		<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveEmployee}>
			<label class="text-sm">{t('pr.code')}<input bind:value={fCode} maxlength="40" class="mt-1 block w-24 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">{t('pr.name')}<input bind:value={fName} maxlength="120" class="mt-1 block w-44 rounded border px-2 py-1" /></label>
			<label class="text-sm">NPWP<input bind:value={fNPWP} maxlength="16" class="mt-1 block w-40 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">NIK<input bind:value={fNIK} maxlength="16" class="mt-1 block w-40 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">{t('pr.ptkp')}
				<select bind:value={fPTKP} class="mt-1 block rounded border px-2 py-1">{#each ptkp as p (p)}<option value={p}>{p}</option>{/each}</select>
			</label>
			<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={fDTP} />{t('pr.dtp')}</label>
			{#if can('purchase.payroll', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{editID ? t('common.save') : t('pr.add')}</button>{/if}
			{#if editID}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={resetForm}>{t('common.cancel')}</button>{/if}
		</form>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.code')}</th><th>{t('pr.name')}</th><th>NPWP / NIK</th>
				<th>{t('pr.ptkp')}</th><th>{t('pr.category')}</th><th>{t('pr.dtp')}</th><th></th></tr></thead>
			<tbody>
				{#each employees.data ?? [] as e (e.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{e.code}</td><td>{e.name}</td><td class="font-mono text-xs">{e.npwp || e.nik || '—'}</td>
						<td>{e.ptkp_status}</td><td>{e.ter_category}</td><td>{e.dtp ? '✓' : '—'}</td>
						<td class="text-right">{#if can('purchase.payroll', 'create')}<button class="rounded border px-2 py-1 text-xs" onclick={() => edit(e)}>{t('common.edit')}</button>{/if}
							{#if can('purchase.payroll', 'delete')}<button class="ml-1 rounded border px-2 py-1 text-xs text-red-700" onclick={() => removeEmployee(e)}>{t('common.delete')}</button>{/if}</td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.ter')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('pr.terHint')}</p>
		<div class="mt-2 flex flex-wrap items-center gap-2 text-sm">
			<button type="button" class="rounded border px-3 py-1.5" onclick={downloadTemplate}>{t('pr.template')}</button>
			{#if can('purchase.payroll', 'edit')}<button type="button" class="rounded border px-3 py-1.5" onclick={verifyTER}>{t('pr.verify')}</button>{/if}
			{#if terStatus.data}
				<span class="rounded px-2 py-0.5 text-xs {terStatus.data.verified ? 'bg-green-100 text-green-700' : 'bg-amber-100 text-amber-700'}">
					{terStatus.data.verified ? t('pr.verified') : t('pr.notVerified')}
				</span>
				<span class="text-xs text-slate-500">{terStatus.data.rows} {t('pr.rows')} · {terStatus.data.source || '—'}</span>
			{/if}
		</div>
		{#if verify}
			<div class="mt-2 rounded border p-3 text-sm {verify.match ? 'border-green-200 bg-green-50' : 'border-red-200 bg-red-50'}">
				<div class="font-medium">{verify.match ? t('pr.match') : t('pr.mismatch')} ({verify.rows}/{verify.expected})</div>
				{#if verify.differences.length}<ul class="mt-1 list-disc pl-5 text-xs">{#each verify.differences as d, i (i)}<li>{d}</li>{/each}</ul>{/if}
				<p class="mt-1 text-xs text-slate-600">{verify.source}</p>
			</div>
		{/if}
		<form class="mt-2" onsubmit={importTER}>
			<textarea bind:value={terCSV} rows="4" placeholder="A,0,5400000,0.5&#10;A,5400000,,1" class="w-full rounded border px-2 py-1 font-mono text-sm"></textarea>
			{#if can('purchase.payroll', 'edit')}<button class="mt-2 rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pr.terImport')}</button>{/if}
		</form>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.category')}</th><th class="text-right">{t('pr.min')}</th><th class="text-right">{t('pr.max')}</th><th class="text-right">{t('pr.rate')}</th></tr></thead>
			<tbody>
				{#each ter.data ?? [] as b (b.id)}
					<tr class="border-t"><td class="py-1">{b.category}</td><td class={cell}>{fmtMoney(b.min)}</td><td class={cell}>{b.max ? fmtMoney(b.max) : '—'}</td><td class={cell}>{b.rate}</td></tr>
				{:else}<tr><td colspan="4" class="py-3 text-slate-500">{t('pr.terEmpty')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.settings')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('pr.settingsHint')}</p>
		<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveSettings}>
			<label class="text-sm">{t('pr.salaryAccount')}<select bind:value={sSalary} class="mt-1 block w-64 rounded border px-2 py-1">
				<option value="">—</option>{#each expenseAccts(acctList) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('pr.pphAccount')}<select bind:value={sPPH} class="mt-1 block w-64 rounded border px-2 py-1">
				<option value="">—</option>{#each liabAccts(acctList) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('pr.cashAccount')}<select bind:value={sCash} class="mt-1 block w-64 rounded border px-2 py-1">
				<option value="">—</option>{#each cashAccts(acctList) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			{#if can('settings', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
		</form>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.honoraria')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('pr.honorariaHint')}</p>
		<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveHonorarium}>
			<label class="text-sm">{t('pr.date')}<input type="date" bind:value={hDate} class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('pr.kind')}<select bind:value={hKind} class="mt-1 block rounded border px-2 py-1">
				<option value="bukan_pegawai">{t('pr.kindNonEmployee')}</option><option value="harian">{t('pr.kindDaily')}</option></select></label>
			<label class="text-sm">{t('pr.recipient')}<input bind:value={hRecipient} maxlength="120" class="mt-1 block w-44 rounded border px-2 py-1" /></label>
			<label class="text-sm">NPWP<input bind:value={hNPWP} maxlength="16" class="mt-1 block w-40 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">{t('pr.gross')}<input bind:value={hGross} inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
			<label class="text-sm">{t('pr.note')}<input bind:value={hNote} maxlength="300" class="mt-1 block w-48 rounded border px-2 py-1" /></label>
			{#if can('purchase.payroll', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pr.add')}</button>{/if}
		</form>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.date')}</th><th>{t('pr.recipient')}</th><th>{t('pr.kind')}</th><th class="text-right">{t('pr.gross')}</th><th class="text-right">{t('pr.dpp')}</th><th class="text-right">PPh 21</th><th>{t('pr.journal')}</th><th></th></tr></thead>
			<tbody>
				{#each honoraria.data ?? [] as h (h.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{h.date}</td><td>{h.recipient}<span class="ml-1 text-xs text-slate-500">{h.note}</span></td>
						<td class="text-xs">{h.kind === 'harian' ? t('pr.kindDaily') : t('pr.kindNonEmployee')}</td>
						<td class={cell}>{fmtMoney(h.gross)}</td><td class={cell}>{fmtMoney(h.dpp)}</td><td class={cell}>{fmtMoney(h.pph21)}</td>
						<td class="text-xs">{h.journal_id ? t('pr.journalDraft') : '—'}</td>
						<td class="text-right">{#if can('purchase.payroll', 'edit')}<button class="rounded border px-2 py-1 text-xs text-red-700" onclick={() => removeHonorarium(h)}>{t('common.delete')}</button>{/if}</td></tr>
				{:else}<tr><td colspan="8" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.pph26')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('pr.pph26Hint')}</p>
		<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={savePPH26}>
			<label class="text-sm">{t('pr.date')}<input type="date" bind:value={pDate} class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('pr.recipient')}<input bind:value={pRecipient} maxlength="120" class="mt-1 block w-44 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('pr.country')}<input bind:value={pCountry} maxlength="60" class="mt-1 block w-32 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('pr.gross')}<input bind:value={pGross} inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
			<label class="text-sm">{t('pr.ratePct')}<input bind:value={pRate} class="mt-1 block w-20 rounded border px-2 py-1 text-right font-mono" /></label>
			<label class="text-sm">{t('pr.note')}<input bind:value={pNote} maxlength="300" class="mt-1 block w-40 rounded border px-2 py-1" /></label>
			{#if can('purchase.payroll', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pr.add')}</button>{/if}
		</form>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.date')}</th><th>{t('pr.recipient')}</th><th>{t('pr.country')}</th><th class="text-right">{t('pr.gross')}</th><th class="text-right">{t('pr.ratePct')}</th><th class="text-right">PPh 26</th><th>{t('pr.journal')}</th><th></th></tr></thead>
			<tbody>
				{#each pph26.data ?? [] as p (p.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{p.date}</td><td>{p.recipient}<span class="ml-1 text-xs text-slate-500">{p.note}</span></td><td>{p.country || '—'}</td>
						<td class={cell}>{fmtMoney(p.gross)}</td><td class={cell}>{p.rate}%</td><td class={cell}>{fmtMoney(p.pph26)}</td>
						<td class="text-xs">{p.journal_id ? t('pr.journalDraft') : '—'}</td>
						<td class="text-right">{#if can('purchase.payroll', 'edit')}<button class="rounded border px-2 py-1 text-xs text-red-700" onclick={() => removePPH26(p)}>{t('common.delete')}</button>{/if}</td></tr>
				{:else}<tr><td colspan="8" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.calc')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('pr.calcHint')}</p>
		<form class="mt-2 rounded border bg-white p-4" onsubmit={calculate}>
			<label class="text-sm">{t('pr.period')}<input type="month" bind:value={period} class="ml-1 rounded border px-2 py-1" /></label>
			<div class="mt-3 overflow-x-auto"><table class="w-full text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.code')}</th><th>{t('pr.name')}</th><th>{t('pr.ptkp')}</th><th class="text-right">{t('pr.gross')}</th></tr></thead>
				<tbody>
					{#each employees.data ?? [] as e (e.id)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{e.code}</td><td>{e.name}{#if e.dtp}<span class="ml-1 text-xs text-green-700">{t('pr.dtp')}</span>{/if}</td><td>{e.ptkp_status}</td>
							<td class="text-right"><input bind:value={gross[e.id]} inputmode="decimal" class="w-36 rounded border px-2 py-1 text-right font-mono" /></td></tr>
					{:else}<tr><td colspan="4" class="py-3 text-slate-500">{t('pr.addFirst')}</td></tr>{/each}
				</tbody>
			</table></div>
			{#if can('purchase.payroll', 'create')}<button class="mt-3 rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pr.calcSave')}</button>{/if}
		</form>
		{#if run.data}
			{#if run.data.journal_id}<p class="mt-2 text-xs text-slate-500">{t('pr.journalNote')}</p>{/if}
			<div class="mt-3 overflow-x-auto"><table class="w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.code')}</th><th>{t('pr.name')}</th><th>{t('pr.category')}</th><th class="text-right">{t('pr.gross')}</th>
					{#if run.data.method === 'annual'}<th class="text-right">{t('pr.annualGross')}</th><th class="text-right">{t('pr.pkp')}</th><th class="text-right">{t('pr.annualTax')}</th><th class="text-right">{t('pr.withheld')}</th>
					{:else}<th class="text-right">{t('pr.rate')}</th>{/if}
					<th class="text-right">PPh 21</th><th class="text-right">{t('pr.dtp')}</th></tr></thead>
				<tbody>
					{#each run.data.lines as l (l.employee_id)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{l.code}</td><td>{l.name}</td><td>{l.ter_category}</td>
							<td class={cell}>{fmtMoney(l.gross)}</td>
							{#if run.data.method === 'annual'}<td class={cell}>{fmtMoney(l.annual_gross ?? '0')}</td><td class={cell}>{fmtMoney(l.pkp ?? '0')}</td><td class={cell}>{fmtMoney(l.annual_tax ?? '0')}</td><td class={cell}>{fmtMoney(l.withheld ?? '0')}</td>
							{:else}<td class={cell}>{l.rate}</td>{/if}
							<td class={cell}>{fmtMoney(l.pph21)}</td><td class={cell}>{fmtMoney(l.dtp_amount)}</td></tr>
					{/each}
					<tr class="border-t bg-slate-50 font-medium"><td colspan="3" class="py-1">{t('pr.total')}</td><td class={cell}>{fmtMoney(run.data.gross)}</td>
						{#if run.data.method === 'annual'}<td colspan="4"></td>{:else}<td></td>{/if}
						<td class={cell}>{fmtMoney(run.data.pph21)}</td><td class={cell}>{fmtMoney(run.data.dtp_amount)}</td></tr>
				</tbody>
			</table></div>
		{:else if run.isError}<p class="mt-3 text-sm text-slate-500">{t('pr.noRun')}</p>{/if}
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.runs')}</h2>
		<label class="mt-1 block text-sm">{t('cal.year')}<input type="number" min="2000" max="2100" bind:value={year} class="ml-1 w-24 rounded border px-2 py-1" /></label>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.period')}</th><th class="text-right">{t('pr.gross')}</th><th class="text-right">PPh 21</th><th class="text-right">{t('pr.dtp')}</th></tr></thead>
			<tbody>
				{#each runs.data ?? [] as r (r.period)}
					<tr class="border-t"><td class="py-1 font-mono text-xs"><button class="underline" onclick={() => (period = r.period)}>{r.period}</button></td>
						<td class={cell}>{fmtMoney(r.gross)}</td><td class={cell}>{fmtMoney(r.pph21)}</td><td class={cell}>{fmtMoney(r.dtp_amount)}</td></tr>
				{:else}<tr><td colspan="4" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('pr.a1')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('pr.a1Hint')}</p>
		<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={(ev) => { ev.preventDefault(); issueA1(); }}>
			<label class="text-sm">{t('cal.year')}<input type="number" min="2000" max="2100" bind:value={year} class="mt-1 block w-24 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('pr.a1Date')}<input type="date" bind:value={a1Date} class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('pr.a1Signer')}<input bind:value={a1Signer} maxlength="120" class="mt-1 block w-48 rounded border px-2 py-1" /></label>
			{#if can('purchase.payroll', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('pr.a1IssueAll')}</button>{/if}
			<button type="button" class="rounded border px-3 py-2 text-sm" onclick={exportA1} disabled={!a1.data?.slips.length}>{t('pr.a1Csv')}</button>
		</form>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('pr.a1No')}</th><th>{t('pr.date')}</th><th>{t('pr.name')}</th><th class="text-right">{t('pr.annualGross')}</th><th class="text-right">{t('pr.annualTax')}</th><th></th></tr></thead>
			<tbody>
				{#each a1.data?.slips ?? [] as s (s.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{s.number}</td><td class="font-mono text-xs">{s.issue_date}</td><td>{s.name}</td>
						<td class={cell}>{fmtMoney(s.gross_total)}</td><td class={cell}>{fmtMoney(s.annual_tax)}</td>
						<td class="space-x-1 text-right"><button class="rounded border px-2 py-1 text-xs" onclick={() => printA1(s)}>{t('pr.a1Print')}</button>
							{#if can('purchase.payroll', 'delete')}<button class="rounded border px-2 py-1 text-xs text-red-700" onclick={() => removeA1(s)}>{t('common.delete')}</button>{/if}</td></tr>
				{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
		{#each a1.data?.pending ?? [] as p (p.employee_id)}
			<p class="mt-1 text-sm">{p.code} · {p.name}
				{#if p.ready}{#if can('purchase.payroll', 'create')}<button class="ml-2 rounded border px-2 py-1 text-xs" onclick={() => issueA1(p.employee_id)}>{t('pr.a1Issue')}</button>{/if}
				{:else}<span class="ml-2 text-xs text-amber-700">{t('pr.a1NoDec')}</span>{/if}</p>
		{/each}
	</section>

	{#if a1Sheet}
		{@const s = a1Sheet}
		<section class="a1-sheet mt-8 rounded border bg-white p-6 text-sm">
			<h2 class="text-lg font-semibold">{t('pr.a1Title')} — {s.number}</h2>
			<p class="text-xs text-slate-500">{t('pr.a1Year')} {s.year} · {t('pr.a1Date')} {s.issue_date}</p>
			<div class="mt-3 grid grid-cols-2 gap-x-6 gap-y-1">
				<div><b>{t('pr.a1Payer')}</b>: {a1.data?.company_name} · NPWP {a1.data?.company_npwp || '—'}</div>
				<div><b>{t('pr.a1Recipient')}</b>: {s.name} · NPWP {s.npwp || '—'} · NIK {s.nik || '—'} · {s.ptkp_status}</div>
			</div>
			<table class="mt-3 w-full [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th>{t('pr.period')}</th><th class="text-right">{t('pr.gross')}</th><th class="text-right">PPh 21</th></tr></thead>
				<tbody>{#each s.months as m (m.period)}<tr class="border-t"><td class="font-mono text-xs">{m.period}</td><td class={cell}>{fmtMoney(m.gross)}</td><td class={cell}>{fmtMoney(m.pph21)}</td></tr>{/each}</tbody>
			</table>
			<dl class="mt-3 grid grid-cols-[1fr_auto] gap-x-6 gap-y-1">
				<dt>{t('pr.annualGross')}</dt><dd class={cell}>{fmtMoney(s.gross_total)}</dd>
				<dt>{t('pr.a1BiayaJabatan')}</dt><dd class={cell}>{fmtMoney(s.biaya_jabatan)}</dd>
				<dt>PTKP ({s.ptkp_status})</dt><dd class={cell}>{fmtMoney(s.ptkp_amount)}</dd>
				<dt>{t('pr.pkp')}</dt><dd class={cell}>{fmtMoney(s.pkp)}</dd>
				<dt>{t('pr.annualTax')}</dt><dd class={cell}>{fmtMoney(s.annual_tax)}</dd>
				<dt>{t('pr.a1JanNov')}</dt><dd class={cell}>{fmtMoney(s.withheld_jan_nov)}</dd>
				<dt>{t('pr.a1Dec')}</dt><dd class={cell}>{fmtMoney(s.pph21_december)}</dd>
				<dt>{t('pr.dtp')}</dt><dd class={cell}>{fmtMoney(s.dtp_total)}</dd>
			</dl>
			<p class="mt-6">{t('pr.a1SignedBy')}: <b>{s.signer_name}</b></p>
		</section>
	{/if}
</div>
