<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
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
	// Bagan akun sering baru dibuat di jendela lain: selama masih kosong, periksa lagi berkala.
	const accts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts'), refetchInterval: (q) => (q.state.data?.accounts.length === 0 ? 3000 : false) }));
	const byId = $derived(new Map((accts.data?.accounts ?? []).map((a) => [a.id, a])));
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

	const total = (cls: string) => rows.reduce((s, r) => s + (byId.get(r.account_id)?.class === cls ? (toCents(r.debit) || 0) - (toCents(r.credit) || 0) : 0), 0);
	const cards = $derived([
		{ label: t('cls.asset'), icon: 'wallet', v: total('asset') },
		{ label: t('cls.liability'), icon: 'landmark', v: -total('liability') },
		{ label: t('cls.equity'), icon: 'gem', v: -total('equity') }
	]);
	const status = $derived(posted ? { text: t('op.locked'), icon: 'lock', cls: 'bg-green-100 text-green-700' } : oq.data?.journal ? { text: t('jr.draft'), icon: 'file-pen', cls: 'bg-amber-100 text-amber-800' } : { text: t('op.none'), icon: 'circle-dashed', cls: 'bg-slate-100 text-slate-600' });
	const loadErr = $derived(accts.error ?? periods.error ?? oq.error);
	const longDate = (d?: string) => (d ? new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'long' }).format(new Date(`${d}T00:00`)) : '—');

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
			const { id } = await api<{ id: string }>('/api/opening', { date: first?.start_date, memo: `${t('op.title')} ${year}`, lines }, 'PUT');
			if (post) {
				if (!(await ask(t('jr.confirmPost')))) { qc.invalidateQueries({ queryKey: ['opening'] }); return; }
				await api(`/api/journals/${id}/post`, {});
			} else info = t('common.saved');
			qc.invalidateQueries({ queryKey: ['opening'] });
			qc.invalidateQueries({ queryKey: ['journals'] });
		} catch (x) { error = errKey(x); qc.invalidateQueries({ queryKey: ['opening'] }); } finally { busy = false; }
	}
