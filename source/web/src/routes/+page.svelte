<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { auth } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { api } from '#lib/api.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents, toView } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { i18n } from '#lib/i18n/index.svelte.ts';

	type Step = { step: string; done_at: string | null; available: boolean };
	type Row = { name: string; amount: string };
	type Income = { total_revenue: string; total_cogs: string; total_expense: string; net_profit: string; cogs: Row[]; expense: Row[] };
	type Aging = { totals: { current: string; d1_30: string; d31_60: string; d61_90: string; over90: string; total: string } };
	type Flow = { operating: { total: string }; investing: { total: string }; financing: { total: string }; net_change: string; closing_cash: string };
	type Bs = { total_assets: string; total_liabilities: string; total_equity: string };
	type Jr = { id: string; number: string | null; date: string; memo: string; status: string; total: string };

	const on = (m: string) => !!co.active && can(m);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const today = todayISO();
	const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
	// 6 bulan terakhir; bulan berjalan dipotong sampai hari ini.
	const now = new Date();
	const months = Array.from({ length: 6 }, (_, i) => {
		const m = new Date(now.getFullYear(), now.getMonth() - 5 + i, 1);
		return { m, from: iso(m), to: i === 5 ? today : iso(new Date(m.getFullYear(), m.getMonth() + 1, 0)) };
	});

	// Kunci mencakup perusahaan aktif: berpindah perusahaan memuat ulang data.
	const q = createQuery(() => ({ queryKey: ['company', co.active], queryFn: () => api<{ company: { name: string }; onboarding: Step[] }>('/api/company'), enabled: on('company') }));
	const target: Record<string, string> = { coa: '/accounts', bank: '/banking', period: '/settings/periods' };
	const cashQ = createQuery(() => ({ queryKey: ['banking-cash', co.active], queryFn: () => api<{ accounts: { name: string; balance: string }[] }>('/api/banking/accounts'), enabled: on('banking') }));
	const trendQ = createQuery(() => ({ queryKey: ['home-trend', co.active, today], queryFn: () => Promise.all(months.map((x) => api<Income>(`/api/reports/income?from=${x.from}&to=${x.to}`))), enabled: on('reports') }));
	const bsQ = createQuery(() => ({ queryKey: ['home-bs', co.active, today], queryFn: () => api<Bs>(`/api/reports/balance-sheet?as_of=${today}`), enabled: on('reports') }));
	const flowQ = createQuery(() => ({ queryKey: ['home-flow', co.active, today], queryFn: () => api<Flow>(`/api/reports/cash-flow?from=${today.slice(0, 7)}-01&to=${today}`), enabled: on('reports') }));
	const arQ = createQuery(() => ({ queryKey: ['home-ar', co.active, today], queryFn: () => api<Aging>(`/api/reports/receivables-aging?as_of=${today}`), enabled: on('sales') && on('reports.subledger') }));
	const apQ = createQuery(() => ({ queryKey: ['home-ap', co.active, today], queryFn: () => api<Aging>(`/api/reports/payables-aging?as_of=${today}`), enabled: on('purchase') && on('reports.subledger') }));
	const jrQ = createQuery(() => ({ queryKey: ['home-journals', co.active], queryFn: () => api<{ journals: Jr[] }>('/api/journals?limit=6'), enabled: on('journal') }));

	const c = (s?: string) => toCents(s ?? '0');
	const money = (v: number) => fmtCents(v, loc);
	const compact = (v: number) => (toView(v) / 100).toLocaleString(i18n.locale, { notation: 'compact', maximumFractionDigits: 1 });

	const trend = $derived((trendQ.data ?? []).map((d, i) => ({ label: months[i].m.toLocaleDateString(i18n.locale, { month: 'short' }), rev: c(d.total_revenue), exp: c(d.total_cogs) + c(d.total_expense), net: c(d.net_profit) })));
	const cur = $derived(trend[5]), prev = $derived(trend[4]);
	const delta = $derived(cur && prev && prev.net !== 0 ? ((cur.net - prev.net) / Math.abs(prev.net)) * 100 : null);
	const cashAccts = $derived((cashQ.data?.accounts ?? []).map((a) => ({ name: a.name, v: c(a.balance) })).sort((a, b) => b.v - a.v).slice(0, 6));
	const cashTotal = $derived((cashQ.data?.accounts ?? []).reduce((s, a) => s + c(a.balance), 0));
	const PAL = ['#2d659a', '#14b8a6', '#f59e0b', '#8b5cf6', '#f43f5e', '#94a3b8'];
	// Komposisi biaya bulan ini: 5 terbesar + sisanya.
	const costs = $derived.by(() => {
		const d = trendQ.data?.[5];
		if (!d) return [] as { name: string; v: number }[];
		const all = [...d.cogs, ...d.expense].map((r) => ({ name: r.name, v: c(r.amount) })).filter((r) => r.v > 0).sort((a, b) => b.v - a.v);
		const rest = all.slice(5).reduce((s, r) => s + r.v, 0);
		return rest ? [...all.slice(0, 5), { name: t('dash.others'), v: rest }] : all.slice(0, 5);
	});
	const costSum = $derived(costs.reduce((s, r) => s + r.v, 0));
	const BUCKETS = [['current', 'dash.b0', '#10b981'], ['d1_30', 'dash.b1', '#84cc16'], ['d31_60', 'dash.b2', '#f59e0b'], ['d61_90', 'dash.b3', '#f97316'], ['over90', 'dash.b4', '#e11d48']] as const;
	const aging = (a?: Aging) => BUCKETS.map(([k, l, col]) => ({ l, col, v: c(a?.totals[k]) }));
	const arB = $derived(aging(arQ.data)), apB = $derived(aging(apQ.data));
	const bs = $derived(bsQ.data ? { a: c(bsQ.data.total_assets), l: c(bsQ.data.total_liabilities), e: c(bsQ.data.total_equity) } : null);
	const flows = $derived(flowQ.data ? [['dash.fOp', c(flowQ.data.operating.total)], ['dash.fInv', c(flowQ.data.investing.total)], ['dash.fFin', c(flowQ.data.financing.total)]] as [string, number][] : []);
	const flowMax = $derived(Math.max(1, ...flows.map(([, v]) => Math.abs(v))));

	// --- geometri grafik batang 6 bulan ---
	const W = 620, H = 230, PL = 44, PR = 10, PT = 14, PB = 26;
	const hi = $derived(Math.max(1, ...trend.flatMap((d) => [d.rev, d.exp, d.net]))), lo = $derived(Math.min(0, ...trend.map((d) => d.net)));
	const y = (v: number) => PT + ((hi - v) / (hi - lo || 1)) * (H - PT - PB);
	const gx = (i: number) => PL + (i + 0.5) * ((W - PL - PR) / 6);
	const bw = (W - PL - PR) / 6 / 3.2;
	const ticks = $derived([0, 1, 2, 3].map((i) => lo + ((hi - lo) * i) / 3));
	const spark = $derived(trend.length ? trend.map((d, i) => `${(i / 5) * 100},${22 - ((d.net - Math.min(...trend.map((x) => x.net))) / (Math.max(...trend.map((x) => x.net)) - Math.min(...trend.map((x) => x.net)) || 1)) * 20}`).join(' ') : '');
	const sum = (a: { v: number }[]) => a.reduce((s, x) => s + x.v, 0);
	const R = 42, CIRC = 2 * Math.PI * R;
	const arcs = $derived.by(() => { let off = 0; return costs.map((r, i) => { const len = (r.v / (costSum || 1)) * CIRC; const a = { ...r, col: PAL[i % PAL.length], len, off }; off += len; return a; }); });
	const hasTrend = $derived(trend.some((d) => d.rev || d.exp));
