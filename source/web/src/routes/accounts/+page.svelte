<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type Acct = { id: string; code: string; name: string; class: string; parent_id: string | null; is_group: boolean; is_cash_bank: boolean; currency: string; active: boolean; normal_balance: string; in_use: boolean; pl_section: string | null; must_have: boolean; locked: boolean };
	const classes = ['asset', 'liability', 'equity', 'revenue', 'expense'];
	const sections: Record<string, string[]> = { revenue: ['revenue', 'other_revenue'], expense: ['cogs', 'opex', 'other_expense'] };

	const qc = useQueryClient();
	const q = createQuery(() => ({ queryKey: ['accounts', co.active], queryFn: () => api<{ accounts: Acct[] }>('/api/accounts') }));
	const list = $derived(q.data?.accounts ?? []);
	const kids = (id: string | null) => list.filter((a) => a.parent_id === id);
	const groups = $derived(list.filter((a) => a.is_group));

	// form: id kosong = tambah
	let form = $state<{ id: string; code: string; name: string; class: string; parent_id: string; is_group: boolean; is_cash_bank: boolean; currency: string; active: boolean; pl_section: string } | null>(null);
	let error = $state(''), info = $state('');
	const editing = $derived(form?.id ? list.find((a) => a.id === form!.id) : undefined);

	const blank = (parent?: Acct) => ({ id: '', code: '', name: '', class: parent?.class ?? 'asset', parent_id: parent?.id ?? '', is_group: false, is_cash_bank: false, currency: 'IDR', active: true, pl_section: parent?.pl_section ?? '' });
	const edit = (a: Acct) => (form = { id: a.id, code: a.code, name: a.name, class: a.class, parent_id: a.parent_id ?? '', is_group: a.is_group, is_cash_bank: a.is_cash_bank, currency: a.currency || 'IDR', active: a.active, pl_section: a.pl_section ?? '' });

	async function run(fn: () => Promise<unknown>, msg = '') {
		error = info = '';
		try { await fn(); info = msg; qc.invalidateQueries({ queryKey: ['accounts'] }); qc.invalidateQueries({ queryKey: ['company'] }); } catch (x) { error = errKey(x); }
	}
	const save = () => run(async () => {
		const f = form!;
		const body = { code: f.code, name: f.name, class: f.class, parent_id: f.parent_id || null, is_group: f.is_group, is_cash_bank: f.is_cash_bank, currency: f.is_cash_bank ? f.currency : 'IDR', active: f.active, pl_section: f.pl_section };
		if (f.id) await api(`/api/accounts/${f.id}`, body, 'PUT'); else await api('/api/accounts', body);
		form = null;
	}, 'common.saved');
	const remove = (a: Acct) => confirm(t('coa.confirmDelete')) && run(() => api(`/api/accounts/${a.id}`, undefined, 'DELETE'));
	const template = (key: string) => run(() => api('/api/accounts/template', { template: key }));
	const parentOptions = $derived(groups.filter((g) => g.class === form?.class && g.id !== form?.id));
</script>

