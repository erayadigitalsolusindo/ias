<script lang="ts">
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { fmtMoney } from '#lib/money.ts';

	type Row = { line: number; values: string[]; errors: string[] };
	type Preview = { type: string; headers: string[]; rows: Row[]; total: number; valid: number; invalid: number; balanced?: boolean; debit?: string; credit?: string };
	const types = ['coa', 'opening', 'customers', 'suppliers'] as const;
	type ImportType = (typeof types)[number];

	let type = $state<ImportType>('coa');
	let content = $state('');
	let preview = $state<Preview | null>(null);
	let error = $state('');
	let info = $state('');
	let busy = $state(false);

	async function pick(e: Event) {
		const f = (e.currentTarget as HTMLInputElement).files?.[0];
		if (f) content = await f.text();
		preview = null;
		error = info = '';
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
				{t('imp.file')}
				<input type="file" accept=".csv,text/csv" class="hidden" onchange={pick} />
			</label>
		</div>
		<label class="block text-sm">{t('imp.paste')}
			<textarea bind:value={content} oninput={() => (preview = null)} rows="6" class="mt-1 w-full rounded border px-3 py-2 font-mono text-xs"></textarea>
		</label>
		<p class="text-xs text-slate-500">{t('imp.note')}</p>
		<div class="flex gap-2">
			<button class="rounded bg-slate-800 px-3 py-2 text-sm text-white hover:bg-slate-700 disabled:opacity-50" disabled={busy} onclick={check}>{t('imp.preview')}</button>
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
</div>
