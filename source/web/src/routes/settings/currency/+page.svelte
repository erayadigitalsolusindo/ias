<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Cur = { code: string; name: string; symbol: string; decimals: number; active: boolean };
	type Rate = { id: number; currency: string; date: string; rate: string; source: string; note: string; at: string };
	type Settings = { gain_account_id: string | null; loss_account_id: string | null; auto_fetch: boolean; ready: boolean };
	type A = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean };
	type Diff = { kind: string; number: string; date: string; currency: string; amount_foreign: string; fx_diff: string };
	type Tax = { currency: string; week_start: string; rate: string; source: string; fetched_at: string };

	const qc = useQueryClient();
	const cur = createQuery(() => ({ queryKey: ['fx-cur', co.active], queryFn: () => api<{ currencies: Cur[] }>('/api/fx/currencies') }));
	const set = createQuery(() => ({ queryKey: ['fx-set', co.active], queryFn: () => api<Settings>('/api/fx/settings') }));
	const acc = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: A[] }>('/api/accounts') }));
	const diffs = createQuery(() => ({ queryKey: ['fx-diff', co.active], queryFn: () => api<{ differences: Diff[] }>('/api/fx/differences') }));
	const tax = createQuery(() => ({ queryKey: ['fx-tax', co.active], queryFn: () => api<{ rates: Tax[] }>('/api/fx/tax-rates?weeks=12') }));

	let sel = $state('USD');
	const rates = createQuery(() => ({
		queryKey: ['fx-rates', co.active, sel],
		queryFn: () => api<{ rates: Rate[] }>(`/api/fx/rates?currency=${encodeURIComponent(sel)}`),
		enabled: sel.length === 3
	}));

	const ledger = $derived((acc.data?.accounts ?? []).filter((a) => !a.is_group && a.active));
	const gains = $derived(ledger.filter((a) => a.class === 'revenue' || a.class === 'other_revenue'));
	const losses = $derived(ledger.filter((a) => a.class === 'expense' || a.class === 'other_expense'));

	let error = $state(''), saved = $state('');
	let gain = $state(''), loss = $state(''), auto = $state(true), loaded = $state('');
	$effect(() => {
		const s = set.data;
		if (s && loaded !== co.active) {
			gain = s.gain_account_id ?? '';
			loss = s.loss_account_id ?? '';
			auto = s.auto_fetch;
			loaded = co.active;
		}
	});

	let date = $state(todayISO()), rate = $state(''), note = $state(''), csv = $state(''), imported = $state(0);
	let revalDate = $state(todayISO()), reval = $state<{ journal_number: string; reversal_number: string; total_diff: string; rows: { currency: string; side: string; booked: string; closing: string; diff: string }[] } | null>(null);
	async function run(fn: () => Promise<unknown>) {
		error = saved = '';
		try { await fn(); await qc.invalidateQueries(); saved = t('common.saved'); return true; }
		catch (x) { error = errKey(x); return false; }
	}
	const toggle = (c: Cur) => run(() => api(`/api/fx/currencies/${c.code}`, { active: !c.active }, 'PUT'));
	const saveSettings = (e: Event) => { e.preventDefault(); run(() => api('/api/fx/settings', { gain_account_id: gain || null, loss_account_id: loss || null, auto_fetch: auto }, 'PUT')); };
	const saveRate = (e: Event) => { e.preventDefault(); run(() => api('/api/fx/rates', { currency: sel, date, rate, note })); };
	async function importCsv(e: Event) {
		e.preventDefault(); imported = 0;
		const ok = await run(async () => { const r = await api<{ imported: number }>('/api/fx/rates/import', { content: csv }); imported = r.imported; });
		if (ok) csv = '';
	}
	async function doRevalue(e: Event) {
		e.preventDefault(); reval = null;
		await run(async () => { reval = await api('/api/fx/revalue', { date: revalDate }); });
	}
</script>