</script>

{#snippet empty()}<p class="py-10 text-center text-sm text-slate-400">{t('dash.noData')}</p>{/snippet}

{#snippet stack(items: { l: string; col: string; v: number }[])}
	{@const tot = sum(items)}
	{#if tot > 0}
		<div class="flex h-5 overflow-hidden rounded-full bg-slate-100">
			{#each items as b}{#if b.v > 0}<div style="width:{(b.v / tot) * 100}%;background:{b.col}" title="{te(b.l)}: {money(b.v)}"></div>{/if}{/each}
		</div>
		<div class="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 text-xs sm:grid-cols-5">
			{#each items as b}<div class="flex items-center gap-1.5"><i class="h-2 w-2 shrink-0 rounded-full" style="background:{b.col}"></i><span class="truncate text-slate-500">{te(b.l)}</span><span class="ml-auto font-medium tabular-nums">{compact(b.v)}</span></div>{/each}
		</div>
	{:else}<p class="py-3 text-center text-xs text-slate-400">{t('dash.noData')}</p>{/if}
{/snippet}

<div class="mx-auto max-w-7xl space-y-4 p-4 sm:p-6">
	<div class="flex flex-wrap items-end justify-between gap-2">
		<div>
			<h1 class="text-2xl font-semibold">{t('home.welcome')}, {auth.account?.name}</h1>
			{#if q.data}<p class="text-slate-500">{q.data.company.name} · {new Date().toLocaleDateString(i18n.locale, { dateStyle: 'long' })}</p>{/if}
		</div>
		<div class="flex flex-wrap gap-2">
			{#if can('journal', 'create')}<a href="/journals/new" class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('jr.new')}</a>{/if}
			{#if can('journal')}<a href="/journals" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100">{t('nav.journals')}</a>{/if}
			{#if can('coa')}<a href="/accounts" class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100">{t('nav.accounts')}</a>{/if}
		</div>
	</div>
	{#if q.isError}<p class="text-sm text-red-600">{te(`err.${(q.error as { code?: string }).code ?? 'server_error'}`)}</p>{/if}

	<!-- KPI -->
	<div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
		{#if can('banking')}
			<a href="/banking" class="rounded-xl border bg-white p-4 hover:bg-slate-50"><p class="text-sm text-slate-500">{t('dash.cash')}</p><p class="mt-1 text-xl font-semibold tabular-nums">{money(cashTotal)}</p><p class="mt-1 text-xs text-slate-400">{cashQ.data?.accounts.length ?? 0} {t('dash.accounts')}</p></a>
		{/if}
		{#if can('reports')}
			<a href="/reports/income" class="rounded-xl border bg-white p-4 hover:bg-slate-50">
				<div class="flex items-start justify-between gap-2"><p class="text-sm text-slate-500">{t('dash.profitMonth')}</p>
					{#if delta !== null}<span class="rounded-full px-2 py-0.5 text-xs font-semibold {delta >= 0 ? 'bg-emerald-100 text-emerald-700' : 'bg-rose-100 text-rose-700'}">{delta >= 0 ? '▲' : '▼'} {Math.abs(delta).toFixed(0)}%</span>{/if}</div>
				<p class="mt-1 text-xl font-semibold tabular-nums">{cur ? money(cur.net) : '—'}</p>
				{#if spark}<svg viewBox="0 0 100 24" class="mt-1 h-6 w-full" preserveAspectRatio="none"><polyline points={spark} fill="none" stroke="#2d659a" stroke-width="1.6" vector-effect="non-scaling-stroke" /></svg>{/if}
			</a>
			<a href="/reports/income" class="rounded-xl border bg-white p-4 hover:bg-slate-50"><p class="text-sm text-slate-500">{t('dash.revenueMonth')}</p><p class="mt-1 text-xl font-semibold tabular-nums">{cur ? money(cur.rev) : '—'}</p><p class="mt-1 text-xs text-slate-400">{t('dash.expenseMonth')}: {cur ? money(cur.exp) : '—'}</p></a>
		{/if}
		{#if can('sales') && can('reports.subledger')}
			<a href="/reports/receivables" class="rounded-xl border bg-white p-4 hover:bg-slate-50"><p class="text-sm text-slate-500">{t('dash.receivable')}</p><p class="mt-1 text-xl font-semibold tabular-nums">{money(c(arQ.data?.totals.total))}</p><p class="mt-1 text-xs text-rose-600">{t('dash.b4')}: {money(c(arQ.data?.totals.over90))}</p></a>
		{/if}
		{#if can('purchase') && can('reports.subledger')}
			<a href="/reports/payables" class="rounded-xl border bg-white p-4 hover:bg-slate-50"><p class="text-sm text-slate-500">{t('dash.payable')}</p><p class="mt-1 text-xl font-semibold tabular-nums">{money(c(apQ.data?.totals.total))}</p><p class="mt-1 text-xs text-rose-600">{t('dash.b4')}: {money(c(apQ.data?.totals.over90))}</p></a>
		{/if}
	</div>

	{#if can('reports')}
		<div class="grid gap-4 lg:grid-cols-3">
			<!-- Pendapatan vs beban -->
			<section class="rounded-xl border bg-white p-4 lg:col-span-2">
				<div class="flex flex-wrap items-center justify-between gap-2"><h2 class="font-semibold">{t('dash.trend')}</h2>
					<div class="flex gap-3 text-xs text-slate-500"><span class="flex items-center gap-1"><i class="h-2 w-2 rounded-sm" style="background:#2d659a"></i>{t('dash.revenue')}</span><span class="flex items-center gap-1"><i class="h-2 w-2 rounded-sm" style="background:#f59e0b"></i>{t('dash.expense')}</span><span class="flex items-center gap-1"><i class="h-0.5 w-3" style="background:#10b981"></i>{t('dash.net')}</span></div></div>
				{#if hasTrend}
					<svg viewBox="0 0 {W} {H}" class="mt-2 w-full" role="img" aria-label={t('dash.trend')}>
						{#each ticks as tk}<line x1={PL} x2={W - PR} y1={y(tk)} y2={y(tk)} stroke="currentColor" class="text-slate-200" stroke-dasharray="3 3" /><text x={PL - 6} y={y(tk) + 3} text-anchor="end" font-size="10" fill="currentColor" class="text-slate-400">{compact(tk)}</text>{/each}
						{#each trend as d, i}
							<rect x={gx(i) - bw - 1} y={y(Math.max(d.rev, 0))} width={bw} height={Math.max(1, y(0) - y(Math.max(d.rev, 0)))} rx="3" fill="#2d659a"><title>{d.label} · {t('dash.revenue')}: {money(d.rev)}</title></rect>
							<rect x={gx(i) + 1} y={y(Math.max(d.exp, 0))} width={bw} height={Math.max(1, y(0) - y(Math.max(d.exp, 0)))} rx="3" fill="#f59e0b"><title>{d.label} · {t('dash.expense')}: {money(d.exp)}</title></rect>
							<text x={gx(i)} y={H - 8} text-anchor="middle" font-size="11" fill="currentColor" class="text-slate-500">{d.label}</text>
						{/each}
						<polyline points={trend.map((d, i) => `${gx(i)},${y(d.net)}`).join(' ')} fill="none" stroke="#10b981" stroke-width="2" stroke-linejoin="round" />
						{#each trend as d, i}<circle cx={gx(i)} cy={y(d.net)} r="3.5" fill="#10b981" stroke="white" stroke-width="1.5"><title>{d.label} · {t('dash.net')}: {money(d.net)}</title></circle>{/each}
					</svg>
				{:else if trendQ.isPending}<p class="py-10 text-center text-sm text-slate-400">…</p>{:else}{@render empty()}{/if}
			</section>

			<!-- Komposisi biaya -->
			<section class="rounded-xl border bg-white p-4">
				<h2 class="font-semibold">{t('dash.costMix')}</h2>
				{#if costSum > 0}
					<div class="mt-3 flex items-center gap-4">
						<svg viewBox="0 0 100 100" class="h-32 w-32 shrink-0 -rotate-90">
							<circle cx="50" cy="50" r={R} fill="none" stroke="currentColor" class="text-slate-100" stroke-width="14" />
							{#each arcs as a}<circle cx="50" cy="50" r={R} fill="none" stroke={a.col} stroke-width="14" stroke-dasharray="{a.len} {CIRC - a.len}" stroke-dashoffset={-a.off}><title>{a.name}: {money(a.v)}</title></circle>{/each}
						</svg>
						<ul class="min-w-0 flex-1 space-y-1.5 text-xs">
							{#each arcs as a}<li class="flex items-center gap-1.5"><i class="h-2 w-2 shrink-0 rounded-full" style="background:{a.col}"></i><span class="truncate text-slate-600">{a.name}</span><span class="ml-auto font-medium tabular-nums">{((a.v / costSum) * 100).toFixed(0)}%</span></li>{/each}
						</ul>
					</div>
					<p class="mt-3 text-xs text-slate-400">{t('dash.total')}: <span class="font-medium text-slate-600">{money(costSum)}</span></p>
				{:else}{@render empty()}{/if}
			</section>
		</div>

		<div class="grid gap-4 lg:grid-cols-3">
			<!-- Posisi keuangan -->
			<section class="rounded-xl border bg-white p-4">
				<h2 class="font-semibold">{t('dash.position')}</h2>
				{#if bs && (bs.a || bs.l || bs.e)}
					<div class="mt-3 space-y-3 text-xs">
						<div><div class="mb-1 flex justify-between"><span class="text-slate-500">{t('dash.assets')}</span><span class="font-medium tabular-nums">{money(bs.a)}</span></div><div class="h-4 rounded-full" style="background:#2d659a"></div></div>
						<div><div class="mb-1 flex justify-between"><span class="text-slate-500">{t('dash.liabEq')}</span><span class="font-medium tabular-nums">{money(bs.l + bs.e)}</span></div>
							<div class="flex h-4 overflow-hidden rounded-full bg-slate-100" style="width:{Math.min(100, ((bs.l + bs.e) / (bs.a || 1)) * 100)}%"><div style="width:{(bs.l / (bs.l + bs.e || 1)) * 100}%;background:#f59e0b" title="{t('dash.liabilities')}: {money(bs.l)}"></div><div class="flex-1" style="background:#14b8a6" title="{t('dash.equity')}: {money(bs.e)}"></div></div></div>
						<div class="flex gap-3 text-slate-500"><span class="flex items-center gap-1"><i class="h-2 w-2 rounded-full" style="background:#f59e0b"></i>{t('dash.liabilities')} {compact(bs.l)}</span><span class="flex items-center gap-1"><i class="h-2 w-2 rounded-full" style="background:#14b8a6"></i>{t('dash.equity')} {compact(bs.e)}</span></div>
					</div>
				{:else}{@render empty()}{/if}
			</section>

			<!-- Arus kas -->
			<section class="rounded-xl border bg-white p-4">
				<h2 class="font-semibold">{t('dash.cashflow')}</h2>
				{#if flows.length && flows.some(([, v]) => v)}
					<div class="mt-3 space-y-2.5 text-xs">
						{#each flows as [l, v]}
							<div><div class="mb-1 flex justify-between"><span class="text-slate-500">{te(l)}</span><span class="font-medium tabular-nums {v < 0 ? 'text-rose-600' : 'text-emerald-600'}">{money(v)}</span></div>
								<div class="h-3 rounded-full bg-slate-100"><div class="h-3 rounded-full" style="width:{(Math.abs(v) / flowMax) * 100}%;background:{v < 0 ? '#f43f5e' : '#10b981'}"></div></div></div>
						{/each}
						<p class="border-t pt-2 text-slate-500">{t('dash.closingCash')}: <span class="font-semibold text-slate-800 tabular-nums">{money(c(flowQ.data?.closing_cash))}</span></p>
					</div>
				{:else}{@render empty()}{/if}
			</section>

			<!-- Saldo per akun kas -->
			<section class="rounded-xl border bg-white p-4">
				<h2 class="font-semibold">{t('dash.cashByAcct')}</h2>
				{#if cashAccts.some((a) => a.v)}
					{@const mx = Math.max(1, ...cashAccts.map((a) => Math.abs(a.v)))}
					<ul class="mt-3 space-y-2.5 text-xs">
						{#each cashAccts as a, i}<li><div class="mb-1 flex justify-between gap-2"><span class="truncate text-slate-500">{a.name}</span><span class="font-medium tabular-nums">{compact(a.v)}</span></div><div class="h-3 rounded-full bg-slate-100"><div class="h-3 rounded-full" style="width:{(Math.abs(a.v) / mx) * 100}%;background:{PAL[i % PAL.length]}"></div></div></li>{/each}
					</ul>
				{:else}{@render empty()}{/if}
			</section>
		</div>

		{#if can('reports.subledger') && (can('sales') || can('purchase'))}
			<div class="grid gap-4 lg:grid-cols-2">
				{#if can('sales')}<section class="rounded-xl border bg-white p-4"><h2 class="mb-3 font-semibold">{t('dash.arAging')}</h2>{@render stack(arB)}</section>{/if}
				{#if can('purchase')}<section class="rounded-xl border bg-white p-4"><h2 class="mb-3 font-semibold">{t('dash.apAging')}</h2>{@render stack(apB)}</section>{/if}
			</div>
		{/if}
	{/if}

	<div class="grid gap-4 lg:grid-cols-2">
		{#if can('journal')}
			<section class="rounded-xl border bg-white p-4">
				<div class="flex items-center justify-between"><h2 class="font-semibold">{t('dash.recent')}</h2><a href="/journals" class="text-xs text-orange-700 hover:underline">{t('dash.viewAll')}</a></div>
				<ul class="mt-2 divide-y text-sm">
					{#each jrQ.data?.journals ?? [] as j (j.id)}
						<li><a href="/journals/{j.id}" class="flex items-center gap-3 py-2 hover:bg-slate-50"><span class="w-20 shrink-0 text-xs text-slate-400">{j.date}</span><span class="min-w-0 flex-1 truncate">{j.memo || j.number || '—'}</span><span class="tabular-nums text-xs">{money(c(j.total))}</span><span class="rounded-full px-2 py-0.5 text-[10px] font-semibold {j.status === 'posted' ? 'bg-emerald-100 text-emerald-700' : 'bg-amber-100 text-amber-700'}">{t(j.status === 'posted' ? 'jr.posted' : 'jr.draft')}</span></a></li>
					{:else}<li class="py-6 text-center text-sm text-slate-400">{t('dash.noData')}</li>{/each}
				</ul>
			</section>
		{/if}
		{#if q.data}
			{@const done = q.data.onboarding.filter((s) => s.done_at).length}
			<section class="rounded-xl border bg-white p-4">
				<div class="flex items-center justify-between"><h2 class="font-semibold">{t('onboarding.title')}</h2><span class="text-xs text-slate-500">{done}/{q.data.onboarding.length}</span></div>
				<div class="mt-2 h-2 rounded-full bg-slate-100"><div class="h-2 rounded-full bg-emerald-500" style="width:{(done / (q.data.onboarding.length || 1)) * 100}%"></div></div>
				<ul class="mt-3 space-y-1">
					{#each q.data.onboarding as s}
						<li class="flex items-center justify-between rounded border px-3 py-2 text-sm">
							<span>{te(`step.${s.step}`)}</span>
							{#if s.done_at}<span class="text-sm text-green-700">{t('step.done')}</span>
							{:else if s.available && target[s.step]}<a href={target[s.step]} class="rounded bg-orange-600 px-3 py-1 text-sm text-white hover:bg-orange-700">{t('step.open')}</a>
							{:else}<span class="text-sm text-slate-500">{s.available ? t('step.todo') : t('step.soon')}</span>{/if}
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	</div>
</div>
