<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ReportPage from '#lib/ReportPage.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, fmtMoney, toCents } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Asset = { id: string; number: string; name: string; category: string; acquired_on: string; cost: string; life_months: number; accum: string; book: string };
	type Register = { assets: Asset[]; total_cost: string; total_accum: string; total_book: string };
	type Sched = { asset_id: string; period: string; amount: string; posted: boolean };

	let asOf = $state(todayISO());
	const year = $derived(asOf.slice(0, 4));
	const q = createQuery(() => ({ queryKey: ['rpt-asset-register', co.active, asOf], enabled: !!asOf, queryFn: () => api<Register>(`/api/assets/register?as_of=${asOf}`) }));
	const s = createQuery(() => ({ queryKey: ['rpt-asset-schedule', co.active, year], enabled: !!asOf, queryFn: () => api<Sched[]>(`/api/assets/schedule?year=${year}`) }));
	const v = $derived(q.data);
	// Penyusutan tahun berjalan per aset: hanya yang sudah dijalankan, sampai bulan laporan.
	const dep = $derived.by(() => {
		const m: Record<string, number> = {};
		for (const r of s.data ?? []) if (r.posted && r.period <= asOf.slice(0, 7)) m[r.asset_id] = (m[r.asset_id] ?? 0) + toCents(r.amount);
		return m;
	});
	const cats = $derived.by(() => {
		const m: Record<string, { n: number; cost: number; dep: number; accum: number; book: number }> = {};
		for (const a of v?.assets ?? []) {
			const c = (m[a.category] ??= { n: 0, cost: 0, dep: 0, accum: 0, book: 0 });
			c.n++;
			c.cost += toCents(a.cost);
			c.dep += dep[a.id] ?? 0;
			c.accum += toCents(a.accum);
			c.book += toCents(a.book);
		}
		return Object.entries(m).sort((a, b) => b[1].cost - a[1].cost);
	});
	const totalDep = $derived((v?.assets ?? []).reduce((n, a) => n + (dep[a.id] ?? 0), 0));
	const num = 'text-right font-mono';
	const stats = $derived(v ? [
		{ label: t('ro.as.cost'), value: fmtMoney(v.total_cost), note: `${v.assets.length} ${t('ro.as.unit')}` },
		{ label: `${t('ro.as.year')} ${year}`, value: fmtCents(totalDep), note: t('ro.as.yearHint') },
		{ label: t('ro.as.accum'), value: fmtMoney(v.total_accum) },
		{ label: t('ro.as.book'), value: fmtMoney(v.total_book) }
	] : []);
	const plain = (c: number) => (c / 100).toFixed(2);
	function csv() {
		if (!v) return;
		downloadCsv(`daftar-aset-penyusutan-${asOf}.csv`, [t('as.number'), t('as.name'), t('ro.as.category'), t('ro.as.acquired'), t('ro.as.life'), t('ro.as.cost'), `${t('ro.as.year')} ${year}`, t('ro.as.accum'), t('ro.as.book')], [
			...v.assets.map((a) => [a.number, a.name, a.category, a.acquired_on, a.life_months, a.cost, plain(dep[a.id] ?? 0), a.accum, a.book]),
			[t('ro.total'), '', '', '', '', v.total_cost, plain(totalDep), v.total_accum, v.total_book]
		]);
	}
</script>

<ReportPage title={t('nav.rptAssets')} hint={t('ro.as.hint')} period={`${t('sl.asOf')} ${asOf}`} error={q.error ?? s.error} loading={q.isPending || s.isPending} {stats} csv={v?.assets.length ? csv : undefined}>
	{#snippet filters()}
		<label class="text-sm">{t('sl.asOf')}<input type="date" bind:value={asOf} class="ml-1 rounded border px-2 py-1" /></label>
	{/snippet}
	{#if v}
		{#if !v.assets.length}<p class="mt-6 text-sm text-slate-500">{t('ro.empty')}</p>
		{:else}
			<h2 class="mt-6 font-medium">{t('ro.as.cat')}</h2>
			<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm" data-nofilter>
				<thead><tr class="text-left"><th>{t('ro.as.category')}</th><th class="text-right">{t('ro.as.count')}</th><th class="text-right">{t('ro.as.cost')}</th><th class="text-right">{t('ro.as.year')} {year}</th><th class="text-right">{t('ro.as.accum')}</th><th class="text-right">{t('ro.as.book')}</th></tr></thead>
				<tbody>{#each cats as [k, c] (k)}
					<tr><td>{k || t('ro.as.noCat')}</td><td class={num}>{c.n}</td><td class={num}>{fmtCents(c.cost)}</td><td class={num}>{fmtCents(c.dep)}</td><td class={num}>{fmtCents(c.accum)}</td><td class={num}>{fmtCents(c.book)}</td></tr>
				{/each}</tbody>
			</table></div>
			<h2 class="mt-8 font-medium">{t('ro.as.list')}</h2>
			<div class="mt-2 overflow-x-auto"><table class="w-full bg-white text-sm">
				<thead><tr class="text-left"><th>{t('spt.number')}</th><th>{t('mst.name')}</th><th>{t('ro.as.category')}</th><th>{t('ro.as.acquired')}</th><th class="text-right">{t('ro.as.life')}</th><th class="text-right">{t('ro.as.cost')}</th><th class="text-right">{t('ro.as.year')} {year}</th><th class="text-right">{t('ro.as.accum')}</th><th class="text-right">{t('ro.as.book')}</th></tr></thead>
				<tbody>{#each v.assets as a (a.id)}
					<tr><td class="font-mono text-xs">{a.number}</td><td>{a.name}</td><td>{a.category || '—'}</td><td>{a.acquired_on}</td><td class={num}>{a.life_months}</td><td class={num}>{fmtMoney(a.cost)}</td><td class={num}>{fmtCents(dep[a.id] ?? 0)}</td><td class={num}>{fmtMoney(a.accum)}</td><td class={num}>{fmtMoney(a.book)}</td></tr>
				{/each}</tbody>
				<tfoot><tr><td colspan="5">{t('ro.total')}</td><td class={num}>{fmtMoney(v.total_cost)}</td><td class={num}>{fmtCents(totalDep)}</td><td class={num}>{fmtMoney(v.total_accum)}</td><td class={num}>{fmtMoney(v.total_book)}</td></tr></tfoot>
			</table></div>
		{/if}
	{/if}
</ReportPage>