</script>

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<div>
		{#if can('company.profile')}<a href="/settings/company" class="mb-2 inline-flex items-center gap-1 text-sm text-slate-500 hover:underline"><i class="icon-chevron-left"></i>{t('nav.companyProfile')}</a>{/if}
		<div class="flex flex-wrap items-center gap-3">
			<h1 class="text-2xl font-semibold">{t('op.title')}</h1>
			{#if oq.data}<span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold {status.cls}"><i class="icon-{status.icon}"></i>{status.text}</span>{/if}
		</div>
		<p class="mt-1 text-sm text-slate-500">{t('op.hint')}</p>
	</div>
	{#if loadErr}<p class="text-sm text-red-600" role="alert">{te(errKey(loadErr))}</p>{/if}

	{#if accts.data && !accts.data.accounts.length}
		<section class="rounded border bg-white px-6 py-12 text-center">
			<span class="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-primary-100 text-2xl text-primary-900"><i class="icon-list-tree" aria-hidden="true"></i></span>
			<h2 class="mt-4 font-semibold">{t('op.noAccts')}</h2>
			<p class="mx-auto mt-1 max-w-md text-sm text-slate-500">{t('op.noAcctsHint')}</p>
			{#if can('coa.accounts')}<a href="/accounts" class="mt-5 inline-flex h-10 items-center gap-2 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700"><i class="icon-list-tree"></i>{t('op.openCoa')}</a>{/if}
		</section>
	{:else if accts.data && oq.data}
		<section class="flex flex-wrap items-center gap-x-8 gap-y-3 rounded border bg-white p-4 text-sm">
			<label class="block w-40">{t('op.year')}
				<select bind:value={year} class="block h-10 w-full rounded border bg-white px-3">{#each firsts as p}<option value={p.fiscal_year}>{p.fiscal_year}</option>{/each}</select></label>
			<div><p class="text-xs text-slate-500">{t('op.date')}</p><p class="font-semibold">{longDate(first?.start_date)}</p></div>
			<div><p class="text-xs text-slate-500">{t('company.new.currency')}</p><p class="font-semibold">IDR</p></div>
		</section>

		{#if posted}
			<div class="flex flex-wrap items-center gap-3 rounded border border-green-600 bg-white p-4 text-sm text-green-700">
				<i class="icon-lock text-lg" aria-hidden="true"></i><p class="min-w-0 flex-1">{t('op.lockedHint')}</p>
				<a class="font-semibold underline" href="/journals/{oq.data.journal?.id}">{t('op.see')}</a>
			</div>
		{/if}

		<div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
			{#each cards as c}
				<div class="rounded border bg-white p-4">
					<p class="flex items-center gap-2 text-xs text-slate-500"><i class="icon-{c.icon} text-base text-primary-900" aria-hidden="true"></i>{c.label}</p>
					<p class="mt-1.5 truncate font-bold tabular-nums" title={fmtCents(c.v, loc)}>{fmtCents(c.v, loc)}</p>
				</div>
			{/each}
			<div class="rounded border bg-white p-4">
				<p class="flex items-center gap-2 text-xs text-slate-500"><i class="icon-scale text-base text-primary-900" aria-hidden="true"></i>{t('op.diff')}</p>
				<p class="mt-1.5 truncate font-bold tabular-nums {diff === 0 && !bad ? 'text-green-700' : 'text-red-600'}" role="status">{bad ? te('err.invalid_input') : diff === 0 ? t('jr.balanced') : fmtCents(Math.abs(diff), loc)}</p>
			</div>
		</div>

		<section class="overflow-x-auto rounded border bg-white">
			<table class="w-full min-w-[42rem] text-sm">
				<thead><tr class="text-left text-slate-500"><th class="px-4 py-2.5">{t('jr.account')}</th><th class="w-28">{t('op.group')}</th><th class="w-44 px-2 text-right">{t('jr.debit')}</th><th class="w-44 px-2 text-right">{t('jr.credit')}</th><th class="w-10"></th></tr></thead>
				<tbody>
					{#each rows as r, i}
						{@const a = byId.get(r.account_id)}
						<tr class="border-t">
							<td class="px-4 py-1.5">{#if posted}{a ? `${a.code} ${a.name}` : '—'}{:else}<select bind:value={r.account_id} aria-label={t('jr.account')} class="w-full rounded border px-2 py-1">
								<option value="">{t('jr.pick')}</option>
								<AcctOptions ok={bs} /></select>{/if}</td>
							<td class="text-xs text-slate-500">{a ? t(`cls.${a.class}` as Key) : ''}</td>
							{#if posted}
								<td class="px-2 text-right tabular-nums">{r.debit ? fmtCents(toCents(r.debit), loc) : ''}</td>
								<td class="px-2 text-right tabular-nums">{r.credit ? fmtCents(toCents(r.credit), loc) : ''}</td><td></td>
							{:else}
								<td class="px-2"><input bind:value={r.debit} aria-label={t('jr.debit')} inputmode="decimal" placeholder="0" class="w-full rounded border px-2 py-1 text-right" oninput={() => r.debit && (r.credit = '')} /></td>
								<td class="px-2"><input bind:value={r.credit} aria-label={t('jr.credit')} inputmode="decimal" placeholder="0" class="w-full rounded border px-2 py-1 text-right" oninput={() => r.credit && (r.debit = '')} /></td>
								<td class="text-center"><button class="text-slate-400 hover:text-red-600" aria-label={t('common.delete')} onclick={() => (rows = rows.filter((_, k) => k !== i))}><i class="icon-trash-2"></i></button></td>
							{/if}
						</tr>
					{/each}
				</tbody>
				<tfoot>
					<tr class="border-t bg-slate-50 font-semibold">
						<td class="px-4 py-2.5" colspan="2">{#if !posted}<button class="text-sm font-normal text-orange-700 hover:underline" onclick={() => (rows = [...rows, empty()])}><i class="icon-plus mr-1"></i>{t('jr.addline')}</button>{/if}</td>
						<td class="px-2 text-right tabular-nums">{fmtCents(sum('debit'), loc)}</td><td class="px-2 text-right tabular-nums">{fmtCents(sum('credit'), loc)}</td><td></td></tr>
				</tfoot>
			</table>
		</section>

		{#if !posted && can('journal.opening', 'create')}
			{#if diff !== 0 && !bad}
				<section class="flex flex-wrap items-center gap-3 rounded border border-amber-400 bg-white p-4 text-sm">
					<div class="min-w-56 flex-1"><p class="font-semibold text-amber-600">{t('op.balTitle')}</p><p class="text-xs text-slate-600">{t('op.balHint')}</p></div>
					<select bind:value={balanceTo} aria-label={t('op.balanceTo')} class="h-9 w-64 rounded border bg-white px-2">
						<option value="">{t('op.balanceTo')}</option>
						<AcctOptions ok={equity} /></select>
					<button disabled={!balanceTo} class="h-9 rounded border bg-white px-3 hover:bg-slate-100 disabled:opacity-50" onclick={balance}>{t('op.balance')}</button>
				</section>
			{/if}
			{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
			{#if info}<p class="text-sm text-green-700" role="status">{info}</p>{/if}
			<div class="flex justify-end gap-2">
				<button disabled={busy || bad || !first} class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100 disabled:opacity-50" onclick={() => save(false)}>{t('jr.saveDraft')}</button>
				{#if can('journal.entries', 'approve')}<button disabled={busy || bad || diff !== 0 || !first} class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50" onclick={() => save(true)}>{t('jr.post')}</button>{/if}
			</div>
		{/if}
	{:else if !loadErr}<p class="text-sm text-slate-500">{t('common.loading')}</p>{/if}
</div>
