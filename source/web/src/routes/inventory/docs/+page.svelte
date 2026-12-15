<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type D = { id: string; kind: string; number: string; date: string; warehouse: string; to_warehouse: string | null; memo: string; value: string };
	type Item = { id: string; code: string; name: string; track_stock: boolean; active: boolean };
	type Wh = { id: string; code: string; name: string; active: boolean };
	type Acct = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean; is_cash_bank: boolean };
	type Partner = { id: string; name: string; active: boolean };
	const qc = useQueryClient();
	const dq = createQuery(() => ({ queryKey: ['stock-docs', co.active], queryFn: () => api<{ docs: D[] }>('/api/stock/docs') }));
	const iq = createQuery(() => ({ queryKey: ['items', co.active], queryFn: () => api<{ items: Item[] }>('/api/items') }));
	const wq = createQuery(() => ({ queryKey: ['warehouses', co.active], queryFn: () => api<{ warehouses: Wh[] }>('/api/warehouses') }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const pq = createQuery(() => ({ queryKey: ['partners', co.active, 'supplier'], queryFn: () => api<{ partners: Partner[] }>('/api/partners?kind=supplier') }));
	const items = $derived((iq.data?.items ?? []).filter((i) => i.track_stock && i.active));
	const whs = $derived((wq.data?.warehouses ?? []).filter((x) => x.active));
	const accts = $derived((aq.data?.accounts ?? []).filter((a) => !a.is_group && a.active && !a.is_cash_bank));
	const partners = $derived((pq.data?.partners ?? []).filter((p) => p.active));

	type L = { item_id: string; qty: string; unit_cost: string; batch_no: string; expiry: string };
	type Kind = 'adjustment' | 'opname' | 'transfer' | 'assembly' | 'consign_in' | 'consign_return' | 'owner_receipt';
	let kind = $state<Kind>('adjustment'), date = $state(todayISO()), wh = $state(''), to = $state(''), offset = $state(''), memo = $state('');
	let partner = $state(''), treatment = $state('debt');
	let owner = $state(''), fin = $state(''), ben = $state('');
	let lines = $state<L[]>([blank()]);
	let error = $state('');
	function blank(): L { return { item_id: '', qty: '', unit_cost: '', batch_no: '', expiry: '' }; }
	const path = { adjustment: 'adjustments', opname: 'opnames', transfer: 'transfers', assembly: 'assemblies', consign_in: 'consign-in', consign_return: 'consign-return', owner_receipt: 'owner-receipts' } as const;
	const needOffset = $derived(kind === 'adjustment' || kind === 'opname' || kind === 'owner_receipt');
	const needPartner = $derived(kind === 'consign_in' || kind === 'consign_return' || kind === 'owner_receipt');
	const needCost = $derived(kind === 'adjustment' || kind === 'consign_in' || kind === 'owner_receipt');
	const offsetAccts = $derived(kind === 'owner_receipt' ? accts.filter((a) => a.class === (treatment === 'debt' ? 'liability' : 'equity')) : accts);
	async function save(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api(`/api/stock/${path[kind]}`, {
				date, warehouse_id: wh, to_warehouse_id: kind === 'transfer' ? to : null, offset_account_id: needOffset ? offset : null, partner_id: needPartner ? partner : null, treatment: kind === 'owner_receipt' ? treatment : '', memo,
				legal_owner_id: owner || null, financial_party_id: fin || null, beneficiary_id: ben || null,
				lines: lines.map((l) => ({ item_id: l.item_id, qty: Number(l.qty), unit_cost: needCost ? l.unit_cost || '0' : '0', batch_no: l.batch_no, expiry: l.expiry }))
			});
			lines = [blank()];
			memo = '';
			await qc.invalidateQueries({ queryKey: ['stock-docs'] });
		} catch (x) {
			error = errKey(x);
		}
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('inv.docsTitle')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('inv.docsHint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('jr.date')}</th><th>{t('inv.docKind')}</th><th>{t('inv.warehouse')}</th><th>{t('sl.memo')}</th><th class="text-right">{t('inv.value')}</th></tr></thead>
		<tbody>
			{#each dq.data?.docs ?? [] as d (d.id)}
				<tr class="border-t"><td class="py-1 font-mono text-xs">{d.number}</td><td>{d.date}</td><td>{t(`inv.kind.${d.kind}` as Key)}</td><td>{d.warehouse}{d.to_warehouse ? ` → ${d.to_warehouse}` : ''}</td><td>{d.memo}</td><td class="text-right font-mono">{d.kind === 'transfer' ? '—' : fmtMoney(d.value)}</td></tr>
			{:else}
				<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	{#if can('purchase.stock', 'create')}
		<form class="mt-4 space-y-3 rounded border bg-white p-4" onsubmit={save}>
			<div class="flex flex-wrap items-end gap-3">
				<label class="text-sm">{t('inv.docKind')}<select bind:value={kind} class="mt-1 block rounded border px-2 py-1"><option value="adjustment">{t('inv.kind.adjustment')}</option><option value="opname">{t('inv.kind.opname')}</option><option value="transfer">{t('inv.kind.transfer')}</option><option value="assembly">{t('inv.kind.assembly')}</option><option value="consign_in">{t('inv.kind.consign_in')}</option><option value="consign_return">{t('inv.kind.consign_return')}</option><option value="owner_receipt">{t('inv.kind.owner_receipt')}</option></select></label>
				<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{kind === 'transfer' ? t('inv.from') : t('inv.warehouse')}<select bind:value={wh} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each whs as x (x.id)}<option value={x.id}>{x.code} — {x.name}</option>{/each}</select></label>
				{#if kind === 'transfer'}
					<label class="text-sm">{t('inv.to')}<select bind:value={to} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each whs.filter((x) => x.id !== wh) as x (x.id)}<option value={x.id}>{x.code} — {x.name}</option>{/each}</select></label>
				{/if}
				{#if needPartner}<label class="text-sm">{t('inv.owner')}<select bind:value={partner} required class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each partners as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>{/if}
				{#if kind === 'owner_receipt'}<label class="text-sm">{t('inv.treatment')}<select bind:value={treatment} class="mt-1 block rounded border px-2 py-1"><option value="debt">{t('inv.treatDebt')}</option><option value="equity">{t('inv.treatEquity')}</option></select></label>{/if}
				{#if needOffset}<label class="text-sm">{kind === 'owner_receipt' ? t('inv.creditAccount') : t('inv.offsetAccount')}<select bind:value={offset} required class="mt-1 block w-56 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={offsetAccts} /></select></label>{/if}
				<label class="text-sm">{t('sl.memo')}<input bind:value={memo} maxlength="500" class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			</div>
			<details class="text-sm"><summary class="cursor-pointer text-slate-600">{t('inv.dims')}</summary>
				<p class="mt-1 text-xs text-slate-500">{t('inv.dimsHint')}</p>
				<div class="mt-2 flex flex-wrap gap-3">
					{#each [[t('inv.legalOwner'), 'o'], [t('inv.financialParty'), 'f'], [t('inv.beneficiary'), 'b']] as [label, k] (k)}
						<label class="text-sm">{label}
							{#if k === 'o'}<select bind:value={owner} class="mt-1 block rounded border px-2 py-1"><option value="">{t('inv.own')}</option>{#each partners as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
							{:else if k === 'f'}<select bind:value={fin} class="mt-1 block rounded border px-2 py-1"><option value="">{t('inv.own')}</option>{#each partners as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
							{:else}<select bind:value={ben} class="mt-1 block rounded border px-2 py-1"><option value="">{t('inv.own')}</option>{#each partners as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>{/if}
						</label>
					{/each}
				</div>
			</details>
			<table class="w-full text-sm">
				<thead><tr class="text-left text-slate-500"><th>{t('sl.item')}</th><th class="w-32">{kind === 'opname' ? t('inv.counted') : kind === 'adjustment' ? t('inv.qtySigned') : t('sl.qty')}</th>{#if needCost}<th class="w-36">{t('inv.unitCost')}</th>{/if}<th class="w-28">{t('inv.batchNo')}</th><th class="w-36">{t('inv.expiry')}</th><th></th></tr></thead>
				<tbody>
					{#each lines as l, i (i)}
						<tr>
							<td><select bind:value={l.item_id} required class="w-64 rounded border px-1 py-1"><option value="">{t('bank.choose')}</option>{#each items as it (it.id)}<option value={it.id}>{it.code} — {it.name}</option>{/each}</select></td>
							<td><input bind:value={l.qty} inputmode="decimal" required class="w-full rounded border px-2 py-1 text-right" /></td>
							{#if needCost}<td><input bind:value={l.unit_cost} inputmode="decimal" placeholder={kind === 'adjustment' ? t('inv.avgCost') : ''} class="w-full rounded border px-2 py-1 text-right" /></td>{/if}
							<td><input bind:value={l.batch_no} maxlength="60" class="w-full rounded border px-2 py-1" /></td><td><input type="date" bind:value={l.expiry} class="w-full rounded border px-2 py-1" /></td>
							<td>{#if lines.length > 1}<button type="button" class="text-red-600" onclick={() => (lines = lines.filter((_, j) => j !== i))}>×</button>{/if}</td>
						</tr>
					{/each}
				</tbody>
			</table>
			<button type="button" class="text-sm text-orange-700 hover:underline" onclick={() => kind !== 'assembly' && lines.push(blank())}><i class="icon-plus mr-1"></i>{t('sl.addLine')}</button>
			<p class="text-xs text-slate-500">{kind === 'transfer' ? t('inv.transferHint') : kind === 'consign_in' || kind === 'consign_return' ? t('inv.consignHint') : t('inv.postsNow')}</p>
			<div><button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button></div>
		</form>
	{/if}
</div>
