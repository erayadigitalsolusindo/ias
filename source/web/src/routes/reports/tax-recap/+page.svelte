<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';

	type Line = { code: string; name: string; rate: string; count: number; dpp: string; tax: string };
	type Section = { account_id: string | null; account_code: string; account_name: string; gl: string; sub: string; diff: string; dpp: string; tax: string; non_creditable: string; lines: Line[] };
	type V = { from: string; to: string; output: Section; input: Section; pph_available: boolean; pph: Section };
	let to = $state(todayISO());
	let from = $state(todayISO().slice(0, 4) + '-01-01');
	const q = createQuery(() => ({ queryKey: ['r-tax-recap', co.active, from, to], enabled: !!from && !!to, queryFn: () => api<V>(`/api/reports/tax-recap?from=${from}&to=${to}`) }));
	const v = $derived(q.data);
	const cell = 'text-right font-mono';
	const pct = (r: string) => (r ? Number(r).toLocaleString('id-ID') + '%' : '');
	function csv() {
		if (!v) return;
		const rows: (string | number)[][] = [];
		for (const [side, s] of [[t('txr.output'), v.output], [t('txr.input'), v.input]] as [string, Section][]) {
			for (const l of s.lines) rows.push([side, l.code, l.name, pct(l.rate), l.count, l.dpp, l.tax]);
			rows.push([side, t('ro.total'), '', '', '', s.dpp, s.tax]);
			rows.push([side, t('rc.gl'), s.account_code, s.account_name, '', s.gl, '']);
			rows.push([side, t('rc.diff'), '', '', '', s.diff, '']);
		}
		for (const l of v.pph.lines) rows.push([t('txr.pph'), l.code, l.name, pct(l.rate), l.count, l.dpp, l.tax]);
		if (Number(v.input.non_creditable)) rows.push([t('txr.nonCreditable'), '', '', '', '', '', v.input.non_creditable]);
		downloadCsv(`rekap-pajak-${from}-${to}.csv`, [t('ui.part'), t('txr.code'), t('mst.name'), t('tax.rate'), t('txr.docs'), 'DPP', t('sl.ppn')], rows);
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('txr.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('txr.hint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3 print:hidden">
		<label class="text-sm">{t('rpt.from')}<input type="date" bind:value={from} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('rpt.to')}<input type="date" bind:value={to} class="ml-1 rounded border px-2 py-1" /></label>
		<button class="rounded border px-3 py-1 text-sm" onclick={csv}>CSV</button>
		<button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if q.error}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if v}
		{#each [{ key: 'out', title: t('txr.output'), s: v.output, extra: false }, { key: 'in', title: t('txr.input'), s: v.input, extra: true }] as sec (sec.key)}
			<h2 class="mt-6 font-medium">{sec.title}</h2>
			<table class="mt-2 w-full text-sm">
				<thead><tr class="text-left text-slate-500"><th>{t('txr.code')}</th><th>{t('mst.name')}</th><th class="text-right">{t('tax.rate')}</th><th class="text-right">{t('txr.docs')}</th><th class="text-right">DPP</th><th class="text-right">{t('sl.ppn')}</th></tr></thead>
				<tbody>
					{#each sec.s.lines as l (l.code + l.rate)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{l.code}</td><td>{l.name}</td><td class={cell}>{pct(l.rate)}</td><td class={cell}>{l.count}</td><td class={cell}>{fmtMoney(l.dpp)}</td><td class={cell}>{fmtMoney(l.tax)}</td></tr>
					{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
				</tbody>
				<tfoot><tr class="border-t font-semibold"><td class="py-1" colspan="4">{t('sl.total')}</td><td class={cell}>{fmtMoney(sec.s.dpp)}</td><td class={cell}>{fmtMoney(sec.s.tax)}</td></tr></tfoot>
			</table>
			<table class="mt-2 w-full text-sm">
				<tbody>
					<tr class="border-t"><td class="py-1">{t('rc.gl')}</td><td>{sec.s.account_code} {sec.s.account_name}</td><td class={cell}>{fmtMoney(sec.s.gl)}</td></tr>
					<tr class="border-t"><td class="py-1">{t('rc.sub')}</td><td></td><td class={cell}>{fmtMoney(sec.s.sub)}</td></tr>
					<tr class="border-t {sec.s.diff !== '0.00' && sec.s.diff !== '0' ? 'text-red-600' : ''}"><td class="py-1">{t('rc.diff')}</td><td></td><td class={cell}>{fmtMoney(sec.s.diff)}</td></tr>
					{#if sec.extra}
						<tr class="border-t"><td class="py-1">{t('txr.nonCreditable')}</td><td></td><td class={cell}>{fmtMoney(sec.s.non_creditable)}</td></tr>
					{/if}
				</tbody>
			</table>
		{/each}
		<h2 class="mt-6 font-medium">{t('txr.pph')}</h2>
		<table class="mt-2 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('txr.code')}</th><th>{t('mst.name')}</th><th class="text-right">{t('tax.rate')}</th><th class="text-right">{t('txr.docs')}</th><th class="text-right">DPP</th><th class="text-right">PPh</th></tr></thead>
			<tbody>
				{#each v.pph.lines as l (l.code + l.rate)}
					<tr class="border-t"><td class="py-1 font-mono text-xs">{l.code}</td><td>{l.name}</td><td class={cell}>{pct(l.rate)}</td><td class={cell}>{l.count}</td><td class={cell}>{fmtMoney(l.dpp)}</td><td class={cell}>{fmtMoney(l.tax)}</td></tr>
				{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('txr.pphMissing')}</td></tr>{/each}
			</tbody>
		</table>
		{#if v.pph_available}
			<table class="mt-2 w-full text-sm">
				<tbody>
					<tr class="border-t"><td class="py-1">{t('rc.gl')}</td><td>{v.pph.account_code} {v.pph.account_name}</td><td class={cell}>{fmtMoney(v.pph.gl)}</td></tr>
					<tr class="border-t"><td class="py-1">{t('rc.sub')}</td><td></td><td class={cell}>{fmtMoney(v.pph.sub)}</td></tr>
					<tr class="border-t {v.pph.diff !== '0.00' && v.pph.diff !== '0' ? 'text-red-600' : ''}"><td class="py-1">{t('rc.diff')}</td><td></td><td class={cell}>{fmtMoney(v.pph.diff)}</td></tr>
				</tbody>
			</table>
		{/if}
		<p class="mt-1 text-xs text-slate-500">{t('rc.note')}</p>
	{/if}
</div>
