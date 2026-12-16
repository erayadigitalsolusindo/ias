<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Acc = { code: string; name: string; opening: string; movement: string; closing: string };
	type Sh = { shareholder_id: string; name: string; opening: string; capital: string; draws: string; dividends: string; closing: string };
	type Rep = { accounts: Acc[]; total_opening: string; total_movement: string; total_closing: string; shareholders: Sh[] };
	const start = fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1), today = todayISO();
	let from = $state(start), to = $state(today);
	let applied = $state({ from: start, to: today });
	const q = createQuery(() => ({ queryKey: ['rpt-equity-changes', co.active, applied.from, applied.to], queryFn: () => api<Rep>(`/api/reports/equity-changes?from=${applied.from}&to=${applied.to}`) }));
	const num = 'text-right font-mono';
	function exportCsv() {
		downloadCsv(`perubahan-ekuitas-${applied.from}-${applied.to}.csv`, [t('coa.code'), t('coa.name'), t('ec.opening'), t('ec.movement'), t('ec.closing')],
			(q.data?.accounts ?? []).map((a) => [a.code, a.code ? a.name : t('ec.earnings'), a.opening, a.movement, a.closing]));
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('ec.title')}</h1>
	<form class="mt-4 flex flex-wrap items-end gap-2 text-sm" onsubmit={(e) => { e.preventDefault(); applied = { from, to }; }}>
		<label>{t('cr.from')}<input type="date" bind:value={from} required class="mt-1 block rounded border px-2 py-1" /></label>
		<label>{t('cr.to')}<input type="date" bind:value={to} required class="mt-1 block rounded border px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('cr.run')}</button>
		<button type="button" class="rounded border px-3 py-2" onclick={exportCsv}>CSV</button>
	</form>
	{#if q.data}
		<table class="mt-6 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('jr.account')}</th><th class="text-right">{t('ec.opening')}</th><th class="text-right">{t('ec.movement')}</th><th class="text-right">{t('ec.closing')}</th></tr></thead>
			<tbody>
				{#each q.data.accounts as a (a.code)}
					<tr class="border-t"><td class="py-1">{a.code ? `${a.code} ${a.name}` : t('ec.earnings')}</td><td class={num}>{fmtMoney(a.opening)}</td><td class={num}>{fmtMoney(a.movement)}</td><td class={num}>{fmtMoney(a.closing)}</td></tr>
				{/each}
			</tbody>
			<tfoot class="border-t font-semibold"><tr><td class="py-1">{t('sl.total')}</td><td class={num}>{fmtMoney(q.data.total_opening)}</td><td class={num}>{fmtMoney(q.data.total_movement)}</td><td class={num}>{fmtMoney(q.data.total_closing)}</td></tr></tfoot>
		</table>
		<h2 class="mt-8 font-medium">{t('ec.byHolder')}</h2>
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t('cc.name')}</th><th class="text-right">{t('ec.opening')}</th><th class="text-right">{t('ec.capital')}</th><th class="text-right">{t('ec.draws')}</th><th class="text-right">{t('ec.dividends')}</th><th class="text-right">{t('ec.closing')}</th></tr></thead>
			<tbody>
				{#each q.data.shareholders as s (s.shareholder_id)}
					<tr class="border-t"><td class="py-1">{s.name}</td><td class={num}>{fmtMoney(s.opening)}</td><td class={num}>{fmtMoney(s.capital)}</td><td class={num}>{fmtMoney(s.draws)}</td><td class={num}>{fmtMoney(s.dividends)}</td><td class={num}>{fmtMoney(s.closing)}</td></tr>
				{/each}
			</tbody>
		</table>
		<p class="mt-2 text-xs text-slate-500">{t('ec.hint')}</p>
	{/if}
</div>
