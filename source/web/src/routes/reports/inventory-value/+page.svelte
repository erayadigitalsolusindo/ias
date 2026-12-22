<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';
	import Letterhead from '#lib/Letterhead.svelte';

	type Row = { item_id: string; code: string; name: string; warehouse_code: string; qty: number; value: string; avg_cost: string; min_stock: number; low: boolean };
	type V = { rows: Row[]; total: string; groups: { key: string; label: string; value: string }[]; recon: { account_id: string; code: string; name: string; gl: string; sub: string; diff: string }[] };
	let asOf = $state(todayISO()), by = $state('');
	const q = createQuery(() => ({ queryKey: ['r-inv-value', co.active, asOf, by], queryFn: () => api<V>(`/api/reports/inventory-value?as_of=${asOf}&group_by=${by}`) }));
	const v = $derived(q.data);
	const n = (x: number) => x.toLocaleString('id-ID', { maximumFractionDigits: 4 });
	const cell = 'text-right font-mono';
	function csv() {
		if (v) downloadCsv(`nilai-persediaan-${asOf}.csv`, [t('mst.code'), t('sl.item'), t('inv.warehouse'), t('sl.qty'), t('inv.avgCost'), t('inv.value')], v.rows.map((r) => [r.code, r.name, r.warehouse_code, r.qty, r.avg_cost, r.value]));
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<Letterhead class="mb-3 hidden border-b pb-3 print:flex" />
	<h1 class="text-2xl font-semibold">{t('inv.valueReport')}</h1>
	<div class="mt-4 flex flex-wrap items-end gap-3 print:hidden">
		<label class="text-sm">{t('sl.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('inv.groupBy')}<select bind:value={by} class="ml-1 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><option value="warehouse">{t('inv.warehouse')}</option><option value="owner">{t('inv.legalOwner')}</option><option value="financial">{t('inv.financialParty')}</option><option value="beneficiary">{t('inv.beneficiary')}</option></select></label>
		<button class="rounded border px-3 py-1 text-sm" onclick={csv}>CSV</button><button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if q.error}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if v}
		<table class="mt-4 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('mst.code')}</th><th>{t('sl.item')}</th><th>{t('inv.warehouse')}</th><th class="text-right">{t('sl.qty')}</th><th class="text-right">{t('inv.avgCost')}</th><th class="text-right">{t('inv.value')}</th></tr></thead>
			<tbody>
				{#each v.rows as r (r.item_id + r.warehouse_code)}
					<tr class="border-t {r.low ? 'bg-amber-50' : ''}"><td class="py-1 font-mono text-xs">{r.code}</td><td>{r.name}{#if r.low} <span class="text-xs text-amber-700">({t('inv.low')} {n(r.min_stock)})</span>{/if}</td><td>{r.warehouse_code}</td><td class={cell}>{n(r.qty)}</td><td class={cell}>{fmtMoney(r.avg_cost)}</td><td class={cell}>{fmtMoney(r.value)}</td></tr>
				{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
			<tfoot><tr class="border-t font-semibold"><td class="py-1" colspan="5">{t('sl.total')}</td><td class={cell}>{fmtMoney(v.total)}</td></tr></tfoot>
		</table>
		{#if v.groups.length}
			<h2 class="mt-6 font-medium">{t('inv.groupBy')}</h2>
			<table class="mt-2 w-full text-sm"><tbody>{#each v.groups as g (g.key)}<tr class="border-t"><td class="py-1">{g.label || t('inv.own')}</td><td class={cell}>{fmtMoney(g.value)}</td></tr>{/each}</tbody></table>
		{/if}
		<h2 class="mt-6 font-medium">{t('inv.recon')}</h2>
		<p class="text-xs text-slate-500">{t('inv.reconHint')}</p>
		<table class="mt-2 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('rpt.account')}</th><th class="text-right">{t('inv.gl')}</th><th class="text-right">{t('inv.sub')}</th><th class="text-right">{t('inv.diff')}</th></tr></thead>
			<tbody>{#each v.recon as r (r.account_id)}<tr class="border-t {r.diff !== '0.00' && r.diff !== '0' ? 'text-red-600' : ''}"><td class="py-1">{r.code} {r.name}</td><td class={cell}>{fmtMoney(r.gl)}</td><td class={cell}>{fmtMoney(r.sub)}</td><td class={cell}>{fmtMoney(r.diff)}</td></tr>
			{:else}<tr><td colspan="4" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}</tbody>
		</table>
	{/if}
</div>