{#snippet node(a: Acct, depth: number)}
	<tr class="border-t {a.active ? '' : 'text-slate-400'}">
		<td class="py-1.5" style="padding-left: {depth * 1.25}rem"><span class="font-mono text-xs">{a.code}</span> <span class={a.is_group ? 'font-semibold' : ''}>{a.name}</span>
			{#if a.is_cash_bank}<span class="ml-1 rounded bg-sky-100 px-1 text-xs text-sky-700">{t('coa.cashbank')}</span>{/if}
			{#if a.must_have}<span class="ml-1 rounded bg-amber-100 px-1 text-xs text-amber-700">{t('coa.mustHave')}</span>{/if}
			{#if a.locked}<span class="ml-1 rounded bg-slate-200 px-1 text-xs text-slate-600">{t('coa.locked')}</span>{/if}
			{#if !a.active}<span class="ml-1 text-xs">({t('coa.inactive')})</span>{/if}</td>
		<td class="text-sm">{te(`cls.${a.class}`)}{#if a.pl_section && a.pl_section !== a.class} <span class="text-xs text-slate-500">· {te(`cls.${a.pl_section}`)}</span>{/if}</td>
		<td class="text-sm">{a.normal_balance === 'debit' ? t('coa.debit') : t('coa.credit')}</td>
		<td class="space-x-2 whitespace-nowrap text-right text-sm">
			{#if a.is_group && can('coa', 'create')}<button class="text-orange-700 hover:underline" onclick={() => (form = blank(a))}>{t('common.add')}</button>{/if}
			{#if can('coa', 'edit') && !a.locked}<button class="hover:underline" onclick={() => edit(a)}>{t('common.edit')}</button>{/if}
			{#if can('coa', 'delete') && !a.locked && !a.must_have}<button class="text-red-600 hover:underline" onclick={() => remove(a)}>{t('common.delete')}</button>{/if}
		</td>
	</tr>
	{#each kids(a.id) as c (c.id)}{@render node(c, depth + 1)}{/each}
{/snippet}

<div class="mx-auto max-w-5xl p-8">
	<div class="flex items-center justify-between">
		<h1 class="text-2xl font-semibold">{t('coa.title')}</h1>
		{#if can('coa', 'create')}<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={() => (form = blank())}>{t('coa.add')}</button>{/if}
	</div>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="mt-3 text-sm text-green-700">{te(info)}</p>{/if}

	{#if q.isError}<p class="mt-4 text-red-600">{te(errKey(q.error))}</p>{/if}
	{#if q.data && !list.length && can('coa', 'create')}
		<section class="mt-6 rounded border bg-white p-4">
			<h2 class="font-medium">{t('coa.template.title')}</h2>
			<p class="mt-1 text-sm text-slate-600">{t('coa.template.hint')}</p>
			<div class="mt-3 flex gap-2">
				{#each ['jasa', 'dagang'] as k}<button class="rounded border px-3 py-2 text-sm hover:bg-slate-100" onclick={() => template(k)}>{t(`coa.template.${k}` as 'coa.template.jasa')}</button>{/each}
			</div>
		</section>
	{/if}

	{#if form}
		<form class="mt-6 grid gap-3 rounded border bg-white p-4 sm:grid-cols-2" onsubmit={(e) => { e.preventDefault(); save(); }}>
			<h2 class="font-medium sm:col-span-2">{form.id ? t('coa.edit') : t('coa.add')}</h2>
			<label class="text-sm">{t('coa.code')}<input required maxlength="20" bind:value={form.code} disabled={editing?.in_use || editing?.must_have} class="mt-1 w-full rounded border px-3 py-2" /></label>
			<label class="text-sm">{t('coa.name')}<input required maxlength="150" bind:value={form.name} class="mt-1 w-full rounded border px-3 py-2" /></label>
			<label class="text-sm">{t('coa.class')}
				<select bind:value={form.class} disabled={!!form.id} class="mt-1 w-full rounded border px-3 py-2" onchange={() => (form!.parent_id = form!.pl_section = '')}>
					{#each classes as c}<option value={c}>{te(`cls.${c}`)}</option>{/each}
				</select></label>
			{#if sections[form.class]}
				<label class="text-sm">{t('coa.section')}
					<select bind:value={form.pl_section} disabled={!!form.id} class="mt-1 w-full rounded border px-3 py-2">
						<option value="">{t('coa.sectionAuto')}</option>
						{#each sections[form.class] as s}<option value={s}>{te(`cls.${s}`)}</option>{/each}
					</select></label>
			{/if}
			<label class="text-sm">{t('coa.parent')}
				<select bind:value={form.parent_id} class="mt-1 w-full rounded border px-3 py-2">
					<option value="">{t('coa.root')}</option>
					{#each parentOptions as g}<option value={g.id}>{g.code} {g.name}</option>{/each}
				</select></label>
			<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.is_group} disabled={editing?.in_use || editing?.must_have} />{t('coa.group')}</label>
			<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.is_cash_bank} disabled={form.is_group || form.class !== 'asset' || editing?.must_have} />{t('coa.cashbank')}</label>
			{#if form.is_cash_bank && form.class === 'asset'}
				<label class="text-sm">{t('coa.currency')}<input bind:value={form.currency} maxlength="3" placeholder="IDR" class="mt-1 w-full rounded border px-3 py-2 font-mono uppercase" /></label>
			{/if}
			{#if form.id}<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.active} disabled={editing?.must_have} />{t('coa.active')}</label>{/if}
			<div class="flex gap-2 sm:col-span-2">
				<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('common.save')}</button>
				<button type="button" class="rounded border px-3 py-2 text-sm" onclick={() => (form = null)}>{t('common.cancel')}</button>
			</div>
		</form>
	{/if}

	{#if list.length}
		<table class="mt-6 w-full bg-white text-sm">
			<thead><tr class="text-left text-slate-500"><th class="py-2">{t('coa.name')}</th><th>{t('coa.class')}</th><th>{t('coa.normal')}</th><th></th></tr></thead>
			<tbody>{#each kids(null) as a (a.id)}{@render node(a, 0)}{/each}</tbody>
		</table>
	{/if}
</div>
