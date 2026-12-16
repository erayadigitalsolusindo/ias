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

	type Group = { code: string; name: string; life_years: number; db_rate_bp: number | null };
	type Asset = { id: string; number: string; name: string; fiscal_group: string; fiscal_method: string; status: string };
	type Row = { asset_id: string; number: string; name: string; group: string; method: string; commercial: string; fiscal: string; diff: string; comm_accum: string; fisc_accum: string; temp_diff: string };
	type Report = { year: number; source: string; rows: Row[]; unmapped: number; commercial: string; fiscal: string; diff: string };

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	let year = $state(Number(todayISO().slice(0, 4)));
	const groups = createQuery(() => ({ queryKey: ['asset-fiscal-groups', co.active], queryFn: () => api<{ source: string; groups: Group[] }>('/api/assets/fiscal-groups') }));
	const assets = createQuery(() => ({ queryKey: ['assets', co.active], queryFn: () => api<Asset[]>('/api/assets') }));
	const rep = createQuery(() => ({ queryKey: ['asset-fiscal', co.active, year], queryFn: () => api<Report>(`/api/assets/fiscal?year=${year}`) }));
	const refresh = () => qc.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith('asset') });

	// Impor kelompok: satu baris per kelompok `kode,nama,umur_tahun,tarif_saldo_menurun_%` (tarif kosong = hanya garis lurus).
	let source = $state(''), csv = $state('');
	async function importGroups(ev: Event) {
		ev.preventDefault(); error = ''; info = '';
		try {
			const rows = csv.split('\n').map((l) => l.trim()).filter((l) => l && !/^kode\b/i.test(l)).map((l) => {
				const [code, name, life, rate] = l.split(',').map((x) => x.trim());
				return { code, name: name ?? '', life_years: Number(life), db_rate: rate ?? '' };
			});
			await api('/api/assets/fiscal-groups/import', { source, rows });
			csv = ''; info = t('fx2.imported'); await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function assign(a: Asset, group: string, method: string) {
		error = ''; info = '';
		try { await api(`/api/assets/${a.id}/fiscal`, { group, method: group ? method || 'straight_line' : '' }, 'PUT'); await refresh(); } catch (x) { error = errKey(x); }
	}
	function exportCsv() {
		downloadCsv(`penyusutan-fiskal-${year}.csv`, [t('as.number'), t('as.name'), t('fx2.group'), t('as.method'), t('fx2.commercial'), t('fx2.fiscal'), t('fx2.diff'), `${t('as.accum')} (${t('fx2.commercial')})`, `${t('as.accum')} (${t('fx2.fiscal')})`, t('fx2.tempDiff')],
			(rep.data?.rows ?? []).map((r) => [r.number, r.name, r.group, r.method, r.commercial, r.fiscal, r.diff, r.comm_accum, r.fisc_accum, r.temp_diff]));
	}
	const cell = 'text-right font-mono';
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('fx2.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('fx2.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	<section class="mt-6">
		<h2 class="font-medium">{t('fx2.groups')}</h2>
		{#if groups.data?.source}<p class="text-xs text-slate-500">{t('fx2.source')}: {groups.data.source}</p>{:else}<p class="text-xs text-amber-700">{t('fx2.noGroups')}</p>{/if}
		<table class="mt-2 text-sm [&_td]:pr-4 [&_th]:pr-4">
			<thead><tr class="text-left text-slate-500"><th>{t('fx2.code')}</th><th>{t('fx2.name')}</th><th class="text-right">{t('fx2.life')}</th><th class="text-right">{t('fx2.dbRate')}</th></tr></thead>
			<tbody>{#each groups.data?.groups ?? [] as g (g.code)}<tr class="border-t"><td class="py-1 font-mono">{g.code}</td><td>{g.name}</td><td class={cell}>{g.life_years}</td><td class={cell}>{g.db_rate_bp === null ? '-' : g.db_rate_bp / 100}</td></tr>{/each}</tbody>
		</table>
		{#if can('settings', 'edit')}
			<form class="mt-3 space-y-2" onsubmit={importGroups}>
				<label class="block text-sm">{t('fx2.sourceInput')}<input bind:value={source} required maxlength="300" class="mt-1 block w-full max-w-xl rounded border px-2 py-1" /></label>
				<label class="block text-sm">{t('fx2.csv')}<textarea bind:value={csv} required rows="5" class="mt-1 block w-full max-w-xl rounded border px-2 py-1 font-mono text-xs"></textarea></label>
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('fx2.import')}</button>
			</form>
		{/if}
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('fx2.assign')}</h2>
		<table class="mt-2 text-sm [&_td]:pr-4 [&_th]:pr-4">
			<thead><tr class="text-left text-slate-500"><th>{t('as.number')}</th><th>{t('as.name')}</th><th>{t('fx2.group')}</th><th>{t('as.method')}</th></tr></thead>
			<tbody>
				{#each assets.data ?? [] as a (a.id)}
					<tr class="border-t">
						<td class="py-1 font-mono">{a.number}</td><td>{a.name}</td>
						<td><select class="rounded border px-1 py-0.5" disabled={!can('purchase.assets', 'edit')} value={a.fiscal_group} onchange={(e) => assign(a, e.currentTarget.value, a.fiscal_method)}><option value="">{t('bank.choose')}</option>{#each groups.data?.groups ?? [] as g (g.code)}<option value={g.code}>{g.code}</option>{/each}</select></td>
						<td>{#if a.fiscal_group}<select class="rounded border px-1 py-0.5" disabled={!can('purchase.assets', 'edit')} value={a.fiscal_method} onchange={(e) => assign(a, a.fiscal_group, e.currentTarget.value)}><option value="straight_line">{t('as.straight')}</option><option value="declining_balance">{t('as.declining')}</option></select>{/if}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</section>

	<section class="mt-8">
		<div class="flex items-end justify-between">
			<h2 class="font-medium">{t('fx2.report')}</h2>
			<span class="flex items-end gap-3">
				<label class="text-sm">{t('as.year')}<input type="number" bind:value={year} min="2000" max="2100" class="mt-1 block w-24 rounded border px-2 py-1" /></label>
				<button class="rounded border px-3 py-1 text-sm" onclick={exportCsv}>CSV</button>
			</span>
		</div>
		{#if rep.data?.unmapped}<p class="text-xs text-amber-700">{t('fx2.unmapped')}: {rep.data.unmapped}</p>{/if}
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('as.number')}</th><th>{t('as.name')}</th><th>{t('fx2.group')}</th><th class="text-right">{t('fx2.commercial')}</th><th class="text-right">{t('fx2.fiscal')}</th><th class="text-right">{t('fx2.diff')}</th><th class="text-right">{t('fx2.tempDiff')}</th></tr></thead>
			<tbody>
				{#each rep.data?.rows ?? [] as r (r.asset_id)}
					<tr class="border-t"><td class="py-1 font-mono">{r.number}</td><td>{r.name}</td><td>{r.group}</td><td class={cell}>{fmtMoney(r.commercial)}</td><td class={cell}>{fmtMoney(r.fiscal)}</td><td class={cell}>{fmtMoney(r.diff)}</td><td class={cell}>{fmtMoney(r.temp_diff)}</td></tr>
				{/each}
			</tbody>
			{#if rep.data}<tfoot class="border-t font-semibold"><tr><td colspan="3" class="py-1 text-right">{t('sl.total')}</td><td class={cell}>{fmtMoney(rep.data.commercial)}</td><td class={cell}>{fmtMoney(rep.data.fiscal)}</td><td class={cell}>{fmtMoney(rep.data.diff)}</td><td></td></tr></tfoot>{/if}
		</table>
		<p class="mt-2 text-xs text-slate-500">{t('fx2.diffHint')}</p>
	</section>
</div>
