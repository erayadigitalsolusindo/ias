<script lang="ts">
	// Ekuitas sebelum dan sesudah penutupan satu periode.
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { periodName, type Period } from './types.ts';

	type Acct = { id: string; code: string; name: string };
	export type Equity = { retained: Acct | null; current: Acct | null; before: string; profit: string };
	let { period }: { period: Period } = $props();
	const q = createQuery(() => ({ queryKey: ['period', period.id, 'equity', co.active, period.status], queryFn: () => api<Equity>(`/api/periods/${period.id}/equity`) }));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const before = $derived(toCents(q.data?.before ?? '0')), profit = $derived(toCents(q.data?.profit ?? '0'));
	const acct = $derived(q.data?.retained);
	const rows = $derived([
		{ label: acct ? `${acct.name} (${acct.code})` : t('pc.retained'), a: before, b: before + profit },
		{ label: `${t('pc.profit')} ${periodName(period)}`, a: profit, b: 0 }
	]);
</script>

{#if q.isError}<p class="text-sm text-red-600" role="alert">{te(errKey(q.error))}</p>{/if}
{#if q.data}
	<table class="w-full text-sm" data-nofilter>
		<thead><tr class="text-slate-500"><th></th><th class="py-1.5 text-right">{t('pc.before')}</th><th class="text-right">{t('pc.after')}</th></tr></thead>
		<tbody>{#each rows as r (r.label)}<tr class="border-t border-slate-200"><td class="py-1.5">{r.label}</td><td class="text-right tabular-nums">{fmtCents(r.a, loc)}</td><td class="text-right tabular-nums">{fmtCents(r.b, loc)}</td></tr>{/each}</tbody>
		<tfoot><tr class="border-t-2 border-slate-300 font-semibold"><td class="py-1.5">{t('jr.total')}</td><td class="text-right tabular-nums">{fmtCents(before + profit, loc)}</td><td class="text-right tabular-nums">{fmtCents(before + profit, loc)}</td></tr></tfoot>
	</table>
	<p class="mt-2 text-xs text-slate-500">{t('pc.equityHint')}</p>
{/if}
