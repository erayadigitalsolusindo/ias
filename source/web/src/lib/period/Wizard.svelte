<script lang="ts">
	// Jendela tutup periode: pendapatan & piutang → pengeluaran & hutang → kas/bank → neraca lajur → ajukan / setujui.
	// Bukan <dialog> modal: pilihan akun dan tanggal memakai popover di luar elemen ini, yang akan ikut terkunci.
	import { onMount } from 'svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import AcctOptions from '#lib/AcctOptions.svelte';
	import BankRecon from '#lib/BankRecon.svelte';
	import Docs from './Docs.svelte';
	import Equity, { type Equity as EquityData } from './Equity.svelte';
	import Worksheet from './Worksheet.svelte';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { ask, notify } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { periodName, type Period } from './types.ts';

	let { period, onclose }: { period: Period; onclose: () => void } = $props();
	type Bank = { account_id: string; code: string; name: string; book: string; statement: string | null; ok: boolean };
	type Draft = { journal_id: string; date: string; memo: string };
	type Acct = { id: string; code: string; name: string; class: string; active: boolean; is_group: boolean };
	const STEPS: Key[] = ['pc.step1', 'pc.step2', 'pc.step3', 'pc.step4'];

	const qc = useQueryClient();
	const open = $derived(period.status === 'open');
	const mayReview = $derived(open && can('journal.periods', 'edit')), mayApprove = $derived(period.status === 'submitted' && can('settings', 'approve'));
	const reached = $derived(open ? period.review_step + 1 : 4); // langkah terjauh yang boleh dibuka
	// svelte-ignore state_referenced_locally
	let step = $state(open ? Math.min(period.review_step + 1, 4) : 4);
	let busy = $state(false), error = $state(''), failed = $state<{ id: string; label: string; error: string }[]>([]), bank = $state(''), adjusting = $state(false);
	let retained = $state(''), current = $state('');
	let panel = $state<HTMLElement>();
	onMount(() => panel?.focus());

	const kind = $derived(step === 1 ? 'revenue_journals' : 'other_journals');
	const drafts = createQuery(() => ({
		queryKey: ['period', period.id, 'drafts', co.active, kind], enabled: mayReview && step < 3,
		queryFn: async () => {
			const all: Draft[] = [];
			let cursor = '';
			do {
				const p = await api<{ docs: Draft[]; next_cursor: string }>(`/api/periods/${period.id}/docs?${new URLSearchParams({ kind, draft: 'true', cursor })}`);
				all.push(...p.docs);
				cursor = p.next_cursor;
			} while (cursor);
			return all;
		}
	}));
	const banks = createQuery(() => ({ queryKey: ['period', period.id, 'banks', co.active], enabled: step === 3, queryFn: () => api<{ banks: Bank[] }>(`/api/periods/${period.id}/banks`) }));
	const bankId = $derived(bank || banks.data?.banks[0]?.account_id || '');
	const equity = createQuery(() => ({ queryKey: ['period', period.id, 'equity', co.active, period.status], enabled: step === 4, queryFn: () => api<EquityData>(`/api/periods/${period.id}/equity`) }));
	const accts = createQuery(() => ({ queryKey: ['accounts', co.active], enabled: mayApprove && can('coa'), queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const equityAccts = $derived((accts.data?.accounts ?? []).filter((a) => a.class === 'equity' && a.active && !a.is_group));
	const unset = $derived(!!equity.data && (!equity.data.retained || !equity.data.current) && +equity.data.profit !== 0);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const refresh = () => Promise.all(['period', 'periods', 'journals'].map((k) => qc.invalidateQueries({ queryKey: [k] })));

	function go(n: number) { step = n; error = ''; failed = []; adjusting = false; }
	async function run(fn: () => Promise<void>) {
		busy = true; error = ''; failed = [];
		try { await fn(); } catch (x) { error = errKey(x); } finally { await refresh(); busy = false; }
	}
	// OK langkah 1–2: draf langkah ini masuk jurnal dulu, baru langkahnya ditandai selesai.
	const ok = () => run(async () => {
		const todo = step < 3 ? (drafts.data ?? []).toSorted((a, b) => a.date.localeCompare(b.date)) : [];
		if (todo.length && !(await ask(t('jr.confirmPostN').replace('{n}', String(todo.length))))) return;
		for (let i = 0; i < todo.length; i += 100) { // batas server 100 per permintaan
			const part = todo.slice(i, i + 100);
			const { results } = await api<{ results: { id: string; error?: string }[] }>('/api/journals/post-bulk', { ids: part.map((d) => d.journal_id) });
			failed.push(...results.flatMap((r) => { const d = part.find((x) => x.journal_id === r.id); return r.error ? [{ id: r.id, label: d?.memo || d?.date || r.id, error: r.error }] : []; }));
		}
		if (failed.length) return;
		await api(`/api/periods/${period.id}/review`, { step });
		step++;
	});
	const submit = () => run(async () => {
		if (!(await ask(t('pc.confirmSubmit')))) return;
		await api(`/api/periods/${period.id}/submit`, {});
		notify('success', t('pc.submitted'));
		onclose();
	});
	const approve = () => run(async () => {
		if (!(await ask(t('pc.confirmApprove')))) return;
		await api(`/api/periods/${period.id}/close`, { retained_account_id: retained || null, current_account_id: current || null });
		notify('success', t('pc.approved'));
		onclose();
	});
	const sendBack = () => run(async () => {
		const reason = prompt(t('pc.returnReason'));
		if (!reason?.trim()) return;
		await api(`/api/periods/${period.id}/reopen`, { reason });
		onclose();
	});
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !busy && !adjusting && !e.defaultPrevented && !document.querySelector('dialog[open], :popover-open')) onclose(); }} />

