<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Slip = { id: string; purchase_payment_id: string; payment_number: string; number: string; kind: string; partner_name: string; partner_npwp: string; date: string; period: string; pph_code: string; pph_rate: string; dpp: string; pph_amount: string; deposit_id: string | null; note: string };
	type Deposit = { id: string; tax_kind: string; period: string; amount: string; billing_code: string; ntpn: string; paid_date: string; note: string; slips: number; covered: string };
	type In = { id: string; partner_id: string | null; partner_name: string; number: string; kind: string; date: string; period: string; dpp: string; pph_amount: string; pph_code: string; note: string };
	type Summary = { period: string; slips: number; withheld: string; deposited: string; diff: string };
	type Partner = { id: string; name: string };

	let period = $state(todayISO().slice(0, 7));
	const qc = useQueryClient();
	const key = $derived(['tax-wh', co.active, period]);
	const slips = createQuery(() => ({ queryKey: [...key, 'slips'], queryFn: () => api<Slip[]>(`/api/tax/withholding/slips?period=${period}`) }));
	const deposits = createQuery(() => ({ queryKey: [...key, 'deposits'], queryFn: () => api<Deposit[]>(`/api/tax/withholding/deposits?period=${period}`) }));
	const ins = createQuery(() => ({ queryKey: [...key, 'in'], queryFn: () => api<In[]>(`/api/tax/withholding/in?period=${period}`) }));
	const sum = createQuery(() => ({ queryKey: [...key, 'summary'], queryFn: () => api<Summary>(`/api/tax/withholding/summary?period=${period}`) }));
	const partners = createQuery(() => ({ queryKey: ['partners', co.active, 'customer'], queryFn: () => api<{ partners: Partner[] }>('/api/partners?kind=customer') }));

	let error = $state(''), ok = $state('');
	async function refresh() {
		await qc.invalidateQueries({ queryKey: ['tax-wh'] });
	}
	async function generate() {
		error = ''; ok = '';
		try {
			const r = await api<{ created: number }>('/api/tax/withholding/slips/generate', { period }, 'POST');
			ok = `+${r.created}`;
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	let dKind = $state('pph23'), dPeriod = $state(todayISO().slice(0, 7)), dAmount = $state('');
	let dBilling = $state(''), dNtpn = $state(''), dDate = $state(todayISO()), dNote = $state(''), dSlipIDs = $state<string[]>([]);
	const family = (c: string) => /^PPH23/.test(c) ? 'pph23' : /^(PPH42|PPH4_2)/.test(c) ? 'pph4_2' : /^PPH21/.test(c) ? 'pph21' : /^PPH26/.test(c) ? 'pph26' : /^PPH(_)?FINAL/.test(c) ? 'pph_final' : 'other';
	const openSlips = $derived((slips.data ?? []).filter((s) => s.period === dPeriod && !s.deposit_id &&
		dKind !== 'ppn' && (dKind === 'other' || family(s.pph_code) === dKind)));
	const picked = $derived(openSlips.filter((s) => dSlipIDs.includes(s.id)).reduce((n, s) => n + Number(s.pph_amount), 0).toFixed(2));
	async function saveDeposit(e: Event) {
		e.preventDefault(); error = ''; ok = '';
		try {
			await api('/api/tax/withholding/deposits', { tax_kind: dKind, period: dPeriod, amount: dAmount, billing_code: dBilling, ntpn: dNtpn, paid_date: dDate, note: dNote, slip_ids: dSlipIDs }, 'POST');
			dAmount = ''; dBilling = ''; dNtpn = ''; dNote = ''; dSlipIDs = [];
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function unlinkSlip(s: Slip) {
		error = '';
		try { await api(`/api/tax/withholding/deposits/${s.deposit_id}/slips/${s.id}`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
	async function removeDeposit(d: Deposit) {
		error = '';
		try { await api(`/api/tax/withholding/deposits/${d.id}`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
	let iPartner = $state(''), iNumber = $state(''), iDate = $state(todayISO()), iDpp = $state('');
	let iPph = $state(''), iCode = $state('PPH23_JASA'), iNote = $state('');
	async function saveIn(e: Event) {
		e.preventDefault(); error = ''; ok = '';
		try {
			await api('/api/tax/withholding/in', { partner_id: iPartner || null, number: iNumber, kind: 'bppu', date: iDate, period: iDate.slice(0, 7), dpp: iDpp, pph_amount: iPph, pph_code: iCode, note: iNote }, 'POST');
			iNumber = ''; iDpp = ''; iPph = ''; iNote = '';
			await refresh();
		} catch (x) { error = errKey(x); }
	}
	async function removeIn(r: In) {
		error = '';
		try { await api(`/api/tax/withholding/in/${r.id}`, {}, 'DELETE'); await refresh(); } catch (x) { error = errKey(x); }
	}
	const KINDS: Record<string, string> = { ppn: 'PPN', pph23: 'PPh 23', pph4_2: 'PPh 4(2)', pph_final: 'PPh final' };
	const cell = 'text-right font-mono';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('wh.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('wh.hint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3">
		<label class="text-sm">{t('wh.period')}<input type="month" bind:value={period} class="ml-1 rounded border px-2 py-1" /></label>
	</div>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if ok}<p class="mt-3 text-sm text-green-700">{ok}</p>{/if}

	{#if sum.data}
		<div class="mt-4 grid gap-3 sm:grid-cols-3">
			<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('wh.withheld')}</div><div class="font-mono">{fmtMoney(sum.data.withheld)}</div></div>
			<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('wh.deposited')}</div><div class="font-mono">{fmtMoney(sum.data.deposited)}</div></div>
			<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('wh.diff')}</div><div class="font-mono {sum.data.diff !== '0.00' ? 'text-red-600' : ''}">{fmtMoney(sum.data.diff)}</div></div>
		</div>
	{/if}

	<section class="mt-8">
		<div class="flex items-center justify-between gap-2">
			<h2 class="font-medium">{t('wh.slips')}</h2>
			{#if can('purchase.tax', 'create')}<button class="rounded bg-orange-600 px-3 py-1 text-sm text-white hover:bg-orange-700" onclick={generate}>{t('wh.generate')}</button>{/if}
		</div>
		<p class="mt-1 text-xs text-slate-500">{t('wh.slipsHint')}</p>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('wh.number')}</th><th>{t('wh.date')}</th><th>{t('wh.partner')}</th><th>{t('wh.code')}</th><th class="text-right">DPP</th><th class="text-right">PPh</th><th>{t('wh.deposit')}</th></tr></thead>
			<tbody>
				{#each slips.data ?? [] as s (s.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{s.number}<div class="text-slate-500">{s.payment_number}</div></td><td>{s.date}</td>
						<td>{s.partner_name}<div class="text-xs text-slate-500">{s.partner_npwp}</div></td><td class="text-xs">{s.pph_code}</td>
						<td class={cell}>{fmtMoney(s.dpp)}</td><td class={cell}>{fmtMoney(s.pph_amount)}</td>
						<td class="text-xs">{#if s.deposit_id}<span class="text-green-700">{t('wh.linked')}</span>
							{#if can('purchase.tax', 'edit')}<button class="ml-1 rounded border px-1 text-red-700" onclick={() => unlinkSlip(s)}>{t('wh.unlink')}</button>{/if}
						{:else}<span class="text-slate-500">{t('wh.unlinked')}</span>{/if}</td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('wh.deposits')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('wh.depositsHint')}</p>
		<form class="mt-3 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveDeposit}>
			<label class="text-sm">{t('wh.taxKind')}
				<select bind:value={dKind} class="mt-1 block rounded border px-2 py-1">
					<option value="ppn">PPN</option><option value="pph23">PPh 23</option><option value="pph4_2">PPh 4(2)</option>
					<option value="pph_final">PPh final</option><option value="other">{t('fn.other')}</option>
				</select>
			</label>
			<label class="text-sm">{t('wh.period')}<input type="month" bind:value={dPeriod} class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('wh.amount')}<input bind:value={dAmount} inputmode="decimal" class="mt-1 block w-28 rounded border px-2 py-1 text-right font-mono" /></label>
			<label class="text-sm">{t('wh.billing')}<input bind:value={dBilling} maxlength="15" inputmode="numeric" class="mt-1 block w-40 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">NTPN<input bind:value={dNtpn} maxlength="16" class="mt-1 block w-40 rounded border px-2 py-1 font-mono uppercase" /></label>
			<label class="text-sm">{t('wh.date')}<input type="date" bind:value={dDate} class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('wh.note')}<input bind:value={dNote} maxlength="500" class="mt-1 block rounded border px-2 py-1" /></label>
			{#if can('purchase.tax', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
		</form>
		{#if openSlips.length}
			<div class="mt-2 rounded border bg-white p-3 text-sm">
				<div class="text-slate-500">{t('wh.linkSlips')} <span class="font-mono">{fmtMoney(picked)}</span></div>
				{#each openSlips as s (s.id)}
					<label class="mt-1 flex items-center gap-2"><input type="checkbox" checked={dSlipIDs.includes(s.id)}
						onchange={(e) => (dSlipIDs = e.currentTarget.checked ? [...dSlipIDs, s.id] : dSlipIDs.filter((x) => x !== s.id))} />
						<span class="font-mono text-xs">{s.number}</span><span>{s.partner_name}</span><span class="ml-auto font-mono">{fmtMoney(s.pph_amount)}</span></label>
				{/each}
			</div>
		{/if}
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('wh.taxKind')}</th><th>{t('wh.period')}</th><th>{t('wh.date')}</th><th>{t('wh.billing')}</th><th>NTPN</th><th class="text-right">{t('wh.amount')}</th><th></th></tr></thead>
			<tbody>
				{#each deposits.data ?? [] as d (d.id)}
					<tr class="border-t"><td class="py-1">{KINDS[d.tax_kind] ?? t('fn.other')}</td><td>{d.period}</td><td>{d.paid_date}</td>
						<td class="font-mono text-xs">{d.billing_code}</td><td class="font-mono text-xs">{d.ntpn}</td><td class={cell}>{fmtMoney(d.amount)}<div class="text-xs text-slate-500">{d.slips} {t('ro.wh.unit')} · {fmtMoney(d.covered)}</div></td>
						<td class="text-right">{#if can('purchase.tax', 'delete')}<button class="rounded border px-2 py-1 text-xs text-red-700" onclick={() => removeDeposit(d)}>{t('common.delete')}</button>{/if}</td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('wh.ins')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('wh.insHint')}</p>
		<form class="mt-3 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveIn}>
			<label class="text-sm">{t('wh.partner')}
				<select bind:value={iPartner} class="mt-1 block rounded border px-2 py-1">
					<option value="">{t('bank.choose')}</option>
					{#each partners.data?.partners ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
				</select>
			</label>
			<label class="text-sm">{t('wh.number')}<input bind:value={iNumber} maxlength="60" class="mt-1 block w-40 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">{t('wh.date')}<input type="date" bind:value={iDate} class="mt-1 block rounded border px-2 py-1" /></label>
			<label class="text-sm">DPP<input bind:value={iDpp} inputmode="decimal" class="mt-1 block w-28 rounded border px-2 py-1 text-right font-mono" /></label>
			<label class="text-sm">PPh<input bind:value={iPph} inputmode="decimal" class="mt-1 block w-28 rounded border px-2 py-1 text-right font-mono" /></label>
			<label class="text-sm">{t('wh.code')}<input bind:value={iCode} maxlength="30" class="mt-1 block w-32 rounded border px-2 py-1 font-mono" /></label>
			<label class="text-sm">{t('wh.note')}<input bind:value={iNote} maxlength="500" class="mt-1 block rounded border px-2 py-1" /></label>
			{#if can('sales', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
		</form>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('wh.number')}</th><th>{t('wh.date')}</th><th>{t('wh.partner')}</th><th>{t('wh.code')}</th><th class="text-right">DPP</th><th class="text-right">PPh</th><th></th></tr></thead>
			<tbody>
				{#each ins.data ?? [] as r (r.id)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{r.number}</td><td>{r.date}</td><td>{r.partner_name || '—'}</td><td class="text-xs">{r.pph_code || '—'}</td>
						<td class={cell}>{fmtMoney(r.dpp)}</td><td class={cell}>{fmtMoney(r.pph_amount)}</td>
						<td class="text-right">{#if can('sales', 'delete')}<button class="rounded border px-2 py-1 text-xs text-red-700" onclick={() => removeIn(r)}>{t('common.delete')}</button>{/if}</td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>
</div>
