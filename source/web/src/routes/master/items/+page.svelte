<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { paged } from '#lib/paged.svelte.ts';
	import More from '#lib/More.svelte';
	import Search from '#lib/Search.svelte';
	import MasterSelect from '#lib/MasterSelect.svelte';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney, toCents } from '#lib/money.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type Unit = { id: string; code: string; name: string };
	type Cat = { id: string; name: string };
	type Item = { id: string; code: string; name: string; kind: 'goods' | 'service'; unit_id: string | null; category_id: string | null; sale_price: string; buy_price: string; active: boolean; track_stock: boolean; inventory_account_id: string | null; cogs_account_id: string | null; min_stock: number; revenue_account_id: string | null; tracking: string; units: { unit_id: string; factor: number }[] };
	type Acct = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean; is_cash_bank: boolean };

	const qc = useQueryClient();
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const units = createQuery(() => ({ queryKey: ['units', co.active], queryFn: () => api<{ units: Unit[] }>('/api/units') }));
	const cats = createQuery(() => ({ queryKey: ['item-categories', co.active], queryFn: () => api<{ categories: Cat[] }>('/api/item-categories') }));
	const items = paged<Item>(() => ({ key: ['items', co.active], path: '/api/items', field: 'items' }));
	const aq = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const acctList = $derived((aq.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	// dibaca di tingkat atas (bukan di dalam baris tabel) agar ikut diperbarui
	const unitList = $derived(units.data?.units ?? []);
	const catList = $derived(cats.data?.categories ?? []);
	const unitName = (id: string | null) => unitList.find((u) => u.id === id)?.code ?? '—';
	const catName = (id: string | null) => catList.find((c) => c.id === id)?.name ?? '—';

	let error = $state('');
	const w = $derived(can('company.items', 'create')), ed = $derived(can('company.items', 'edit'));
	async function run(fn: () => Promise<unknown>, keys: string[]) {
		error = '';
		try {
			await fn();
			for (const k of keys) await qc.invalidateQueries({ queryKey: [k] });
			return true;
		} catch (x) {
			error = errKey(x);
			return false;
		}
	}

	let uEdit = $state<string | null>(null), uCode = $state(''), uName = $state('');
	async function saveUnit(e: Event) {
		e.preventDefault();
		const path = uEdit ? `/api/units/${uEdit}` : '/api/units';
		if (await run(() => api(path, { code: uCode, name: uName }, uEdit ? 'PUT' : 'POST'), ['units'])) uEdit = null, (uCode = uName = '');
	}
	let cEdit = $state<string | null>(null), cName = $state('');
	async function saveCat(e: Event) {
		e.preventDefault();
		const path = cEdit ? `/api/item-categories/${cEdit}` : '/api/item-categories';
		if (await run(() => api(path, { name: cName }, cEdit ? 'PUT' : 'POST'), ['item-categories'])) cEdit = null, (cName = '');
	}
	let iEdit = $state<string | null>(null), iCode = $state(''), iName = $state(''), iKind = $state<'goods' | 'service'>('goods');
	let iUnit = $state(''), iCat = $state(''), iSale = $state('0'), iBuy = $state('0'), iActive = $state(true);
	let iTrack = $state(false), iInv = $state(''), iCogs = $state(''), iMin = $state('0'), iRev = $state(''), iTracking = $state('none');
	let uRows = $state<{ unit_id: string; factor: string }[]>([]), bRows = $state<{ component_id: string; qty: string }[]>([]);
	function editItem(i: Item) {
		iEdit = i.id; iCode = i.code; iName = i.name; iKind = i.kind; iUnit = i.unit_id ?? ''; iCat = i.category_id ?? '';
		iSale = i.sale_price; iBuy = i.buy_price; iActive = i.active;
		iTrack = i.track_stock; iInv = i.inventory_account_id ?? ''; iCogs = i.cogs_account_id ?? ''; iMin = String(i.min_stock); iRev = i.revenue_account_id ?? ''; iTracking = i.tracking;
		uRows = i.units.map((u) => ({ unit_id: u.unit_id, factor: String(u.factor) })); bRows = [];
		if (i.track_stock) api<{ lines: { component_id: string; qty: number }[] }>(`/api/items/${i.id}/bom`).then((r) => (bRows = r.lines.map((x) => ({ component_id: x.component_id, qty: String(x.qty) })))).catch(() => {});
	}
	function resetItem() {
		iEdit = null; iCode = iName = ''; iKind = 'goods'; iUnit = iCat = ''; iSale = iBuy = '0'; iActive = true; iTrack = false; iInv = iCogs = iRev = ''; iMin = '0'; iTracking = 'none'; uRows = []; bRows = [];
	}
	async function saveItem(e: Event) {
		e.preventDefault();
		if (Number.isNaN(toCents(iSale)) || Number.isNaN(toCents(iBuy))) return (error = 'err.invalid_input');
		const body = { code: iCode, name: iName, kind: iKind, unit_id: iUnit || null, category_id: iCat || null, sale_price: iSale, buy_price: iBuy, active: iActive, track_stock: iTrack && iKind === 'goods', inventory_account_id: iTrack ? iInv || null : null, cogs_account_id: iTrack ? iCogs || null : null, min_stock: Number(iMin) || 0, revenue_account_id: iRev || null, tracking: iTrack ? iTracking : 'none' };
		if (await run(() => api(iEdit ? `/api/items/${iEdit}` : '/api/items', body, iEdit ? 'PUT' : 'POST'), ['items'])) resetItem();
	}
	async function saveUnits() {
		await run(() => api(`/api/items/${iEdit}/units`, { units: uRows.filter((u) => u.unit_id).map((u) => ({ unit_id: u.unit_id, factor: Number(u.factor) })) }, 'PUT'), ['items']);
	}
	async function saveBom() {
		await run(() => api(`/api/items/${iEdit}/bom`, { lines: bRows.filter((b) => b.component_id).map((b) => ({ component_id: b.component_id, qty: Number(b.qty) })) }, 'PUT'), ['items']);
	}
	const del = async (path: string, key: string) => (await ask(t('mst.confirmDelete'), 'danger')) && run(() => api(path, undefined, 'DELETE'), [key]);
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('mst.itemsTitle')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('mst.itemsHint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}

	<section class="mt-6">
		<h2 class="font-medium">{t('mst.items')}</h2>
		<Search q={items} />
		<table data-nofilter={items.partial || undefined} class="mt-2 w-full bg-white text-sm">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('mst.code')}</th><th>{t('mst.name')}</th><th>{t('mst.kind')}</th><th>{t('mst.unit')}</th><th>{t('mst.category')}</th><th class="text-right">{t('mst.salePrice')}</th><th class="text-right">{t('mst.buyPrice')}</th><th>{t('inv.tracked')}</th><th></th></tr></thead>
			<tbody>
				{#each items.rows as i (i.id)}
					<tr class="border-t {i.active ? '' : 'text-slate-400'}">
						<td class="py-1 font-mono text-xs">{i.code}</td><td>{i.name}{#if !i.active} <span class="text-xs">({t('mst.inactive')})</span>{/if}</td><td>{t(`mst.${i.kind}`)}</td>
						<td>{unitName(i.unit_id)}</td><td>{catName(i.category_id)}</td>
						<td class="text-right">{fmtMoney(i.sale_price, loc)}</td><td class="text-right">{fmtMoney(i.buy_price, loc)}</td><td>{i.track_stock ? '✓' : ''}</td>
						<td class="text-right whitespace-nowrap">
							{#if ed}<button class="text-orange-700 hover:underline" onclick={() => editItem(i)}>{t('common.edit')}</button>{/if}
							{#if can('company.items', 'delete')}<button class="ml-2 text-red-600 hover:underline" onclick={() => del(`/api/items/${i.id}`, 'items')}>{t('common.delete')}</button>{/if}
						</td>
					</tr>
				{:else}
					<tr><td colspan="9" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
				{/each}
			</tbody>
		</table>
		<More q={items} />
		{#if w || iEdit}
			<form class="mt-3 flex flex-wrap items-end gap-2 rounded border bg-white p-4" onsubmit={saveItem}>
				<label class="text-sm">{t('mst.code')}<input bind:value={iCode} maxlength="30" required class="mt-1 block w-28 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('mst.name')}<input bind:value={iName} maxlength="150" required class="mt-1 block w-56 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('mst.kind')}<select bind:value={iKind} class="mt-1 block rounded border px-2 py-1"><option value="goods">{t('mst.goods')}</option><option value="service">{t('mst.service')}</option></select></label>
				<label class="text-sm">{t('mst.unit')}<select bind:value={iUnit} class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each unitList as u (u.id)}<option value={u.id}>{u.code}</option>{/each}</select></label>
				<label class="text-sm">{t('mst.category')}<select bind:value={iCat} class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each catList as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></label>
				<label class="text-sm">{t('mst.salePrice')}<input bind:value={iSale} inputmode="decimal" class="mt-1 block w-28 rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('mst.buyPrice')}<input bind:value={iBuy} inputmode="decimal" class="mt-1 block w-28 rounded border px-2 py-1" /></label>
				<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={iActive} />{t('coa.active')}</label>
				<label class="text-sm">{t('inv.revAccount')}<select bind:value={iRev} class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('inv.defaultAccount')}</option><AcctOptions ok={acctList.filter((a) => a.class === 'revenue' || a.class === 'other_revenue')} /></select></label>
				{#if iKind === 'goods'}
					<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={iTrack} />{t('inv.tracked')}</label>
					{#if iTrack}
						<label class="text-sm">{t('inv.invAccount')}<select bind:value={iInv} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={acctList.filter((a) => a.class === 'asset' && !a.is_cash_bank)} /></select></label>
						<label class="text-sm">{t('inv.cogsAccount')}<select bind:value={iCogs} required class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option><AcctOptions ok={acctList.filter((a) => a.class === 'cogs' || a.class === 'expense')} /></select></label>
						<label class="text-sm">{t('inv.tracking')}<select bind:value={iTracking} class="mt-1 block rounded border px-2 py-1"><option value="none">{t('inv.trackNone')}</option><option value="batch">{t('inv.trackBatch')}</option><option value="serial">{t('inv.trackSerial')}</option></select></label>
						<label class="text-sm">{t('inv.minStock')}<input bind:value={iMin} inputmode="decimal" class="mt-1 block w-24 rounded border px-2 py-1" /></label>
					{/if}
				{/if}
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{iEdit ? t('common.save') : t('common.add')}</button>
				{#if iEdit}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={resetItem}>{t('common.cancel')}</button>{/if}
			</form>
			{#if iEdit && iTrack}
				<div class="mt-2 grid gap-3 rounded border bg-white p-4 text-sm sm:grid-cols-2">
					<div>
						<h3 class="font-medium">{t('inv.unitConv')}</h3>
						<p class="text-xs text-slate-500">{t('inv.unitConvHint')}</p>
						{#each uRows as u, k (k)}
							<div class="mt-1 flex items-center gap-2"><select bind:value={u.unit_id} class="rounded border px-1 py-1"><option value="">{t('bank.choose')}</option>{#each unitList as x (x.id)}<option value={x.id}>{x.code}</option>{/each}</select>
								×<input bind:value={u.factor} inputmode="decimal" class="w-20 rounded border px-1 py-1 text-right" /><button type="button" class="text-red-600" onclick={() => (uRows = uRows.filter((_, j) => j !== k))}>×</button></div>
						{/each}
						<button type="button" class="mt-1 text-orange-700 hover:underline" onclick={() => uRows.push({ unit_id: '', factor: '1' })}><i class="icon-plus mr-1"></i>{t('sl.addLine')}</button>
						<button type="button" class="ml-3 rounded border px-2 py-1" onclick={saveUnits}>{t('common.save')}</button>
					</div>
					<div>
						<h3 class="font-medium">{t('inv.bom')}</h3>
						<p class="text-xs text-slate-500">{t('inv.bomHint')}</p>
						{#each bRows as b, k (k)}
							<div class="mt-1 flex items-center gap-2"><MasterSelect bind:value={b.component_id} src="item" filter={{ track: 'true' }} skip={iEdit} label={(r) => r.code} class="rounded border px-1 py-1" />
								×<input bind:value={b.qty} inputmode="decimal" class="w-20 rounded border px-1 py-1 text-right" /><button type="button" class="text-red-600" onclick={() => (bRows = bRows.filter((_, j) => j !== k))}>×</button></div>
						{/each}
						<button type="button" class="mt-1 text-orange-700 hover:underline" onclick={() => bRows.push({ component_id: '', qty: '1' })}><i class="icon-plus mr-1"></i>{t('sl.addLine')}</button>
						<button type="button" class="ml-3 rounded border px-2 py-1" onclick={saveBom}>{t('common.save')}</button>
					</div>
				</div>
			{/if}
		{/if}
	</section>

	<div class="mt-8 grid gap-6 sm:grid-cols-2">
		<section>
			<h2 class="font-medium">{t('mst.units')}</h2>
			<table class="mt-2 w-full bg-white text-sm"><tbody>
				{#each unitList as u (u.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{u.code}</td><td>{u.name}</td>
						<td class="text-right whitespace-nowrap">
							{#if ed}<button class="text-orange-700 hover:underline" onclick={() => { uEdit = u.id; uCode = u.code; uName = u.name; }}>{t('common.edit')}</button>{/if}
							{#if can('company.items', 'delete')}<button class="ml-2 text-red-600 hover:underline" onclick={() => del(`/api/units/${u.id}`, 'units')}>{t('common.delete')}</button>{/if}
						</td></tr>
				{:else}<tr><td class="py-2 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody></table>
			{#if w || uEdit}
				<form class="mt-2 flex flex-wrap items-end gap-2 rounded border bg-white p-3" onsubmit={saveUnit}>
					<label class="text-sm">{t('mst.code')}<input bind:value={uCode} maxlength="10" required class="mt-1 block w-20 rounded border px-2 py-1" /></label>
					<label class="text-sm">{t('mst.name')}<input bind:value={uName} maxlength="50" required class="mt-1 block w-36 rounded border px-2 py-1" /></label>
					<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{uEdit ? t('common.save') : t('common.add')}</button>
					{#if uEdit}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={() => { uEdit = null; uCode = uName = ''; }}>{t('common.cancel')}</button>{/if}
				</form>
			{/if}
		</section>
		<section>
			<h2 class="font-medium">{t('mst.categories')}</h2>
			<table class="mt-2 w-full bg-white text-sm"><tbody>
				{#each catList as c (c.id)}
					<tr class="border-t"><td class="py-1">{c.name}</td>
						<td class="text-right whitespace-nowrap">
							{#if ed}<button class="text-orange-700 hover:underline" onclick={() => { cEdit = c.id; cName = c.name; }}>{t('common.edit')}</button>{/if}
							{#if can('company.items', 'delete')}<button class="ml-2 text-red-600 hover:underline" onclick={() => del(`/api/item-categories/${c.id}`, 'item-categories')}>{t('common.delete')}</button>{/if}
						</td></tr>
				{:else}<tr><td class="py-2 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody></table>
			{#if w || cEdit}
				<form class="mt-2 flex flex-wrap items-end gap-2 rounded border bg-white p-3" onsubmit={saveCat}>
					<label class="text-sm">{t('mst.name')}<input bind:value={cName} maxlength="100" required class="mt-1 block w-48 rounded border px-2 py-1" /></label>
					<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{cEdit ? t('common.save') : t('common.add')}</button>
					{#if cEdit}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={() => { cEdit = null; cName = ''; }}>{t('common.cancel')}</button>{/if}
				</form>
			{/if}
		</section>
	</div>
</div>
