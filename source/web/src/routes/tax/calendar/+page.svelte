<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Month = {
		period: string; ppn_due: string; pph_pay_due: string; pph_report_due: string;
		out_docs: number; in_docs: number; slips: number; withheld: string; deposited: string;
		ppn_payable: string; ppn_deposited: string; rejected: number; status: string;
	};
	type Item = { kind: string; number: string; problem: string };
	type Compliance = {
		period: string; issued_invoices: number; invoices_without_result: number; invoices_rejected: number;
		slips: number; slips_without_deposit: number; slips_rejected: number; deposit_diff: string; items: Item[];
	};
	type UMKMRow = { period: string; omzet: string; tax: string; deposited: string; diff: string };
	type UMKM = { year: number; rate: string; months: UMKMRow[]; ytd: UMKMRow; threshold: string; over: boolean };

	let year = $state(Number(todayISO().slice(0, 4)));
	let period = $state(todayISO().slice(0, 7));
	const cal = createQuery(() => ({
		queryKey: ['tax-cal', co.active, year],
		queryFn: () => api<Month[]>(`/api/tax/calendar?year=${year}`)
	}));
	const comp = createQuery(() => ({
		queryKey: ['tax-compliance', co.active, period],
		queryFn: () => api<Compliance>(`/api/tax/compliance?period=${period}`)
	}));
	const umkm = createQuery(() => ({
		queryKey: ['tax-umkm', co.active, year],
		queryFn: () => api<UMKM>(`/api/tax/umkm?year=${year}`)
	}));
	const cell = 'text-right font-mono';
	const badge = (s: string) => s === 'ok' ? 'bg-green-100 text-green-700' : s === 'attention' ? 'bg-red-100 text-red-700' : 'bg-slate-100 text-slate-500';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('cal.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('cal.hint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3">
		<label class="text-sm">{t('cal.year')}<input type="number" min="2000" max="2100" bind:value={year} class="ml-1 w-24 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('cal.period')}<input type="month" bind:value={period} class="ml-1 rounded border px-2 py-1" /></label>
	</div>
	{#if cal.error || comp.error || umkm.error}<p class="mt-3 text-sm text-red-600">{te(errKey(cal.error ?? comp.error ?? umkm.error))}</p>{/if}

	<section class="mt-6">
		<h2 class="font-medium">{t('cal.calendar')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('cal.calendarHint')}</p>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('cal.period')}</th><th>{t('cal.ppnDue')}</th><th>{t('cal.pphDue')}</th>
				<th class="text-right">PPN</th><th class="text-right">{t('cal.withheld')}</th><th class="text-right">{t('cal.deposited')}</th><th>{t('cal.status')}</th></tr></thead>
			<tbody>
				{#each cal.data ?? [] as m (m.period)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{m.period}</td>
						<td class="text-xs">{m.ppn_due}</td><td class="text-xs">{m.pph_pay_due} / {m.pph_report_due}</td>
						<td class={cell}>{fmtMoney(m.ppn_payable)}</td><td class={cell}>{fmtMoney(m.withheld)}</td><td class={cell}>{fmtMoney(m.deposited)}</td>
						<td><button class="rounded px-2 py-0.5 text-xs {badge(m.status)}" onclick={() => (period = m.period)}>{t(m.status === 'ok' ? 'cal.ok' : m.status === 'attention' ? 'cal.attention' : 'cal.empty')}</button></td></tr>
				{:else}<tr><td colspan="7" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('cal.compliance')} <span class="font-mono text-sm text-slate-500">{period}</span></h2>
		{#if comp.data}
			<div class="mt-2 grid gap-3 text-sm sm:grid-cols-4">
				<div class="rounded border bg-white p-3"><div class="text-slate-500">{t('cal.invoices')}</div><div class="font-mono">{comp.data.issued_invoices}</div></div>
				<div class="rounded border bg-white p-3"><div class="text-slate-500">{t('cal.noResult')}</div><div class="font-mono">{comp.data.invoices_without_result}</div></div>
				<div class="rounded border bg-white p-3"><div class="text-slate-500">{t('cal.slips')}</div><div class="font-mono">{comp.data.slips}</div></div>
				<div class="rounded border bg-white p-3"><div class="text-slate-500">{t('cal.noDeposit')}</div><div class="font-mono">{comp.data.slips_without_deposit}</div></div>
			</div>
			{#if comp.data.items.length}
				<ul class="mt-3 list-disc pl-5 text-sm">
					{#each comp.data.items as i, n (n)}<li><span class="font-mono text-xs">{i.kind} {i.number}</span> — {i.problem}</li>{/each}
				</ul>
			{:else}<p class="mt-3 text-sm text-green-700">{t('cal.clean')}</p>{/if}
		{/if}
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('cal.umkm')} <span class="text-sm text-slate-500">{umkm.data?.rate ?? ''}</span></h2>
		<p class="mt-1 text-xs text-slate-500">{t('cal.umkmHint')}</p>
		{#if umkm.data?.over}<p class="mt-2 rounded border border-red-200 bg-red-50 p-2 text-sm text-red-700">{t('cal.over')}</p>{/if}
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('cal.period')}</th><th class="text-right">{t('cal.omzet')}</th>
				<th class="text-right">{t('cal.finalTax')}</th><th class="text-right">{t('cal.deposited')}</th><th class="text-right">{t('wh.diff')}</th></tr></thead>
			<tbody>
				{#each umkm.data?.months ?? [] as m (m.period)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{m.period}</td><td class={cell}>{fmtMoney(m.omzet)}</td>
						<td class={cell}>{fmtMoney(m.tax)}</td><td class={cell}>{fmtMoney(m.deposited)}</td>
						<td class="{cell} {m.diff !== '0.00' ? 'text-red-600' : ''}">{fmtMoney(m.diff)}</td></tr>
				{/each}
				{#if umkm.data}
					<tr class="border-t bg-slate-50 font-medium"><td class="py-1">{t('cal.ytd')}</td><td class={cell}>{fmtMoney(umkm.data.ytd.omzet)}</td>
						<td class={cell}>{fmtMoney(umkm.data.ytd.tax)}</td><td class={cell}>{fmtMoney(umkm.data.ytd.deposited)}</td><td class={cell}>{fmtMoney(umkm.data.ytd.diff)}</td></tr>
				{/if}
			</tbody>
		</table></div>
		<p class="mt-2 text-xs text-slate-500">{t('cal.threshold')} <span class="font-mono">{fmtMoney(umkm.data?.threshold ?? '0')}</span></p>
	</section>
</div>