<div class="fixed inset-0 z-40 flex bg-slate-950/40 p-2 sm:p-4">
	<div bind:this={panel} tabindex="-1" role="dialog" aria-modal="true" aria-label="{t('pc.title')} {periodName(period)}" class="flex w-full flex-col overflow-hidden rounded-xl border border-slate-200 bg-slate-50 shadow-2xl outline-none">
		<header class="flex items-center gap-3 border-b border-slate-200 bg-white px-5 py-3">
			<h2 class="mr-auto text-lg font-semibold">{t('pc.title')} {periodName(period)}</h2>
			<button type="button" class="ic-btn" title={t('win.close')} aria-label={t('win.close')} disabled={busy} onclick={onclose}><i class="icon-x"></i></button>
		</header>
		<nav class="border-b border-slate-200 bg-white px-5 py-3" aria-label={t('pc.steps')}>
			<ol class="flex flex-wrap gap-2">
				{#each STEPS as s, i (s)}
					{@const n = i + 1}{@const finished = !open || period.review_step >= n}
					<li class="min-w-44 flex-1"><button type="button" data-noicon disabled={busy || n > reached} aria-current={step === n ? 'step' : undefined} onclick={() => go(n)}
						class="flex w-full items-center gap-2 rounded-lg border px-3 py-2 text-left text-sm disabled:opacity-50 {step === n ? 'border-orange-600 bg-orange-50 font-semibold' : 'border-slate-200'}">
						<span class="flex size-6 shrink-0 items-center justify-center rounded-full text-xs {finished ? 'bg-green-600 text-white' : step === n ? 'bg-orange-600 text-white' : 'bg-slate-200 text-slate-600'}">{#if finished}<i class="icon-check"></i>{:else}{n}{/if}</span>{t(s)}
					</button></li>
				{/each}
			</ol>
		</nav>

		<div class="min-h-0 flex-1 overflow-y-auto p-5">
			{#if step === 1}<Docs {period} side="revenue" />
			{:else if step === 2}<Docs {period} side="spending" />
			{:else if step === 3}
				{#if banks.isError}<p class="text-sm text-red-600" role="alert">{te(errKey(banks.error))}</p>{/if}
				<p class="text-sm text-slate-500">{t('pc.bankHint')}</p>
				{#if banks.data}
					<div class="mt-3 flex flex-wrap gap-2">
						{#each banks.data.banks as b (b.account_id)}
							<button type="button" data-noicon aria-pressed={bankId === b.account_id} onclick={() => (bank = b.account_id)} class="rounded-lg border bg-white px-3 py-2 text-left text-sm {bankId === b.account_id ? 'border-orange-600' : 'border-slate-200'}">
								<span class="font-medium">{b.code} {b.name}</span> <i class="{b.ok ? 'icon-circle-check text-green-600' : 'icon-triangle-alert text-amber-600'}" title={t(b.ok ? 'pc.bankOk' : 'pc.bankTodo')}></i>
								<span class="block text-xs tabular-nums text-slate-500">{fmtMoney(b.book, loc)}</span>
							</button>
						{:else}<p class="text-sm text-slate-500">{t('pc.noBanks')}</p>{/each}
					</div>
					{#if bankId}{#key bankId}<BankRecon account={bankId} asOf={period.end_date} from={period.start_date} readonly={!open} onsaved={refresh} />{/key}{/if}
				{/if}
			{:else}
				<Worksheet {period} bind:editing={adjusting} />
				<section class="mt-5 rounded border bg-white p-4">
					<h3 class="mb-2 font-semibold">{t('pc.equityTitle')} {periodName(period)}</h3>
					<Equity {period} />
					{#if mayApprove && unset}
						<div class="mt-3 grid gap-3 rounded border border-amber-300 bg-amber-50 p-3 text-sm sm:grid-cols-2">
							<p class="sm:col-span-2">{t('pc.pickAccounts')}</p>
							{#if !equity.data?.retained}<label>{t('pc.retained')}<select bind:value={retained} class="h-9 w-full rounded border px-2"><option value="">{t('jr.pick')}</option><AcctOptions ok={equityAccts} /></select></label>{/if}
							{#if !equity.data?.current}<label>{t('pc.current')}<select bind:value={current} class="h-9 w-full rounded border px-2"><option value="">{t('jr.pick')}</option><AcctOptions ok={equityAccts} /></select></label>{/if}
						</div>
					{/if}
				</section>
			{/if}
		</div>

		<footer class="flex flex-wrap items-center gap-3 border-t border-slate-200 bg-white px-5 py-3 text-sm">
			<div class="mr-auto min-w-0">
				{#if error}<p class="text-red-600" role="alert">{te(error)}</p>{/if}
				{#if failed.length}<ul class="max-h-24 overflow-y-auto text-red-600" role="alert">{#each failed as f (f.id)}<li><a class="hover:underline" href="/journals/{f.id}">{f.label}</a> — {te('err.' + f.error)}</li>{/each}</ul>{/if}
				{#if !open}<p class="text-slate-500">{t(period.status === 'submitted' ? 'pc.waiting' : 'per.closed')}</p>{/if}
			</div>
			{#if step > 1}<button type="button" class="h-9 rounded border border-slate-300 px-3 hover:bg-slate-100" disabled={busy} onclick={() => go(step - 1)}>{t('common.back')}</button>{/if}
			{#if mayReview && step < 4}
				<button type="button" data-noicon class="h-9 rounded bg-orange-600 px-4 font-medium text-white hover:bg-orange-700 disabled:opacity-50" disabled={busy || (step < 3 ? !drafts.data : !banks.data?.banks.every((b) => b.ok))} onclick={ok}>
					{drafts.data?.length && step < 3 ? t('pc.okPost').replace('{n}', String(drafts.data.length)) : t('pc.ok')} <i class="icon-arrow-right ml-1"></i></button>
			{:else if step < 4 && step < reached}
				<button type="button" data-noicon class="h-9 rounded border border-slate-300 px-3 hover:bg-slate-100" onclick={() => go(step + 1)}>{t('pc.next')} <i class="icon-arrow-right ml-1"></i></button>
			{:else if step === 4}
				{#if open && can('journal.periods', 'create')}<button type="button" class="h-9 rounded bg-orange-600 px-4 font-medium text-white hover:bg-orange-700 disabled:opacity-50" disabled={busy || adjusting || period.review_step < 3} onclick={submit}><i class="icon-send mr-1.5"></i>{t('pc.submit')}</button>{/if}
				{#if mayApprove}
					<button type="button" class="h-9 rounded border border-slate-300 px-3 text-red-600 hover:bg-red-50" disabled={busy} onclick={sendBack}><i class="icon-undo-2 mr-1.5"></i>{t('pc.return')}</button>
					<button type="button" class="h-9 rounded bg-orange-600 px-4 font-medium text-white hover:bg-orange-700 disabled:opacity-50" disabled={busy || !equity.data || (unset && ((!equity.data.retained && !retained) || (!equity.data.current && !current)))} onclick={approve}><i class="icon-check mr-1.5"></i>{t('pc.approve')}</button>
				{/if}
			{/if}
		</footer>
	</div>
</div>
