<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';
	import Letterhead from '#lib/Letterhead.svelte';

	type G = { id: string; code: string; name: string; class: string };
	type CA = { company_id: string; company_name: string; id: string; code: string; name: string; class: string; group_account_id: string | null };
	type R = { code: string; name: string; class: string; amount: string; by_company?: { company_id: string; amount: string }[] };
	type Rep = {
		companies: { id: string; name: string }[]; trial_balance: R[]; income: R[];
		total_debit: string; total_credit: string; assets: string; liabilities: string; equity: string;
		current_earnings: string; net_profit: string; balanced: boolean; unmapped: number;
		eliminations: { seller_id: string; buyer_id: string; sales: string; purchases: string; eliminated_sales: string; receivable: string; payable: string; eliminated_balance: string; sales_diff: string; balance_diff: string;
			lines: { company_id: string; code: string; name: string; class: string; amount: string }[] }[];
	};
	const classes = ['asset', 'liability', 'equity', 'revenue', 'expense'];

	const qc = useQueryClient();
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	let from = $state(fiscalStartISO()), to = $state(todayISO());
	let code = $state(''), name = $state(''), cls = $state('asset'), error = $state(''), onlyUnmapped = $state(false);

	const groups = createQuery(() => ({ queryKey: ['group-accounts', co.active], queryFn: () => api<{ accounts: G[] }>('/api/group/accounts') }));
	const cas = createQuery(() => ({ queryKey: ['group-company-accounts', co.active], queryFn: () => api<{ accounts: CA[] }>('/api/group/company-accounts') }));
	let picked = $state<string[]>([]); // kosong = semua perusahaan
	const qs = $derived(`from=${from}&to=${to}${picked.length ? `&companies=${picked.join(',')}` : ''}`);
	const rep = createQuery(() => ({ queryKey: ['group-report', co.active, qs], queryFn: () => api<Rep>(`/api/group/reports?${qs}`) }));
	type Own = { key: string; name: string; own: boolean; sold_qty: number; revenue: string; cost: string; margin: string; stock_value: string };
	const owners = createQuery(() => ({ queryKey: ['group-owners', co.active, qs], queryFn: () => api<{ rows: Own[]; revenue: string; cost: string; margin: string }>(`/api/group/reports/owners?${qs}`) }));
	let autoMsg = $state('');
	async function autoMap() {
		error = autoMsg = '';
		try {
			const r = await api<{ mapped: number; left: number }>('/api/group/auto-map', {});
			autoMsg = t('grp.autoDone').replace('{n}', String(r.mapped)).replace('{m}', String(r.left));
		} catch (x) { error = errKey(x); }
		for (const k of ['group-company-accounts', 'group-report', 'group-owners']) await qc.invalidateQueries({ queryKey: [k] });
	}

	const caList = $derived(cas.data?.accounts ?? []);
	const orgCompanies = $derived([...new Map(caList.map((a) => [a.company_id, a.company_name])).entries()]);
	const unmappedCount = $derived(caList.filter((a) => !a.group_account_id).length);
	const shownAccounts = $derived(onlyUnmapped ? caList.filter((a) => !a.group_account_id) : caList);
	const groupList = $derived(groups.data?.accounts ?? []); // dibaca saat mount: data kueri yang baru dibaca di dalam baris tabel tidak ikut diperbarui
	async function addGroup(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api('/api/group/accounts', { code, name, class: cls });
			code = name = '';
			await qc.invalidateQueries({ queryKey: ['group-accounts'] });
		} catch (x) { error = errKey(x); }
	}
	async function delGroup(g: G) {
		if (!(await ask(t('grp.confirmDelete'), 'danger'))) return;
		error = '';
		try {
			await api(`/api/group/accounts/${g.id}`, undefined, 'DELETE');
		} catch (x) { error = errKey(x); }
		for (const k of ['group-accounts', 'group-company-accounts', 'group-report']) await qc.invalidateQueries({ queryKey: [k] });
	}
	// Baris tanpa akun grup dinamai server dalam bahasa Indonesia; kodenya selalu "—".
	const rowName = (r: { code: string; name: string; class: string }) => (r.code === '—' ? `${t('grp.notMapped')} (${te(`cls.${r.class}`)})` : r.name);
	function exportCsv() {
		const d = rep.data;
		if (!d) return;
		downloadCsv(`neraca-saldo-gabungan-${to}.csv`, [t('coa.code'), t('grp.groupAccount'), t('coa.class'), t('grp.amount'), ...d.companies.map((c) => c.name)],
			d.trial_balance.map((r) => [r.code, rowName(r), te(`cls.${r.class}`), r.amount, ...d.companies.map((c) => r.by_company?.find((b) => b.company_id === c.id)?.amount ?? '0.00')]));
	}
	async function setMap(a: CA, gid: string) {
		error = '';
		try {
			await api('/api/group/map', { company_id: a.company_id, account_id: a.id, group_account_id: gid || null }, 'PUT');
		} catch (x) { error = errKey(x); }
		await qc.invalidateQueries({ queryKey: ['group-company-accounts'] });
		await qc.invalidateQueries({ queryKey: ['group-report'] });
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<Letterhead class="mb-3 hidden border-b pb-3 print:flex" />
	<h1 class="text-2xl font-semibold">{t('grp.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('grp.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if groups.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(groups.error))}</p>{/if}
	{#if cas.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(cas.error))}</p>{/if}
	{#if rep.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(rep.error))}</p>{/if}

	<section class="mt-6">
		<div class="mt-4 flex items-end gap-2">
			<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
			<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
			{#if orgCompanies.length > 1}
				<div class="text-sm">{t('grp.pick')}
					{#each orgCompanies as [id, nm]}<label class="ml-2 inline-flex items-center gap-1"><input type="checkbox" checked={picked.includes(id)} onchange={() => (picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id])} />{nm}</label>{/each}
				</div>
			{/if}
			<button type="button" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" onclick={exportCsv}>{t('grp.exportCsv')}</button>
			<button type="button" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" onclick={printPage}>{t('grp.print')}</button>
		</div>
		{#if rep.data}
			{@const d = rep.data}
			<p class="mt-3 text-sm text-slate-500">{t('grp.companies')}: {d.companies.map((c) => c.name).join(', ')}</p>
			{#if d.unmapped > 0}<p class="mt-2 rounded bg-amber-50 p-2 text-sm text-amber-800">{t('grp.unmapped')}: {d.unmapped}</p>{/if}
			<p class="mt-2 text-sm {d.balanced ? 'text-green-700' : 'text-red-600'}">{d.balanced ? t('grp.balanced') : t('grp.notBalanced')}</p>

			{#if d.eliminations.length}
				{@const nm = (id: string) => d.companies.find((c) => c.id === id)?.name ?? id}
				<h2 class="mt-5 font-medium">{t('grp.elim')}</h2>
				<p class="mt-1 text-xs text-slate-500">{t('grp.elimHint')}</p>
				{#each d.eliminations as e}
					<div class="mt-2 rounded border bg-white p-3 text-sm">
						<p class="font-medium">{nm(e.seller_id)} → {nm(e.buyer_id)}</p>
						<p class="flex justify-between"><span>{t('grp.elimSales')}</span><span>{fmtMoney(e.sales, loc)} / {fmtMoney(e.purchases, loc)} → {fmtMoney(e.eliminated_sales, loc)}</span></p>
						<p class="flex justify-between"><span>{t('grp.elimBalance')}</span><span>{fmtMoney(e.receivable, loc)} / {fmtMoney(e.payable, loc)} → {fmtMoney(e.eliminated_balance, loc)}</span></p>
						{#each e.lines as l}<p class="flex justify-between text-xs text-slate-600"><span>{nm(l.company_id)}: {l.code} {l.name}</span><span>{fmtMoney(l.amount, loc)}</span></p>{/each}
						{#if Number(e.sales_diff) !== 0 || Number(e.balance_diff) !== 0}
							<p class="mt-1 rounded bg-amber-50 p-2 text-amber-800">{t('grp.elimDiff')}: {fmtMoney(e.sales_diff, loc)} / {fmtMoney(e.balance_diff, loc)}</p>
						{/if}
					</div>
				{/each}
			{/if}

			<h2 class="mt-5 font-medium">{t('grp.trial')}</h2>
			<table class="mt-2 w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('coa.code')}</th><th>{t('coa.name')}</th><th>{t('coa.class')}</th><th class="text-right">{t('grp.amount')}</th></tr></thead>
				<tbody>
					{#each d.trial_balance as r}<tr class="border-t"><td class="py-1 font-mono text-xs">{r.code}</td><td>{rowName(r)}</td><td>{te(`cls.${r.class}`)}</td><td class="text-right">{fmtMoney(r.amount, loc)}</td></tr>{/each}
					<tr class="border-t font-medium"><td colspan="3" class="py-1">{t('grp.total')}</td><td class="text-right">{fmtMoney(d.total_debit, loc)} / {fmtMoney(d.total_credit, loc)}</td></tr>
				</tbody>
			</table>

			<div class="mt-5 grid gap-3 sm:grid-cols-2">
				<div class="rounded border bg-white p-4 text-sm">
					<h2 class="font-medium">{t('grp.bs')}</h2>
					<p class="mt-2 flex justify-between"><span>{t('grp.assets')}</span><span>{fmtMoney(d.assets, loc)}</span></p>
					<p class="flex justify-between"><span>{t('grp.liabilities')}</span><span>{fmtMoney(d.liabilities, loc)}</span></p>
					<p class="flex justify-between"><span>{t('grp.equity')}</span><span>{fmtMoney(d.equity, loc)}</span></p>
				</div>
				<div class="rounded border bg-white p-4 text-sm">
					<h2 class="font-medium">{t('grp.income')}</h2>
					{#each d.income as r}<p class="mt-1 flex justify-between"><span>{rowName(r)}</span><span>{fmtMoney(r.amount, loc)}</span></p>{/each}
					<p class="mt-2 flex justify-between border-t pt-1 font-medium"><span>{t('grp.net')}</span><span>{fmtMoney(d.net_profit, loc)}</span></p>
				</div>
			</div>
			<p class="mt-2 text-xs text-slate-500">{t('grp.signHint')}</p>
		{/if}
	</section>
	<section class="mt-8">
		<h2 class="font-medium">{t('grp.owners')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('grp.ownersHint')}</p>
		{#if owners.data}
			<table class="mt-2 w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('grp.owner')}</th><th class="text-right">{t('grp.sold')}</th><th class="text-right">{t('grp.revenue')}</th><th class="text-right">{t('grp.cost')}</th><th class="text-right">{t('grp.margin')}</th><th class="text-right">{t('grp.stock')}</th></tr></thead>
				<tbody>
					{#each owners.data.rows as o (o.key)}
						<tr class="border-t"><td class="py-1">{o.own ? t('grp.ownGoods') : o.name}</td><td class="text-right">{o.sold_qty}</td><td class="text-right">{fmtMoney(o.revenue, loc)}</td><td class="text-right">{fmtMoney(o.cost, loc)}</td><td class="text-right">{fmtMoney(o.margin, loc)}</td><td class="text-right">{fmtMoney(o.stock_value, loc)}</td></tr>
					{/each}
					<tr class="border-t font-medium"><td class="py-1">{t('grp.total')}</td><td></td><td class="text-right">{fmtMoney(owners.data.revenue, loc)}</td><td class="text-right">{fmtMoney(owners.data.cost, loc)}</td><td class="text-right">{fmtMoney(owners.data.margin, loc)}</td><td></td></tr>
				</tbody>
			</table>
		{/if}
	</section>
	<section class="mt-8">
		<h2 class="font-medium">{t('grp.tab.map')}</h2>
		<form class="mt-2 flex flex-wrap items-end gap-2 rounded border bg-white p-4" onsubmit={addGroup}>
			<label class="text-sm">{t('coa.code')}<input bind:value={code} maxlength="20" required class="mt-1 block w-24 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('coa.name')}<input bind:value={name} maxlength="150" required class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('coa.class')}<select bind:value={cls} class="mt-1 block rounded border px-2 py-1">{#each classes as c}<option value={c}>{te(`cls.${c}`)}</option>{/each}</select></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('grp.addGroup')}</button>
		</form>
		{#if groupList.length > 0}
			<ul class="mt-3 flex flex-wrap gap-2 text-sm">
				{#each groupList as g (g.id)}<li class="rounded border bg-white px-2 py-1"><span class="font-mono text-xs">{g.code}</span> {g.name} <span class="text-slate-400">({te(`cls.${g.class}`)})</span> <button class="ml-1 text-red-600 hover:underline" onclick={() => delGroup(g)}>{t('grp.deleteGroup')}</button></li>{/each}
			</ul>
		{/if}
		<div class="mt-3 flex items-center gap-4 text-sm">
			<span class={unmappedCount > 0 ? 'text-amber-700' : 'text-green-700'}>{t('grp.unmappedAccounts')}: {unmappedCount} / {caList.length}</span>
			<label class="flex items-center gap-1"><input type="checkbox" bind:checked={onlyUnmapped} />{t('grp.onlyUnmapped')}</label>
			<button type="button" class="rounded border bg-white px-3 py-1 hover:bg-slate-100" onclick={autoMap}>{t('grp.autoMap')}</button>
			{#if autoMsg}<span class="text-green-700">{autoMsg}</span>{/if}
		</div>
		{#if groupList.length === 0}<p class="mt-3 text-sm text-slate-500">{t('grp.noGroup')}</p>{/if}
		<table class="mt-4 w-full bg-white text-sm">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('grp.company')}</th><th>{t('coa.code')}</th><th>{t('coa.name')}</th><th>{t('coa.class')}</th><th>{t('grp.groupAccount')}</th></tr></thead>
			<tbody>
				{#each shownAccounts as a (a.id)}
					<tr class="border-t {a.group_account_id ? '' : 'bg-amber-50'}"><td class="py-1">{a.company_name}</td><td class="font-mono text-xs">{a.code}</td><td>{a.name}</td><td>{te(`cls.${a.class}`)}</td>
						<td><select class="rounded border px-1 py-0.5" value={a.group_account_id ?? ''} onchange={(e) => setMap(a, e.currentTarget.value)}>
							<option value="">{t('bank.choose')}</option>
							{#each groupList.filter((g) => g.class === a.class) as g (g.id)}<option value={g.id}>{g.code} {g.name}</option>{/each}
						</select></td></tr>
				{/each}
			</tbody>
		</table>
	</section>
</div>
