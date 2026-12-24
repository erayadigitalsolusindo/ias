<script lang="ts">
	import type { Snippet } from 'svelte';
	import { i18n, t, te } from '#lib/i18n/index.svelte.ts';
	import { TYPES, endpointsFor, withoutHr, bodyFields, bodyOwner, bodySample, fieldText, isRequired, keyOf, queryRequired, responseSample, typeName, uriSample, type Auth, type Endpoint, type Field } from '#lib/apidocs.ts';
	import { isHr, loadSso } from '#lib/auth.svelte.ts';
	import { AUTH_ERRORS, DESC, GROUPS, GUIDE, PATH_PARAMS, type Text } from '#lib/apidocs.text.ts';
	import { plainSample, requestSample, type Lang } from '#lib/devdocs.ts';

	let { base, sampleKey, lang, setLang, code, langTabs }: {
		base: string; sampleKey: string; lang: Lang; setLang: (l: Lang) => void;
		code: Snippet<[string, string]>; langTabs: Snippet<[Lang, (l: Lang) => void]>;
	} = $props();

	const AUTHS: Auth[] = ['key', 'bearer', 'operator', 'public'];
	let find = $state(''), auth = $state<Auth | ''>(''), open = $state(''), groups = $state<Record<string, boolean>>({ v1: true });

	const li = $derived<0 | 1>(i18n.locale === 'id' ? 0 : 1);
	loadSso();
	const tx = (x: Text) => (isHr() ? x[li] : withoutHr(x[li])); // IAS juga dijual tanpa HR
	// Semua kata harus cocok, di urutan mana pun: "post faktur" menemukan POST /api/v1/invoices.
	const shown = $derived.by(() => {
		const words = find.toLowerCase().split(/\s+/).filter(Boolean);
		return endpointsFor(isHr()).filter((e) => {
			const hay = `${keyOf(e)} ${e.scope ?? ''} ${(e.perms ?? []).join(' ')} ${DESC[keyOf(e)]?.join(' ') ?? ''}`.toLowerCase();
			return (!auth || e.auth === auth) && words.every((w) => hay.includes(w));
		});
	});
	const sections = $derived(GROUPS.map((g) => ({ ...g, rows: shown.filter((e) => GROUPS.find((x) => x.match.test(e.path)) === g) })).filter((g) => g.rows.length));
	const isOpen = (id: string) => !!find || !!auth || !!groups[id];

	const mcol: Record<string, string> = { GET: 'bg-sky-500/15 text-sky-600', POST: 'bg-emerald-500/15 text-emerald-600', PUT: 'bg-amber-500/15 text-amber-600', PATCH: 'bg-amber-500/15 text-amber-600', DELETE: 'bg-rose-500/15 text-rose-600' };
	const typeLabel = (s: string) => s.replace(/^map:/, 'map → ').replace(/\{[^}]+\}/, 'object');
	const sampleOf = (e: Endpoint) => (e.auth === 'key' ? requestSample(lang, base, sampleKey, e.method, uriSample(e), bodySample(e)) : plainSample(lang, base, e.auth !== 'public', e.method, uriSample(e), bodySample(e)));
	const errorsOf = (e: Endpoint) => {
		const own = AUTH_ERRORS[e.auth].map((x) => ({ status: x.status, code: x.code, text: tx(x.text) }));
		const rest = (e.errors ?? []).filter((x) => (isHr() || !/managed_by_hr$/i.test(x.code)) && !(e.auth === 'key' && x.code === 'no_company') && !own.some((o) => o.status === x.status && o.code === x.code)).map((x) => ({ ...x, text: te(`err.${x.code}`) }));
		return [...own, ...rest].sort((a, b) => a.status - b.status);
	};
</script>

