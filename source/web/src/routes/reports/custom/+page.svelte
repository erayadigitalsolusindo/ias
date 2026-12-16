<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { fiscalStartISO, todayISO } from '#lib/dates.ts';
	import { downloadCsv } from '#lib/export.ts';

	type Config = { from: string; to: string; classes: string[]; group_by: string; cost_center_id: string | null; columns: string[] };
	type Row = { key: string; label: string; debit: string; credit: string; net: string };
	type Result = { config: Config; rows: Row[]; total_debit: string; total_credit: string; total_net: string };
	type Saved = { id: string; name: string; config: Config };
	type CC = { id: string; code: string; name: string };
	const classes = ['asset', 'liability', 'equity', 'revenue', 'expense'];
	const cols = ['debit', 'credit', 'net'];

	const qc = useQueryClient();
	let error = $state(''), info = $state('');
	let from = $state(fiscalStartISO(co.list.find((c) => c.id === co.active)?.fiscal_year_start_month ?? 1)), to = $state(todayISO());
	let picked = $state<string[]>(['revenue', 'expense']);
	let groupBy = $state('cost_center'), cc = $state(''), shown = $state<string[]>([...cols]), name = $state('');
	let result = $state<Result | null>(null);
	const ccs = createQuery(() => ({ queryKey: ['cost-centers', co.active], queryFn: () => api<CC[]>('/api/cost-centers') }));
	const saved = createQuery(() => ({ queryKey: ['saved-reports', co.active], queryFn: () => api<Saved[]>('/api/reports/saved') }));
	const config = (): Config => ({ from, to, classes: picked, group_by: groupBy, cost_center_id: cc || null, columns: shown });
	const toggle = (list: string[], v: string) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
	async function run(ev?: Event) {
		ev?.preventDefault(); error = ''; info = '';
		try { result = await api<Result>('/api/reports/custom/run', config()); } catch (x) { error = errKey(x); }
	}
	async function save() {
		error = ''; info = '';
		try { await api('/api/reports/saved', { name, config: config() }); info = t('cr.saved'); name = ''; await qc.invalidateQueries({ queryKey: ['saved-reports'] }); } catch (x) { error = errKey(x); }
	}
	function load(s: Saved) {
		from = s.config.from; to = s.config.to; picked = s.config.classes ?? []; groupBy = s.config.group_by; cc = s.config.cost_center_id ?? '';
		shown = s.config.columns?.length ? s.config.columns : [...cols]; name = s.name; run();
	}
	async function drop(s: Saved) {
		error = '';
		try { await api(`/api/reports/saved/${s.id}`, {}, 'DELETE'); await qc.invalidateQueries({ queryKey: ['saved-reports'] }); } catch (x) { error = errKey(x); }
	}
	function exportCsv() {
		const c = shown.length ? shown : cols;
		downloadCsv('laporan-kustom.csv', [t('coa.code'), t(`cr.g.${result?.config.group_by}` as Key), ...c.map((k) => t(`cr.c.${k}` as Key))], (result?.rows ?? []).map((r) => [r.key, r.label, ...c.map((k) => r[k as 'debit'])]));
	}
	const num = 'text-right font-mono';
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('cr.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('cr.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	{#if saved.data?.length}
		<p class="mt-4 text-sm">{t('cr.savedList')}:
			{#each saved.data as s (s.id)}
				<span class="mr-3 whitespace-nowrap"><button class="text-orange-700 hover:underline" onclick={() => load(s)}>{s.name}</button>{#if can('reports', 'delete')} <button class="text-red-600" aria-label={t('common.delete')} onclick={() => drop(s)}>×</button>{/if}</span>
			{/each}
		</p>
	{/if}

	<form class="mt-4 space-y-3 text-sm" onsubmit={run}>
		<div class="flex flex-wrap items-end gap-3">
			<label>{t('cr.from')}<input type="date" bind:value={from} required class="mt-1 block rounded border px-2 py-1" /></label>
			<label>{t('cr.to')}<input type="date" bind:value={to} required class="mt-1 block rounded border px-2 py-1" /></label>
			<label>{t('cr.groupBy')}<select bind:value={groupBy} class="mt-1 block rounded border px-2 py-1">{#each ['account', 'class', 'month', 'cost_center'] as g}<option value={g}>{t(`cr.g.${g}` as Key)}</option>{/each}</select></label>
			<label>{t('cc.title')}<select bind:value={cc} class="mt-1 block rounded border px-2 py-1"><option value="">{t('bank.choose')}</option>{#each ccs.data ?? [] as c (c.id)}<option value={c.id}>{c.code} {c.name}</option>{/each}</select></label>
		</div>
		<div class="flex flex-wrap gap-x-4 gap-y-1"><span class="text-slate-500">{t('cr.classes')}:</span>{#each classes as k}<label><input type="checkbox" checked={picked.includes(k)} onchange={() => (picked = toggle(picked, k))} /> {t(`cls.${k}` as Key)}</label>{/each}</div>
		<div class="flex flex-wrap gap-x-4 gap-y-1"><span class="text-slate-500">{t('cr.columns')}:</span>{#each cols as k}<label><input type="checkbox" checked={shown.includes(k)} onchange={() => (shown = toggle(shown, k))} /> {t(`cr.c.${k}` as Key)}</label>{/each}</div>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('cr.run')}</button>
		{#if can('reports', 'create')}
			<span class="ml-4"><input bind:value={name} placeholder={t('cr.name')} maxlength="100" class="rounded border px-2 py-1" /> <button type="button" class="rounded border px-3 py-1" disabled={!name.trim()} onclick={save}>{t('cr.save')}</button></span>
		{/if}
	</form>

	{#if result}
		{@const c = shown.length ? shown : cols}
		<div class="mt-6 flex justify-between"><h2 class="font-medium">{t('cr.result')}</h2><button class="rounded border px-3 py-1 text-sm" onclick={exportCsv}>CSV</button></div>
		<table class="mt-2 w-full text-sm [&_td]:pr-3 [&_th]:pr-3">
			<thead><tr class="text-left text-slate-500"><th>{t(`cr.g.${result.config.group_by}` as Key)}</th>{#each c as k}<th class="text-right">{t(`cr.c.${k}` as Key)}</th>{/each}</tr></thead>
			<tbody>
				{#each result.rows as r (r.key)}
					<tr class="border-t"><td class="py-1">{result.config.group_by === 'class' ? t(`cls.${r.key}` as Key) : result.config.group_by === 'cost_center' && !r.key ? t('cr.noCenter') : `${r.key}${r.label && r.label !== r.key ? ' ' + r.label : ''}`}</td>{#each c as k}<td class={num}>{fmtMoney(r[k as 'debit'])}</td>{/each}</tr>
				{/each}
			</tbody>
			<tfoot class="border-t font-semibold"><tr><td class="py-1">{t('sl.total')}</td>{#each c as k}<td class={num}>{fmtMoney(k === 'debit' ? result.total_debit : k === 'credit' ? result.total_credit : result.total_net)}</td>{/each}</tr></tfoot>
		</table>
		<p class="mt-2 text-xs text-slate-500">{t('cr.netHint')}</p>
	{/if}
</div>
