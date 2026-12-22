<script lang="ts">
	// Neraca lajur satu periode: saldo awal, mutasi, sebelum penyesuaian, penyesuaian (bisa diisi), sesudah penyesuaian.
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { worksheet, type AdjInput, type SheetAccount, type WorksheetRow } from './worksheet.ts';
	import { periodName, type Period } from './types.ts';

	let { period, editing = $bindable(false) }: { period: Period; editing?: boolean } = $props();
	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['period', period.id, 'sheet', co.active], queryFn: () => api<{ rows: WorksheetRow[] }>(`/api/reports/trial-balance?from=${period.start_date}&to=${period.end_date}`) }));
	const accts = createQuery(() => ({ queryKey: ['accounts', co.active], enabled: can('coa'), queryFn: () => api<{ accounts: (SheetAccount & { active: boolean; is_group: boolean })[] }>('/api/accounts') }));
	const ledger = $derived((accts.data?.accounts ?? []).filter((a) => a.active && !a.is_group));
	const mayAdjust = $derived(period.status === 'open' && can('journal.entries', 'create') && can('journal.entries', 'approve'));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');

	let adj = $state<Record<string, AdjInput>>({}), extra = $state<string[]>([]), pick = $state(''), memo = $state(''), error = $state(''), busy = $state(false);
	const sheet = $derived(worksheet(q.data?.rows ?? [], extra.flatMap((id) => ledger.find((a) => a.id === id) ?? []), editing ? adj : {}));
	const pairs = $derived([t('rpt.opening'), t('lr.movement'), t('pc.beforeAdj'), t('pc.adj'), t('pc.afterAdj')]);
	const money = (c: number) => (c ? fmtCents(c, loc) : '–');

	function start() { adj = {}; extra = []; error = ''; memo = `${t('jr.kind.adjustment')} ${periodName(period)}`; editing = true; }
	function set(id: string, side: 'd' | 'c', v: string) { adj[id] = { d: '', c: '', [side]: v }; }
	function add() { if (pick && !sheet.rows.some((r) => r.id === pick)) extra.push(pick); pick = ''; }

	async function post() {
		if (!(await ask(t('jr.confirmPost')))) return;
		busy = true; error = '';
		try {
			const { id } = await api<{ id: string }>('/api/journals', { date: period.end_date, memo, kind: 'adjustment', lines: sheet.lines });
			try { await api(`/api/journals/${id}/post`, {}); } catch (x) {
				await api(`/api/journals/${id}`, undefined, 'DELETE').catch(() => {}); // jangan tinggalkan draf ganda saat dicoba lagi
				throw x;
			}
			editing = false;
			for (const k of ['period', 'periods', 'journals']) qc.invalidateQueries({ queryKey: [k] });
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<div class="flex flex-wrap items-center gap-3">
	<p class="mr-auto text-sm text-slate-500">{t('pc.sheetHint')}</p>
	{#if mayAdjust && !editing}<button type="button" class="rounded border border-slate-300 bg-white px-3 py-2 text-sm hover:bg-slate-100" onclick={start}><i class="icon-plus mr-1.5"></i>{t('pc.newAdj')}</button>{/if}
</div>
{#if q.isError}<p class="mt-3 text-sm text-red-600" role="alert">{te(errKey(q.error))}</p>{/if}
{#if editing}
	<div class="mt-3 flex flex-wrap items-end gap-3 rounded border border-orange-300 bg-orange-50 p-3 text-sm">
		<label class="min-w-56 flex-1">{t('jr.memo')}<input bind:value={memo} maxlength="500" class="h-9 w-full rounded border px-2" /></label>
		<label>{t('pc.addAccount')}<select bind:value={pick} onchange={add} class="h-9 w-64 rounded border px-2"><option value="">{t('jr.pick')}</option><AcctOptions ok={ledger} /></select></label>
		<span role="status" class="rounded px-2 py-1 text-xs {sheet.ok ? 'bg-green-100 text-green-700' : 'bg-red-50 text-red-600'}">{sheet.bad ? te('err.invalid_input') : sheet.diff ? `${t('jr.diff')}: ${fmtCents(Math.abs(sheet.diff), loc)}` : t('jr.balanced')}</span>
		<button type="button" disabled={busy} class="h-9 rounded border border-slate-300 bg-white px-3" onclick={() => (editing = false)}>{t('common.cancel')}</button>
		<button type="button" disabled={busy || !sheet.ok} class="h-9 rounded bg-orange-600 px-4 text-white hover:bg-orange-700 disabled:opacity-50" onclick={post}>{t('pc.postAdj')}</button>
	</div>
{/if}
{#if error}<p class="mt-2 text-sm text-red-600" role="alert">{te(error)}</p>{/if}
{#if q.data}
	<div class="mt-3 max-h-[60vh] overflow-auto rounded border bg-white">
		<table class="ws w-full text-xs" data-nofilter>
			<thead class="sticky top-0 z-10 bg-slate-50">
				<tr><th rowspan="2">{t('rpt.code')}</th><th rowspan="2">{t('rpt.name')}</th>{#each pairs as p (p)}<th colspan="2" class="edge mid">{p}</th>{/each}</tr>
				<tr>{#each pairs as p (p)}<th class="num edge">{t('jr.debit')}</th><th class="num">{t('jr.credit')}</th>{/each}</tr>
			</thead>
			<tbody>
				{#each sheet.rows as r (r.id)}
					<tr>
						<td class="font-mono text-slate-500">{r.code}</td><td class="min-w-44">{r.name}</td>
						{#each r.cols as c, i (i)}
							{#if editing && (i === 6 || i === 7)}
								{@const side = i === 6 ? 'd' : 'c'}
								<td class="num {i % 2 ? '' : 'edge'}">{#if r.posted[i - 6]}<div class="mb-0.5 text-slate-500">{money(r.posted[i - 6])}</div>{/if}<input inputmode="decimal" value={adj[r.id]?.[side] ?? ''} oninput={(e) => set(r.id, side, e.currentTarget.value)} aria-label="{t('pc.adj')} {side === 'd' ? t('jr.debit') : t('jr.credit')} {r.code}" class="h-7 w-28 rounded border bg-orange-50 px-1 text-right" /></td>
							{:else}<td class="num {i % 2 ? '' : 'edge'}">{money(c)}</td>{/if}
						{/each}
					</tr>
				{:else}<tr><td colspan="12" class="text-slate-500">{t('rpt.empty')}</td></tr>{/each}
			</tbody>
			<tfoot class="sticky bottom-0 bg-slate-100 font-semibold"><tr><td colspan="2">{t('rpt.total')}</td>{#each sheet.total as c, i (i)}<td class="num {i % 2 ? '' : 'edge'}">{money(c)}</td>{/each}</tr></tfoot>
		</table>
	</div>
{/if}

<style>
	.ws :is(th, td) { padding: 0.3rem 0.5rem; text-align: left; border-bottom: 1px solid var(--color-slate-200); }
	.ws :is(th, td).num { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
	.ws th.mid { text-align: center; }
	.ws .edge { border-left: 1px solid var(--color-slate-200); }
</style>
