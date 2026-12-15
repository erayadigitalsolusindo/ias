<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney, toCents, fmtCents } from '#lib/money.ts';

	type Plan = { id: string; key: string; name: string; price: string; period_months: number; max_companies: number; max_users: number; features: string[]; active: boolean };
	type Invoice = { id: string; number: string; issued_at: string; due_at: string; amount: string; status: string; plan_name: string; months: number; paid_at: string | null; provider: string; payment_code: string; payment_expires_at: string | null };
	type Overview = {
		organization: string;
		plan: Plan;
		status: string;
		trial_ends_at: string | null;
		trial_days_left: number;
		period_start: string | null;
		period_end: string | null;
		companies: number;
		users: number;
		plans: Plan[];
		invoices: Invoice[];
		provider: string;
		sandbox: boolean;
	};

	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['billing', co.active], queryFn: () => api<Overview>('/api/billing') }));
	const o = $derived(q.data);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	let planID = $state('');
	let months = $state(1);
	let error = $state('');
	let info = $state('');
	let busy = $state(false);

	const limit = (n: number) => (n === 0 ? t('bill.unlimited') : String(n));
	const badge = (s: string) =>
		s === 'active' ? 'bg-green-100 text-green-800' : s === 'trial' ? 'bg-sky-100 text-sky-800' : 'bg-red-100 text-red-800';

	async function run(fn: () => Promise<unknown>, msg = '') {
		error = info = '';
		busy = true;
		try {
			await fn();
			info = msg;
			await qc.invalidateQueries({ queryKey: ['billing'] });
		} catch (x) {
			error = errKey(x);
		} finally {
			busy = false;
		}
	}
	const order = () =>
		run(async () => {
			const id = planID || o?.plans.find((p) => p.key !== 'trial')?.id || '';
			if (!id) throw new Error('invalid_input');
			const inv = await api<Invoice>('/api/billing/subscribe', { plan_id: id, months });
			info = `${t('bill.created')} ${inv.number}`;
		});
	const pay = (inv: Invoice) => run(() => api(`/api/billing/invoices/${inv.id}/pay`));
	const simulate = (inv: Invoice) => run(() => api(`/api/billing/invoices/${inv.id}/simulate-paid`));
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('bill.title')}</h1>
	<p class="mt-1 text-sm text-slate-600">{t('bill.hint')}</p>
	{#if o?.sandbox}<p class="mt-3 rounded border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-900">{t('bill.sandbox')}</p>{/if}
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}
	{#if q.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}

	{#if o}
		<section class="mt-6 grid gap-4 rounded border bg-white p-4 sm:grid-cols-2">
			<div>
				<p class="text-xs uppercase text-slate-400">{t('bill.plan')}</p>
				<p class="text-lg font-semibold">{o.plan.name} <span class="ml-2 rounded px-2 py-0.5 text-xs {badge(o.status)}">{te(`bill.status.${o.status}`)}</span></p>
				<p class="mt-1 text-sm text-slate-600">{o.organization}</p>
				{#if o.status === 'trial'}<p class="mt-1 text-sm">{t('bill.trialLeft')}: <strong>{o.trial_days_left}</strong></p>{/if}
				{#if o.period_start && o.period_end}<p class="mt-1 text-sm">{t('bill.period')}: {o.period_start} — {o.period_end}</p>{/if}
			</div>
			<div class="text-sm">
				<p class="text-xs uppercase text-slate-400">{t('bill.usage')}</p>
				<p class="mt-1">{t('bill.companies')}: <strong>{o.companies}</strong> / {limit(o.plan.max_companies)}</p>
				<p class="mt-1">{t('bill.users')}: <strong>{o.users}</strong> / {limit(o.plan.max_users)}</p>
				{#if o.plan.features.length}
					<p class="mt-2 text-xs text-slate-500">{o.plan.features.join(' · ')}</p>
				{/if}
			</div>
		</section>

		<section class="mt-6 rounded border bg-white p-4">
			<h2 class="font-medium">{t('bill.planFeatures')}</h2>
			<div class="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
				{#each o.plans as p (p.id)}
					<button
						class="rounded border p-3 text-left text-sm hover:bg-slate-50 {planID === p.id ? 'border-orange-500 ring-1 ring-orange-500' : ''}"
						onclick={() => (planID = p.id)}
					>
						<span class="block font-semibold">{p.name}</span>
						<span class="block text-slate-600">{fmtMoney(p.price, loc)} / {p.period_months} {t('bill.months')}</span>
						<span class="mt-1 block text-xs text-slate-500">{p.max_companies === 0 ? t('bill.unlimited') : p.max_companies} {t('bill.companies')} · {p.max_users === 0 ? t('bill.unlimited') : p.max_users} {t('bill.users')}</span>
					</button>
				{/each}
			</div>
			<div class="mt-3 flex flex-wrap items-end gap-2">
				<label class="text-sm">{t('bill.months')}
					<input type="number" min="1" max="12" bind:value={months} class="mt-1 w-24 rounded border px-3 py-2" />
				</label>
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50" disabled={busy} onclick={order}>{t('bill.order')}</button>
			</div>
		</section>

		<section class="mt-6">
			<h2 class="font-medium">{t('bill.invoices')}</h2>
			{#if !o.invoices.length}
				<p class="mt-2 text-sm text-slate-500">{t('bill.noInvoices')}</p>
			{:else}
				<table class="mt-2 w-full bg-white text-sm">
					<thead><tr class="text-left text-slate-500"><th class="py-2">{t('bill.number')}</th><th>{t('bill.issued')}</th><th>{t('bill.due')}</th><th class="text-right">{t('bill.amount')}</th><th class="pl-4">{t('bill.status')}</th><th></th></tr></thead>
					<tbody>
						{#each o.invoices as inv (inv.id)}
							<tr class="border-t align-top">
								<td class="py-1.5 font-mono text-xs">{inv.number}<span class="ml-2 text-slate-500">{inv.plan_name} ({inv.months})</span></td>
								<td>{inv.issued_at}</td>
								<td>{inv.due_at}</td>
								<td class="text-right">{fmtCents(toCents(inv.amount), loc)}</td>
								<td class="pl-4">
									{inv.status === 'paid' ? t('bill.paid') : inv.status === 'issued' ? t('bill.issuedStatus') : inv.status}
									{#if inv.payment_code}
										<div class="mt-1 text-xs text-slate-600">{t('bill.code')}: <span class="font-mono">{inv.payment_code}</span></div>
									{/if}
								</td>
								<td class="space-x-2 whitespace-nowrap text-right">
									{#if inv.status === 'issued'}
										<button class="text-orange-700 hover:underline" disabled={busy} onclick={() => pay(inv)}>{t('bill.pay')}</button>
										{#if o.sandbox && inv.payment_code}<button class="text-green-700 hover:underline" disabled={busy} onclick={() => simulate(inv)}>{t('bill.simulate')}</button>{/if}
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</section>
	{/if}
</div>
