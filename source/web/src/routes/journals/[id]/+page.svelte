<script lang="ts">
	import AcctOptions from '#lib/AcctOptions.svelte';
	import { tick } from 'svelte';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { ask, notify } from '#lib/alerts.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { fmtCents, toCents } from '#lib/money.ts';
	import { coaTree } from '#lib/coaTree.ts';
	import { leavesCell } from '#lib/grid.ts';
	import { shownText } from '#lib/numfmt.ts';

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
	// Akun yang bisa dijurnal, berurutan pohon (akun induk tidak termasuk).
	const ledger = $derived(coaTree((accts.data?.accounts ?? []).filter((a) => a.active)).map((x) => x.a).filter((a) => !a.is_group));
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
	// Tampilan terposting: kolom yang seluruhnya kosong tidak ditampilkan.
	const lines = $derived(jq.data?.lines ?? []), hasMemo = $derived(lines.some((l) => l.memo)), hasCC = $derived(lines.some((l) => l.cost_center_id));
	const sum = (k: 'debit' | 'credit') => rows.reduce((s, r) => s + (toCents(r[k]) || 0), 0);
	const bad = $derived(rows.some((r) => Number.isNaN(toCents(r.debit)) || Number.isNaN(toCents(r.credit))));
	const diff = $derived(sum('debit') - sum('credit'));
	let error = $state(''), info = $state(''), busy = $state(false);

	// ---- Tabel: navigasi sel, cari akun (F1), bersihkan ----
	let grid = $state<HTMLElement>(), dlg = $state<HTMLDialogElement>(), hits = $state<HTMLUListElement>();
	let term = $state(''), hi = $state(0), at = -1; // at = baris yang sedang diisi saat F1 ditekan
	const found = $derived.by(() => {
		const words = term.toLowerCase().split(/\s+/).filter(Boolean);
		return ledger.filter((a) => words.every((w) => `${a.code} ${a.name}`.toLowerCase().includes(w)));
	});
	const cells = (row?: number) => [...(grid?.querySelectorAll<HTMLInputElement | HTMLSelectElement>(row === undefined ? '[data-cell]' : `tr:nth-child(${row + 1}) [data-cell]`) ?? [])];
	function focusCell(el?: HTMLInputElement | HTMLSelectElement) {
		el?.focus();
		if (el instanceof HTMLInputElement) el.select();
	}
	async function addRow() {
		rows.push(empty());
		await tick();
		focusCell(cells(rows.length - 1)[0]);
	}
	// Fokus pindah ke kolom yang sama di baris pengganti; tabel tidak pernah kosong total.
	async function delRow(i: number, col = 0) {
		rows.splice(i, 1);
		if (!rows.length) rows.push(empty());
		await tick();
		focusCell(cells(Math.min(i, rows.length - 1))[col]);
	}
	function cellKeys(e: KeyboardEvent) {
		const el = e.target as HTMLInputElement | HTMLSelectElement;
		if (e.ctrlKey && e.key === 'Delete' && el.hasAttribute('data-cell')) {
			e.preventDefault();
			const i = [...grid!.children].indexOf(el.closest('tr')!);
			delRow(i, cells(i).indexOf(el));
			return;
		}
		if (!el.hasAttribute('data-cell') || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey || e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { // kolom sama, baris atas/bawah
			e.preventDefault();
			const tr = el.closest('tr')!, i = [...grid!.children].indexOf(tr);
			focusCell(cells(i + (e.key === 'ArrowDown' ? 1 : -1))[cells(i).indexOf(el)]);
			return;
		}
		const dir = e.key === 'Enter' || e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
		if (!dir || (e.key !== 'Enter' && el instanceof HTMLInputElement && !leavesCell(dir, el.selectionStart ?? 0, el.selectionEnd ?? 0, shownText(el).length))) return;
		e.preventDefault();
		const all = cells(), next = all[all.indexOf(el) + dir];
		if (next) focusCell(next);
		else if (e.key === 'Enter') addRow();
	}
	function openFind() {
		if (posted || document.querySelector('dialog[open]')) return;
		const tr = document.activeElement?.closest('tr');
		at = tr && grid?.contains(tr) ? [...grid.children].indexOf(tr) : -1;
		term = ''; hi = 0;
		dlg?.showModal();
	}
	function findKeys(e: KeyboardEvent) {
		if (e.key === 'Enter') { e.preventDefault(); if (found[hi]) insert(found[hi]); return; }
		if ((e.key !== 'ArrowDown' && e.key !== 'ArrowUp') || !found.length) return;
		e.preventDefault();
		hi = (hi + (e.key === 'ArrowDown' ? 1 : -1) + found.length) % found.length;
		tick().then(() => hits?.querySelector('[aria-selected=true]')?.scrollIntoView({ block: 'nearest' }));
	}
	// Isi baris aktif bila akunnya kosong, kalau tidak baris kosong pertama, kalau tidak tambah baris baru.
	async function insert(a: Acct) {
		let i = rows[at] && !rows[at].account_id ? at : rows.findIndex((r) => !r.account_id && !r.debit && !r.credit && !r.memo);
		if (i < 0) i = rows.push(empty()) - 1;
		rows[i].account_id = a.id;
		dlg?.close();
		await tick();
		focusCell(cells(i)[1]);
	}
	async function clearRows() {
		const old = rows, from = id;
		rows = [empty(), empty()];
		notify('info', t('jr.cleared'), { label: t('jr.undo'), run: () => { if (id === from) rows = old; } }, 8000);
		await tick();
		focusCell(cells()[0]);
	}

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

<svelte:window onkeydown={(e) => { if (e.key === 'F1' && !posted) { e.preventDefault(); openFind(); } }} />

{#snippet key(k: string)}<kbd class="rounded border border-slate-300 bg-slate-50 px-1.5 py-0.5 font-mono text-[11px] text-slate-600">{k}</kbd>{/snippet}

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<div class="flex flex-wrap items-center gap-3">
		<a href="/journals" title={t('common.back')} aria-label={t('common.back')} class="flex size-9 items-center justify-center rounded-lg border border-slate-300 bg-white text-slate-600 hover:bg-slate-100"><i class="icon-chevron-left"></i></a>
		<h1 class="text-2xl font-semibold">{isNew ? t('jr.new') : `${t('jr.edit')} ${jq.data?.number ?? ''}`}</h1>
		{#if !isNew && jq.data}<span class="rounded px-2 py-0.5 text-xs {posted ? 'bg-green-100 text-green-700' : 'bg-slate-100 text-slate-600'}">{t(posted ? 'jr.posted' : 'jr.draft')}</span>{/if}
		{#if isNew && tpls.data?.templates.length}
			<div class="ml-auto flex items-center gap-2 text-sm">
				{#if tplId && can('journal.entries', 'delete')}<button class="text-red-600 hover:underline" onclick={delTpl}>{t('common.delete')}</button>{/if}
				<label>{t('jr.tpl.use')}<select bind:value={tplId} onchange={applyTpl} class="h-9 w-56 border px-3">
					<option value="">{t('jr.tpl.none')}</option>
					{#each tpls.data.templates as tp}<option value={tp.id}>{tp.name}</option>{/each}
				</select></label>
			</div>
		{/if}
	</div>
	{#if posted}<p class="text-sm text-slate-600">{t('jr.readonly')}</p>{/if}
	{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
	{#if info}<p class="text-sm text-green-700">{info}</p>{/if}
	{#if jq.data && jq.data.kind !== 'general'}
		<p class="text-sm text-blue-700">{te('jr.kind.' + jq.data.kind)}{#if jq.data.reverses_id} — <a class="underline" href="/journals/{jq.data.reverses_id}">{t('jr.reverses')}</a>{/if}
			{#if jq.data.kind === 'opening'} — <a class="underline" href="/opening">{t('op.title')}</a>{/if}</p>
	{/if}
	{#if jq.isError}<p class="text-sm text-red-600">{te(errKey(jq.error))}</p>{/if}

	<div class="grid gap-4 rounded border bg-white p-4 sm:grid-cols-[12rem_1fr]">
		<label class="text-sm">{t('jr.date')}<input type="date" bind:value={date} disabled={posted} class="h-10 w-full border px-3" /></label>
		<label class="text-sm">{t('jr.memo')}<input bind:value={memo} disabled={posted} maxlength="500" class="h-10 w-full border px-3" /></label>
	</div>

	<div class="rounded border bg-white">
		<div class="flex flex-wrap items-center gap-2 border-b border-slate-200 px-4 py-2.5 text-sm">
			<span class="mr-auto font-semibold capitalize">{t('jr.lines')}</span>
			{#if !posted}
				<button class="h-8 rounded border border-slate-300 px-3 hover:bg-slate-50" onclick={addRow}><i class="icon-plus mr-1.5"></i>{t('jr.addline')}</button>
				<button class="h-8 rounded border border-slate-300 px-3 text-red-600 hover:bg-red-50" onclick={clearRows}><i class="icon-eraser mr-1.5"></i>{t('jr.clear')}</button>
			{/if}
		</div>
		<div class="overflow-x-auto">
			{#if posted}
			<table class="w-full text-sm">
				<thead><tr class="text-left"><th class="w-10 text-center">#</th><th class="w-24">{t('mst.code')}</th><th>{t('jr.account')}</th>{#if hasMemo}<th>{t('jr.memo')}</th>{/if}{#if hasCC}<th class="w-32">{t('cc.short')}</th>{/if}<th class="w-44 text-right">{t('jr.debit')}</th><th class="w-44 text-right">{t('jr.credit')}</th></tr></thead>
				<tbody>
					{#each lines as l, i}
						<tr>
							<td class="text-center text-slate-400">{i + 1}</td>
							<td class="font-mono text-xs text-slate-600">{l.account_code}</td>
							<td class={+l.credit ? 'pl-8' : ''}>{l.account_name}</td>
							{#if hasMemo}<td class="text-slate-600">{l.memo}</td>{/if}
							{#if hasCC}<td class="text-slate-600">{(ccs.data ?? []).find((c) => c.id === l.cost_center_id)?.code ?? ''}</td>{/if}
							<td class="text-right tabular-nums">{+l.debit ? fmtCents(toCents(l.debit), loc) : ''}</td>
							<td class="text-right tabular-nums">{+l.credit ? fmtCents(toCents(l.credit), loc) : ''}</td>
						</tr>
					{/each}
				</tbody>
				<tfoot><tr><td colspan={3 + +hasMemo + +hasCC} class="text-right">{t('jr.total')}</td><td class="text-right tabular-nums">{fmtCents(sum('debit'), loc)}</td><td class="text-right tabular-nums">{fmtCents(sum('credit'), loc)}</td></tr></tfoot>
			</table>
			{:else}
			<table class="w-full min-w-[46rem] text-sm">
				<thead><tr class="text-left"><th class="w-10 text-center">#</th><th class="w-[32%]">{t('jr.account')}</th><th>{t('jr.memo')}</th>{#if ccList.length}<th class="w-32">{t('cc.short')}</th>{/if}<th class="w-40 text-right">{t('jr.debit')}</th><th class="w-40 text-right">{t('jr.credit')}</th><th class="w-10"></th></tr></thead>
					<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
					<tbody bind:this={grid} class="[&_td]:px-1" onkeydown={cellKeys}>
						{#each rows as r, i}
							<tr>
								<td class="text-center text-slate-400">{i + 1}</td>
								<td><select data-cell bind:value={r.account_id} aria-label="{t('jr.account')} {i + 1}" onchange={() => focusCell(cells(i)[1])} class="h-8 w-full border px-2">
									<option value="">{t('jr.pick')}</option>
									<AcctOptions ok={ledger} />
								</select></td>
								<td><input data-cell bind:value={r.memo} aria-label="{t('jr.memo')} {i + 1}" maxlength="500" class="h-8 w-full border px-2" /></td>
								{#if ccList.length}<td><select data-cell bind:value={r.cost_center_id} aria-label="{t('cc.short')} {i + 1}" class="h-8 w-full border px-2"><option value="">{t('bank.choose')}</option>{#each ccList as c}<option value={c.id}>{c.code}</option>{/each}</select></td>{/if}
								<td><input data-cell bind:value={r.debit} aria-label="{t('jr.debit')} {i + 1}" inputmode="decimal" placeholder="0" class="h-8 w-full border px-2 text-right" oninput={() => r.debit && (r.credit = '')} /></td>
								<td><input data-cell bind:value={r.credit} aria-label="{t('jr.credit')} {i + 1}" inputmode="decimal" placeholder="0" class="h-8 w-full border px-2 text-right" oninput={() => r.credit && (r.debit = '')} /></td>
								<td class="text-center"><button class="size-7 rounded text-slate-400 hover:bg-red-50 hover:text-red-600" title="{t('jr.k5')} (Ctrl+Del)" aria-label="{t('jr.k5')} {i + 1}" onclick={() => delRow(i)}><i class="icon-trash-2"></i></button></td>
							</tr>
						{/each}
					</tbody>
			</table>
			{/if}
		</div>
		{#if !posted}<p class="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-slate-200 px-4 py-2 text-xs text-slate-500"><span>{@render key('←')} {@render key('→')} {@render key('↑')} {@render key('↓')} {t('jr.k3')}</span><span>{@render key('Enter')} {t('jr.k4')}</span><span>{@render key('F1')} {t('jr.find')}</span><span>{@render key('Ctrl')} + {@render key('Del')} {t('jr.k5')}</span></p>{/if}
	</div>

	{#if posted && can('journal.entries', 'create')}
		<div class="flex flex-wrap items-center gap-2 rounded border bg-white p-4 text-sm">
			{#if jq.data?.reversed_by}
				<a class="text-orange-700 hover:underline" href="/journals/{jq.data.reversed_by}">{t('jr.reversedBy')} →</a>
			{:else}
				<label>{t('jr.reverseDate')}<input type="date" bind:value={revDate} class="h-9 border px-3" /></label>
				<button disabled={busy} class="h-9 rounded border border-slate-300 px-3 hover:bg-slate-100" onclick={reverse}>{t('jr.reverse')}</button>
				<span class="text-slate-500">{t('jr.reverseHint')}</span>
			{/if}
			<button class="h-9 rounded border border-slate-300 px-3 hover:bg-slate-100" onclick={saveTpl}>{t('jr.tpl.save')}</button>
		</div>
	{/if}
	{#if !posted}
		<!-- Total dan aksi selalu terlihat walau barisnya banyak. -->
		<div class="sticky bottom-3 z-10 flex flex-wrap items-center gap-x-6 gap-y-3 rounded border bg-white px-4 py-3 text-sm">
			<div><div class="text-xs text-slate-500">{t('jr.sumDebit')}</div><div class="font-semibold tabular-nums">{fmtCents(sum('debit'), loc)}</div></div>
			<div><div class="text-xs text-slate-500">{t('jr.sumCredit')}</div><div class="font-semibold tabular-nums">{fmtCents(sum('credit'), loc)}</div></div>
			<span role="status" class="rounded px-2 py-1 text-xs {diff === 0 && !bad ? 'bg-green-100 text-green-700' : 'bg-red-50 text-red-600'}">{bad ? te('err.invalid_input') : diff === 0 ? t('jr.balanced') : `${t('jr.diff')}: ${fmtCents(Math.abs(diff), loc)}`}</span>
			<div class="ml-auto flex flex-wrap gap-2">
				{#if !isNew && can('journal.entries', 'delete')}<button disabled={busy} class="h-9 rounded border border-slate-300 px-3 text-red-600 hover:bg-red-50" onclick={del}>{t('common.delete')}</button>{/if}
				{#if can('journal.entries', 'create')}<button disabled={busy} class="h-9 rounded border border-slate-300 px-3 hover:bg-slate-100" onclick={saveTpl}>{t('jr.tpl.save')}</button>{/if}
				{#if can('journal.entries', isNew ? 'create' : 'edit')}<button disabled={busy || bad} class="h-9 rounded border border-slate-300 px-3 hover:bg-slate-100" onclick={saveDraft}>{t('jr.saveDraft')}</button>{/if}
				{#if can('journal.entries', 'approve') && can('journal.entries', isNew ? 'create' : 'edit')}<button disabled={busy || bad || diff !== 0} class="h-9 rounded bg-orange-600 px-4 text-white hover:bg-orange-700 disabled:opacity-50" onclick={post}>{t('jr.post')}</button>{/if}
			</div>
		</div>
	{/if}
</div>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dlg} aria-label={t('jr.find')} class="mx-auto mt-[12vh] w-[min(92vw,34rem)] rounded-xl border border-slate-200 bg-white p-0 text-sm text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclick={(e) => { if (e.target === dlg) dlg?.close(); }}>
	<div class="relative border-b border-slate-200 p-2">
		<i class="icon-search pointer-events-none absolute left-5 top-1/2 -translate-y-1/2 text-slate-400"></i>
		<!-- svelte-ignore a11y_autofocus -->
		<input autofocus bind:value={term} oninput={() => (hi = 0)} onkeydown={findKeys} data-nofl placeholder={t('jr.findHint')} aria-label={t('jr.findHint')} role="combobox" aria-expanded="true" aria-controls="acct-hits" aria-activedescendant={found[hi] ? `acct-${found[hi].id}` : undefined} autocomplete="off" class="h-10 w-full border pl-9 pr-3" />
	</div>
	<ul bind:this={hits} id="acct-hits" role="listbox" aria-label={t('jr.account')} class="h-80 overflow-y-auto p-1">
		{#each found as a, n (a.id)}
			<li id="acct-{a.id}" role="option" aria-selected={n === hi} class="!mb-0 flex cursor-pointer gap-2 rounded px-2 py-0.5 {n === hi ? 'bg-primary-100 text-primary-900' : 'hover:bg-slate-50'}" onclick={() => insert(a)}><span class="w-14 shrink-0 font-mono text-xs leading-5 text-slate-500">{a.code}</span>{a.name}</li>
		{:else}<li class="px-3 py-6 text-center text-slate-500">{t('sel.none')}</li>{/each}
	</ul>
	<p class="flex gap-4 border-t border-slate-200 px-3 py-2 text-xs text-slate-500"><span>{@render key('↑')} {@render key('↓')} {t('jr.k1')}</span><span>{@render key('Enter')} {t('jr.k2')}</span><span>{@render key('Esc')} {t('win.close')}</span></p>
</dialog>