{#snippet fieldRows(owner: string, fields: Field[], req: ((f: Field) => boolean) | null, ep: string, depth: number)}
	{#each fields as f (f.name)}
		{@const sub = typeName(f.type)}
		<tr class="border-t align-top">
			<td class="whitespace-nowrap py-1.5 pr-3" style="padding-left:{0.75 + depth}rem"><code class="font-mono text-xs font-semibold">{f.name}</code>{#if req?.(f)}<span class="ml-2 rounded bg-rose-100 px-1.5 py-0.5 text-[10px] text-rose-700">{t('api.ref.required')}</span>{/if}</td>
			<td class="whitespace-nowrap px-3 py-1.5 font-mono text-xs text-slate-500">{typeLabel(f.type)}</td>
			<td class="w-full px-3 py-1.5 text-xs text-slate-600">{fieldText(owner, f, li, ep)}</td>
		</tr>
		{#if sub && depth < 3}{@render fieldRows(sub, TYPES[sub], req && ((x) => isRequired(sub, x)), ep, depth + 1)}{/if}
	{/each}
{/snippet}

{#snippet fieldTable(owner: string, fields: Field[], req: ((f: Field) => boolean) | null, ep: string)}
	<div class="overflow-x-auto rounded-lg border bg-white">
		<table class="w-full text-left" data-nofilter>
			<thead class="bg-slate-50 text-xs text-slate-500"><tr><th class="px-3 py-1.5">{t('api.ref.field')}</th><th class="px-3 py-1.5">{t('api.ref.type')}</th><th class="px-3 py-1.5">{t('api.ref.meaning')}</th></tr></thead>
			<tbody>{@render fieldRows(owner, fields, req, ep, 0)}</tbody>
		</table>
	</div>
{/snippet}

{#snippet detail(e: Endpoint)}
	{@const ep = keyOf(e)}
	{@const params = [...e.path.matchAll(/\{(\w+)\}/g)].map((m) => m[1])}
	{@const body = bodyFields(e)}
	{@const errors = errorsOf(e)}
	<div class="space-y-4 border-t bg-slate-50 p-4">
		<p class="max-w-4xl text-sm text-slate-700">{tx(DESC[ep])}</p>
		<p class="flex flex-wrap items-center gap-1.5 text-xs text-slate-600">
			<b>{t('api.ref.access')}:</b> {te(`api.ref.${e.auth}`)}
			{#if e.scope}<code class="rounded bg-slate-200 px-1.5 py-0.5 font-mono">{e.scope}</code>{/if}
			{#if e.auth === 'bearer' && e.perms}· <b>{t('api.ref.perm')}:</b>{#each e.perms as p}<code class="rounded bg-slate-200 px-1.5 py-0.5 font-mono">{p.split('|').join(` ${t('api.ref.or')} `)}</code>{/each}{/if}
		</p>
		{#if params.length}
			<section><h4 class="mb-1 text-sm font-semibold">{t('api.ref.path')}</h4>
				<ul class="space-y-1 text-xs text-slate-600">{#each params as p}<li><code class="font-mono font-semibold">{`{${p}}`}</code> — {tx(PATH_PARAMS[p])}</li>{/each}</ul></section>
		{/if}
		{#if e.query}<section><h4 class="mb-1 text-sm font-semibold">{t('api.ref.query')}</h4>{@render fieldTable('', e.query, (f) => queryRequired(e, f), ep)}</section>{/if}
		{#if body}<section><h4 class="mb-1 text-sm font-semibold">{t('api.ref.body')}</h4>{@render fieldTable(bodyOwner(e), body, (f) => isRequired(bodyOwner(e), f, ep), ep)}</section>{/if}
		<section><h4 class="mb-1 text-sm font-semibold">{t('api.ref.sample')}</h4>
			{#if body || params.length || e.query}<p class="mb-2 text-xs text-slate-500">{t('api.ref.minimal')}</p>{/if}
			{@render langTabs(lang, setLang)}{@render code(sampleOf(e), ep)}</section>
		{#each e.responses as r, i}
			{@const json = responseSample(r)}
			{@const list = r.fields ?? (r.type && typeName(r.type) ? TYPES[typeName(r.type)!] : undefined)}
			<section><h4 class="mb-1 text-sm font-semibold">{t('api.ref.response')} <span class="font-mono {r.status < 400 ? 'text-emerald-600' : 'text-rose-600'}">{r.status}</span>{#if !json}<span class="ml-2 text-xs font-normal text-slate-500">{t('api.ref.empty')}</span>{/if}</h4>
				{#if json}<div class="grid gap-2 lg:grid-cols-2"><div class="min-w-0">{@render code(json, `${ep}#${i}`)}</div>{#if list}<div class="max-h-[28rem] min-w-0 overflow-auto">{@render fieldTable(r.type ? typeName(r.type)! : '', list, null, '')}</div>{/if}</div>{/if}</section>
		{/each}
		{#if errors.length}
			<section><h4 class="mb-1 text-sm font-semibold">{t('api.ref.errors')}</h4>
				<div class="overflow-x-auto rounded-lg border bg-white"><table class="w-full text-left text-xs" data-nofilter><tbody>
					{#each errors as x (x.status + x.code)}<tr class="border-t first:border-t-0"><td class="px-3 py-1.5 font-mono text-rose-600">{x.status}</td><td class="whitespace-nowrap px-3 py-1.5 font-mono font-semibold">{x.code}</td><td class="w-full px-3 py-1.5 text-slate-600">{x.text}</td></tr>{/each}
				</tbody></table></div></section>
		{/if}
	</div>
{/snippet}

<section class="space-y-3">
	<details class="rounded-xl border bg-white p-4" open>
		<summary class="cursor-pointer font-semibold">{t('api.ref.guide')}</summary>
		<div class="mt-3 grid gap-3 md:grid-cols-2">
			{#each GUIDE as g}<div class="rounded-lg bg-slate-50 p-3"><h3 class="text-sm font-semibold">{tx(g.title)}</h3><p class="mt-1 break-words text-xs leading-relaxed text-slate-600">{tx(g.body)}</p></div>{/each}
		</div>
	</details>
	<div class="relative"><i class="icon-search absolute left-3 top-3 text-slate-400"></i><input type="search" bind:value={find} placeholder={t('api.refSearch')} aria-label={t('api.refSearch')} class="w-full rounded-xl border bg-white py-2.5 pl-9 pr-3 text-sm" data-nofl /></div>
	<div class="flex flex-wrap gap-1">
		{#each ['', ...AUTHS] as (Auth | '')[] as a}
			<button data-noicon style="text-transform:none" aria-pressed={auth === a} class="rounded-full border px-3 py-1 text-xs {auth === a ? 'border-primary-600 bg-primary-600 text-white' : 'bg-white hover:bg-slate-100'}" onclick={() => (auth = a)}>{te(`api.ref.${a || 'all'}`)} ({a ? endpointsFor(isHr()).filter((e) => e.auth === a).length : endpointsFor(isHr()).length})</button>
		{/each}
	</div>
	<!-- text-transform inline: app.css mengapitalkan semua tombol dan mengalahkan kelas normal-case. -->
	{#each sections as g (g.id)}
		<div class="overflow-hidden rounded-xl border bg-white">
			<button data-noicon style="text-transform:none" aria-expanded={isOpen(g.id)} class="flex w-full items-center gap-2 bg-slate-50 px-4 py-2.5 text-left hover:bg-slate-100" onclick={() => (groups[g.id] = !groups[g.id])}>
				<i class={isOpen(g.id) ? 'icon-chevron-down' : 'icon-chevron-right'}></i><span class="text-sm font-semibold">{tx(g.title)}</span><span class="ml-auto text-xs text-slate-500">{g.rows.length}</span>
			</button>
			{#if isOpen(g.id)}
				{#each g.rows as e (keyOf(e))}
					{@const ep = keyOf(e)}
					<div class="border-t">
						<button data-noicon style="text-transform:none" aria-expanded={open === ep} class="flex w-full flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 text-left hover:bg-slate-50" onclick={() => (open = open === ep ? '' : ep)}>
							<span class="w-16 rounded px-2 py-0.5 text-center font-mono text-xs font-semibold {mcol[e.method]}">{e.method}</span>
							<code class="break-all font-mono text-sm">{e.path}</code>
							{#if e.scope}<span class="ml-auto rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px]">{e.scope}</span>{/if}
							<span class="w-full truncate text-xs text-slate-500">{tx(DESC[ep])}</span>
						</button>
						{#if open === ep}{@render detail(e)}{/if}
					</div>
				{/each}
			{/if}
		</div>
	{:else}<p class="rounded-xl border bg-white p-6 text-center text-sm text-slate-400">{t('api.noMatch')}</p>{/each}
</section>
