<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { todayISO } from '#lib/dates.ts';

	type Issue = { number: string; message: string };
	type Result = { kind: string; number: string; status: string; message: string; imported_at: string };
	type Check = { key: string; ok: boolean; detail: string };
	type Preflight = { period: string; ready: boolean; template: string; checks: Check[] };

	let period = $state(todayISO().slice(0, 7));
	let kind = $state('faktur');
	let issues = $state<Issue[]>([]);
	let error = $state(''), info = $state(''), csv = $state(''), pf = $state<Preflight | null>(null);
	const qc = useQueryClient();
	const results = createQuery(() => ({
		queryKey: ['coretax-results', co.active, period],
		queryFn: () => api<Result[]>(`/api/tax/coretax/results?period=${period}`)
	}));
	const label = $derived(kind === 'faktur' ? t('ct.faktur') : t('ct.bupot'));

	async function check() {
		error = ''; info = '';
		try {
			const r = await api<{ count: number; issues: Issue[] }>(`/api/tax/coretax/check?kind=${kind}&period=${period}`);
			issues = r.issues ?? [];
			info = issues.length ? '' : r.count === 0 ? t('ct.empty') : t('ct.clean');
		} catch (x) { error = errKey(x); }
	}
	async function preflight() {
		error = ''; info = ''; issues = []; pf = null;
		try { pf = await api<Preflight>(`/api/tax/coretax/preflight?period=${period}`); } catch (x) { error = errKey(x); }
	}
	const checkLabel = $derived<Record<string, string>>({
		dokumen: t('ct.chkDocs'), validasi_faktur: t('ct.chkFaktur'), validasi_bupot: t('ct.chkBupot'),
		rekap_gl: t('ct.chkGl'), setoran_pph: t('ct.chkDeposit'), hasil_ditolak: t('ct.chkRejected')
	});
	async function download() {
		error = ''; info = ''; issues = [];
		try {
			const r = await api<{ filename: string; content: string; template: string }>(`/api/tax/coretax/export?kind=${kind}&period=${period}`);
			const url = URL.createObjectURL(new Blob([r.content], { type: 'application/xml;charset=utf-8' }));
			const a = document.createElement('a');
			a.href = url;
			a.download = r.filename;
			a.click();
			URL.revokeObjectURL(url);
			info = `${r.filename} · ${r.template}`;
		} catch (x) { error = errKey(x); }
	}
	async function submitImport(e: Event) {
		e.preventDefault(); error = ''; info = ''; issues = [];
		const rows = csv.split('\n').map((l) => l.trim()).filter(Boolean).map((l) => {
			const [number, status, ...rest] = l.split(',');
			return { number: (number ?? '').trim(), status: (status ?? '').trim(), message: rest.join(',').trim() };
		});
		try {
			const r = await api<{ created: number }>('/api/tax/coretax/import', { kind, rows });
			info = t('ct.imported') + ' ' + r.created;
			csv = '';
			await qc.invalidateQueries({ queryKey: ['coretax-results'] });
		} catch (x) { error = errKey(x); }
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('ct.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('ct.hint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3">
		<label class="text-sm">{t('ct.period')}<input type="month" bind:value={period} class="ml-1 rounded border px-2 py-1" /></label>
		<label class="text-sm">{t('ct.kind')}
			<select bind:value={kind} class="ml-1 rounded border px-2 py-1">
				<option value="faktur">{t('ct.faktur')}</option>
				<option value="bupot">{t('ct.bupot')}</option>
			</select>
		</label>
		<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100" onclick={check}>{t('ct.check')}</button>
		<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100" onclick={preflight}>{t('ct.preflight')}</button>
		{#if can('sales.tax', 'view')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={download}>{t('ct.download')}</button>{/if}
	</div>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	{#if pf}
		<div class="mt-4 rounded border bg-white p-3 text-sm">
			<div class="flex items-center justify-between">
				<span class="font-medium">{t('ct.preflight')}</span>
				<span class="rounded px-2 py-0.5 text-xs {pf.ready ? 'bg-green-100 text-green-700' : 'bg-red-100 text-red-700'}">{pf.ready ? t('ct.ready') : t('ct.notReady')}</span>
			</div>
			<ul class="mt-2 space-y-1">
				{#each pf.checks as c (c.key)}
					<li><span class={c.ok ? 'text-green-700' : 'text-red-700'}>{c.ok ? '✓' : '✗'}</span> {checkLabel[c.key] ?? c.key} — <span class="text-slate-600">{c.detail}</span></li>
				{/each}
			</ul>
			<p class="mt-2 text-xs text-slate-500">{t('ct.template')} <span class="font-mono">{pf.template}</span></p>
		</div>
	{/if}
	{#if issues.length}
		<div class="mt-4 rounded border border-red-200 bg-red-50 p-3 text-sm">
			<div class="font-medium text-red-700">{t('ct.issues')} ({issues.length})</div>
			<ul class="mt-1 list-disc pl-5">
				{#each issues as i, n (n)}
					<li><span class="font-mono text-xs">{i.number || '—'}</span> — {i.message}</li>
				{/each}
			</ul>
		</div>
	{/if}

	<section class="mt-8">
		<h2 class="font-medium">{t('ct.import')}</h2>
		<p class="mt-1 text-xs text-slate-500">{t('ct.importHint')}</p>
		<form class="mt-2" onsubmit={submitImport}>
			<textarea bind:value={csv} rows="5" placeholder="NSFP,accepted,&#10;BP/2026/0001,rejected,NPWP tidak aktif"
				class="w-full rounded border px-2 py-1 font-mono text-sm"></textarea>
			{#if can('sales.tax', 'edit')}<button class="mt-2 rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('ct.importSave')}</button>{/if}
		</form>
	</section>

	<section class="mt-8">
		<h2 class="font-medium">{t('ct.results')}</h2>
		<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
			<thead><tr class="text-left text-slate-500"><th class="py-1">{t('ct.kind')}</th><th>{t('ct.number')}</th><th>{t('ct.status')}</th><th>{t('ct.message')}</th><th>{t('ct.importedAt')}</th></tr></thead>
			<tbody>
				{#each results.data ?? [] as r (r.kind + r.number)}
					<tr class="border-t"><td class="py-1">{r.kind === 'faktur' ? t('ct.faktur') : t('ct.bupot')}</td>
						<td class="font-mono text-xs">{r.number}</td>
						<td class={r.status === 'accepted' ? 'text-green-700' : 'text-red-700'}>{r.status === 'accepted' ? t('ct.accepted') : t('ct.rejected')}</td>
						<td>{r.message || '—'}</td><td class="text-xs">{r.imported_at}</td></tr>
				{:else}<tr><td colspan="5" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
			</tbody>
		</table></div>
	</section>
</div>
