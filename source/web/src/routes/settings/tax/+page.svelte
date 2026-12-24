<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co, loadCompanies } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type Prof = { tax_enabled: boolean; npwp: string | null; is_pkp: boolean; nitku: string | null; tax_address: string | null; pkp_since: string | null };
	type Rule = { id: string; domain: string; key: string; value: string; valid_from: string; valid_to: string | null; source_ref: string; verification: string };
	type Code = { id: string; code: string; kind: string; name: string; rate: string; base_num: number; base_den: number; creditable: boolean; valid_from: string; valid_to: string | null; verification: string };

	const qc = useQueryClient();
	const prof = createQuery(() => ({ queryKey: ['tax-profile', co.active], queryFn: () => api<Prof>('/api/tax/profile') }));
	const enabled = $derived(prof.data?.tax_enabled === true);
	const ref = createQuery(() => ({ queryKey: ['tax-ref', co.active], queryFn: () => api<{ rules: Rule[]; codes: Code[] }>('/api/tax/reference'), enabled }));

	let nitku = $state(''), address = $state(''), since = $state('');
	let loaded = $state('');
	$effect(() => {
		const p = prof.data;
		if (p && loaded !== co.active) { nitku = p.nitku ?? ''; address = p.tax_address ?? ''; since = p.pkp_since ?? ''; loaded = co.active; }
	});
	let error = $state(''), saved = $state(false);
	async function save(e: Event) {
		e.preventDefault();
		error = '';
		saved = false;
		try {
			await api('/api/tax/profile', { nitku: nitku || null, tax_address: address || null, pkp_since: since || null }, 'PUT');
			saved = true;
			await qc.invalidateQueries({ queryKey: ['tax-profile'] });
		} catch (x) { error = errKey(x); }
	}
	// NPWP/PKP diubah lewat PUT /api/company (belum ada layar profil perusahaan); nama & bulan tahun buku dibawa apa adanya.
	const me = $derived(co.list.find((c) => c.id === co.active));
	let npwp = $state(''), pkp = $state(false), npwpFor = $state('');
	$effect(() => {
		if (me && npwpFor !== co.active) { npwp = me.npwp ?? ''; pkp = me.is_pkp; npwpFor = co.active; }
	});
	async function saveNpwp(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await api('/api/company', { name: me!.name, npwp: npwp.trim() || null, is_pkp: pkp, fiscal_year_start_month: me!.fiscal_year_start_month }, 'PATCH');
			await loadCompanies();
			for (const k of ['tax-profile', 'tax-ref']) await qc.invalidateQueries({ queryKey: [k] });
		} catch (x) { error = errKey(x); }
	}
	const badge = (v: string) => (v === 'verified' ? 'bg-green-100 text-green-800' : 'bg-amber-100 text-amber-800');
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('tax.title')}</h1>
	{#if prof.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(prof.error))}</p>{/if}
	{#if prof.data}
		<form class="mt-4 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveNpwp}>
			<label class="text-sm">{t('tax.npwp')}<input bind:value={npwp} disabled={me?.hr_managed} title={me?.hr_managed ? t('err.MANAGED_BY_HR') : undefined} inputmode="numeric" maxlength="30" class="mt-1 block w-56 rounded border px-2 py-1 font-mono" /></label>
			<label class="flex items-center gap-1 text-sm"><input type="checkbox" bind:checked={pkp} />{t('tax.pkp')}</label>
			{#if can('company', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
		</form>
		{#if error}<p class="mt-2 text-sm text-red-600">{te(error)}</p>{/if}
	{/if}
	{#if prof.data && !enabled}
		<p class="mt-4 rounded bg-amber-50 p-3 text-sm text-amber-800">{t('tax.disabled')}</p>
	{:else if prof.data}
		<p class="mt-2 rounded bg-amber-50 p-3 text-sm text-amber-800">{t('tax.warn')}</p>
		<section class="mt-6">
			<h2 class="font-medium">{t('tax.profile')}</h2>
			<form class="mt-3 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={save}>
				<label class="text-sm">{t('tax.nitku')}<input bind:value={nitku} maxlength="22" inputmode="numeric" class="mt-1 block w-56 rounded border px-2 py-1 font-mono" /></label>
				<label class="text-sm">{t('tax.pkpSince')}<input type="date" bind:value={since} class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('tax.address')}<input bind:value={address} maxlength="500" class="mt-1 block w-80 rounded border px-2 py-1" /></label>
				{#if can('settings', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
			</form>
			<p class="mt-1 text-xs text-slate-500">{t('tax.nitkuHint')}</p>
			{#if saved}<p class="mt-2 text-sm text-green-700">{t('common.saved')}</p>{/if}
		</section>

		<section class="mt-8">
			<h2 class="font-medium">{t('tax.codes')}</h2>
			{#if ref.isError}<p class="mt-2 text-sm text-red-600">{te(errKey(ref.error))}</p>{/if}
			<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('mst.code')}</th><th>{t('mst.name')}</th><th class="text-right">{t('tax.rate')}</th><th class="text-right">{t('tax.base')}</th><th>{t('tax.creditable')}</th><th>{t('tax.validFrom')}</th><th>{t('tax.status')}</th></tr></thead>
				<tbody>
					{#each ref.data?.codes ?? [] as c (c.id)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{c.code}</td><td>{c.name}</td><td class="text-right">{Number(c.rate)}</td><td class="text-right">{c.base_num}/{c.base_den}</td>
							<td>{c.creditable ? t('tax.yes') : t('tax.no')}</td><td>{c.valid_from}{c.valid_to ? ` – ${c.valid_to}` : ''}</td>
							<td><span class="rounded px-2 py-0.5 text-xs {badge(c.verification)}">{c.verification === 'verified' ? t('tax.verified') : t('tax.needsReview')}</span></td></tr>
					{/each}
				</tbody>
			</table></div>
		</section>
		<section class="mt-8">
			<h2 class="font-medium">{t('tax.rules')}</h2>
			<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('tax.rules')}</th><th>{t('tax.source')}</th><th>{t('tax.validFrom')}</th><th>{t('tax.status')}</th></tr></thead>
				<tbody>
					{#each ref.data?.rules ?? [] as r (r.id)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{r.domain}/{r.key}</td><td>{r.source_ref}</td><td>{r.valid_from}{r.valid_to ? ` – ${r.valid_to}` : ''}</td>
							<td><span class="rounded px-2 py-0.5 text-xs {badge(r.verification)}">{r.verification === 'verified' ? t('tax.verified') : t('tax.needsReview')}</span></td></tr>
					{/each}
				</tbody>
			</table></div>
		</section>
	{/if}
</div>
