<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, printPage } from '#lib/export.ts';
	import Letterhead from '#lib/Letterhead.svelte';

	type Row = { key: string; code: string; name: string; gl: string; sub: string; diff: string };
	type V = { as_of: string; rows: Row[]; different: number };
	let asOf = $state(todayISO());
	const q = createQuery(() => ({ queryKey: ['r-subrecon', co.active, asOf], queryFn: () => api<V>(`/api/reports/subledger-recon?as_of=${asOf}`) }));
	const v = $derived(q.data);
	const cell = 'text-right font-mono';
	const label = (k: string) => (k === 'ar' ? t('rc.ar') : k === 'ap' ? t('rc.ap') : t('rc.inventory'));
	function csv() {
		if (v) downloadCsv(`rekonsiliasi-${asOf}.csv`, [t('rc.ledger'), t('rpt.account'), t('rc.gl'), t('rc.sub'), t('rc.diff')], v.rows.map((r) => [label(r.key), `${r.code} ${r.name}`, r.gl, r.sub, r.diff]));
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<Letterhead class="mb-3 hidden border-b pb-3 print:flex" />
	<h1 class="text-2xl font-semibold">{t('rc.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('rc.hint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3 print:hidden">
		<label class="text-sm">{t('sl.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>
		<button class="rounded border px-3 py-1 text-sm" onclick={csv}>CSV</button>
		<button class="rounded border px-3 py-1 text-sm" onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if q.error}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if v}
		{#if !v.rows.length}
			<p class="mt-3 text-sm text-slate-500">{t('rc.empty')}</p>
		{:else if v.different}
			<p class="mt-3 rounded border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-800">{t('rc.warn')} ({v.different})</p>
		{:else}
			<p class="mt-3 rounded border border-emerald-300 bg-emerald-50 px-3 py-2 text-sm text-emerald-800">{t('rc.ok')}</p>
		{/if}
		<table class="mt-4 w-full text-sm">
			<thead><tr class="text-left text-slate-500"><th>{t('rc.ledger')}</th><th>{t('rpt.account')}</th><th class="text-right">{t('rc.gl')}</th><th class="text-right">{t('rc.sub')}</th><th class="text-right">{t('rc.diff')}</th></tr></thead>
			<tbody>
				{#each v.rows as r, i (r.key + r.code + i)}
					<tr class="border-t {r.diff !== '0.00' && r.diff !== '0' ? 'text-red-600' : ''}"><td class="py-1">{label(r.key)}</td><td>{r.code} {r.name}</td><td class={cell}>{fmtMoney(r.gl)}</td><td class={cell}>{fmtMoney(r.sub)}</td><td class={cell}>{fmtMoney(r.diff)}</td></tr>
				{:else}<tr><td colspan="5" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table>
		<p class="mt-4 text-xs text-slate-500">{t('rc.note')}</p>
	{/if}
</div>
