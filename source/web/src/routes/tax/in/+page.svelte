<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import Search from '#lib/Search.svelte';
	import { paged } from '#lib/paged.svelte.ts';
	import More from '#lib/More.svelte';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Bill = { id: string; number: string; supplier_name: string; date: string; net: string; tax: string; total: string; tax_creditable: boolean };
	type Doc = { id: string; purchase_bill_id: string; bill_number: string; nsfp: string; seller_name: string; seller_npwp: string; date: string; period: string; dpp: string; ppn: string; creditable: boolean; b3_reason: string; note: string; bill_date: string; bill_creditable: boolean };
	type Prof = { tax_enabled: boolean; is_pkp: boolean };

	const qc = useQueryClient();
	const prof = createQuery(() => ({ queryKey: ['tax-profile', co.active], queryFn: () => api<Prof>('/api/tax/profile') }));
	const docs = paged<Doc>(() => ({ key: ['tax-in', co.active], path: '/api/tax/in', field: 'docs' }));
	const bills = paged<Bill>(() => ({ key: ['purchase-bills', co.active], path: '/api/purchase/bills?only=untaxed', field: 'bills', limit: 500, enabled: prof.data?.tax_enabled === true }));

	let error = $state(''), ok = $state(false);
	let editID = $state(''), billID = $state(''), nsfp = $state(''), date = $state(todayISO()), period = $state(todayISO().slice(0, 7));
	const editing = $derived(docs.rows.find((d) => d.id === editID));
	let creditable = $state(true), reason = $state(''), note = $state('');

	function billChanged(id: string) {
		const b = bills.rows.find((x) => x.id === id);
		if (!b) return;
		date = b.date;
		period = b.date.slice(0, 7);
		creditable = b.tax_creditable;
	}
	function edit(d: Doc) {
		editID = d.id; billID = d.purchase_bill_id; nsfp = d.nsfp; date = d.date; period = d.period;
		creditable = d.creditable; reason = d.b3_reason; note = d.note;
	}
	function reset() {
		editID = ''; billID = ''; nsfp = ''; date = todayISO(); period = todayISO().slice(0, 7);
		creditable = true; reason = ''; note = '';
	}
	async function refresh() {
		for (const k of ['tax-in', 'purchase-bills']) await qc.invalidateQueries({ queryKey: [k] });
	}
	async function save(e: Event) {
		e.preventDefault();
		error = '';
		ok = false;
		const body = { purchase_bill_id: billID, nsfp, date, period, creditable, b3_reason: creditable ? '' : reason, note };
		try {
			if (editID) await api(`/api/tax/in/${editID}`, body, 'PUT');
			else await api('/api/tax/in', body, 'POST');
			ok = true;
			reset();
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function remove(d: Doc) {
		error = '';
		try {
			await api(`/api/tax/in/${d.id}`, {}, 'DELETE');
			if (editID === d.id) reset();
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	const cell = 'text-right font-mono';
	const b3Name = (r: string) =>
		({
			incomplete: t('tin.b3_incomplete'),
			no_relation: t('tin.b3_no_relation'),
			exempt: t('tin.b3_exempt'),
			other: t('tin.b3_other')
		})[r] ?? r;
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('tin.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('tin.hint')}</p>
	{#if prof.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(prof.error))}</p>{/if}
	{#if prof.data && (!prof.data.tax_enabled || !prof.data.is_pkp)}
		<p class="mt-4 rounded bg-amber-50 p-3 text-sm text-amber-800">{t('tin.notPkp')}</p>
	{:else if prof.data}
		{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
		{#if ok}<p class="mt-3 text-sm text-green-700">{t('common.saved')}</p>{/if}
		<form class="mt-5 rounded border bg-white p-4" onsubmit={save}>
			<h2 class="font-medium">{editID ? t('tin.edit') : t('tin.new')}</h2>
			<div class="mt-3 grid gap-3 md:grid-cols-2">
				<label class="text-sm md:col-span-2">{t('tin.bill')}
					<select bind:value={billID} disabled={!!editID} onchange={() => billChanged(billID)} class="mt-1 block w-full rounded border px-2 py-1 disabled:bg-slate-100">
						<option value="">{t('tin.pickBill')}</option>
						{#if editing}<option value={editing.purchase_bill_id}>{editing.bill_number} — {editing.seller_name}</option>
						{:else}{#each bills.rows as b (b.id)}
							<option value={b.id}>{b.number} — {b.supplier_name} — DPP {fmtMoney(b.net)} / PPN {fmtMoney(b.tax)}</option>
						{/each}{/if}
					</select>
				</label>
				{#if !editID}<div class="md:col-span-2"><More q={bills} /></div>{/if}
				<label class="text-sm md:col-span-2">{t('tin.nsfp')}<input bind:value={nsfp} maxlength="17" inputmode="numeric" class="mt-1 block w-full rounded border px-2 py-1 font-mono" /></label>
				<label class="text-sm">{t('tin.docDate')}<input type="date" bind:value={date} class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('tin.period')}<input type="month" bind:value={period} class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={creditable} />{t('tin.creditable')}</label>
				{#if !creditable}
					<label class="text-sm">{t('tin.b3')}
						<select bind:value={reason} class="mt-1 block w-full rounded border px-2 py-1">
							<option value="">{t('tin.pickB3')}</option>
							<option value="incomplete">{t('tin.b3Incomplete')}</option>
							<option value="no_relation">{t('tin.b3Relation')}</option>
							<option value="exempt">{t('tin.b3Exempt')}</option>
							<option value="other">{t('tin.b3Other')}</option>
						</select>
					</label>
				{/if}
				<label class="text-sm md:col-span-2">{t('tin.note')}<input bind:value={note} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			</div>
			<p class="mt-2 text-xs text-slate-500">{t('tin.periodHint')}</p>
			<div class="mt-3 flex gap-2">
				{#if can('purchase.tax', editID ? 'edit' : 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
				{#if editID}<button type="button" class="rounded border px-3 py-2 text-sm" onclick={reset}>{t('common.cancel')}</button>{/if}
			</div>
		</form>

		<section class="mt-8">
			<h2 class="font-medium">{t('tin.docs')}</h2>
			<Search q={docs} />
			<div class="overflow-x-auto"><table data-nofilter={docs.partial || undefined} class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('tin.period')}</th><th>{t('tin.docDate')}</th><th>{t('tin.bill')}</th><th>{t('tin.seller')}</th><th class="text-right">DPP</th><th class="text-right">{t('tin.ppn')}</th><th>{t('tin.status')}</th><th>{t('tin.nsfp')}</th><th></th></tr></thead>
				<tbody>
					{#each docs.rows as d (d.id)}
						<tr class="border-t align-top">
							<td class="py-1">{d.period}</td>
							<td>{d.date}</td>
							<td>{d.bill_number}<div class="text-xs text-slate-500">{d.seller_name}</div></td>
							<td class="text-xs">NPWP {d.seller_npwp}</td>
							<td class={cell}>{fmtMoney(d.dpp)}</td>
							<td class={cell}>{fmtMoney(d.ppn)}</td>
							<td>{d.creditable ? t('tin.credited') : `${t('tin.b3Short')}: ${b3Name(d.b3_reason)}`}</td>
							<td class="font-mono text-xs">{d.nsfp}</td>
							<td class="py-1 text-right">
								{#if can('purchase.tax', 'edit')}<button class="rounded border px-2 py-1 text-xs" onclick={() => edit(d)}>{t('tin.edit')}</button>{/if}
								{#if can('purchase.tax', 'delete')}<button class="ml-1 rounded border px-2 py-1 text-xs text-red-700" onclick={() => remove(d)}>{t('common.delete')}</button>{/if}
							</td>
						</tr>
					{:else}<tr><td colspan="9" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
				</tbody>
			</table></div>
			<More q={docs} />
		</section>
	{/if}
</div>
