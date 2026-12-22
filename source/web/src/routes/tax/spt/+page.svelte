<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';
	import { todayISO } from '#lib/dates.ts';
	import { downloadCsv, excelText, printPage } from '#lib/export.ts';
	import Letterhead from '#lib/Letterhead.svelte';

	type Line = { date: string; number: string; partner: string; npwp: string; kind: string; dpp: string; ppn: string };
	type Section = { lines: Line[]; count: number; dpp: string; ppn: string };
	type GL = { key: string; account: string; name: string; book: string; tax: string; diff: string };
	type Report = {
		period: string; out_normal: Section; out_replacement: Section; out_returns: Section; in_normal: Section; in_replacement: Section; in_b3: Section;
		output_ppn: string; input_ppn: string; payable: string; withheld: string; deposited: string; deposit_diff: string; gl: GL[];
	};

	let period = $state(todayISO().slice(0, 7));
	const q = createQuery(() => ({
		queryKey: ['tax-spt', co.active, period],
		queryFn: () => api<Report>(`/api/tax/spt?period=${period}`)
	}));
	const r = $derived(q.data);
	const cell = 'text-right font-mono';
	const section = (s: Section | undefined, title: string, note: string) => ({ s, title, note });
	const parts = $derived(
		r ? [
			section(r.out_normal, t('spt.a1'), t('spt.a1hint')),
			section(r.out_replacement, t('spt.a2'), t('spt.a2hint')),
			section(r.out_returns, t('spt.ret'), t('spt.rethint')),
			section(r.in_normal, t('spt.b1'), t('spt.b1hint')),
			section(r.in_replacement, t('spt.b2'), t('spt.b2hint')),
			section(r.in_b3, t('spt.b3'), t('spt.b3hint'))
		] : []
	);
	const glName = $derived<Record<string, string>>({ ppn_out: t('spt.glOut'), ppn_in: t('spt.glIn'), pph: t('spt.glPph') });
	function csv() {
		if (!r) return;
		const rows: string[][] = [];
		for (const p of parts) {
			for (const l of p.s?.lines ?? []) rows.push([p.title, l.date, excelText(l.number), l.partner, excelText(l.npwp), l.dpp, l.ppn, '']);
			rows.push([`${p.title} - ${t('ro.total')}`, '', '', '', '', p.s?.dpp ?? '0.00', p.s?.ppn ?? '0.00', '']);
		}
		const value = (label: string, v: string) => rows.push([label, '', '', '', '', '', '', v]);
		value(t('spt.output'), r.output_ppn);
		value(t('spt.input'), r.input_ppn);
		value(t('spt.payable'), r.payable);
		value(t('wh.withheld'), r.withheld);
		value(t('wh.deposited'), r.deposited);
		value(t('wh.diff'), r.deposit_diff);
		for (const g of r.gl) {
			const name = `${glName[g.key] ?? g.key} (${g.account} ${g.name})`;
			value(`${name} - ${t('spt.book')}`, g.book);
			value(`${name} - ${t('spt.tax')}`, g.tax);
			value(`${name} - ${t('wh.diff')}`, g.diff);
		}
		downloadCsv(`rekap-spt-${r.period}.csv`, [t('ui.part'), t('spt.date'), t('spt.number'), t('spt.partner'), 'NPWP', 'DPP', 'PPN', t('inv.value')], rows);
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<Letterhead class="mb-3 hidden border-b pb-3 print:flex" />
	<h1 class="text-2xl font-semibold">{t('spt.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('spt.hint')}</p>
	<div class="mt-4 flex flex-wrap items-end gap-3">
		<label class="text-sm">{t('spt.period')}
			<input type="month" bind:value={period} class="ml-1 rounded border px-2 py-1" />
		</label>
		<button class="rounded border px-3 py-1 text-sm print:hidden" disabled={!r} onclick={csv}>CSV</button>
		<button class="rounded border px-3 py-1 text-sm print:hidden" disabled={!r} onclick={printPage}>{t('sl.print')}</button>
	</div>
	{#if q.error}<p class="mt-3 text-sm text-red-600">{te(errKey(q.error))}</p>{/if}

	{#if r}
		<div class="mt-4 grid gap-3 sm:grid-cols-3">
			<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('spt.output')}</div><div class="font-mono">{fmtMoney(r.output_ppn)}</div></div>
			<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('spt.input')}</div><div class="font-mono">{fmtMoney(r.input_ppn)}</div></div>
			<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('spt.payable')}</div><div class="font-mono">{fmtMoney(r.payable)}</div></div>
		</div>

		{#each parts as p (p.title)}
			<section class="mt-8">
				<div class="flex items-baseline justify-between">
					<h2 class="font-medium">{p.title}</h2>
					<span class="font-mono text-sm">DPP {fmtMoney(p.s?.dpp ?? '0')} · PPN {fmtMoney(p.s?.ppn ?? '0')}</span>
				</div>
				<p class="mt-1 text-xs text-slate-500">{p.note}</p>
				<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
					<thead><tr class="text-left text-slate-500"><th class="py-1">{t('spt.date')}</th><th>{t('spt.number')}</th><th>{t('spt.partner')}</th><th>NPWP</th><th class="text-right">DPP</th><th class="text-right">PPN</th></tr></thead>
					<tbody>
						{#each p.s?.lines ?? [] as l (l.date + l.number)}
							<tr class="border-t"><td class="py-1">{l.date}</td><td class="font-mono text-xs">{l.number}</td><td>{l.partner}</td>
								<td class="font-mono text-xs">{l.npwp || '—'}</td><td class={cell}>{fmtMoney(l.dpp)}</td><td class={cell}>{fmtMoney(l.ppn)}</td></tr>
						{:else}<tr><td colspan="6" class="py-3 text-slate-500">{t('mst.none')}</td></tr>{/each}
					</tbody>
				</table></div>
			</section>
		{/each}

		<section class="mt-8">
			<h2 class="font-medium">{t('spt.pph')}</h2>
			<div class="mt-2 grid gap-3 sm:grid-cols-3">
				<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('wh.withheld')}</div><div class="font-mono">{fmtMoney(r.withheld)}</div></div>
				<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('wh.deposited')}</div><div class="font-mono">{fmtMoney(r.deposited)}</div></div>
				<div class="rounded border bg-white p-3 text-sm"><div class="text-slate-500">{t('wh.diff')}</div><div class="font-mono {r.deposit_diff !== '0.00' ? 'text-red-600' : ''}">{fmtMoney(r.deposit_diff)}</div></div>
			</div>
		</section>

		<section class="mt-8">
			<h2 class="font-medium">{t('spt.gl')}</h2>
			<p class="mt-1 text-xs text-slate-500">{t('spt.glHint')}</p>
			<div class="overflow-x-auto"><table class="mt-2 w-full bg-white text-sm [&_td]:px-2 [&_th]:px-2">
				<thead><tr class="text-left text-slate-500"><th class="py-1">{t('spt.glKey')}</th><th>{t('spt.account')}</th><th class="text-right">{t('spt.book')}</th><th class="text-right">{t('spt.tax')}</th><th class="text-right">{t('wh.diff')}</th></tr></thead>
				<tbody>
					{#each r.gl as g (g.key)}
						<tr class="border-t"><td class="py-1">{glName[g.key] ?? g.key}</td><td class="font-mono text-xs">{g.account} {g.name}</td>
							<td class={cell}>{fmtMoney(g.book)}</td><td class={cell}>{fmtMoney(g.tax)}</td>
							<td class="{cell} {g.diff !== '0.00' ? 'text-red-600' : ''}">{fmtMoney(g.diff)}</td></tr>
					{:else}<tr><td colspan="5" class="py-3 text-slate-500">{t('spt.glNone')}</td></tr>{/each}
				</tbody>
			</table></div>
		</section>
	{/if}
</div>
