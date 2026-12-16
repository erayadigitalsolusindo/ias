<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { notify } from '#lib/alerts.svelte.ts';
	import { co } from '#lib/company.svelte.ts';

	type Mod = { module: string; counts: { name: string; count: number }[]; blocked_by: string[] };
	const icons: Record<string, string> = { sales: 'receipt', purchase: 'shopping-cart', inventory: 'package', assets: 'monitor', payroll: 'id-card', equity: 'gem', journal: 'notebook-pen', items: 'boxes', partners: 'users', coa: 'list-tree' };

	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['clear', co.active], queryFn: () => api<{ modules: Mod[] }>('/api/company/clear') }));
	const me = $derived(co.list.find((c) => c.id === co.active));
	const title = (k: string) => t(`dz.${k}` as Key);
	// Penghalang berupa modul disebut namanya; sisanya punya kalimat sendiri.
	const why = (m: Mod) => {
		const mods = m.blocked_by.filter((b) => icons[b]).map(title);
		return [...(mods.length ? [`${t('dz.first')} ${mods.join(', ')}`] : []), ...m.blocked_by.filter((b) => !icons[b]).map((b) => t(`dz.by.${b}` as Key))];
	};

	let dlg = $state<HTMLDialogElement>(), sel = $state<Mod | null>(null), name = $state(''), error = $state(''), busy = $state(false);
	function open(m: Mod) { sel = m; name = error = ''; dlg?.showModal(); }
	async function clear(e: Event) {
		e.preventDefault();
		busy = true; error = '';
		try {
			const k = sel!.module;
			await api(`/api/company/clear/${k}`, { confirm_name: name });
			notify('success', `${title(k)}: ${t('dz.done')}`);
			dlg?.close();
		} catch (x) { error = errKey(x); } finally { busy = false; qc.invalidateQueries(); }
	}
</script>

{#snippet counts(m: Mod)}
	<ul class="flex flex-wrap gap-1.5">
		{#each m.counts as c}<li class="rounded-full bg-slate-100 px-2.5 py-0.5 text-xs text-slate-600"><b class="tabular-nums text-slate-800">{c.count.toLocaleString('id-ID')}</b> {t(`dz.t.${c.name}` as Key)}</li>{/each}
	</ul>
{/snippet}

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<div class="relative overflow-hidden rounded-2xl bg-gradient-to-br from-red-800 to-red-600 p-6 text-[#fff]">
		<i class="icon-triangle-alert pointer-events-none absolute -bottom-8 right-4 text-[9rem]! leading-none! opacity-10" aria-hidden="true"></i>
		<p class="flex items-center gap-2 text-xl font-bold" role="heading" aria-level="1"><i class="icon-triangle-alert"></i>{t('nav.danger')}</p>
		<p class="mt-1.5 max-w-2xl text-sm opacity-90">{t('dz.lead')}</p>
		<p class="mt-3 inline-flex items-center gap-2 rounded-lg bg-black/20 px-3 py-1.5 text-sm"><i class="icon-building-2"></i>{t('win.company')}: <b>{me?.name}</b></p>
	</div>

	{#if q.isError}<p class="text-sm text-red-600" role="alert">{te(errKey(q.error))}</p>{/if}
	{#if q.isPending}<p class="text-sm text-slate-500">{t('common.loading')}</p>{/if}

	{#if q.data}
		<div class="divide-y divide-red-500/20 overflow-hidden rounded-2xl border border-red-500/40 bg-white">
			{#each q.data.modules as m (m.module)}
				{@const reasons = why(m)}
				<div class="flex flex-col gap-3 p-4 sm:flex-row sm:items-center">
					<span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-red-600/10 text-lg text-red-600"><i class="icon-{icons[m.module]}" aria-hidden="true"></i></span>
					<div class="min-w-0 flex-1 space-y-1.5">
						<p class="font-semibold">{title(m.module)}</p>
						<p class="text-xs text-slate-500">{t(`dz.${m.module}.d` as Key)}</p>
						{#if m.counts.length}
							{@render counts(m)}
							{#each reasons as r}<p class="flex items-start gap-1.5 text-xs font-medium text-amber-600"><i class="icon-lock mt-0.5" aria-hidden="true"></i>{r}</p>{/each}
						{:else}<p class="flex items-center gap-1.5 text-xs text-green-700"><i class="icon-circle-check" aria-hidden="true"></i>{t('dz.empty')}</p>{/if}
					</div>
					<button type="button" disabled={!m.counts.length || !!reasons.length} aria-label="{t('dz.clear')}: {title(m.module)}" class="shrink-0 rounded border border-red-600 px-4 py-2 text-sm text-red-600 enabled:hover:bg-red-600 enabled:hover:text-[#fff] disabled:border-slate-300 disabled:text-slate-400" onclick={() => open(m)}><i class="icon-eraser mr-1.5"></i>{t('dz.clear')}</button>
				</div>
			{/each}
		</div>
		<p class="text-xs text-slate-500">{t('dz.foot')} <a href="/settings/company" class="text-red-600 hover:underline">{t('company.delete.title')}</a></p>
	{/if}
</div>

<dialog bind:this={dlg} aria-labelledby="dz-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border-t-4 border-red-600 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/60" onclose={() => (sel = null)}>
	{#if sel}
		<form class="space-y-4 p-5" onsubmit={clear}>
			<p id="dz-title" class="flex items-center gap-2 text-lg font-bold text-red-600"><i class="icon-triangle-alert"></i>{t('dz.clear')}: {title(sel.module)}</p>
			<p class="text-sm">{t('dz.warn')}</p>
			{@render counts(sel)}
			<label class="block text-sm" data-nofl><span>{t('company.delete.confirm')}: <b>{me?.name}</b></span><input bind:value={name} autocomplete="off" class="mt-1.5 h-10 w-full border px-3" /></label>
			{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
			<div class="flex justify-end gap-2">
				<button type="button" class="rounded border px-4 py-2 text-sm hover:bg-slate-100" onclick={() => dlg?.close()}>{t('common.cancel')}</button>
				<button disabled={busy || name.trim() !== me?.name} class="rounded bg-red-600 px-4 py-2 text-sm text-[#fff] hover:bg-red-700 disabled:opacity-50"><i class="icon-eraser mr-1.5"></i>{t('dz.confirm')}</button>
			</div>
		</form>
	{/if}
</dialog>
