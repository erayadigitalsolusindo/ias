<script lang="ts">
	import { useQueryClient } from '@tanstack/svelte-query';
	import { page } from '$app/state';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { paged } from '#lib/paged.svelte.ts';
	import More from '#lib/More.svelte';
	import Search from '#lib/Search.svelte';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type P = { id: string; kind: string; code: string; name: string; npwp: string | null; email: string | null; phone: string | null; address: string | null; active: boolean; affiliate_company_id: string | null };

	// /master/partners?kind=supplier ; bawaan pelanggan. Izin mengikuti jenis: pelanggan -> sales, pemasok -> purchase.
	const kind = $derived(page.url.searchParams.get('kind') === 'supplier' ? 'supplier' : 'customer');
	const mod = $derived(kind === 'supplier' ? 'purchase.suppliers' : 'sales.customers');
	const qc = useQueryClient();
	const q = paged<P>(() => ({ key: ['partners', co.active], path: `/api/partners?kind=${kind}`, field: 'partners' }));

	let error = $state('');
	let edit = $state<string | null>(null), code = $state(''), name = $state(''), npwp = $state(''), email = $state(''), phone = $state(''), address = $state(''), active = $state(true), affiliate = $state('');
	function reset() { edit = null; code = name = npwp = email = phone = address = affiliate = ''; active = true; }
	function start(p: P) {
		edit = p.id; code = p.code; name = p.name; npwp = p.npwp ?? ''; email = p.email ?? ''; phone = p.phone ?? ''; address = p.address ?? ''; active = p.active; affiliate = p.affiliate_company_id ?? '';
	}
	async function run(fn: () => Promise<unknown>) {
		error = '';
		try {
			await fn();
			await qc.invalidateQueries({ queryKey: ['partners'] });
			return true;
		} catch (x) {
			error = errKey(x);
			return false;
		}
	}
	async function save(e: Event) {
		e.preventDefault();
		const body = { kind, code, name, npwp, email, phone, address, active, affiliate_company_id: affiliate || null };
		if (await run(() => api(edit ? `/api/partners/${edit}` : '/api/partners', body, edit ? 'PUT' : 'POST'))) reset();
	}
	const del = async (p: P) => (await ask(t('mst.confirmDelete'), 'danger')) && run(() => api(`/api/partners/${p.id}`, undefined, 'DELETE'));
	$effect(() => { kind; reset(); q.search = ''; });
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{kind === 'supplier' ? t('mst.suppliersTitle') : t('mst.customersTitle')}</h1>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if q.error}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	<Search {q} />
	<table data-nofilter={q.partial || undefined} class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-1">{t('mst.code')}</th><th>{t('mst.name')}</th><th>{t('mst.npwp')}</th><th>{t('mst.email')}</th><th>{t('mst.phone')}</th><th></th></tr></thead>
		<tbody>
			{#each q.rows as p (p.id)}
				<tr class="border-t {p.active ? '' : 'text-slate-400'}">
					<td class="py-1 font-mono text-xs">{p.code}</td><td>{p.name}{#if p.affiliate_company_id} <span class="rounded bg-sky-50 px-1 text-xs text-sky-700">{t('mst.affiliate')}</span>{/if}{#if !p.active} <span class="text-xs">({t('mst.inactive')})</span>{/if}</td>
					<td>{p.npwp ?? '—'}</td><td>{p.email ?? '—'}</td><td>{p.phone ?? '—'}</td>
					<td class="text-right whitespace-nowrap">
						{#if can(mod, 'edit')}<button class="text-orange-700 hover:underline" onclick={() => start(p)}>{t('common.edit')}</button>{/if}
						{#if can(mod, 'delete')}<button class="ml-2 text-red-600 hover:underline" onclick={() => del(p)}>{t('common.delete')}</button>{/if}
					</td>
				</tr>
			{:else}
				<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
			{/each}
		</tbody>
	</table>
	<More {q} />
	{#if can(mod, 'create')}
		<form class="mt-4 flex flex-wrap items-end gap-2 rounded border bg-white p-4" onsubmit={save}>
			<label class="text-sm">{t('mst.code')}<input bind:value={code} maxlength="30" required class="mt-1 block w-28 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.name')}<input bind:value={name} maxlength="150" required class="mt-1 block w-56 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.npwp')}<input bind:value={npwp} maxlength="30" class="mt-1 block w-44 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.email')}<input type="email" bind:value={email} maxlength="254" class="mt-1 block w-48 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.phone')}<input bind:value={phone} maxlength="30" class="mt-1 block w-32 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.address')}<input bind:value={address} maxlength="500" class="mt-1 block w-64 rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('mst.affiliateOf')}<select bind:value={affiliate} class="mt-1 block w-48 rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each co.list.filter((c) => c.id !== co.active && c.organization_id === co.list.find((x) => x.id === co.active)?.organization_id) as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></label>
			<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={active} />{t('coa.active')}</label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{edit ? t('common.save') : t('common.add')}</button>
			{#if edit}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={reset}>{t('common.cancel')}</button>{/if}
		</form>
	{/if}
</div>
