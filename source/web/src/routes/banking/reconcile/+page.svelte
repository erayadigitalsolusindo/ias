<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';

	type Cash = { id: string; code: string; name: string; balance: string };
	type Line = { journal_id: string; date: string; number: string | null; memo: string; debit: string; credit: string; balance: string; matched: boolean };
	type Recon = {
		account_id: string;
		as_of: string;
		book_balance: string;
		statement_balance: string | null;
		difference: string | null;
		statement_id: string | null;
		note: string;
		marked_count: number;
		lines: Line[];
	};
	type Statement = { id: string; as_of: string; closing_balance: string; note: string; created_at: string };

	const qc = useQueryClient();
	const cash = createQuery(() => ({
		queryKey: ['banking-cash', co.active],
		queryFn: () => api<{ accounts: Cash[] }>('/api/banking/accounts')
	}));
	let accountId = $state('');
	let asOf = $state(todayISO());
	let applied = $state({ account: '', asOf: todayISO() });
	let statement = $state('');
	let note = $state('');
	let marked = $state<string[]>([]);
	let initKey = '';
	let busy = $state(false);
	let error = $state('');
	let saved = $state('');

	const q = createQuery(() => ({
		queryKey: ['banking-recon', co.active, applied.account, applied.asOf],
		queryFn: () => api<Recon>(`/api/banking/reconcile?account_id=${applied.account}&as_of=${applied.asOf}`),
		enabled: !!applied.account
	}));
	const history = createQuery(() => ({
		queryKey: ['banking-statements', co.active, applied.account],
		queryFn: () => api<{ statements: Statement[] }>(`/api/banking/statements?account_id=${applied.account}`),
		enabled: !!applied.account
	}));
	const loc = $derived(i18n.locale === 'en' ? 'en-US' : 'id-ID');
	// Pilih akun kas/bank pertama supaya halaman langsung terisi.
	$effect(() => {
		const first = cash.data?.accounts[0];
		if (first && !accountId) {
			accountId = first.id;
			applied = { account: first.id, asOf };
		}
	});
	$effect(() => {
		const d = q.data;
		if (!d) return;
		const key = `${d.account_id}|${d.as_of}`;
		if (key === initKey) return;
		initKey = key;
		marked = d.lines.filter((l) => l.matched).map((l) => l.journal_id);
		statement = d.statement_balance ?? '';
		note = d.note ?? '';
	});
	// Baca state kotak centang dari event, bukan menebak dari array.
	function setMark(id: string, on: boolean) {
		marked = on ? [...new Set([...marked, id])] : marked.filter((x) => x !== id);
	}

	async function save(e: Event) {
		e.preventDefault();
		error = '';
		saved = '';
		busy = true;
		try {
			await api('/api/banking/reconcile', {
				account_id: applied.account,
				as_of: applied.asOf,
				statement_balance: statement || '0',
				note,
				marked
			});
			saved = t('recon.saved');
			await qc.invalidateQueries({ queryKey: ['banking-recon'] });
			await qc.invalidateQueries({ queryKey: ['banking-statements'] });
		} catch (x) {
			error = errKey(x);
		} finally {
			busy = false;
		}
	}
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('recon.title')}</h1>
	<form
		class="mt-4 flex flex-wrap items-end gap-2 text-sm"
		onsubmit={(e) => {
			e.preventDefault();
			applied = { account: accountId, asOf };
		}}
	>
		<label>{t('recon.account')}
			<select bind:value={accountId} class="mt-1 block rounded border bg-white px-2 py-1">
				<option value="">{t('bank.choose')}</option>
				{#each cash.data?.accounts ?? [] as a (a.id)}<option value={a.id}>{a.code} — {a.name}</option>{/each}
			</select>
		</label>
		<label>{t('recon.asOf')}<input type="date" bind:value={asOf} class="mt-1 block rounded border bg-white px-2 py-1" /></label>
		<button class="rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700">{t('rpt.show')}</button>
	</form>

	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if q.data}
		<form class="mt-4" onsubmit={save}>
			<div class="grid gap-3 sm:grid-cols-3">
				<div class="rounded border bg-white p-3 text-sm">
					<p class="text-slate-500">{t('recon.book')}</p>
					<p class="text-lg font-semibold">{fmtMoney(q.data.book_balance, loc)}</p>
				</div>
				<label class="rounded border bg-white p-3 text-sm">{t('recon.statement')}
					<input bind:value={statement} inputmode="decimal" class="mt-1 block w-full rounded border px-2 py-1" />
				</label>
				<div class="rounded border bg-white p-3 text-sm">
					<p class="text-slate-500">{t('recon.diff')}</p>
					<p class="text-lg font-semibold">{fmtMoney(q.data.difference ?? '0.00', loc)}</p>
					<p class="text-xs text-slate-500">{t('recon.marked')}: {marked.length}</p>
				</div>
			</div>
			<label class="mt-3 block text-sm">{t('recon.note')}<input bind:value={note} maxlength="500" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			<table class="mt-4 w-full bg-white text-sm">
				<thead>
					<tr class="text-left text-slate-500">
						<th class="py-2 pl-2">{t('recon.match')}</th>
						<th>{t('jr.date')}</th>
						<th>{t('jr.number')}</th>
						<th>{t('jr.memo')}</th>
						<th class="text-right">{t('jr.debit')}</th>
						<th class="text-right">{t('jr.credit')}</th>
						<th class="pr-2 text-right">{t('rpt.balance')}</th>
					</tr>
				</thead>
				<tbody>
					{#each q.data.lines as l (l.journal_id)}
						<tr class="border-t">
							<td class="py-1.5 pl-2"><input type="checkbox" checked={marked.includes(l.journal_id)} onchange={(e) => setMark(l.journal_id, e.currentTarget.checked)} /></td>
							<td>{l.date}</td>
							<td class="font-mono text-xs">{l.number ?? '—'}</td>
							<td>{l.memo}</td>
							<td class="text-right">{fmtMoney(l.debit, loc)}</td>
							<td class="text-right">{fmtMoney(l.credit, loc)}</td>
							<td class="pr-2 text-right">{fmtMoney(l.balance, loc)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
			{#if q.data.lines.length === 0}<p class="mt-3 text-sm text-slate-500">{t('recon.empty')}</p>{/if}
			{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
			{#if saved}<p class="mt-3 text-sm text-green-700">{saved}</p>{/if}
			<button disabled={busy} class="mt-3 rounded bg-orange-600 px-3 py-2 text-white hover:bg-orange-700 disabled:opacity-50">{t('recon.save')}</button>
		</form>

		<h2 class="mt-8 font-medium">{t('recon.history')}</h2>
		{#if history.data && history.data.statements.length}
			<table class="mt-2 w-full bg-white text-sm">
				<thead>
					<tr class="text-left text-slate-500"><th class="py-2 pl-2">{t('recon.asOf')}</th><th class="text-right">{t('recon.statement')}</th><th>{t('recon.note')}</th></tr>
				</thead>
				<tbody>
					{#each history.data.statements as s (s.id)}
						<tr class="border-t"><td class="py-1.5 pl-2">{s.as_of}</td><td class="text-right">{fmtMoney(s.closing_balance, loc)}</td><td>{s.note}</td></tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<p class="mt-2 text-sm text-slate-500">{t('recon.noHistory')}</p>
		{/if}
	{/if}
</div>
