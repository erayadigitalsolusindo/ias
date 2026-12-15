<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Asset = { id: string; number: string; name: string; category: string; memo: string; acquired_on: string; in_service_on: string; cost: string; salvage: string;
		life_months: number; method: string; rate_bp: number; bill_number: string | null; acq_journal_id: string | null; status: string; disposed_on: string | null;
		disposal_proceeds: string | null; disposal_number: string | null; disposal_journal_id: string | null; accum: string; book: string; depr_months: number };
	type Settings = { asset_account_id: string | null; accum_account_id: string | null; depr_expense_account_id: string | null; gain_loss_account_id: string | null };
	type Run = { period: string; total: string; assets: number; journal_id: string | null; journal_status: string | null };
	type SchedRow = { asset_id: string; number: string; name: string; period: string; amount: string; accum_after: string; book_after: string; posted: boolean };
	type Register = { as_of: string; assets: Asset[]; total_cost: string; total_accum: string; total_book: string };
	type Account = { id: string; code: string; name: string; class: string; is_cash_bank: boolean; is_group: boolean; subledger?: string; depr_method?: string | null };

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	let year = $state(Number(todayISO().slice(0, 4)));
	let asOf = $state(todayISO());

	const assets = createQuery(() => ({ queryKey: ['assets', co.active], queryFn: () => api<Asset[]>('/api/assets') }));
	const settings = createQuery(() => ({ queryKey: ['asset-settings', co.active], queryFn: () => api<Settings>('/api/assets/settings') }));
	const runs = createQuery(() => ({ queryKey: ['asset-runs', co.active], queryFn: () => api<Run[]>('/api/assets/depreciation') }));
	const sched = createQuery(() => ({ queryKey: ['asset-schedule', co.active, year], queryFn: () => api<SchedRow[]>(`/api/assets/schedule?year=${year}`) }));
	const reg = createQuery(() => ({ queryKey: ['asset-register', co.active, asOf], queryFn: () => api<Register>(`/api/assets/register?as_of=${asOf}`) }));
	const accounts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Account[] }>('/api/accounts') }));
	const acctList = $derived((accounts.data?.accounts ?? []).filter((a) => !a.is_group));
	const byClass = (cls: string[]) => acctList.filter((a) => cls.includes(a.class));
	const refresh = () => qc.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith('asset') });

	// --- setelan akun
	let sAsset = $state(''), sAccum = $state(''), sExp = $state(''), sGL = $state(''), sInit = $state(false);
	$effect(() => {
		if (settings.data && !sInit) {
			sAsset = settings.data.asset_account_id ?? ''; sAccum = settings.data.accum_account_id ?? '';
			sExp = settings.data.depr_expense_account_id ?? ''; sGL = settings.data.gain_loss_account_id ?? ''; sInit = true;
		}
	});
	// Setelan belum ada: usulkan akun dari COA baku (aset bermetode depresiasi terakhir, akumulasinya, beban penyusutan, laba/rugi lain-lain). Tetap perlu disimpan.
	$effect(() => {
		if (!sInit || !acctList.length || sAsset || sAccum || sExp || sGL) return;
		const fa = acctList.filter((a) => a.subledger === 'fixed_asset' && a.depr_method).at(-1);
		sAsset = fa?.id ?? '';
		sAccum = acctList.find((a) => a.class === 'asset' && /akumulasi|accumulated/i.test(a.name) && fa && a.name.includes(fa.name.split(' ')[0]))?.id ?? '';
		sExp = acctList.find((a) => a.class === 'expense' && /penyusutan|depreciation/i.test(a.name))?.id ?? '';
		sGL = acctList.find((a) => a.class === 'revenue' && /lain/i.test(a.name))?.id ?? '';
	});
	async function saveSettings(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			await api('/api/assets/settings', { asset_account_id: sAsset, accum_account_id: sAccum, depr_expense_account_id: sExp, gain_loss_account_id: sGL }, 'PUT');
			info = t('as.settingsSaved'); await refresh();
		} catch (x) { error = errKey(x); }
	}

	// --- aset (tambah/ubah)
	let editID = $state(''), fName = $state(''), fCat = $state(''), fMemo = $state(''), fAcq = $state(todayISO()), fSvc = $state(''), fCost = $state(''), fSalv = $state('0');
	let fLife = $state(60), fMethod = $state('straight_line'), fRate = $state('25');
	function reset() { editID = ''; fName = ''; fCat = ''; fMemo = ''; fAcq = todayISO(); fSvc = ''; fCost = ''; fSalv = '0'; fLife = 60; fMethod = 'straight_line'; fRate = '25'; }
	function edit(a: Asset) {
		editID = a.id; fName = a.name; fCat = a.category; fMemo = a.memo; fAcq = a.acquired_on; fSvc = a.in_service_on; fCost = a.cost; fSalv = a.salvage;
		fLife = a.life_months; fMethod = a.method; fRate = String(a.rate_bp / 100);
	}
	const payload = () => ({ name: fName, category: fCat, memo: fMemo, acquired_on: fAcq, in_service_on: fSvc || fAcq, cost: fCost, salvage: fSalv || '0',
		life_months: Number(fLife), method: fMethod, rate_bp: fMethod === 'declining_balance' ? Math.round(Number(fRate) * 100) : 0 });
	async function saveAsset(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			if (editID) await api(`/api/assets/${editID}`, payload(), 'PUT');
			else await api('/api/assets', payload(), 'POST');
			reset(); info = t('as.saved'); await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function removeAsset(a: Asset) {
		error = ''; info = '';
		try { await api(`/api/assets/${a.id}`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
	const editable = (a: Asset) => a.status === 'active' && a.depr_months === 0;

	// --- pelepasan
	let dispID = $state(''), dDate = $state(todayISO()), dProceeds = $state('0'), dAcct = $state('');
	async function dispose(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			await api(`/api/assets/${dispID}/dispose`, { date: dDate, proceeds: dProceeds || '0', account_id: Number(dProceeds) > 0 ? dAcct : null }, 'POST');
			dispID = ''; dProceeds = '0'; info = t('as.disposed'); await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function undoDisposal(a: Asset) {
		error = ''; info = '';
		try { await api(`/api/assets/${a.id}/dispose`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}

	// --- penyusutan
	let through = $state(todayISO().slice(0, 7));
	async function runDepr(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			const r = await api<{ periods: string[] }>('/api/assets/depreciation', { through }, 'POST');
			info = `${t('as.deprDone')}: ${r.periods.length}`; await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function removeRun(r: Run) {
		error = ''; info = '';
		try { await api(`/api/assets/depreciation/${r.period}`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
	const methodLabel = (m: string) => (m === 'declining_balance' ? t('as.declining') : m === 'double_declining' ? t('as.ddb') : m === 'sum_of_years' ? t('as.syd') : t('as.straight'));
	function exportSchedule() {
		downloadCsv(`jadwal-penyusutan-${year}.csv`, ['number', 'name', 'period', 'amount', 'accum_after', 'book_after', 'posted'],
			(sched.data ?? []).map((r) => [r.number, r.name, r.period, r.amount, r.accum_after, r.book_after, r.posted ? 1 : 0]));
	}
	function exportRegister() {
		downloadCsv(`daftar-aset-${asOf}.csv`, ['number', 'name', 'category', 'acquired_on', 'cost', 'accum', 'book'],
			(reg.data?.assets ?? []).map((a) => [a.number, a.name, a.category, a.acquired_on, a.cost, a.accum, a.book]));
	}
	const cell = 'text-right font-mono';
	const sel = 'mt-1 block w-64 rounded border px-2 py-1';
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('as.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('as.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	<section class="mt-6">
		<h2 class="font-medium">{t('as.settings')}</h2>
		<form class="mt-2 flex flex-wrap items-end gap-3" onsubmit={saveSettings}>
			<label class="text-sm">{t('as.assetAccount')}<select bind:value={sAsset} required class={sel}><option value=""></option>{#each byClass(['asset']) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('as.accumAccount')}<select bind:value={sAccum} required class={sel}><option value=""></option>{#each byClass(['asset']) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('as.expenseAccount')}<select bind:value={sExp} required class={sel}><option value=""></option>{#each byClass(['expense', 'cogs', 'other_expense']) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('as.gainLossAccount')}<select bind:value={sGL} required class={sel}><option value=""></option>{#each byClass(['revenue', 'other_revenue', 'expense', 'other_expense']) as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			{#if can('settings', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('as.save')}</button>{/if}
		</form>
	</section>

	{#if can('purchase.assets', 'create')}
		<section class="mt-8">
			<h2 class="font-medium">{editID ? t('as.edit') : t('as.add')}</h2>
			<form class="mt-2 flex flex-wrap items-end gap-3" onsubmit={saveAsset}>
				<label class="text-sm">{t('as.name')}<input bind:value={fName} required maxlength="200" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('as.category')}<input bind:value={fCat} maxlength="100" class="mt-1 block w-36 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('as.acquiredOn')}<input type="date" bind:value={fAcq} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('as.inServiceOn')}<input type="date" bind:value={fSvc} class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('as.cost')}<input bind:value={fCost} required inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
				<label class="text-sm">{t('as.salvage')}<input bind:value={fSalv} inputmode="decimal" class="mt-1 block w-32 rounded border px-2 py-1 text-right font-mono" /></label>
				<label class="text-sm">{t('as.life')}<input type="number" min="1" max="600" bind:value={fLife} required class="mt-1 block w-24 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('as.method')}<select bind:value={fMethod} class="mt-1 block rounded border px-2 py-1"><option value="straight_line">{t('as.straight')}</option><option value="declining_balance">{t('as.declining')}</option><option value="double_declining">{t('as.ddb')}</option><option value="sum_of_years">{t('as.syd')}</option></select></label>
				{#if fMethod === 'declining_balance'}<label class="text-sm">{t('as.rate')}<input bind:value={fRate} inputmode="decimal" class="mt-1 block w-20 rounded border px-2 py-1 text-right" /></label>{/if}
				<label class="text-sm">{t('sl.memo')}<input bind:value={fMemo} maxlength="500" class="mt-1 block w-48 rounded border px-2 py-1" /></label>
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('as.save')}</button>
				{#if editID}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={reset}>{t('as.cancel')}</button>{/if}
			</form>
			<p class="mt-1 text-xs text-slate-500">{t('as.fromBillHint')}</p>
		</section>
	{/if}

	<section class="mt-8">
		<h2 class="font-medium">{t('as.list')}</h2>
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('as.number')}</th><th>{t('as.name')}</th><th>{t('as.acquiredOn')}</th><th class="text-right">{t('as.cost')}</th><th class="text-right">{t('as.accum')}</th><th class="text-right">{t('as.book')}</th><th>{t('as.method')}</th><th>{t('as.status')}</th><th></th></tr></thead>
			<tbody>
				{#each assets.data ?? [] as a (a.id)}
					<tr class="border-t align-top">
						<td class="py-1 font-mono">{a.number}</td>
						<td>{a.name}{#if a.category}<span class="text-xs text-slate-500"> · {a.category}</span>{/if}{#if a.bill_number}<span class="text-xs text-slate-500"> · {a.bill_number}</span>{/if}</td>
						<td>{a.acquired_on}</td>
						<td class={cell}>{fmtMoney(a.cost)}</td><td class={cell}>{fmtMoney(a.accum)}</td><td class={cell}>{fmtMoney(a.book)}</td>
						<td>{methodLabel(a.method)} · {a.life_months} {t('as.months')}</td>
						<td>{a.status === 'disposed' ? `${t('as.statusDisposed')} ${a.disposed_on}` : t('as.statusActive')}</td>
						<td class="space-x-2 whitespace-nowrap text-right">
							{#if a.acq_journal_id}<a class="text-orange-700 hover:underline" href={`/journals/${a.acq_journal_id}`}>{t('as.acqJournal')}</a>{/if}
							{#if a.disposal_journal_id}<a class="text-orange-700 hover:underline" href={`/journals/${a.disposal_journal_id}`}>{t('as.dispJournal')}</a>{/if}
							{#if a.status === 'active' && can('purchase.assets', 'edit')}<button class="text-orange-700 hover:underline" onclick={() => (dispID = dispID === a.id ? '' : a.id)}>{t('as.dispose')}</button>{/if}
							{#if a.status === 'disposed' && can('purchase.assets', 'edit')}<button class="text-orange-700 hover:underline" onclick={() => undoDisposal(a)}>{t('as.undoDispose')}</button>{/if}
							{#if editable(a) && can('purchase.assets', 'edit')}<button class="text-orange-700 hover:underline" onclick={() => edit(a)}>{t('as.edit')}</button>{/if}
							{#if editable(a) && can('purchase.assets', 'delete')}<button class="text-red-600 hover:underline" onclick={() => removeAsset(a)}>{t('as.delete')}</button>{/if}
						</td>
					</tr>
					{#if dispID === a.id}
						<tr><td colspan="9" class="bg-slate-50 p-3">
							<form class="flex flex-wrap items-end gap-3" onsubmit={dispose}>
								<label class="text-sm">{t('as.dispDate')}<input type="date" bind:value={dDate} required class="mt-1 block rounded border px-2 py-1" /></label>
								<label class="text-sm">{t('as.proceeds')}<input bind:value={dProceeds} inputmode="decimal" class="mt-1 block w-36 rounded border px-2 py-1 text-right font-mono" /></label>
								{#if Number(dProceeds) > 0}<label class="text-sm">{t('as.proceedsAccount')}<select bind:value={dAcct} required class={sel}><option value=""></option>{#each byClass(['asset']) as x (x.id)}<option value={x.id}>{x.code} {x.name}</option>{/each}</select></label>{/if}
								<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('as.dispose')}</button>
							</form>
							<p class="mt-1 text-xs text-slate-500">{t('as.disposeHint')}</p>
						</td></tr>
					{/if}
				{/each}
			</tbody>
		</table>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('as.depreciation')}</h2>
		<p class="text-xs text-slate-500">{t('as.deprHint')}</p>
		{#if can('purchase.assets', 'create')}
			<form class="mt-2 flex items-end gap-3" onsubmit={runDepr}>
				<label class="text-sm">{t('as.through')}<input type="month" bind:value={through} required class="mt-1 block rounded border px-2 py-1" /></label>
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('as.runDepr')}</button>
			</form>
		{/if}
		<table class="mt-3 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('as.period')}</th><th class="text-right">{t('as.assetsCount')}</th><th class="text-right">{t('as.deprAmount')}</th><th>{t('as.journal')}</th><th></th></tr></thead>
			<tbody>
				{#each runs.data ?? [] as r, i (r.period)}
					<tr class="border-t">
						<td class="py-1">{r.period}</td><td class={cell}>{r.assets}</td><td class={cell}>{fmtMoney(r.total)}</td>
						<td>{#if r.journal_id}<a class="text-orange-700 hover:underline" href={`/journals/${r.journal_id}`}>{r.journal_status === 'posted' ? t('as.posted') : t('as.draft')}</a>{:else}-{/if}</td>
						<td class="text-right">{#if i === 0 && r.journal_status !== 'posted' && can('purchase.assets', 'delete')}<button class="text-red-600 hover:underline" onclick={() => removeRun(r)}>{t('as.delete')}</button>{/if}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</section>

	<section class="mt-8">
		<div class="flex items-end justify-between">
			<h2 class="font-medium">{t('as.schedule')}</h2>
			<span class="flex items-end gap-3">
				<label class="text-sm">{t('as.year')}<input type="number" bind:value={year} min="2000" max="2100" class="mt-1 block w-24 rounded border px-2 py-1" /></label>
				<button class="rounded border px-3 py-1 text-sm" onclick={exportSchedule}>CSV</button>
			</span>
		</div>
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('as.period')}</th><th>{t('as.number')}</th><th>{t('as.name')}</th><th class="text-right">{t('as.deprAmount')}</th><th class="text-right">{t('as.accum')}</th><th class="text-right">{t('as.book')}</th><th>{t('as.status')}</th></tr></thead>
			<tbody>
				{#each sched.data ?? [] as r (r.asset_id + r.period)}
					<tr class="border-t"><td class="py-1">{r.period}</td><td class="font-mono">{r.number}</td><td>{r.name}</td><td class={cell}>{fmtMoney(r.amount)}</td><td class={cell}>{fmtMoney(r.accum_after)}</td><td class={cell}>{fmtMoney(r.book_after)}</td><td>{r.posted ? t('as.deprPosted') : t('as.deprPlanned')}</td></tr>
				{/each}
			</tbody>
		</table>
	</section>

	<section class="mt-8">
		<div class="flex items-end justify-between">
			<h2 class="font-medium">{t('as.register')}</h2>
			<span class="flex items-end gap-3">
				<label class="text-sm">{t('as.asOf')}<input type="date" bind:value={asOf} class="mt-1 block rounded border px-2 py-1" /></label>
				<button class="rounded border px-3 py-1 text-sm" onclick={exportRegister}>CSV</button>
			</span>
		</div>
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('as.number')}</th><th>{t('as.name')}</th><th class="text-right">{t('as.cost')}</th><th class="text-right">{t('as.accum')}</th><th class="text-right">{t('as.book')}</th></tr></thead>
			<tbody>
				{#each reg.data?.assets ?? [] as a (a.id)}
					<tr class="border-t"><td class="py-1 font-mono">{a.number}</td><td>{a.name}</td><td class={cell}>{fmtMoney(a.cost)}</td><td class={cell}>{fmtMoney(a.accum)}</td><td class={cell}>{fmtMoney(a.book)}</td></tr>
				{/each}
			</tbody>
			{#if reg.data}<tfoot class="border-t font-semibold"><tr><td colspan="2" class="py-1 text-right">{t('sl.total')}</td><td class={cell}>{fmtMoney(reg.data.total_cost)}</td><td class={cell}>{fmtMoney(reg.data.total_accum)}</td><td class={cell}>{fmtMoney(reg.data.total_book)}</td></tr></tfoot>{/if}
		</table>
	</section>
</div>
