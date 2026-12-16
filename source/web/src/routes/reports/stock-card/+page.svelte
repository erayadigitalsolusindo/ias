<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Row = { seq: number; date: string; kind: string; ref: string; warehouse: string; qty: number; value: string; bal_qty: number; bal_value: string; legal_owner: string | null; financial_party: string | null; beneficiary: string | null; memo: string };
	type Card = { code: string; name: string; open_qty: number; open_value: string; rows: Row[]; close_qty: number; close_value: string };
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1);
	let item = $state(''), wh = $state(''), scope = $state(''), from = $state(start), to = $state(todayISO());
	const iq = createQuery(() => ({ queryKey: ['items', co.active], queryFn: () => api<{ items: { id: string; code: string; name: string; track_stock: boolean }[] }>('/api/items') }));
	const wq = createQuery(() => ({ queryKey: ['warehouses', co.active], queryFn: () => api<{ warehouses: { id: string; code: string; name: string }[] }>('/api/warehouses') }));
	const oq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], queryFn: () => api<{ partners: { id: string; name: string }[] }>('/api/partners?kind=supplier') }));
	const cq = createQuery(() => ({ queryKey: ['r-stock-card', co.active, item, wh, scope, from, to], enabled: !!item, queryFn: () => api<Card>(`/api/reports/stock-card?item_id=${item}&warehouse_id=${wh}&scope=${scope}&from=${from}&to=${to}`) }));
	const c = $derived(cq.data);
	const n = (v: number) => v.toLocaleString('id-ID', { maximumFractionDigits: 4 });
	const cell = 'text-right font-mono';
	function csv() {
		if (c) downloadCsv(`kartu-stok-${c.code}.csv`, [t('jr.date'), t('inv.doc'), t('inv.docKind'), t('inv.warehouse'), t('sl.qty'), t('inv.value'), t('inv.balQty'), t('inv.balValue'), t('inv.legalOwner'), t('inv.financialParty'), t('inv.beneficiary')],
			c.rows.map((r) => [r.date, r.ref, t(`inv.move.${r.kind}` as Key), r.warehouse, r.qty, r.value, r.bal_qty, r.bal_value, r.legal_owner ?? '', r.financial_party ?? '', r.beneficiary ?? '']));
	}
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('inv.stockCard')}</h1>
	<div class="mt-4 flex flex-wrap items-end gap-3 print:hidden">
		<select bind:value={item} class="rounded border px-2 py-1 text-sm"><option value="">{t('sl.item')}…</option>{#each (iq.data?.items ?? []).filter((i) => i.track_stock) as i (i.id)}<option value={i.id}>{i.code} — {i.name}</option>{/each}</select>
		<select bind:value={wh} class="rounded border px-2 py-1 text-sm"><option value="">{t('inv.allWarehouses')}</option>{#each wq.data?.warehouses ?? [] as w (w.id)}<option value={w.id}>{w.code} — {w.name}</option>{/each}</select>
		<select bind:value={scope} class="rounded border px-2 py-1 text-sm"><option value="">{t('inv.ownStock')}</option><option value="all">{t('inv.allStock')}</option>{#each oq.data?.partners ?? [] as p (p.id)}<option value={p.id}>{t('inv.consignedBy')} {p.name}</option>{/each}</select>
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
		<button class="rounded border px-3 py-1 text-sm" onclick={csv}>CSV</button><button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if cq.error}<p class="mt-3 text-sm text-red-600">{te(errKey(cq.error))}</p>{/if}
	{#if c}
		<p class="mt-4 text-sm">{c.code} — {c.name}. {t('inv.opening')}: <span class="font-mono">{n(c.open_qty)} / {fmtMoney(c.open_value)}</span></p>
		<table class="mt-2 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('jr.date')}</th><th>{t('inv.doc')}</th><th>{t('inv.docKind')}</th><th>{t('inv.warehouse')}</th><th class="text-right">{t('sl.qty')}</th><th class="text-right">{t('inv.value')}</th><th class="text-right">{t('inv.balQty')}</th><th class="text-right">{t('inv.balValue')}</th><th>{t('inv.dims')}</th></tr></thead>
			<tbody>
				{#each c.rows as r (r.seq)}
					<tr class="border-t"><td class="py-1">{r.date}</td><td class="font-mono text-xs">{r.ref}</td><td>{t(`inv.move.${r.kind}` as Key)}</td><td>{r.warehouse}</td><td class={cell}>{n(r.qty)}</td><td class={cell}>{fmtMoney(r.value)}</td><td class={cell}>{n(r.bal_qty)}</td><td class={cell}>{fmtMoney(r.bal_value)}</td>
						<td class="text-xs text-slate-500">{[r.legal_owner && `${t('inv.legalOwner')}: ${r.legal_owner}`, r.financial_party && `${t('inv.financialParty')}: ${r.financial_party}`, r.beneficiary && `${t('inv.beneficiary')}: ${r.beneficiary}`].filter(Boolean).join('; ')}</td></tr>
				{:else}<tr><td colspan="9" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
			<tfoot><tr class="border-t font-semibold"><td class="py-1" colspan="6">{t('inv.closing')}</td><td class={cell}>{n(c.close_qty)}</td><td class={cell}>{fmtMoney(c.close_value)}</td><td></td></tr></tfoot>
		</table>
	{/if}
</div>
