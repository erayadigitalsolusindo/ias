<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api, setToken } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { perms } from '#lib/permissions.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type C = { id: string; name: string; organization: string; created_at: string; members: number; journals: number; last_activity: string | null; suspended_at: string | null };
	type Tenant = { organization_id: string; name: string; created_at: string; companies: number; members: number; plan_name: string | null; status: string | null; trial_ends_at: string | null; period_end: string | null };
	type Plan = { id: string; key: string; name: string; price: string; period_months: number; max_companies: number; max_users: number; features: string[]; active: boolean; sort: number; subscribers: number };
	type Audit = { id: number; account: string | null; action: string; target: string; at: string };

	type Form = { id: string; key: string; name: string; price: string; period_months: number; max_companies: number; max_users: number; features: string; active: boolean; sort: number };
	const blank = (): Form => ({ id: '', key: '', name: '', price: '0.00', period_months: 1, max_companies: 1, max_users: 1, features: '', active: true, sort: 100 });

	const qc = useQueryClient();
	const ok = () => ({ enabled: perms.operator }); // seluruh instalasi
	const any = () => ({ enabled: !!perms.level }); // termasuk pengelola organisasi
	const companies = createQuery(() => ({ queryKey: ['operator-companies'], queryFn: () => api<{ companies: C[] }>('/api/operator/companies'), ...any() }));
	const tenants = createQuery(() => ({ queryKey: ['operator-tenants'], queryFn: () => api<{ tenants: Tenant[] }>('/api/operator/tenants'), ...any() }));
	const plans = createQuery(() => ({ queryKey: ['operator-plans'], queryFn: () => api<{ plans: Plan[] }>('/api/operator/plans'), ...ok() }));
	const audit = createQuery(() => ({ queryKey: ['operator-audit'], queryFn: () => api<{ audit: Audit[] }>('/api/operator/audit'), ...any() }));
	type Access = { account_id: string; email: string; name: string; level: 'super' | 'platform' | 'org'; organization: string | null; created_at: string };
	const access = createQuery(() => ({ queryKey: ['operator-access'], queryFn: () => api<{ access: Access[] }>('/api/operator/access'), ...ok() }));
	let gEmail = $state(''), gLevel = $state<'org' | 'platform'>('org'), gOrg = $state('');
	const canRevoke = (a: Access) => a.level === 'org' || (a.level === 'platform' && perms.level === 'super');
	async function changeAccess(fn: () => Promise<unknown>) {
		error = info = '';
		try {
			await fn();
			info = t('op.access.saved');
			qc.invalidateQueries({ queryKey: ['operator-access'] });
			qc.invalidateQueries({ queryKey: ['operator-audit'] });
		} catch (x) { error = errKey(x); }
	}
	const grant = (e: Event) => {
		e.preventDefault();
		changeAccess(async () => { await api('/api/operator/access', { email: gEmail, level: gLevel, organization_id: gLevel === 'org' ? gOrg : null }); gEmail = gOrg = ''; });
	};
	const revoke = (a: Access) => { if (confirm(`${t('op.access.confirm')}\n${a.email}`)) changeAccess(() => api(`/api/operator/access/${a.account_id}`, undefined, 'DELETE')); };
	type TaxRow = { id: string; label: string; valid_from: string; detail: string; verification: string };
	const tax = createQuery(() => ({ queryKey: ['operator-tax'], queryFn: () => api<{ rules: TaxRow[]; codes: TaxRow[] }>('/api/operator/tax'), ...ok() }));
	type FxLog = { id: number; at: string; slot: string; ok: boolean; message: string; requests: number };
	type FxStatus = { provider: string; quota: { provider: string; total: number; used: number; remaining: number; error?: string }; last_rate_date: string | null; last_tax_week: string | null; log: FxLog[]; slots: number[] };
	const fxq = createQuery(() => ({ queryKey: ['operator-fx'], queryFn: () => api<FxStatus>('/api/operator/fx'), ...ok() }));
	let taxWeek = $state(todayISO()), taxContent = $state('');
	async function fetchFx() {
		error = info = '';
		try {
			await api('/api/operator/fx/fetch', {});
			info = t('op.fx.done');
			await qc.invalidateQueries({ queryKey: ['operator-fx'] });
		} catch (x) { error = errKey(x); }
	}
	async function importTax(e: Event) {
		e.preventDefault();
		error = info = '';
		try {
			const r = await api<{ saved: number }>('/api/operator/fx/tax/import', { content: taxContent, week_start: taxWeek });
			info = `${t('op.fx.saved')}: ${r.saved}`;
			taxContent = '';
			await qc.invalidateQueries({ queryKey: ['operator-fx'] });
		} catch (x) { error = errKey(x); }
	}
	async function verify(table: 'rules' | 'codes', r: TaxRow) {
		error = '';
		try {
			await api(`/api/operator/tax/${table}/${r.id}/verification`, { verification: r.verification === 'verified' ? 'needs_review' : 'verified' });
			await qc.invalidateQueries({ queryKey: ['operator-tax'] });
			await qc.invalidateQueries({ queryKey: ['operator-audit'] });
		} catch (x) { error = errKey(x); }
	}
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const fmt = (s: string | null) => (s ? new Date(s).toLocaleString(i18n.locale) : '—');
	let error = $state(''), info = $state('');
	let form = $state<Form | null>(null);

	async function toggle(c: C) {
		error = '';
		let body: { reason: string } | undefined = {} as { reason: string };
		if (!c.suspended_at) {
			const reason = prompt(t('op.panel.reason'));
			if (!reason?.trim()) return;
			body = { reason };
		}
		try {
			await api(`/api/operator/companies/${c.id}/${c.suspended_at ? 'activate' : 'suspend'}`, body);
			qc.invalidateQueries({ queryKey: ['operator-companies'] });
			qc.invalidateQueries({ queryKey: ['operator-audit'] });
		} catch (x) {
			error = errKey(x);
		}
	}
	async function enter(c: C) {
		error = '';
		const reason = prompt(`${t('support.ask')}\n${c.name}`);
		if (!reason?.trim()) return;
		try {
			const r = await api<{ access_token: string }>('/api/support/enter', { company_id: c.id, reason });
			const desk = window.parent as any;
			if (desk !== window) await desk.__siakCreated(r.access_token);
			else { setToken(r.access_token); location.href = '/'; }
		} catch (x) { error = errKey(x); }
	}
	const edit = (p: Plan) =>
		(form = { id: p.id, key: p.key, name: p.name, price: p.price, period_months: p.period_months, max_companies: p.max_companies, max_users: p.max_users, features: p.features.join(', '), active: p.active, sort: p.sort });
	async function save() {
		error = info = '';
		const f = form!;
		const body = {
			key: f.key,
			name: f.name,
			price: f.price,
			period_months: Number(f.period_months),
			max_companies: Number(f.max_companies),
			max_users: Number(f.max_users),
			features: f.features.split(',').map((s) => s.trim()).filter(Boolean),
			active: f.active,
			sort: Number(f.sort)
		};
		try {
			if (f.id) await api(`/api/operator/plans/${f.id}`, body, 'PUT');
			else await api('/api/operator/plans', body);
			form = null;
			info = t('op.panel.plan.saved');
			qc.invalidateQueries({ queryKey: ['operator-plans'] });
			qc.invalidateQueries({ queryKey: ['operator-audit'] });
		} catch (x) {
			error = errKey(x);
		}
	}
