<script lang="ts">
	import { t, te, type Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';

	type Row = { line: number; values: string[]; errors: string[] };
	type Preview = { type: string; headers: string[]; rows: Row[]; total: number; valid: number; invalid: number; balanced?: boolean; debit?: string; credit?: string };
	const types = ['coa', 'opening', 'customers', 'suppliers'] as const;
	type ImportType = (typeof types)[number];

	// Panduan: nama kolom dan nilainya harus sama dengan yang diterima buildCOA/buildOpening di server.
	type Col = readonly [name: string, text: Key, required: boolean];
	const cols: readonly Col[] = [
		['code', 'imp.g.code', true], ['name', 'imp.g.name', true], ['class', 'imp.g.class', true], ['parent_code', 'imp.g.parent', false], ['is_group', 'imp.g.group', false],
		['is_cash_bank', 'imp.g.cash', false], ['noncurrent', 'imp.g.nc', false], ['pl_section', 'imp.g.pl', false]
	];
	const openingCols: readonly Col[] = [['account_code', 'imp.o.acc', true], ['debit', 'imp.o.debit', false], ['credit', 'imp.o.credit', false]];
	const sides = [
		['debit', 'coa.c.asset.t', 'coa.c.asset.e'], ['credit', 'imp.o.contra.t', 'imp.o.contra.e'], ['credit', 'coa.c.liability.t', 'coa.c.liability.e'],
		['credit', 'coa.c.equity.t', 'coa.c.equity.e'], ['debit', 'imp.o.loss.t', 'imp.o.loss.e']
	] as const;
	const classes = [
		['asset', '', 'coa.c.asset.t', 'coa.c.asset.e'], ['liability', '', 'coa.c.liability.t', 'coa.c.liability.e'], ['equity', '', 'coa.c.equity.t', 'coa.c.equity.e'],
		['revenue', 'revenue', 'cls.revenue', 'imp.g.rev'], ['revenue', 'other_revenue', 'cls.other_revenue', 'coa.f.otherHint'],
		['expense', 'cogs', 'cls.cogs', 'coa.c.cogs.e'], ['expense', 'opex', 'cls.opex', 'coa.c.expense.e'], ['expense', 'other_expense', 'cls.other_expense', 'coa.f.otherHint']
	] as const;

	let type = $state<ImportType>('coa');
	let content = $state('');
	let preview = $state<Preview | null>(null);
	let error = $state('');
	let info = $state('');
	let busy = $state(false);

	async function pick(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const f = input.files?.[0];
		if (!f) return;
		preview = null;
		content = await f.text();
		input.value = ''; // agar berkas yang sama bisa dipilih lagi setelah diperbaiki
		await check();
	}
	async function download() {
		error = '';
		try {
			const r = await api<{ filename: string; content: string }>(`/api/import/template?type=${type}`);
			const url = URL.createObjectURL(new Blob([r.content], { type: 'text/csv;charset=utf-8' }));
			const a = document.createElement('a');
			a.href = url;
			a.download = r.filename;
			a.click();
			URL.revokeObjectURL(url);
		} catch (x) {
			error = errKey(x);
		}
	}
	async function check() {
		error = info = '';
		if (!content.trim()) {
			error = 'imp.choose';
			return;
		}
		busy = true;
		try {
			preview = await api<Preview>('/api/import/preview', { type, content });
		} catch (x) {
			preview = null;
			error = errKey(x);
		} finally {
			busy = false;
		}
	}
	async function commit() {
		error = info = '';
		busy = true;
		try {
			const r = await api<{ created: number }>('/api/import/commit', { type, content });
			info = `${t('imp.created')} ${r.created}`;
			preview = null;
			content = '';
		} catch (x) {
			error = errKey(x);
		} finally {
			busy = false;
		}
	}
	function changeType() {
		preview = null;
		error = info = '';
	}
</script>

<div class="mx-auto max-w-5xl p-8">
	<h1 class="text-2xl font-semibold">{t('imp.title')}</h1>
	<p class="mt-1 text-sm text-slate-600">{t('imp.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{info}</p>{/if}

	<section class="mt-6 space-y-3 rounded border bg-white p-4">
		<label class="block text-sm">{t('imp.type')}
			<select bind:value={type} onchange={changeType} class="mt-1 w-full rounded border px-3 py-2 sm:w-80">
				{#each types as k}<option value={k}>{t(`imp.type.${k}` as 'imp.type.coa')}</option>{/each}
			</select>
		</label>
		<div class="flex flex-wrap gap-2">
			<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100" onclick={download}>{t('imp.template')}</button>
			<label class="cursor-pointer rounded border px-3 py-2 text-sm hover:bg-slate-100">
				<i class="icon-upload mr-1.5"></i>{t('imp.file')}
				<input type="file" accept=".csv,text/csv" class="hidden" onchange={pick} />
			</label>
		</div>
		<label class="block text-sm">{t('imp.paste')}
			<textarea bind:value={content} oninput={() => (preview = null)} rows="6" class="mt-1 w-full rounded border px-3 py-2 font-mono text-xs"></textarea>
		</label>
		<p class="text-xs text-slate-500">{t('imp.note')}</p>
		<div class="flex gap-2">
			<button class="rounded bg-slate-800 px-3 py-2 text-sm text-slate-50 hover:bg-slate-700 disabled:opacity-50" disabled={busy} onclick={check}>{t('imp.preview')}</button>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50" disabled={busy || !preview || preview.invalid > 0 || preview.total === 0} onclick={commit}>{t('imp.confirm')}</button>
		</div>
	</section>

	{#if preview}
		<section class="mt-6 rounded border bg-white p-4">
			<div class="flex flex-wrap gap-6 text-sm">
				<span>{t('imp.valid')}: <strong class="text-green-700">{preview.valid}</strong></span>
				<span>{t('imp.invalid')}: <strong class={preview.invalid ? 'text-red-600' : ''}>{preview.invalid}</strong></span>
				{#if preview.type === 'opening'}
					<span>{t('imp.debit')}: {fmtMoney(preview.debit ?? '0')}</span>
					<span>{t('imp.credit')}: {fmtMoney(preview.credit ?? '0')}</span>
					<span class={preview.balanced ? 'text-green-700' : 'text-red-600'}>{preview.balanced ? t('imp.balanced') : t('imp.unbalanced')}</span>
				{/if}
			</div>
			<div class="mt-3 overflow-x-auto">
				<table class="w-full text-sm">
					<thead>
						<tr class="text-left text-slate-500">
							<th class="py-2">{t('imp.line')}</th>
							{#each preview.headers as h}<th>{h}</th>{/each}
							<th>{t('imp.errors')}</th>
						</tr>
					</thead>
					<tbody>
						{#each preview.rows as r (r.line)}
							<tr class="border-t {r.errors.length ? 'bg-red-50' : ''}">
								<td class="py-1.5 font-mono text-xs">{r.line}</td>
								{#each preview.headers as _, i}<td class="pr-3 font-mono text-xs">{r.values[i] ?? ''}</td>{/each}
								<td class="text-xs text-red-600">{r.errors.map((e) => te(`err.${e}`)).join(', ')}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		</section>
	{/if}

	{#snippet basics(steps: Key[], note: Key, columns: readonly Col[])}
		<ol class="mt-3 list-decimal space-y-1 pl-5">
			{#each steps as k}<li>{t(k)}</li>{/each}
		</ol>
		<p class="mt-3 rounded border bg-slate-50 px-3 py-2">{t(note)}</p>

		<p class="mt-5 font-semibold">{t('imp.g.colTitle')}</p>
		<div class="mt-2 overflow-x-auto">
			<table class="w-full">
				<thead><tr class="text-left text-slate-500"><th class="py-2 pr-4">{t('imp.g.col')}</th><th class="pr-4"></th><th>{t('imp.g.fill')}</th></tr></thead>
				<tbody>
					{#each columns as [col, key, required]}
						<tr class="border-t align-top">
							<td class="py-2 pr-4 font-mono text-xs">{col}</td>
							<td class="py-2 pr-4 text-xs {required ? 'font-semibold text-red-600' : 'text-slate-500'}">{t(required ? 'imp.g.req' : 'imp.g.opt')}</td>
							<td class="min-w-64 whitespace-normal! py-2">{t(key)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/snippet}

	{#if type === 'coa'}
		<details open class="mt-6 rounded border bg-white p-4 text-sm" data-nofilter>
			<summary class="cursor-pointer font-semibold">{t('imp.g.title')}</summary>
			{@render basics(['imp.g.s1', 'imp.g.s2', 'imp.g.s3', 'imp.g.s4'], 'imp.g.keep', cols)}

			<p class="mt-5 font-semibold">{t('imp.g.classTitle')}</p>
			<p class="mt-1 text-slate-600">{t('imp.g.classHint')}</p>
			<div class="mt-2 overflow-x-auto">
				<table class="w-full">
					<thead><tr class="text-left text-slate-500"><th class="py-2 pr-4">{cols[2][0]}</th><th class="pr-4">{cols[7][0]}</th><th>{t('imp.g.for')}</th></tr></thead>
					<tbody>
						{#each classes as [cls, pl, title, example]}
							<tr class="border-t align-top">
								<td class="py-2 pr-4 font-mono text-xs">{cls}</td>
								<td class="py-2 pr-4 text-xs {pl ? 'font-mono' : 'italic text-slate-500'}">{pl || t('imp.g.empty')}</td>
								<td class="min-w-64 whitespace-normal! py-2"><span class="font-medium">{t(title)}</span><br /><span class="text-slate-600">{t(example)}</span></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		</details>
	{:else if type === 'opening'}
		<details open class="mt-6 rounded border bg-white p-4 text-sm" data-nofilter>
			<summary class="cursor-pointer font-semibold">{t('imp.o.title')}</summary>
			{@render basics(['imp.g.s1', 'imp.o.s2', 'imp.g.s3', 'imp.g.s4', 'imp.o.s5'], 'imp.o.keep', openingCols)}

			<p class="mt-5 font-semibold">{t('imp.o.sideTitle')}</p>
			<p class="mt-1 text-slate-600">{t('imp.o.sideHint')}</p>
			<div class="mt-2 overflow-x-auto">
				<table class="w-full">
					<thead><tr class="text-left text-slate-500"><th class="py-2 pr-4">{t('imp.o.side')}</th><th>{t('imp.g.for')}</th></tr></thead>
					<tbody>
						{#each sides as [side, title, example]}
							<tr class="border-t align-top">
								<td class="py-2 pr-4 font-mono text-xs">{side}</td>
								<td class="min-w-64 whitespace-normal! py-2"><span class="font-medium">{t(title)}</span><br /><span class="text-slate-600">{t(example)}</span></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		</details>
	{/if}
</div>
