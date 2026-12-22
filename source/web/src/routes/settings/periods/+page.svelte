<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Equity from '#lib/period/Equity.svelte';
	import Wizard from '#lib/period/Wizard.svelte';
	import { periodName, type Period } from '#lib/period/types.ts';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['periods', co.active], queryFn: () => api<{ periods: Period[] }>('/api/periods') }));
	const periods = $derived(q.data?.periods ?? []);
	const years = $derived([...new Set(periods.map((p) => p.fiscal_year))]);
	const firstOpen = $derived(periods.find((p) => p.status === 'open')?.id), lastDone = $derived(periods.findLast((p) => p.status !== 'open')?.id);
	let year = $state(new Date().getFullYear() + 1), error = $state(''), shown = $state('');
	// Di URL, supaya tombol kembali dari jurnal/faktur yang dibuka mendarat di wizard yang sama.
	const active = $derived(periods.find((p) => p.id === page.url.searchParams.get('close')));
	const wizard = (id: string) => goto(`/settings/periods?close=${id}`);

	const STATUS: Record<Period['status'], [Key, string]> = {
		open: ['per.open', 'border-blue-200 bg-blue-50 text-blue-700'],
		submitted: ['pc.pending', 'border-amber-200 bg-amber-50 text-amber-700'],
		closed: ['per.closed', 'border-slate-200 bg-slate-100 text-slate-600']
	};
	const when = (iso: string) => new Date(iso).toLocaleString(i18n.locale, { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });

	async function reopen(p: Period) {
		error = '';
		const reason = prompt(t('per.reason'));
		if (!reason?.trim()) return;
		try {
			await api(`/api/periods/${p.id}/reopen`, { reason });
			for (const k of ['period', 'periods', 'journals']) qc.invalidateQueries({ queryKey: [k] });
		} catch (x) { error = errKey(x); }
	}
	async function closeYear(y: number) {
		error = '';
		try {
			const r = await api<{ id: string }>(`/api/closing/${y}`, {});
			goto(`/journals/${r.id}`);
		} catch (x) { error = errKey(x); }
	}
	async function generate() {
		error = '';
		try {
			await api('/api/periods', { fiscal_year: year });
			qc.invalidateQueries({ queryKey: ['periods'] });
			qc.invalidateQueries({ queryKey: ['company'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-6xl p-8">
	<h1 class="text-2xl font-semibold">{t('per.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('per.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600" role="alert">{te(error)}</p>{/if}
	{#if q.isError}<p class="mt-3 text-sm text-red-600" role="alert">{te(errKey(q.error))}</p>{/if}
	{#if can('settings', 'create')}
		<div class="mt-4 flex items-end gap-2">
			<label class="text-sm">{t('per.year')}<input type="number" min="2000" max="2100" bind:value={year} class="mt-1 block w-28 rounded border bg-white px-3 py-2" /></label>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={generate}>{t('per.generate')}</button>
		</div>
	{/if}
	{#each years as y (y)}
		<div class="mt-6 flex items-center justify-between"><h2 class="font-medium">{t('per.year')} {y}</h2>{#if can('journal', 'create')}<button class="text-sm text-orange-700 hover:underline" onclick={() => closeYear(y)}>{t('per.closeYear')}</button>{/if}</div>
		<div class="mt-2 overflow-x-auto rounded border bg-white">
			<table class="w-full text-sm" data-nofilter>
				<thead><tr class="text-slate-500">
					<th class="px-3 py-2 text-left">{t('per.month')}</th><th class="px-3">{t('per.status')}</th><th class="px-3">{t('pc.drafts')}</th><th class="px-3">{t('pc.posted')}</th>
					<th class="px-3 text-left">{t('pc.trail')}</th><th class="px-3">{t('pc.figures')}</th><th class="px-3">{t('pc.action')}</th>
				</tr></thead>
				<tbody>
					{#each periods.filter((p) => p.fiscal_year === y) as p (p.id)}
						{@const [label, tone] = STATUS[p.status]}
						<tr class="border-t text-center">
							<td class="whitespace-nowrap px-3 py-3 text-left font-medium">{periodName(p)}</td>
							<td class="px-3"><span class="whitespace-nowrap rounded border px-2 py-0.5 text-xs {tone}">{t(label)}</span></td>
							<td class="px-3 tabular-nums {p.drafts ? 'text-amber-700' : 'text-slate-400'}">{p.drafts}</td>
							<td class="px-3 tabular-nums {p.posted ? 'text-green-700' : 'text-slate-400'}">{p.posted}</td>
							<td class="px-3 text-left text-xs text-slate-500">
								{#if p.submitted_at}<div>{t('pc.by')} {p.submitted_by ?? '—'} · {when(p.submitted_at)}</div>{/if}
								{#if p.closed_at}<div>{t('pc.closedBy')} {p.closed_by ?? '—'} · {when(p.closed_at)}</div>{/if}
								{#if p.closing_journal_id}<a class="text-orange-700 hover:underline" data-noicon href="/journals/{p.closing_journal_id}">{t('pc.closingJournal')}</a>{/if}
								{#if !p.submitted_at && !p.closed_at}—{/if}
							</td>
							<td class="px-3"><button data-noicon class="rounded border border-slate-300 px-2.5 py-1 hover:bg-slate-100" aria-expanded={shown === p.id} aria-label="{t('pc.view')} {periodName(p)}" onclick={() => (shown = shown === p.id ? '' : p.id)}>{t(shown === p.id ? 'win.close' : 'pc.view')}</button></td>
							<td class="whitespace-nowrap px-3">
								{#if p.id === firstOpen && can('journal.periods', 'edit')}
									<button class="rounded bg-orange-600 px-3 py-1.5 text-white hover:bg-orange-700" onclick={() => wizard(p.id)}><i class="icon-send mr-1.5"></i>{t(p.review_step ? 'pc.continue' : 'pc.start')}</button>
								{:else if p.status === 'submitted' && can('settings', 'approve')}
									<button class="rounded bg-orange-600 px-3 py-1.5 text-white hover:bg-orange-700" onclick={() => wizard(p.id)}><i class="icon-check mr-1.5"></i>{t('pc.review')}</button>
								{:else if p.status === 'submitted'}<span class="text-slate-400">{t('pc.waiting')}</span>
								{:else if p.status === 'closed' && p.id === lastDone && can('settings', 'approve')}
									<button data-noicon class="rounded border border-slate-300 px-3 py-1.5 hover:bg-slate-100" onclick={() => reopen(p)}><i class="icon-lock-open mr-1.5"></i>{t('per.reopen')}</button>
								{:else}<span class="text-slate-400">—</span>{/if}
							</td>
						</tr>
						{#if shown === p.id}
							<tr class="bg-slate-50"><td colspan="7" class="px-4 py-4"><h3 class="mb-1 font-semibold">{t('pc.equityTitle')} {periodName(p)}</h3><Equity period={p} /></td></tr>
						{/if}
					{/each}
				</tbody>
			</table>
		</div>
	{/each}
</div>

{#if active}{#key active.id}<Wizard period={active} onclose={() => goto('/settings/periods')} />{/key}{/if}