</script>

<div class="mx-auto max-w-6xl space-y-8 p-8">
	<div>
		<h1 class="text-2xl font-semibold">{t('op.panel.title')}</h1>
		<p class="mt-1 text-sm text-slate-500">{t('op.panel.hint')}</p>
		{#if !perms.level}<p class="mt-4 text-red-600">{te('err.forbidden')}</p>{/if}
		{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
		{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}
	</div>

	{#if perms.operator}
	<section>
		<h2 class="font-medium">{t('op.access.title')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('op.access.hint')}</p>
		<form class="mt-3 flex flex-wrap items-end gap-3 rounded border bg-white p-4" onsubmit={grant}>
			<label class="text-sm">{t('members.email')}<input type="email" required bind:value={gEmail} class="mt-1 block w-64 rounded border px-3 py-2" /></label>
			{#if perms.level === 'super'}
				<label class="text-sm">{t('op.access.level')}<select bind:value={gLevel} class="mt-1 block rounded border px-3 py-2"><option value="org">{t('op.access.level.org')}</option><option value="platform">{t('op.access.level.platform')}</option></select></label>
			{/if}
			{#if gLevel === 'org'}
				<label class="text-sm">{t('op.panel.org')}<select required bind:value={gOrg} class="mt-1 block w-64 rounded border px-3 py-2"><option value="" disabled>{t('op.access.pickOrg')}</option>{#each tenants.data?.tenants ?? [] as x (x.organization_id)}<option value={x.organization_id}>{x.name}</option>{/each}</select></label>
			{/if}
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('op.access.grant')}</button>
		</form>
		{#if access.isError}<p class="mt-2 text-sm text-red-600">{te(errKey(access.error))}</p>{/if}
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-2">{t('members.email')}</th><th>{t('op.access.level')}</th><th>{t('op.panel.org')}</th><th>{t('op.panel.created')}</th><th></th></tr></thead>
				<tbody>
					{#each access.data?.access ?? [] as a (a.account_id)}
						<tr class="border-t">
							<td class="py-1.5">{a.email}<span class="ml-2 text-slate-500">{a.name}</span></td><td>{te(`op.access.level.${a.level}`)}</td><td>{a.organization ?? '—'}</td><td>{fmt(a.created_at)}</td>
							<td class="text-right">{#if canRevoke(a)}<button class="text-red-600 hover:underline" onclick={() => revoke(a)}>{t('op.access.revoke')}</button>{/if}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
	{/if}

	<section>
		<h2 class="font-medium">{t('op.panel.tenants')}</h2>
		{#if tenants.isError}<p class="mt-2 text-sm text-red-600">{te(errKey(tenants.error))}</p>{/if}
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-2">{t('op.panel.org')}</th><th>{t('op.panel.created')}</th><th class="text-right">{t('bill.companies')}</th><th class="text-right">{t('op.panel.members')}</th><th class="pl-4">{t('op.panel.subscription')}</th><th>{t('op.panel.status')}</th><th class="pl-4">{t('op.panel.trialEnds')}</th></tr></thead>
				<tbody>
					{#each tenants.data?.tenants ?? [] as x (x.organization_id)}
						<tr class="border-t">
							<td class="py-1.5">{x.name}</td>
							<td>{fmt(x.created_at)}</td>
							<td class="text-right">{x.companies}</td>
							<td class="text-right">{x.members}</td>
							<td class="pl-4">{x.plan_name ?? '—'}</td>
							<td class={x.status === 'active' ? 'text-green-700' : x.status === 'past_due' ? 'text-red-600' : ''}>{x.status ? te(`bill.status.${x.status}`) : '—'}</td>
							<td class="pl-4">{x.trial_ends_at ? fmt(x.trial_ends_at) : x.period_end ?? '—'}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	{#if perms.operator}
	<section>
		<div class="flex items-center justify-between">
			<h2 class="font-medium">{t('op.panel.plans')}</h2>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={() => (form = blank())}>{t('op.panel.plan.new')}</button>
		</div>
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-2">{t('op.panel.plan.key')}</th><th>{t('op.panel.plan.name')}</th><th class="text-right">{t('op.panel.plan.price')}</th><th class="text-right">{t('op.panel.plan.months')}</th><th class="text-right">{t('op.panel.plan.companies')}</th><th class="text-right">{t('op.panel.plan.users')}</th><th class="text-right">{t('op.panel.plan.subscribers')}</th><th>{t('op.panel.status')}</th><th></th></tr></thead>
				<tbody>
					{#each plans.data?.plans ?? [] as p (p.id)}
						<tr class="border-t">
							<td class="py-1.5 font-mono text-xs">{p.key}</td>
							<td>{p.name}</td>
							<td class="text-right">{fmtMoney(p.price, loc)}</td>
							<td class="text-right">{p.period_months}</td>
							<td class="text-right">{p.max_companies === 0 ? '∞' : p.max_companies}</td>
							<td class="text-right">{p.max_users === 0 ? '∞' : p.max_users}</td>
							<td class="text-right">{p.subscribers}</td>
							<td class={p.active ? 'text-green-700' : 'text-slate-400'}>{p.active ? t('op.panel.plan.active') : '—'}</td>
							<td class="text-right"><button class="text-orange-700 hover:underline" onclick={() => edit(p)}>{te('common.edit')}</button></td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>

		{#if form}
			<form class="mt-4 grid gap-3 rounded border bg-white p-4 sm:grid-cols-2 lg:grid-cols-3" onsubmit={(e) => { e.preventDefault(); save(); }}>
				<h3 class="font-medium sm:col-span-2 lg:col-span-3">{form.id ? form.name : t('op.panel.plan.new')}</h3>
				<label class="text-sm">{t('op.panel.plan.key')}<input required maxlength="20" bind:value={form.key} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="text-sm">{t('op.panel.plan.name')}<input required maxlength="100" bind:value={form.name} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="text-sm">{t('op.panel.plan.price')}<input required bind:value={form.price} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="text-sm">{t('op.panel.plan.months')}<input type="number" min="1" max="120" bind:value={form.period_months} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="text-sm">{t('op.panel.plan.companies')}<input type="number" min="0" bind:value={form.max_companies} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="text-sm">{t('op.panel.plan.users')}<input type="number" min="0" bind:value={form.max_users} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="text-sm sm:col-span-2">{t('op.panel.plan.features')}<input bind:value={form.features} class="mt-1 w-full rounded border px-3 py-2" /><span class="text-xs text-slate-500">{t('op.panel.plan.featuresHint')}</span></label>
				<label class="text-sm">{t('op.panel.plan.months')}<input type="number" bind:value={form.sort} class="mt-1 w-full rounded border px-3 py-2" /></label>
				<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.active} />{t('op.panel.plan.active')}</label>
				<div class="flex gap-2 sm:col-span-2 lg:col-span-3">
					<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('op.panel.plan.save')}</button>
					<button type="button" class="rounded border px-3 py-2 text-sm" onclick={() => (form = null)}>{te('common.cancel')}</button>
				</div>
			</form>
		{/if}
	</section>

	{/if}

	<section>
		<h2 class="font-medium">{t('op.panel.company')}</h2>
		{#if companies.isError}<p class="mt-2 text-sm text-red-600">{te(errKey(companies.error))}</p>{/if}
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-2">{t('op.panel.company')}</th><th>{t('op.panel.org')}</th><th>{t('op.panel.created')}</th><th class="text-right">{t('op.panel.members')}</th><th class="text-right">{t('op.panel.journals')}</th><th class="pl-4">{t('op.panel.last')}</th><th>{t('op.panel.status')}</th><th></th></tr></thead>
				<tbody>
					{#each companies.data?.companies ?? [] as c (c.id)}
						<tr class="border-t">
							<td class="py-1.5">{c.name}</td><td>{c.organization}</td><td>{fmt(c.created_at)}</td>
							<td class="text-right">{c.members}</td><td class="text-right">{c.journals}</td><td class="pl-4">{fmt(c.last_activity)}</td>
							<td class={c.suspended_at ? 'text-red-600' : 'text-green-700'}>{c.suspended_at ? t('op.panel.suspended') : t('op.panel.active')}</td>
							<td class="space-x-2 whitespace-nowrap text-right">{#if perms.level === 'super' && !c.suspended_at}<button class="text-primary-700 hover:underline" onclick={() => enter(c)}>{t('support.enter')}</button>{/if}<button class="text-orange-700 hover:underline" onclick={() => toggle(c)}>{c.suspended_at ? t('op.panel.activate') : t('op.panel.suspend')}</button></td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	{#if perms.operator}
	<section>
		<h2 class="font-medium">{t('op.tax.title')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('op.tax.hint')}</p>
		{#each [{ tbl: 'rules' as const, rows: tax.data?.rules ?? [] }, { tbl: 'codes' as const, rows: tax.data?.codes ?? [] }] as { tbl, rows } (tbl)}
			<table class="mt-3 w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{tbl === 'rules' ? t('tax.rules') : t('tax.codes')}</th><th>{t('tax.validFrom')}</th><th>{t('tax.source')}</th><th>{t('tax.status')}</th><th></th></tr></thead>
				<tbody>
					{#each rows as r (r.id)}
						<tr class="border-t"><td class="py-1 font-mono text-xs">{r.label}</td><td>{r.valid_from}</td><td>{r.detail}</td>
							<td class={r.verification === 'verified' ? 'text-green-700' : 'text-amber-700'}>{r.verification === 'verified' ? t('tax.verified') : t('tax.needsReview')}</td>
							<td class="text-right"><button class="text-orange-700 hover:underline" onclick={() => verify(tbl, r)}>{r.verification === 'verified' ? t('op.tax.markReview') : t('op.tax.markVerified')}</button></td></tr>
					{/each}
				</tbody>
			</table>
		{/each}
	</section>

	<section>
		<h2 class="font-medium">{t('op.fx.title')}</h2>
		<p class="mt-1 text-sm text-slate-500">{t('op.fx.hint')}</p>
		{#if fxq.data}
			<div class="mt-2 flex flex-wrap gap-6 rounded border bg-white p-4 text-sm">
				<div><p class="text-xs text-slate-500">{t('op.fx.provider')}</p><p class="font-medium">{fxq.data.provider}</p></div>
				<div><p class="text-xs text-slate-500">{t('op.fx.quota')}</p><p class="font-medium">{fxq.data.quota.used} / {fxq.data.quota.total} · {t('op.fx.remaining')} {fxq.data.quota.remaining}</p>{#if fxq.data.quota.error}<p class="text-xs text-red-600">{fxq.data.quota.error}</p>{/if}</div>
				<div><p class="text-xs text-slate-500">{t('op.fx.lastRate')}</p><p class="font-medium">{fxq.data.last_rate_date ?? '—'}</p></div>
				<div><p class="text-xs text-slate-500">{t('op.fx.lastTax')}</p><p class="font-medium">{fxq.data.last_tax_week ?? '—'}</p></div>
				<div class="self-end"><button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={fetchFx}>{t('op.fx.fetch')}</button></div>
				<p class="self-end text-xs text-slate-500">{fxq.data.slots.map((h) => `${String(h).padStart(2, '0')}:00`).join(' · ')} WIB</p>
			</div>
			<form class="mt-3 space-y-2 rounded border bg-white p-4" onsubmit={importTax}>
				<h3 class="text-sm font-medium">{t('op.fx.taxImport')}</h3>
				<div class="flex flex-wrap items-end gap-3">
					<label class="text-sm">{t('op.fx.taxWeek')}<input type="date" bind:value={taxWeek} required class="mt-1 block rounded border px-2 py-1" /></label>
					<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('op.fx.import')}</button>
				</div>
				<textarea bind:value={taxContent} required rows="4" placeholder={t('op.fx.taxContent')} class="w-full rounded border px-2 py-1 font-mono text-xs"></textarea>
			</form>
			<div class="mt-3 overflow-x-auto">
				<table class="w-full bg-white text-sm">
					<thead><tr class="text-left text-slate-500"><th class="py-1">{t('op.panel.when')}</th><th>{t('op.fx.slot')}</th><th>{t('op.panel.status')}</th><th>{t('ct.message')}</th><th class="text-right">{t('op.fx.requests')}</th></tr></thead>
					<tbody>
						{#each fxq.data.log as l (l.id)}
							<tr class="border-t"><td class="py-1">{l.at}</td><td>{l.slot}</td><td class={l.ok ? 'text-green-700' : 'text-red-600'}>{l.ok ? 'OK' : t('ui.failed')}</td><td class="text-xs">{l.message}</td><td class="text-right">{l.requests}</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else if fxq.isError}
			<p class="mt-2 text-sm text-red-600">{te(errKey(fxq.error))}</p>
		{/if}
	</section>

	{/if}

	<section>
		<h2 class="font-medium">{t('op.panel.audit')}</h2>
		<div class="mt-2 overflow-x-auto">
			<table class="w-full bg-white text-sm">
				<thead><tr class="text-left text-slate-500"><th class="py-2">{t('op.panel.when')}</th><th>{t('activity.who')}</th><th>{t('op.panel.action')}</th><th>{t('op.panel.target')}</th></tr></thead>
				<tbody>
					{#each audit.data?.audit ?? [] as a (a.id)}
						<tr class="border-t"><td class="py-1.5">{fmt(a.at)}</td><td>{a.account ?? '—'}</td><td class="font-mono text-xs">{a.action}</td><td>{a.target}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
</div>
