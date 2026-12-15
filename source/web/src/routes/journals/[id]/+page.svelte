<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { coaTree } from '#lib/coaTree.ts';

	type Acct = { id: string; code: string; name: string; parent_id: string | null; is_group: boolean; active: boolean };
	type Row = { account_id: string; debit: string; credit: string; memo: string; cost_center_id: string };
	type CC = { id: string; code: string; name: string; active: boolean };
	type Tpl = { id: string; name: string; memo: string; lines: { account_id: string; side: 'debit' | 'credit'; amount: string; memo: string }[] };
	type Journal = { id: string; number: string | null; date: string; memo: string; status: string; kind: string; reverses_id: string | null; reversed_by: string | null; lines: { account_id: string; debit: string; credit: string; memo: string; cost_center_id?: string; account_code: string; account_name: string }[] };

	const qc = useQueryClient();
	const id = $derived(page.params.id!);
	const isNew = $derived(id === 'new');
	const accts = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts'), enabled: can('coa') }));
	const ccs = createQuery(() => ({ queryKey: ['cost-centers', co.active], queryFn: () => api<CC[]>('/api/cost-centers'), enabled: can('coa') }));
	const ccList = $derived((ccs.data ?? []).filter((c) => c.active));
	const jq = createQuery(() => ({ queryKey: ['journal', co.active, id], queryFn: () => api<Journal>(`/api/journals/${id}`), enabled: !isNew }));
	const tpls = createQuery(() => ({ queryKey: ['jtemplates', co.active], queryFn: () => api<{ templates: Tpl[] }>('/api/journal-templates'), enabled: isNew }));
	let tplId = $state('');
	function applyTpl() {
		const tp = tpls.data?.templates.find((x) => x.id === tplId);
		if (!tp) return;
		memo = tp.memo;
		rows = tp.lines.map((l) => ({ account_id: l.account_id, debit: l.side === 'debit' && +l.amount ? l.amount : '', credit: l.side === 'credit' && +l.amount ? l.amount : '', memo: l.memo, cost_center_id: '' }));
	}
	async function delTpl() {
		if (!tplId || !(await ask(t('jr.tpl.delete'), 'danger'))) return;
		try { await api(`/api/journal-templates/${tplId}`, undefined, 'DELETE'); tplId = ''; qc.invalidateQueries({ queryKey: ['jtemplates'] }); } catch (x) { error = errKey(x); }
	}
	async function saveTpl() {
		const name = prompt(t('jr.tpl.name'))?.trim();
		if (!name) return;
		error = ''; info = '';
		try {
			const lines = rows.filter((r) => r.account_id).map((r) => ({ account_id: r.account_id, side: toCents(r.credit) > 0 && !toCents(r.debit) ? 'credit' : 'debit', amount: toCents(r.credit) > 0 && !toCents(r.debit) ? r.credit : r.debit, memo: r.memo }));
			await api('/api/journal-templates', { name, memo, lines });
			info = t('jr.tpl.saved');
			qc.invalidateQueries({ queryKey: ['jtemplates'] });
		} catch (x) { error = errKey(x); }
	}
	$effect(() => { id; error = ''; info = ''; }); // pesan tidak terbawa antar-jurnal
	let revDate = $state(new Date().toLocaleDateString('sv'));
	const reverse = () => run(async () => {
		error = '';
		try { const r = await api<{ id: string }>(`/api/journals/${id}/reverse`, { date: revDate }); qc.invalidateQueries({ queryKey: ['journals'] }); qc.invalidateQueries({ queryKey: ['journal'] }); goto(`/journals/${r.id}`); } catch (x) { error = errKey(x); }
	});
	// Semua akun aktif berurutan pohon; akun induk (header) tampil merah dan tidak bisa dipilih.
	const coa = $derived(coaTree((accts.data?.accounts ?? []).filter((a) => a.active)));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');

	const empty = (): Row => ({ account_id: '', debit: '', credit: '', memo: '', cost_center_id: '' });
	let date = $state(new Date().toLocaleDateString('sv')), memo = $state(''), rows = $state<Row[]>([empty(), empty()]);
	let loaded = '';
	$effect(() => {
		const j = jq.data;
		if (j && loaded !== j.id) {
			loaded = j.id;
			date = j.date; memo = j.memo;
			rows = j.lines.map((l) => ({ account_id: l.account_id, debit: +l.debit ? l.debit : '', credit: +l.credit ? l.credit : '', memo: l.memo, cost_center_id: l.cost_center_id ?? '' }));
		}
	});
	$effect(() => { if (jq.data?.kind === 'opening' && jq.data.status === 'draft') goto('/opening'); }); // draf saldo awal diubah di halamannya
	const posted = $derived(jq.data?.status === 'posted');
	const sum = (k: 'debit' | 'credit') => rows.reduce((s, r) => s + (toCents(r[k]) || 0), 0);
	const bad = $derived(rows.some((r) => Number.isNaN(toCents(r.debit)) || Number.isNaN(toCents(r.credit))));
	const diff = $derived(sum('debit') - sum('credit'));
	let error = $state(''), info = $state(''), busy = $state(false);

	async function save(): Promise<string | null> {
		error = '';
		try {
			const lines = rows.filter((r) => r.account_id || r.debit || r.credit).map((r) => ({ ...r, cost_center_id: r.cost_center_id || null }));
			const body = { date, memo, lines };
			let jid = id;
			if (isNew) jid = (await api<{ id: string }>('/api/journals', body)).id;
			else await api(`/api/journals/${id}`, body, 'PUT');
			qc.invalidateQueries({ queryKey: ['journals'] });
			qc.invalidateQueries({ queryKey: ['journal'] });
			return jid;
		} catch (x) { error = errKey(x); return null; }
	}
	async function run(fn: () => Promise<void>) { busy = true; try { await fn(); } finally { busy = false; } }
	const saveDraft = () => run(async () => { const j = await save(); if (j) goto(`/journals/${j}`); });
	const post = () => run(async () => {
		if (!(await ask(t('jr.confirmPost')))) return;
		const j = jq.data?.kind === 'closing' ? id : await save(); // draf penutup dibuat server, tidak diedit
		if (!j) return;
		try {
			await api(`/api/journals/${j}/post`, {});
			qc.invalidateQueries({ queryKey: ['journals'] });
			qc.invalidateQueries({ queryKey: ['journal'] });
			goto(`/journals/${j}`);
		} catch (x) { error = errKey(x); if (isNew) goto(`/journals/${j}`); } // draf sudah tersimpan
	});
	const del = () => run(async () => {
		if (!(await ask(t('jr.confirmDelete'), 'danger'))) return;
		try { await api(`/api/journals/${id}`, undefined, 'DELETE'); qc.invalidateQueries({ queryKey: ['journals'] }); goto('/journals'); } catch (x) { error = errKey(x); }
	});
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{isNew ? t('jr.new') : `${t('jr.edit')} ${jq.data?.number ?? ''}`}
		{#if posted}<span class="ml-2 rounded bg-green-100 px-2 py-0.5 align-middle text-xs text-green-700">{t('jr.posted')}</span>{/if}</h1>
	{#if posted}<p class="mt-2 text-sm text-slate-600">{t('jr.readonly')}</p>{/if}
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}
	{#if jq.data && jq.data.kind !== 'general'}
		<p class="mt-2 text-sm text-blue-700">{te('jr.kind.' + jq.data.kind)}{#if jq.data.reverses_id} — <a class="underline" href="/journals/{jq.data.reverses_id}">{t('jr.reverses')}</a>{/if}
			{#if jq.data.kind === 'opening'} — <a class="underline" href="/opening">{t('op.title')}</a>{/if}</p>
	{/if}
	{#if isNew && tpls.data?.templates.length}
		<div class="mt-4 flex items-center gap-2 text-sm">
			<select bind:value={tplId} onchange={applyTpl} class="rounded border bg-white px-2 py-1.5">
				<option value="">{t('jr.tpl.none')}</option>
				{#each tpls.data.templates as tp}<option value={tp.id}>{tp.name}</option>{/each}
			</select>
			<span class="text-slate-500">{t('jr.tpl.use')}</span>
			{#if tplId && can('journal.entries', 'delete')}<button class="text-red-600 hover:underline" onclick={delTpl}>{t('common.delete')}</button>{/if}
		</div>
	{/if}
	{#if jq.isError}<p class="mt-3 text-sm text-red-600">{te(errKey(jq.error))}</p>{/if}

	<div class="mt-4 grid gap-3 sm:grid-cols-3">
		<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} disabled={posted} class="mt-1 w-full rounded border bg-white px-3 py-2" /></label>
		<label class="text-sm sm:col-span-2">{t('jr.memo')}<input bind:value={memo} disabled={posted} maxlength="500" class="mt-1 w-full rounded border bg-white px-3 py-2" /></label>
	</div>

	<table class="mt-4 w-full bg-white text-sm">
		<thead><tr class="text-left text-slate-500"><th class="py-2">{t('jr.account')}</th><th>{t('jr.memo')}</th>{#if ccList.length || posted}<th class="w-36">{t('cc.short')}</th>{/if}<th class="w-40 text-right">{t('jr.debit')}</th><th class="w-40 text-right">{t('jr.credit')}</th><th class="w-8"></th></tr></thead>
		<tbody>
			{#if posted}
				{#each jq.data?.lines ?? [] as l}
					<tr class="border-t"><td class="py-1.5">{l.account_code} {l.account_name}</td><td>{l.memo}</td>{#if ccList.length || posted}<td>{(ccs.data ?? []).find((c) => c.id === l.cost_center_id)?.code ?? ''}</td>{/if}
						<td class="text-right">{+l.debit ? fmtCents(toCents(l.debit), loc) : ''}</td><td class="text-right">{+l.credit ? fmtCents(toCents(l.credit), loc) : ''}</td><td></td></tr>
				{/each}
			{:else}
				{#each rows as r, i}
					<tr class="border-t">
						<td class="py-1.5 pr-2">
							<select bind:value={r.account_id} class="w-full rounded border px-2 py-1">
								<option value="">{t('jr.pick')}</option>
								{#each coa as { a, depth }}<option value={a.id} disabled={a.is_group} class={a.is_group ? 'hdr' : ''} data-depth={depth}>{a.code} {a.name}</option>{/each}
							</select></td>
						<td class="pr-2"><input bind:value={r.memo} maxlength="500" class="w-full rounded border px-2 py-1" /></td>
						{#if ccList.length}<td class="pr-2"><select bind:value={r.cost_center_id} class="w-full rounded border px-1 py-1"><option value="">-</option>{#each ccList as c}<option value={c.id}>{c.code}</option>{/each}</select></td>{/if}
						<td class="pr-2"><input bind:value={r.debit} inputmode="decimal" placeholder="0" class="w-full rounded border px-2 py-1 text-right" oninput={() => r.debit && (r.credit = '')} /></td>
						<td class="pr-2"><input bind:value={r.credit} inputmode="decimal" placeholder="0" class="w-full rounded border px-2 py-1 text-right" oninput={() => r.credit && (r.debit = '')} /></td>
						<td><button class="text-slate-400 hover:text-red-600" aria-label={t('common.delete')} onclick={() => (rows = rows.filter((_, k) => k !== i))}>×</button></td>
					</tr>
				{/each}
			{/if}
		</tbody>
		{#if !posted}
			<tfoot>
				<tr class="border-t font-medium">
					<td colspan={ccList.length ? 3 : 2} class="py-2"><button class="text-sm font-normal text-orange-700 hover:underline" onclick={() => (rows = [...rows, empty()])}>+ {t('jr.addline')}</button></td>
					<td class="text-right">{fmtCents(sum('debit'), loc)}</td><td class="text-right">{fmtCents(sum('credit'), loc)}</td><td></td>
				</tr>
				<tr><td colspan={ccList.length ? 3 : 2}></td><td colspan="2" class="text-right text-sm {diff === 0 && !bad ? 'text-green-700' : 'text-red-600'}">
					{bad ? te('err.invalid_input') : diff === 0 ? t('jr.balanced') : `${t('jr.diff')}: ${fmtCents(Math.abs(diff), loc)}`}</td><td></td></tr>
			</tfoot>
		{/if}
	</table>

	{#if posted && can('journal.entries', 'create')}
		<div class="mt-6 flex flex-wrap items-end gap-2 text-sm">
			{#if jq.data?.reversed_by}
				<a class="text-orange-700 hover:underline" href="/journals/{jq.data.reversed_by}">{t('jr.reversedBy')} →</a>
			{:else}
				<label>{t('jr.reverseDate')}<input type="date" bind:value={revDate} class="mt-1 block rounded border bg-white px-3 py-2" /></label>
				<button disabled={busy} class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={reverse}>{t('jr.reverse')}</button>
				<span class="text-slate-500">{t('jr.reverseHint')}</span>
			{/if}
			<button class="rounded border bg-white px-3 py-2 hover:bg-slate-100" onclick={saveTpl}>{t('jr.tpl.save')}</button>
		</div>
	{/if}
	{#if !posted}
		<div class="mt-6 flex gap-2">
			{#if can('journal.entries', isNew ? 'create' : 'edit')}<button disabled={busy || bad} class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" onclick={saveDraft}>{t('jr.saveDraft')}</button>{/if}
			{#if can('journal.entries', 'approve') && can('journal.entries', isNew ? 'create' : 'edit')}<button disabled={busy || bad || diff !== 0} class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50" onclick={post}>{t('jr.post')}</button>{/if}
			{#if can('journal.entries', 'create')}<button disabled={busy} class="rounded border bg-white px-3 py-2 text-sm hover:bg-slate-100" onclick={saveTpl}>{t('jr.tpl.save')}</button>{/if}
			{#if !isNew && can('journal.entries', 'delete')}<button disabled={busy} class="rounded border px-3 py-2 text-sm text-red-600 hover:bg-red-50" onclick={del}>{t('common.delete')}</button>{/if}
		</div>
	{/if}
	<a href="/journals" class="mt-6 inline-block text-sm text-slate-500 hover:underline">← {t('common.back')}</a>
</div>
