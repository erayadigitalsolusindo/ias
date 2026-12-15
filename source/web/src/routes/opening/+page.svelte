<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';

	type Acct = { id: string; code: string; name: string; class: string; is_group: boolean; active: boolean };
	type P = { fiscal_year: number; month_no: number; start_date: string };
	type Row = { account_id: string; debit: string; credit: string };
	type Journal = { id: string; status: string; date: string; lines: { account_id: string; debit: string; credit: string }[] };

	const qc = useQueryClient();
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	const accts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const periods = createQuery(() => ({ queryKey: ['periods', co.active], queryFn: () => api<{ periods: P[] }>('/api/periods') }));
	const firsts = $derived((periods.data?.periods ?? []).filter((p) => p.month_no === 1));
	let year = $state(0);
	$effect(() => { if (!year && firsts.length) year = (firsts.find((p) => p.fiscal_year === new Date().getFullYear()) ?? firsts[0]).fiscal_year; });
	const first = $derived(firsts.find((p) => p.fiscal_year === year));
	const oq = createQuery(() => ({ queryKey: ['opening', co.active, year], queryFn: () => api<{ journal: Journal | null }>(`/api/opening/${year}`), enabled: year > 0 }));
	const bs = $derived((accts.data?.accounts ?? []).filter((a) => a.active && !a.is_group && ['asset', 'liability', 'equity'].includes(a.class)));
	const equity = $derived(bs.filter((a) => a.class === 'equity'));

	const empty = (): Row => ({ account_id: '', debit: '', credit: '' });
	let rows = $state<Row[]>([empty(), empty()]), loaded = '', balanceTo = $state(''), error = $state(''), info = $state(''), busy = $state(false);
	$effect(() => {
		const key = `${year}:${oq.data?.journal?.id ?? ''}`;
		if (!oq.data || loaded === key) return;
		loaded = key;
		const j = oq.data.journal;
		rows = j ? j.lines.map((l) => ({ account_id: l.account_id, debit: +l.debit ? l.debit : '', credit: +l.credit ? l.credit : '' })) : [empty(), empty()];
	});
	const posted = $derived(oq.data?.journal?.status === 'posted');
	const sum = (k: 'debit' | 'credit') => rows.reduce((s, r) => s + (toCents(r[k]) || 0), 0);
	const diff = $derived(sum('debit') - sum('credit'));
	const bad = $derived(rows.some((r) => Number.isNaN(toCents(r.debit)) || Number.isNaN(toCents(r.credit))));

	// Selisih ditaruh ke baris akun ekuitas penyeimbang pilihan pengguna.
	function balance() {
		if (!balanceTo || !diff) return;
		const rest = rows.filter((r) => r.account_id !== balanceTo && (r.account_id || r.debit || r.credit));
		const d = rest.reduce((s, r) => s + (toCents(r.debit) || 0) - (toCents(r.credit) || 0), 0);
		rows = [...rest, d > 0 ? { account_id: balanceTo, debit: '', credit: (d / 100).toFixed(2) } : { account_id: balanceTo, debit: (-d / 100).toFixed(2), credit: '' }];
	}
	async function save(post: boolean) {
		error = info = ''; busy = true;
		try {
			const lines = rows.filter((r) => r.account_id || r.debit || r.credit);
			const { id } = await api<{ id: string }>('/api/opening', { date: first?.start_date, memo: `Saldo awal ${year}`, lines }, 'PUT');
			if (post) {
				if (!(await ask(t('jr.confirmPost')))) { qc.invalidateQueries({ queryKey: ['opening'] }); return; }
				await api(`/api/journals/${id}/post`, {});
			} else info = t('common.saved');
			qc.invalidateQueries({ queryKey: ['opening'] });
			qc.invalidateQueries({ queryKey: ['journals'] });
		} catch (x) { error = errKey(x); qc.invalidateQueries({ queryKey: ['opening'] }); } finally { busy = false; }
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('op.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('op.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}
	{#if posted}<p class="mt-3 text-sm text-green-700">{t('op.posted')} <a class="underline" href="/journals/{oq.data?.journal?.id}">→</a></p>{/if}

	<label class="mt-4 block text-sm">{t('op.year')}
		<select bind:value={year} class="mt-1 block rounded border bg-white px-3 py-2">{#each firsts as p}<option value={p.fiscal_year}>{p.fiscal_year} ({p.start_date})</option>{/each}</select></label>

	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-2">{t('jr.account')}</th><th class="w-40 text-right">{t('jr.debit')}</th><th class="w-40 text-right">{t('jr.credit')}</th><th class="w-8"></th></tr></thead>
		<tbody>
			{#each rows as r, i}
				<tr class="border-t">
					<td class="py-1.5 pr-2"><select bind:value={r.account_id} disabled={posted} class="w-full rounded border px-2 py-1">
						<option value="">{t('jr.pick')}</option>
						{#each bs as a}<option value={a.id}>{a.code} {a.name}</option>{/each}</select></td>
					<td class="pr-2"><input bind:value={r.debit} disabled={posted} inputmode="decimal" placeholder="0" class="w-full rounded border px-2 py-1 text-right" oninput={() => r.debit && (r.credit = '')} /></td>
					<td class="pr-2"><input bind:value={r.credit} disabled={posted} inputmode="decimal" placeholder="0" class="w-full rounded border px-2 py-1 text-right" oninput={() => r.credit && (r.debit = '')} /></td>
					<td>{#if !posted}<button class="text-slate-400 hover:text-red-600" aria-label={t('common.delete')} onclick={() => (rows = rows.filter((_, k) => k !== i))}>×</button>{/if}</td>
				</tr>
			{/each}
		</tbody>
		<tfoot>
			<tr class="border-t font-medium">
				<td class="py-2">{#if !posted}<button class="text-sm font-normal text-orange-700 hover:underline" onclick={() => (rows = [...rows, empty()])}>+ {t('jr.addline')}</button>{/if}</td>
				<td class="text-right">{fmtCents(sum('debit'), loc)}</td><td class="text-right">{fmtCents(sum('credit'), loc)}</td><td></td></tr>
			<tr><td></td><td colspan="2" class="text-right text-sm {diff === 0 && !bad ? 'text-green-700' : 'text-red-600'}">
				{bad ? te('err.invalid_input') : diff === 0 ? t('jr.balanced') : `${t('jr.diff')}: ${fmtCents(Math.abs(diff), loc)}`}</td><td></td></tr>
		</tfoot>
	</table>

	{#if !posted && can('journal.opening', 'create')}
		<div class="mt-4 flex flex-wrap items-center gap-2 text-sm">
			<select bind:value={balanceTo} class="rounded border bg-white px-2 py-1.5">
				<option value="">{t('op.balanceTo')}</option>
				{#each equity as a}<option value={a.id}>{a.code} {a.name}</option>{/each}</select>
			<button disabled={!balanceTo || diff === 0} class="rounded border bg-white px-3 py-1.5 hover:bg-slate-100 disabled:opacity-50" onclick={balance}>{t('op.balance')}</button>
		</div>
		<div class="mt-6 flex gap-2">
			<button disabled={busy || bad || !first} class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" onclick={() => save(false)}>{t('jr.saveDraft')}</button>
			{#if can('journal.opening', 'approve')}<button disabled={busy || bad || diff !== 0 || !first} class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50" onclick={() => save(true)}>{t('jr.post')}</button>{/if}
		</div>
	{/if}
</div>
