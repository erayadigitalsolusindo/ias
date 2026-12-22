<script lang="ts">
	// Rekonsiliasi satu akun kas/bank per tanggal: isi saldo koran, unggah CSV mutasi, tandai baris yang cocok.
	// from: muat semua baris jurnal sejak tanggal itu (tutup periode); tanpa from hanya 200 baris terakhir.
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtCents, fmtMoney, toCents } from '#lib/money.ts';
	import { endingBalance, matchStatement, parseStatement, type StatementFormat, type StatementRow } from '#lib/bankCsv.ts';

	type Line = { journal_id: string; date: string; number: string | null; memo: string; debit: string; credit: string; balance: string; matched: boolean };
	type Recon = { book_balance: string; statement_balance: string | null; note: string; lines: Line[] };
	let { account, asOf, from = '', readonly = false, onsaved }: { account: string; asOf: string; from?: string; readonly?: boolean; onsaved?: () => void } = $props();

	const qc = useQueryClient();
	const q = createQuery(() => ({
		queryKey: ['banking-recon', co.active, account, asOf, from],
		queryFn: () => api<Recon>(`/api/banking/reconcile?account_id=${account}&as_of=${asOf}&from=${from}`)
	}));
	const banks = createQuery(() => ({ queryKey: ['bank-accounts', co.active], enabled: can('banking.accounts'), queryFn: () => api<{ accounts: { account_id: string; statement_format: StatementFormat | null }[] }>('/api/bank-accounts') }));
	const fmt = $derived(banks.data?.accounts.find((b) => b.account_id === account)?.statement_format);
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');

	let statement = $state(''), note = $state(''), marked = $state<Set<string>>(new Set());
	let missing = $state<StatementRow[]>([]), info = $state(''), error = $state(''), saved = $state(''), busy = $state(false);
	let loaded = '';
	$effect(() => {
		const d = q.data, key = `${account}|${asOf}|${from}`;
		if (!d || key === loaded) return;
		loaded = key;
		marked = new Set(d.lines.filter((l) => l.matched).map((l) => l.journal_id));
		statement = d.statement_balance ?? '';
		note = d.note;
		missing = []; info = error = saved = '';
	});
	const diff = $derived(statement === '' || !q.data ? null : toCents(statement) - toCents(q.data.book_balance));

	function setMark(id: string, on: boolean) {
		const s = new Set(marked);
		if (on) s.add(id); else s.delete(id);
		marked = s;
	}

	async function upload(e: Event & { currentTarget: HTMLInputElement }) {
		const el = e.currentTarget, file = el.files?.[0];
		if (!file || !fmt || !q.data) return;
		error = info = '';
		const { rows, skipped } = parseStatement(await file.text(), fmt, asOf.slice(0, 4));
		el.value = '';
		const inRange = rows.filter((r) => r.date <= asOf && (!from || r.date >= from));
		if (!inRange.length) { error = 'recon.csvNone'; return; }
		const m = matchStatement(inRange, q.data.lines);
		marked = new Set([...marked, ...m.matched]);
		missing = m.missing;
		const end = endingBalance(inRange);
		if (end !== null && end >= 0) statement = (end / 100).toFixed(2);
		info = t('recon.csvDone').replace('{n}', String(inRange.length)).replace('{m}', String(m.matched.length)).replace('{s}', String(skipped + rows.length - inRange.length));
	}

	async function save(e: Event) {
		e.preventDefault();
		error = saved = '';
		busy = true;
		try {
			await api('/api/banking/reconcile', { account_id: account, as_of: asOf, statement_balance: statement || '0', note, marked: [...marked] });
			saved = t('recon.saved');
			await qc.invalidateQueries({ queryKey: ['banking-recon'] });
			await qc.invalidateQueries({ queryKey: ['banking-statements'] });
			onsaved?.();
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

{#if q.isError}<p class="mt-4 text-sm text-red-600" role="alert">{te(errKey(q.error))}</p>{/if}
{#if q.data}
	<form class="mt-4" onsubmit={save}>
		<fieldset disabled={readonly || busy}>
			<div class="grid gap-3 sm:grid-cols-3">
				<div class="rounded border bg-white p-3 text-sm">
					<p class="text-slate-500">{t('recon.book')}</p>
					<p class="text-lg font-semibold tabular-nums">{fmtMoney(q.data.book_balance, loc)}</p>
				</div>
				<label class="rounded border bg-white p-3 text-sm" data-nofl>{t('recon.statement')}
					<input bind:value={statement} inputmode="decimal" class="mt-1 block w-full rounded border px-2 py-1" />
				</label>
				<div class="rounded border bg-white p-3 text-sm">
					<p class="text-slate-500">{t('recon.diff')}</p>
					<p class="text-lg font-semibold tabular-nums {diff ? 'text-red-600' : diff === 0 ? 'text-green-700' : ''}">{diff === null ? '—' : fmtCents(diff, loc)}</p>
					<p class="text-xs text-slate-500">{t('recon.marked')}: {marked.size}/{q.data.lines.length}</p>
				</div>
			</div>
			{#if !readonly}
				<div class="mt-3 rounded border border-dashed bg-white p-3 text-sm">
					{#if fmt}
						<label data-nofl class="flex flex-wrap items-center gap-3"><span class="font-medium">{t('recon.csv')}</span><input type="file" accept=".csv,.txt,text/csv" onchange={upload} /></label>
						<p class="mt-1 text-xs text-slate-500">{t('recon.csvHint')}</p>
					{:else if banks.data}
						<p class="text-slate-600">{t('recon.csvNoFormat')} <a class="text-orange-700 hover:underline" href="/banking/accounts">{t('ba.title')}</a></p>
					{/if}
					{#if info}<p class="mt-2 text-green-700" role="status">{info}</p>{/if}
				</div>
			{/if}
			{#if missing.length}
				<div class="mt-3 rounded border border-amber-300 bg-amber-50 p-3 text-sm">
					<p class="font-medium">{t('recon.missing')} ({missing.length})</p>
					<div class="mt-2 max-h-48 overflow-y-auto">
						<table class="w-full" data-nofilter>
							<tbody>{#each missing as r, i (i)}<tr class="border-t border-amber-200"><td class="whitespace-nowrap py-1 pr-3">{r.date}</td><td class="pr-3">{r.desc}</td><td class="text-right tabular-nums">{fmtCents(r.amount, loc)}</td></tr>{/each}</tbody>
						</table>
					</div>
				</div>
			{/if}
			<label class="mt-4 block text-sm">{t('recon.note')}<input bind:value={note} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			{#if diff}<p class="mt-1 text-xs text-amber-700">{t('recon.noteNeeded')}</p>{/if}
			<div class="mt-4 max-h-[28rem] overflow-auto rounded border bg-white">
				<table class="w-full text-sm" data-nofilter>
					<thead class="sticky top-0 bg-slate-50">
						<tr class="text-left text-slate-500">
							<th class="px-2 py-2">{t('recon.match')}</th><th class="px-2">{t('jr.date')}</th><th class="px-2">{t('jr.number')}</th><th class="px-2">{t('jr.memo')}</th>
							<th class="px-2 text-right">{t('jr.debit')}</th><th class="px-2 text-right">{t('jr.credit')}</th><th class="px-2 text-right">{t('rpt.balance')}</th>
						</tr>
					</thead>
					<tbody>
						{#each q.data.lines as l, i (i)}
							<tr class="border-t">
								<td class="px-2 py-1.5"><input type="checkbox" aria-label="{t('recon.match')} {l.number ?? l.date}" checked={marked.has(l.journal_id)} onchange={(e) => setMark(l.journal_id, e.currentTarget.checked)} /></td>
								<td class="whitespace-nowrap px-2">{l.date}</td>
								<td class="whitespace-nowrap px-2 font-mono text-xs">{l.number ?? '—'}</td>
								<td class="px-2">{l.memo}</td>
								<td class="px-2 text-right tabular-nums">{fmtMoney(l.debit, loc)}</td>
								<td class="px-2 text-right tabular-nums">{fmtMoney(l.credit, loc)}</td>
								<td class="px-2 text-right tabular-nums">{fmtMoney(l.balance, loc)}</td>
							</tr>
						{:else}<tr><td colspan="7" class="p-3 text-slate-500">{t('recon.empty')}</td></tr>{/each}
					</tbody>
				</table>
			</div>
			{#if error}<p class="mt-3 text-sm text-red-600" role="alert">{te(error)}</p>{/if}
			{#if saved}<p class="mt-3 text-sm text-green-700" role="status">{saved}</p>{/if}
			{#if !readonly}<button disabled={statement === '' || Number.isNaN(diff)} class="mt-3 rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('recon.save')}</button>{/if}
		</fieldset>
	</form>
{/if}
