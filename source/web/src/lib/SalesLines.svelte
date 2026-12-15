<script lang="ts" module>
	export type Line = { item_id: string | null; description: string; qty: string; price: string; discount_pct: string; unit_id: string; batch_no: string; expiry: string; consignor_id: string };
	export type ItemOpt = { id: string; name: string; sale_price: string; active: boolean; track_stock?: boolean; tracking?: string; unit_id?: string | null; units?: { unit_id: string; factor: number }[] };
	export const blankLine = (): Line => ({ item_id: null, description: '', qty: '1', price: '0', discount_pct: '0', unit_id: '', batch_no: '', expiry: '', consignor_id: '' });
	export const linesPayload = (ls: Line[]) =>
		ls.map((l) => ({ item_id: l.item_id, description: l.description, qty: Number(l.qty), price: l.price || '0', discount_pct: Number(l.discount_pct) || 0, unit_id: l.unit_id || null, batch_no: l.batch_no, expiry: l.expiry, consignor_id: l.consignor_id || null }));
</script>

<script lang="ts">
	// Editor baris dokumen penjualan (penawaran/faktur): qty × harga − diskon %; net dihitung ulang server.
	import { t } from '#lib/i18n/index.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { createQuery } from '@tanstack/svelte-query';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';

	// mode 'sale' menampilkan pilihan pemilik titipan; 'purchase' menampilkan kedaluwarsa batch.
	let { lines = $bindable(), items, mode = '' }: { lines: Line[]; items: ItemOpt[]; mode?: 'sale' | 'purchase' | '' } = $props();
	const sq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], enabled: mode === 'sale', queryFn: () => api<{ partners: { id: string; name: string; active: boolean }[] }>('/api/partners?kind=supplier') }));
	const itemOf = (l: Line) => items.find((i) => i.id === l.item_id);
	const unitQ = createQuery(() => ({ queryKey: ['units', co.active], queryFn: () => api<{ units: { id: string; code: string }[] }>('/api/units') }));
	const unitCode = (id: string) => unitQ.data?.units.find((u) => u.id === id)?.code ?? id.slice(0, 4);

	// Perkiraan tampilan saja (dalam sen); angka resmi dihitung server.
	const net = (l: Line) => {
		const g = Math.round((Number(l.qty) || 0) * toCents(l.price || '0'));
		return g - Math.round((g * (Number(l.discount_pct) || 0)) / 100);
	};
	function pick(l: Line, id: string) {
		l.item_id = id || null;
		const it = items.find((i) => i.id === id);
		if (it) {
			l.description = it.name;
			l.price = it.sale_price;
		}
	}
</script>

<table class="w-full text-sm">
	<thead><tr class="text-left text-slate-500"><th>{t('sl.item')}</th><th>{t('sl.desc')}</th><th class="w-20">{t('sl.qty')}</th><th class="w-32">{t('sl.price')}</th><th class="w-20">{t('sl.disc')}</th><th class="w-32 text-right">{t('sl.net')}</th><th></th></tr></thead>
	<tbody>
		{#each lines as l, i (i)}
			<tr>
				<td><select class="w-36 rounded border px-1 py-1" value={l.item_id ?? ''} onchange={(e) => pick(l, e.currentTarget.value)}>
					<option value="">{t('bank.choose')}</option>{#each items.filter((x) => x.active) as it (it.id)}<option value={it.id}>{it.name}</option>{/each}
				</select></td>
				<td><input bind:value={l.description} maxlength="300" required class="w-full rounded border px-2 py-1" /></td>
				<td><input bind:value={l.qty} inputmode="decimal" class="w-full rounded border px-2 py-1 text-right" /></td>
				<td><input bind:value={l.price} inputmode="decimal" class="w-full rounded border px-2 py-1 text-right" /></td>
				<td><input bind:value={l.discount_pct} inputmode="decimal" class="w-full rounded border px-2 py-1 text-right" /></td>
				<td class="text-right font-mono">{fmtCents(net(l))}</td>
				<td><button type="button" class="text-red-600" disabled={lines.length < 2} onclick={() => lines.splice(i, 1)}>×</button></td>
			</tr>
			{#if itemOf(l)?.track_stock}
				{@const it = itemOf(l)!}
				<tr class="text-xs text-slate-600"><td></td><td colspan="6"><div class="flex flex-wrap items-center gap-3">
					{#if it.units?.length}
						<label>{t('inv.unit')} <select bind:value={l.unit_id} class="rounded border px-1 py-0.5"><option value="">{it.unit_id ? unitCode(it.unit_id) : t('inv.baseUnit')}</option>{#each it.units as u (u.unit_id)}<option value={u.unit_id}>{unitCode(u.unit_id)} (×{u.factor})</option>{/each}</select></label>
					{/if}
					{#if it.tracking && it.tracking !== 'none'}
						<label>{it.tracking === 'serial' ? t('inv.serialNo') : t('inv.batchNo')} <input bind:value={l.batch_no} maxlength="60" class="w-32 rounded border px-1 py-0.5" /></label>
						{#if mode === 'purchase'}<label>{t('inv.expiry')} <input type="date" bind:value={l.expiry} class="rounded border px-1 py-0.5" /></label>{/if}
					{/if}
					{#if mode === 'sale'}
						<label>{t('inv.consignor')} <select bind:value={l.consignor_id} class="rounded border px-1 py-0.5"><option value="">{t('inv.ownStock')}</option>{#each (sq.data?.partners ?? []).filter((p) => p.active) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
					{/if}
				</div></td></tr>
			{/if}
		{/each}
	</tbody>
</table>
<button type="button" class="mt-2 text-sm text-orange-700 hover:underline" onclick={() => lines.push(blankLine())}><i class="icon-plus mr-1"></i>{t('sl.addLine')}</button>