<div class="mx-auto max-w-6xl space-y-8 p-8">
	<div>
		<h1 class="text-2xl font-semibold">{t('fx.title')}</h1>
		<p class="mt-1 text-sm text-slate-500">{t('fx.hint')}</p>
		{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
		{#if saved}<p class="mt-3 text-sm text-green-700">{saved}</p>{/if}
	</div>

	<section>
		<h2 class="font-medium">{t('fx.currencies')}</h2>
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-2">{t('fx.code')}</th><th>{t('fx.name')}</th><th class="text-right">{t('tax.rate')}</th><th>{t('fx.active')}</th></tr></thead>
				<tbody>
					{#each cur.data?.currencies ?? [] as c (c.code)}
						<tr class="border-t">
							<td class="py-1.5 font-mono text-xs">{c.code}</td>
							<td>{c.name} <span class="text-slate-400">{c.symbol}</span></td>
							<td class="text-right">{c.decimals}</td>
							<td>
								{#if can('settings', 'edit') && c.code !== 'IDR'}
									<button class="text-orange-700 hover:underline" onclick={() => toggle(c)}>{c.active ? t('fx.active') : '—'}</button>
								{:else}
									<span class={c.active ? 'text-green-700' : 'text-slate-400'}>{c.active ? t('fx.active') : '—'}</span>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	<section>
		<h2 class="font-medium">{t('fx.settings')}</h2>
		<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveSettings}>
			<label class="text-sm">{t('fx.gain')}<select bind:value={gain} class="mt-1 block w-64 rounded border px-2 py-1"><option value="">—</option>{#each gains as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="text-sm">{t('fx.loss')}<select bind:value={loss} class="mt-1 block w-64 rounded border px-2 py-1"><option value="">—</option>{#each losses as a (a.id)}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></label>
			<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={auto} />{t('fx.auto')}</label>
			{#if can('settings', 'edit')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>{/if}
		</form>
	</section>

	<section>
		<div class="flex flex-wrap items-end justify-between gap-3">
			<h2 class="font-medium">{t('fx.rates')}</h2>
			<label class="text-sm">{t('fx.currency')}
				<select bind:value={sel} class="mt-1 block rounded border px-2 py-1">
					{#each (cur.data?.currencies ?? []).filter((c) => c.active && c.code !== 'IDR') as c (c.code)}<option value={c.code}>{c.code}</option>{/each}
				</select>
			</label>
		</div>
		{#if can('settings', 'edit')}
			<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={saveRate}>
				<label class="text-sm">{t('fx.date')}<input type="date" bind:value={date} required class="mt-1 block rounded border px-2 py-1" /></label>
				<label class="text-sm">{t('fx.rate')}<input bind:value={rate} required inputmode="decimal" class="mt-1 block w-44 rounded border px-2 py-1 text-right font-mono" /></label>
				<label class="text-sm">{t('fx.note')}<input bind:value={note} maxlength="300" class="mt-1 block w-64 rounded border px-2 py-1" /></label>
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('fx.saveRate')}</button>
			</form>
		{/if}
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('fx.date')}</th><th class="text-right">{t('fx.rate')}</th><th>{t('fx.source')}</th><th>{t('fx.note')}</th></tr></thead>
				<tbody>
					{#each rates.data?.rates ?? [] as r (r.id)}
						<tr class="border-t"><td class="py-1">{r.date}</td><td class="text-right font-mono">{Number(r.rate).toLocaleString('id-ID', { maximumFractionDigits: 10 })}</td><td>{r.source}</td><td>{r.note}</td></tr>
					{:else}
						<tr><td colspan="4" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	<section>
		<h2 class="font-medium">{t('fx.importTitle')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('fx.importHint')}</p>
		{#if can('settings', 'edit')}
			<form class="mt-2 space-y-2 rounded border bg-white p-4" onsubmit={importCsv}>
				<textarea bind:value={csv} required rows="5" placeholder="2026-12-14;USD;16250,00" class="w-full rounded border px-2 py-1 font-mono text-sm"></textarea>
				<div class="flex items-center gap-3"><button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('fx.importBtn')}</button>{#if imported}<span class="text-sm text-green-700">{t('fx.imported')}: {imported}</span>{/if}</div>
			</form>
		{/if}
	</section>

	<section>
		<h2 class="font-medium">{t('fx.revalTitle')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('fx.revalHint')}</p>
		{#if can('journal', 'approve')}
			<form class="mt-2 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={doRevalue}>
				<label class="text-sm">{t('fx.date')}<input type="date" bind:value={revalDate} required class="mt-1 block rounded border px-2 py-1" /></label>
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('fx.revalBtn')}</button>
			</form>
		{/if}
		{#if reval}
			<p class="mt-2 text-sm">{t('fx.journal')}: <span class="font-mono">{reval.journal_number}</span> · {t('fx.reversal')}: <span class="font-mono">{reval.reversal_number}</span> · {t('fx.totalDiff')}: <span class="font-mono">{fmtMoney(reval.total_diff)}</span></p>
			<table class="mt-2 w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('fx.currency')}</th><th>{t('sl.kind')}</th><th class="text-right">{t('rc.gl')}</th><th class="text-right">{t('fx.revalClosing')}</th><th class="text-right">{t('rc.diff')}</th></tr></thead>
				<tbody>{#each reval.rows as r (r.currency + r.side)}<tr class="border-t"><td class="py-1 font-mono text-xs">{r.currency}</td><td>{r.side === 'receivable' ? t('fx.recv') : t('fx.pay')}</td><td class="text-right font-mono">{fmtMoney(r.booked)}</td><td class="text-right font-mono">{fmtMoney(r.closing)}</td><td class="text-right font-mono">{fmtMoney(r.diff)}</td></tr>{/each}</tbody>
			</table>
		{/if}
	</section>

	<section>
		<h2 class="font-medium">{t('fx.taxTitle')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('fx.taxHint')}</p>
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('fx.currency')}</th><th>{t('fx.week')}</th><th class="text-right">{t('fx.rate')}</th><th>{t('fx.source')}</th><th>{t('fx.date')}</th></tr></thead>
				<tbody>
					{#each tax.data?.rates ?? [] as r (r.currency + r.week_start)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{r.currency}</td><td>{r.week_start}</td><td class="text-right font-mono">{Number(r.rate).toLocaleString('id-ID', { maximumFractionDigits: 10 })}</td><td>{r.source}</td><td>{r.fetched_at}</td></tr>
					{:else}
						<tr><td colspan="5" class="py-3 text-slate-500">{t('mst.none')}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	<section>
		<h2 class="font-medium">{t('fx.diffTitle')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('fx.diffHint')}</p>
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('sl.number')}</th><th>{t('fx.date')}</th><th>{t('sl.kind')}</th><th>{t('fx.currency')}</th><th class="text-right">{t('fx.totalForeign')}</th><th class="text-right">{t('fx.diffTitle')}</th></tr></thead>
				<tbody>
					{#each diffs.data?.differences ?? [] as d (d.kind + d.number + d.date)}
						<tr class="border-t">
							<td class="py-1 font-mono text-xs">{d.number}</td><td>{d.date}</td>
							<td>{d.kind === 'sales' ? t('nav.sales') : t('nav.purchase')}</td>
							<td class="font-mono text-xs">{d.currency}</td>
							<td class="text-right font-mono">{fmtMoney(d.amount_foreign)}</td>
							<td class="text-right font-mono">{fmtMoney(d.fx_diff)}</td>
						</tr>
					{:else}
						<tr><td colspan="6" class="py-3 text-slate-500">{t('fx.noDiff')}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
</div>
