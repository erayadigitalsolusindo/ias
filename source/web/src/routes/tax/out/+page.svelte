<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Doc = {
		id: string; sales_invoice_id: string; invoice_number: string; status: string;
		status_code: string; replaces_id: string | null; replaced_by_id: string | null;
		transaction_code: string; transaction_name: string; date: string; period: string;
		serial_number: string | null; buyer_name: string; buyer_npwp: string; buyer_nik: string;
		buyer_nitku: string; buyer_address: string; note: string;
		dpp: string; dpp_lain: string; ppn: string; total: string;
		tax_code: string; tax_rate: string; tax_valid_from: string; tax_verification: string;
		needs_review: boolean; seller_name: string; seller_npwp: string; seller_nitku: string;
		seller_address: string; issued_at: string;
	};
	type Inv = { id: string; number: string; kind: string; customer_id: string; customer_name: string; doc_date: string; net: string; tax: string; total: string; tax_verification: string | null };
	type Partner = { id: string; name: string; npwp: string | null };
	type Serial = { id: string; year: number; number: string; status: string; used_at: string; invoice_number: string | null };
	type ReturnNote = { id: string; sales_invoice_id: string; credit_number: string; tax_out_invoice_id: string | null; serial_number: string; number: string; date: string; dpp: string; ppn: string };
	type CodeOpt = { code: string; name: string };
	type Prof = { tax_enabled: boolean; is_pkp: boolean };

	const qc = useQueryClient();
	const prof = createQuery(() => ({ queryKey: ['tax-profile', co.active], queryFn: () => api<Prof>('/api/tax/profile') }));
	const docs = createQuery(() => ({ queryKey: ['tax-out', co.active], queryFn: () => api<Doc[]>('/api/tax/out') }));
	const invs = createQuery(() => ({ queryKey: ['sales-invoices', co.active, 'invoice'], queryFn: () => api<{ invoices: Inv[] }>('/api/sales/invoices?kind=invoice'), enabled: prof.data?.tax_enabled === true }));
	const partners = createQuery(() => ({ queryKey: ['partners', co.active, 'customer'], queryFn: () => api<{ partners: Partner[] }>('/api/partners?kind=customer'), enabled: prof.data?.tax_enabled === true }));
	const invList = $derived(invs.data?.invoices ?? []);
	const partnerList = $derived(partners.data?.partners ?? []);
	const codes = createQuery(() => ({ queryKey: ['tax-out-codes'], queryFn: () => api<CodeOpt[]>('/api/tax/out/codes') }));
	const serials = createQuery(() => ({ queryKey: ['tax-serials', co.active], queryFn: () => api<Serial[]>('/api/tax/serials') }));
	const credits = createQuery(() => ({ queryKey: ['sales-invoices', co.active, 'credit_note'], queryFn: () => api<{ invoices: Inv[] }>('/api/sales/invoices?kind=credit_note'), enabled: prof.data?.tax_enabled === true }));
	const returns = createQuery(() => ({ queryKey: ['tax-returns', co.active], queryFn: () => api<ReturnNote[]>('/api/tax/returns'), enabled: prof.data?.tax_enabled === true }));
	const returned = $derived(new Set((returns.data ?? []).map((r) => r.sales_invoice_id)));
	const returnable = $derived((credits.data?.invoices ?? []).filter((c) => c.tax !== '0.00' && !returned.has(c.id)));

	const activeDocFor = $derived(new Set((docs.data ?? []).filter((d) => d.status !== 'canceled').map((d) => d.sales_invoice_id)));
	const ready = $derived(invList.filter((i) => i.tax !== '0.00' && !activeDocFor.has(i.id)));
	const available = $derived((serials.data ?? []).filter((s) => s.status === 'available'));

	let error = $state(''), okMsg = $state('');
	let invID = $state(''), txCode = $state('01'), date = $state(todayISO()), buyerName = $state('');
	let npwp = $state(''), nik = $state(''), nitku = $state(''), address = $state(''), note = $state('');
	let serialYear = $state(Number(todayISO().slice(0, 4))), serialText = $state('');
	let issuing = $state(''), serialPick: Record<string, string> = $state({});

	function pick(id: string) {
		invID = id;
		const inv = invList.find((i) => i.id === id);
		if (!inv) return;
		date = inv.doc_date;
		buyerName = inv.customer_name;
		const p = partnerList.find((x) => x.id === inv.customer_id);
		npwp = p?.npwp ?? '';
		nik = '';
	}
	async function refresh() {
		for (const k of ['tax-out', 'tax-serials', 'tax-returns']) await qc.invalidateQueries({ queryKey: [k] });
	}
	async function replace(d: Doc) {
		error = '';
		try {
			await api(`/api/tax/out/${d.id}/replace`, { date: todayISO() }, 'POST');
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function createReturn(c: Inv) {
		error = '';
		try {
			await api('/api/tax/returns', { sales_invoice_id: c.id }, 'POST');
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function create(e: Event) {
		e.preventDefault();
		error = '';
		okMsg = '';
		try {
			await api('/api/tax/out', {
				sales_invoice_id: invID, transaction_code: txCode, date,
				buyer_name: buyerName, buyer_npwp: npwp || null, buyer_nik: nik || null,
				buyer_nitku: nitku || null, buyer_address: address || null, note
			}, 'POST');
			invID = ''; npwp = ''; nik = ''; nitku = ''; address = ''; note = '';
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function issue(d: Doc) {
		error = '';
		okMsg = '';
		const serial_id = serialPick[d.id];
		if (!serial_id) { error = 'txi.pickSerial'; return; }
		issuing = d.id;
		try {
			await api(`/api/tax/out/${d.id}/issue`, { serial_id }, 'POST');
			await refresh();
		} catch (x) { error = errKey(x); } finally { issuing = ''; }
	}
	async function cancel(d: Doc) {
		error = '';
		try {
			await api(`/api/tax/out/${d.id}/cancel`, {}, 'POST');
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function addSerials(e: Event) {
		e.preventDefault();
		error = '';
		okMsg = '';
		const numbers = serialText.split(/[\s;,]+/).map((s) => s.trim()).filter(Boolean);
		try {
			const r = await api<{ added: number }>('/api/tax/serials', { year: serialYear, numbers }, 'POST');
			okMsg = `+${r.added}`;
			serialText = '';
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	const badge = (s: string) =>
		s === 'issued' ? 'bg-green-100 text-green-800' : s === 'replaced' ? 'bg-sky-100 text-sky-800' : s === 'canceled' ? 'bg-slate-200 text-slate-600' : 'bg-amber-100 text-amber-800';
	const statusLabel = (s: string) =>
		s === 'issued' ? t('txi.issued') : s === 'replaced' ? t('txi.replaced') : s === 'canceled' ? t('txi.canceled') : t('txi.draft');
	const pct = (r: string) => (r ? Number(r).toLocaleString('id-ID') + '%' : '');
	const cell = 'text-right font-mono';
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('txi.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('txi.hint')}</p>
	{#if prof.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(prof.error))}</p>{/if}
	{#if prof.data && (!prof.data.tax_enabled || !prof.data.is_pkp)}
		<p class="mt-4 rounded bg-amber-50 p-3 text-sm text-amber-800">{t('txi.notPkp')}</p>
	{:else if prof.data}
		{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
		{#if okMsg}<p class="mt-3 text-sm text-green-700">{okMsg}</p>{/if}

		<form class="mt-5 rounded border bg-white p-4" onsubmit={create}>
			<h2 class="font-medium">{t('txi.new')}</h2>
			<div class="mt-3 grid gap-3 md:grid-cols-2">
				<label class="text-sm md:col-span-2">{t('txi.invoice')}
					<select bind:value={invID} onchange={() => pick(invID)} class="mt-1 block w-full rounded border px-2 py-1">
						<option value="">{t('txi.pickInvoice')}</option>
						{#each ready as i (i.id)}
							<option value={i.id}>{i.number} — {i.customer_name} — DPP {fmtMoney(i.net)} / PPN {fmtMoney(i.tax)}</option>
						{/each}
					</select>
				</label>
				<label class="text-sm">{t('txi.txCode')}
					<select bind:value={txCode} class="mt-1 block w-full rounded border px-2 py-1">
						{#each codes.data ?? [] as c (c.code)}<option value={c.code}>{c.code} — {c.name}</option>{/each}
					</select>
				</label>
				<label class="text-sm">{t('txi.docDate')}<input type="date" bind:value={date} class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('txi.buyerName')}<input bind:value={buyerName} maxlength="150" class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('txi.npwp')}<input bind:value={npwp} maxlength="16" inputmode="numeric" class="mt-1 block w-full rounded border px-2 py-1 font-mono" /></label>
				<label class="text-sm">{t('txi.nik')}<input bind:value={nik} maxlength="16" inputmode="numeric" class="mt-1 block w-full rounded border px-2 py-1 font-mono" /></label>
				<label class="text-sm">{t('txi.nitku')}<input bind:value={nitku} maxlength="22" inputmode="numeric" class="mt-1 block w-full rounded border px-2 py-1 font-mono" /></label>
				<label class="text-sm md:col-span-2">{t('txi.address')}<input bind:value={address} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
				<label class="text-sm md:col-span-2">{t('txi.note')}<input bind:value={note} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			</div>
			<p class="mt-2 text-xs text-slate-500">{t('txi.buyerHint')}</p>
			{#if can('sales.tax', 'create')}<button class="mt-3 rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('txi.create')}</button>{/if}
		</form>

		<section class="mt-8">
			<h2 class="font-medium">{t('txi.docs')}</h2>
			<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('txi.docDate')}</th><th>{t('txi.invoice')}</th><th>{t('txi.buyerName')}</th><th>{t('txi.txCode')}</th><th class="text-right">DPP</th><th class="text-right">{t('txi.dppOther')}</th><th class="text-right">{t('txi.ppn')}</th><th>{t('txi.serialNumber')}</th><th>{t('txi.status')}</th><th></th></tr></thead>
				<tbody>
					{#each docs.data ?? [] as d (d.id)}
						<tr class="border-t align-top">
							<td class="py-1">{d.date}</td>
							<td>{d.invoice_number}</td>
							<td>{d.buyer_name}<div class="text-xs text-slate-500">{d.buyer_npwp ? `NPWP ${d.buyer_npwp}` : `NIK ${d.buyer_nik}`}{d.buyer_nitku ? ` · ${d.buyer_nitku}` : ''}</div></td>
							<td class="text-xs">{d.transaction_code}<div class="text-slate-500">{d.transaction_name}</div></td>
							<td class={cell}>{fmtMoney(d.dpp)}</td>
							<td class={cell}>{fmtMoney(d.dpp_lain)}</td>
							<td class={cell}>{fmtMoney(d.ppn)}</td>
							<td class="font-mono text-xs">{d.serial_number ?? '—'}</td>
							<td><span class="rounded px-2 py-0.5 text-xs {badge(d.status)}">{statusLabel(d.status)}</span>
								{#if d.status_code === '01'}<span class="ml-1 rounded bg-indigo-100 px-2 py-0.5 text-xs text-indigo-800">{t('txi.replacement')}</span>{/if}
								{#if d.needs_review}<div class="mt-1 text-xs text-amber-700">{t('txi.review')}</div>{/if}
							</td>
							<td class="py-1">
								{#if (d.status === 'draft' || d.status === 'issued') && can('sales.tax', 'edit')}
									<div class="flex items-center gap-1">
										{#if d.status === 'draft'}
											<select bind:value={serialPick[d.id]} class="rounded border px-1 py-1 text-xs">
												<option value="">{t('txi.pickSerial')}</option>
												{#each available.filter((s) => s.year === Number(d.date.slice(0, 4)) && s.number.slice(2, 4) === d.status_code) as s (s.id)}
													<option value={s.id}>{s.number}</option>
												{/each}
											</select>
											<button class="rounded border px-2 py-1 text-xs" disabled={issuing === d.id} onclick={() => issue(d)}>{t('txi.issue')}</button>
										{/if}
										{#if d.status_code === '00'}<button class="rounded border px-2 py-1 text-xs" onclick={() => replace(d)}>{t('txi.replace')}</button>{/if}
										<button class="rounded border px-2 py-1 text-xs text-slate-600" onclick={() => cancel(d)}>{t('txi.cancelDoc')}</button>
									</div>
								{/if}
							</td>
						</tr>
					{:else}<tr><td colspan="10" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
				</tbody>
			</table></div>
			<p class="mt-1 text-xs text-slate-500">{t('txi.taxMeta')}: {docs.data?.[0]?.tax_code ?? '—'} {docs.data?.[0] ? pct(docs.data[0].tax_rate) : ''}</p>
		</section>

		<section class="mt-8">
			<h2 class="font-medium">{t('txi.returns')}</h2>
			<p class="mt-1 text-xs text-slate-500">{t('txi.returnsHint')}</p>
			<div class="mt-2 flex flex-wrap gap-2">
				{#each returnable as c (c.id)}
					{#if can('sales.tax', 'create')}<button class="rounded border px-2 py-1 text-xs" onclick={() => createReturn(c)}>{t('txi.makeReturn')}: {c.number}</button>{/if}
				{:else}<span class="text-xs text-slate-500">{t('txi.noReturns')}</span>{/each}
			</div>
			<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('txi.retNumber')}</th><th>{t('txi.docDate')}</th><th>{t('txi.retCredit')}</th><th>{t('txi.serialNumber')}</th><th class="text-right">DPP</th><th class="text-right">{t('txi.ppn')}</th></tr></thead>
				<tbody>
					{#each returns.data ?? [] as r (r.id)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{r.number}</td><td>{r.date}</td><td>{r.credit_number}</td><td class="font-mono text-xs">{r.serial_number || '—'}</td><td class={cell}>{fmtMoney(r.dpp)}</td><td class={cell}>{fmtMoney(r.ppn)}</td></tr>
					{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
				</tbody>
			</table></div>
		</section>

		<section class="mt-8">
			<h2 class="font-medium">{t('txi.serials')}</h2>
			<p class="mt-1 text-xs text-slate-500">{t('txi.serialHint')}</p>
			<form class="mt-3 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={addSerials}>
				<label class="text-sm">{t('txi.year')}<input type="number" min="2000" max="2100" bind:value={serialYear} class="mt-1 block w-28 rounded border px-2 py-1" /></label>
				<label class="text-sm grow">{t('txi.serialNumbers')}
					<textarea bind:value={serialText} rows="3" placeholder="0100xxxxxxxxxxxxx" class="mt-1 block w-full rounded border px-2 py-1 font-mono text-xs"></textarea>
				</label>
				{#if can('sales.tax', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('txi.addSerials')}</button>{/if}
			</form>
			<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('txi.year')}</th><th>{t('txi.serialNumber')}</th><th>{t('txi.status')}</th><th>{t('txi.invoice')}</th></tr></thead>
				<tbody>
					{#each serials.data ?? [] as s (s.id)}
						<tr class="border-t"><td class="py-1">{s.year}</td><td class="font-mono text-xs">{s.number}</td>
							<td>{s.status === 'used' ? t('txi.used') : t('txi.available')}</td><td class="text-xs">{s.invoice_number ?? '—'}</td></tr>
					{:else}<tr><td colspan="4" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
				</tbody>
			</table></div>
		</section>
	{/if}
</div>
