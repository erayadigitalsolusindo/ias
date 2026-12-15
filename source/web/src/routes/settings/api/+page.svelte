<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key as I18nKey } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import { LANGS, ENDPOINTS, EVENTS, requestSample, verifySample, type Lang } from '#lib/devdocs.ts';

	type ApiKey = { id: string; name: string; key_id: string; scopes: string[]; allowed_ips: string[]; rate_per_min: number; created_at: string; last_used_at: string | null; revoked_at: string | null; secret?: string };
	type Hook = { id: string; url: string; events: string[]; active: boolean; created_at: string; secret?: string };
	type Delivery = { id: string; endpoint_id: string; event: string; status: string; attempts: number; last_status: number | null; last_error: string | null; created_at: string };
	const SCOPES = ['journal:write', 'journal:read', 'master:read', 'sales:read', 'sales:write', 'purchase:read', 'banking:read', 'reports:read'];
	const base = typeof location === 'undefined' ? '' : location.origin;

	let tab = $state<'start' | 'keys' | 'hooks' | 'ref' | 'logs'>('start');
	const qc = useQueryClient();
	const keys = createQuery(() => ({ queryKey: ['api-keys', co.active], queryFn: () => api<ApiKey[]>('/api/settings/api-keys') }));
	const hooks = createQuery(() => ({ queryKey: ['webhooks', co.active], queryFn: () => api<Hook[]>('/api/settings/webhooks') }));
	const deliveries = createQuery(() => ({ queryKey: ['webhook-deliveries', co.active], queryFn: () => api<Delivery[]>('/api/settings/webhook-deliveries'), refetchInterval: tab === 'logs' ? 5000 : false }));
	const refresh = () => qc.invalidateQueries({ predicate: (q) => ['api-keys', 'webhooks', 'webhook-deliveries'].includes(q.queryKey[0] as string) });

	let lang = $state<Lang>('cURL'), vlang = $state<Lang>('Node.js');
	let error = $state(''), copied = $state(''), shown = $state<{ what: string; id: string; secret: string } | null>(null);
	let editKey = $state(''), name = $state(''), scopes = $state<string[]>(['journal:write']), ips = $state(''), rate = $state(120), showKeyForm = $state(false);
	let editHook = $state(''), url = $state(''), events = $state<string[]>(['journal.posted']), showHookForm = $state(false);
	let refFind = $state(''), refOpen = $state(''), logFind = $state(''), logStatus = $state('');

	const mayEdit = $derived(can('settings.api', 'approve'));
	const activeKeys = $derived((keys.data ?? []).filter((k) => !k.revoked_at));
	const activeHooks = $derived((hooks.data ?? []).filter((h) => h.active));
	const failed = $derived((deliveries.data ?? []).filter((d) => d.status === 'failed').length);
	const sampleKey = $derived(activeKeys[0]?.key_id ?? 'YOUR_KEY_ID');

	async function run(fn: () => Promise<void>) {
		error = '';
		try { await fn(); await refresh(); } catch (x) { error = errKey(x); }
	}
	const toggle = (list: string[], v: string) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
	const fmt = (s: string | null) => (s ? new Date(s).toLocaleString() : t('api.never'));
	async function copy(text: string, id: string) { await navigator.clipboard?.writeText(text); copied = id; setTimeout(() => (copied = ''), 1500); }

	function newKey() { editKey = ''; name = ''; scopes = ['journal:write']; ips = ''; rate = 120; showKeyForm = true; }
	function startEditKey(k: ApiKey) { editKey = k.id; name = k.name; scopes = [...k.scopes]; ips = k.allowed_ips.join('\n'); rate = k.rate_per_min; showKeyForm = true; }
	const saveKey = (ev: Event) => { ev.preventDefault(); run(async () => {
		const body = { name, scopes, allowed_ips: ips.split('\n').map((s) => s.trim()).filter(Boolean), rate_per_min: rate };
		if (editKey) await api(`/api/settings/api-keys/${editKey}`, body, 'PUT');
		else { const k = await api<ApiKey>('/api/settings/api-keys', body); shown = { what: k.name, id: k.key_id, secret: k.secret ?? '' }; }
		showKeyForm = false;
	}); };
	function newHook() { editHook = ''; url = ''; events = ['journal.posted']; showHookForm = true; }
	function startEditHook(h: Hook) { editHook = h.id; url = h.url; events = [...h.events]; showHookForm = true; }
	const saveHook = (ev: Event) => { ev.preventDefault(); run(async () => {
		if (editHook) { const h = hooks.data?.find((x) => x.id === editHook); await api(`/api/settings/webhooks/${editHook}`, { url, events, active: h?.active ?? true }, 'PUT'); }
		else { const h = await api<Hook>('/api/settings/webhooks', { url, events }); shown = { what: h.url, id: '', secret: h.secret ?? '' }; }
		showHookForm = false;
	}); };

	const refRows = $derived(ENDPOINTS.filter((e) => `${e.method} ${e.path} ${e.scope} ${t(e.desc as I18nKey)}`.toLowerCase().includes(refFind.toLowerCase())));
	const logRows = $derived((deliveries.data ?? []).filter((d) => (!logStatus || d.status === logStatus) && `${d.event} ${hooks.data?.find((h) => h.id === d.endpoint_id)?.url ?? ''} ${d.last_error ?? ''}`.toLowerCase().includes(logFind.toLowerCase())));
	const hookUrl = (id: string) => hooks.data?.find((h) => h.id === id)?.url ?? '—';
	const badge = (s: string) => (s === 'failed' ? 'bg-rose-100 text-rose-700' : s === 'delivered' || s === 'sent' || s === 'ok' ? 'bg-emerald-100 text-emerald-700' : 'bg-amber-100 text-amber-700');
	const mcol = (m: string) => (m === 'GET' ? 'bg-sky-500/15 text-sky-600' : 'bg-emerald-500/15 text-emerald-600');
	const TABS: [typeof tab, string, string][] = [['start', 'api.tabStart', 'icon-rocket'], ['keys', 'api.keys', 'icon-key-round'], ['hooks', 'api.webhooks', 'icon-webhook'], ['ref', 'api.tabRef', 'icon-book-open'], ['logs', 'api.deliveries', 'icon-terminal']];
</script>

{#snippet code(text: string, id: string)}
	<div class="term overflow-hidden rounded-xl border border-slate-700 bg-[#0b1220] text-slate-200">
		<div class="flex items-center justify-between border-b border-slate-700 bg-[#111a2e] px-3 py-1.5 text-xs text-slate-400">
			<span class="flex gap-1.5"><i class="h-2.5 w-2.5 rounded-full bg-rose-500"></i><i class="h-2.5 w-2.5 rounded-full bg-amber-400"></i><i class="h-2.5 w-2.5 rounded-full bg-emerald-500"></i></span>
			<button class="rounded border border-slate-600 px-2 py-0.5 hover:bg-white/10" data-noicon onclick={() => copy(text, id)}>{copied === id ? t('api.copied') : t('api.copy')}</button>
		</div>
		<pre class="max-h-96 overflow-auto p-3 font-mono text-[12px] leading-relaxed"><code>{text}</code></pre>
	</div>
{/snippet}

{#snippet act(label: string, ic: string, onclick: () => void, danger = false)}
	<button data-noicon class="mx-0.5 inline-flex items-center gap-1 rounded border px-2 py-1 text-xs font-medium {danger ? 'border-red-300 bg-red-50 text-red-700 hover:bg-red-100' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'}" {onclick}><i class={ic}></i>{label}</button>
{/snippet}

{#snippet langTabs(cur: Lang, set: (l: Lang) => void)}
	<div class="mb-2 flex flex-wrap gap-1">
		{#each LANGS as l}<button data-noicon class="rounded-full border px-3 py-1 text-xs normal-case {cur === l ? 'border-primary-600 bg-primary-600 text-white' : 'hover:bg-slate-100'}" onclick={() => set(l)}>{l}</button>{/each}
	</div>
{/snippet}

<div class="mx-auto max-w-6xl space-y-4 p-4 sm:p-6">
	<!-- Hero -->
	<div class="term overflow-hidden rounded-2xl bg-gradient-to-br from-[#0b1220] via-[#10213d] to-[#1b3e5e] p-5 text-white sm:p-6">
		<div class="flex flex-wrap items-center gap-2 text-[11px]">
			{#each ['REST API', 'JSON', 'HMAC-SHA256'] as b}<span class="rounded-full border border-white/20 bg-white/10 px-2.5 py-0.5 font-mono">{b}</span>{/each}
		</div>
		<h1 class="mt-3 text-2xl font-semibold">{t('api.title')}</h1>
		<p class="mt-1 max-w-3xl text-sm text-slate-300">{t('api.hint')}</p>
		<div class="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-4">
			{#each [[activeKeys.length, 'api.statKeys'], [activeHooks.length, 'api.statHooks'], [ENDPOINTS.length, 'api.statEndpoints'], [failed, 'api.statFailed']] as [n, l]}
				<div class="rounded-xl border border-white/10 bg-white/5 px-3 py-2"><div class="text-xl font-semibold {l === 'api.statFailed' && failed ? 'text-rose-300' : ''}">{n}</div><div class="text-xs text-slate-300">{te(l as string)}</div></div>
			{/each}
		</div>
	</div>

	{#if error}<p class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">{te(error)}</p>{/if}
	{#if shown}
		<div class="rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900">
			<p class="flex items-center gap-2 font-medium"><i class="icon-shield-check"></i>{shown.what}</p>
			<p class="mt-1">{t('api.secretOnce')}</p>
			{#if shown.id}<p class="mt-2 flex flex-wrap items-center gap-2">{t('api.keyId')}: <code class="rounded bg-white px-2 py-0.5 font-mono">{shown.id}</code><button class="rounded border bg-white px-2 py-0.5 text-xs" data-noicon onclick={() => copy(shown!.id, 'sid')}>{copied === 'sid' ? t('api.copied') : t('api.copy')}</button></p>{/if}
			<p class="mt-1 flex flex-wrap items-center gap-2">{t('api.secret')}: <code class="break-all rounded bg-white px-2 py-0.5 font-mono">{shown.secret}</code><button class="rounded border bg-white px-2 py-0.5 text-xs" data-noicon onclick={() => copy(shown!.secret, 'ssec')}>{copied === 'ssec' ? t('api.copied') : t('api.copy')}</button></p>
			<button class="mt-2 text-primary-700 hover:underline" data-noicon onclick={() => (shown = null)}>OK</button>
		</div>
	{/if}

	<div class="flex gap-1 overflow-x-auto border-b text-sm">
		{#each TABS as [k, label, ic]}
			<button data-noicon class="-mb-px flex items-center gap-2 whitespace-nowrap border-b-2 px-4 py-2 {tab === k ? 'border-primary-600 font-medium text-primary-700' : 'border-transparent text-slate-500 hover:text-slate-800'}" onclick={() => (tab = k)}><i class={ic}></i>{te(label)}</button>
		{/each}
	</div>

	{#if tab === 'start'}
		<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
			{#each [['icon-braces', 'api.f1'], ['icon-shield-check', 'api.f2'], ['icon-network', 'api.f3'], ['icon-key-round', 'api.f4']] as [ic, k]}
				<div class="rounded-xl border bg-white p-4"><i class="{ic} text-lg text-primary-600"></i><h3 class="mt-2 text-sm font-semibold">{te(`${k}.t`)}</h3><p class="mt-1 text-xs text-slate-500">{te(`${k}.d`)}</p></div>
			{/each}
		</div>
		<section class="rounded-xl border bg-white p-4">
			<h2 class="font-semibold">{t('api.authTitle')}</h2>
			<p class="mt-1 text-sm text-slate-600">{t('api.docsSign')}</p>
			<div class="mt-3 grid gap-2 text-xs sm:grid-cols-3">
				{#each [['X-Siak-Key', 'api.h1'], ['X-Siak-Timestamp', 'api.h2'], ['X-Siak-Signature', 'api.h3']] as [h, d]}
					<div class="rounded-lg bg-slate-50 p-3"><code class="font-mono font-semibold">{h}</code><p class="mt-1 text-slate-500">{te(d)}</p></div>
				{/each}
			</div>
			<div class="mt-4">{@render langTabs(lang, (l) => (lang = l))}{@render code(requestSample(lang, base, sampleKey, 'GET', '/api/v1/items?limit=20'), 'req')}</div>
		</section>
	{:else if tab === 'keys'}
		<section class="space-y-3">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<p class="text-sm text-slate-500">{t('api.keysHint')}</p>
				{#if mayEdit}<button class="rounded-lg bg-primary-600 px-3 py-2 text-sm font-medium text-white hover:bg-primary-700" onclick={newKey}>{t('api.create')}</button>{/if}
			</div>
			{#if showKeyForm && mayEdit}
				<form class="grid gap-3 rounded-xl border bg-white p-4 sm:grid-cols-3" onsubmit={saveKey}>
					<label class="text-sm sm:col-span-2">{t('api.name')}<input bind:value={name} required maxlength="100" class="w-full rounded-lg border px-3 py-2" /></label>
					<label class="text-sm">{t('api.rate')}<input type="number" bind:value={rate} min="1" max="6000" class="w-full rounded-lg border px-3 py-2" /></label>
					<div class="text-sm sm:col-span-3"><span class="text-slate-500">{t('api.scopes')}</span>
						<div class="mt-1 grid gap-1.5 sm:grid-cols-2 lg:grid-cols-3">
							{#each SCOPES as sc}<label class="flex items-start gap-2 rounded-lg border p-2 {scopes.includes(sc) ? 'border-primary-500 bg-primary-50' : ''}"><input type="checkbox" class="mt-0.5" checked={scopes.includes(sc)} onchange={() => (scopes = toggle(scopes, sc))} /><span><code class="font-mono text-xs">{sc}</code><span class="block text-xs text-slate-500">{t(`api.scope.${sc}` as I18nKey)}</span></span></label>{/each}
						</div></div>
					<label class="text-sm sm:col-span-3">{t('api.ips')}<textarea bind:value={ips} rows="2" class="w-full rounded-lg border px-3 py-2 font-mono text-xs"></textarea></label>
					<div class="flex gap-2 sm:col-span-3"><button class="rounded-lg bg-primary-600 px-3 py-2 text-sm font-medium text-white hover:bg-primary-700">{editKey ? t('common.save') : t('api.create')}</button><button type="button" class="rounded-lg border px-3 py-2 text-sm" onclick={() => (showKeyForm = false)}>{t('common.cancel')}</button></div>
				</form>
			{/if}
			<div class="overflow-x-auto rounded-xl border bg-white">
				<table class="w-full text-sm" data-nofilter>
					<thead class="bg-slate-50 text-left text-xs uppercase tracking-wide text-slate-500"><tr><th class="px-3 py-2">{t('api.name')}</th><th class="px-3 py-2">{t('api.keyId')}</th><th class="px-3 py-2">{t('api.scopes')}</th><th class="px-3 py-2">IP</th><th class="px-3 py-2">{t('api.rate')}</th><th class="px-3 py-2">{t('api.lastUsed')}</th><th class="px-3 py-2"></th></tr></thead>
					<tbody>
						{#each keys.data ?? [] as k (k.id)}
							<tr class="border-t align-top {k.revoked_at ? 'opacity-50' : ''}">
								<td class="px-3 py-2 font-medium {k.revoked_at ? 'line-through' : ''}">{k.name}{#if k.revoked_at}<span class="ml-2 rounded bg-slate-200 px-1.5 py-0.5 text-[10px] no-underline">{t('api.revoked')}</span>{/if}</td>
								<td class="px-3 py-2"><span class="inline-flex items-center gap-1 font-mono text-xs">{k.key_id}<button class="ic-btn" style="width:1.4rem;height:1.4rem" title={t('api.copy')} aria-label={t('api.copy')} onclick={() => copy(k.key_id, k.id)}><i class={copied === k.id ? 'icon-check' : 'icon-copy'}></i></button></span></td>
								<td class="px-3 py-2"><div class="flex max-w-56 flex-wrap gap-1">{#each k.scopes as sc}<span class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px]">{sc}</span>{/each}</div></td>
								<td class="px-3 py-2 text-xs">{#if k.allowed_ips.length}<span class="font-mono">{k.allowed_ips.join(', ')}</span>{:else}<span class="rounded bg-amber-50 px-1.5 py-0.5 text-amber-700">{t('api.anyIp')}</span>{/if}</td>
								<td class="px-3 py-2 text-xs">{k.rate_per_min}/min</td>
								<td class="px-3 py-2 text-xs text-slate-500">{fmt(k.last_used_at)}</td>
								<td class="whitespace-nowrap px-3 py-2 text-right">{#if !k.revoked_at && mayEdit}{@render act(t('common.edit'), 'icon-pencil', () => startEditKey(k))}{@render act(t('api.revoke'), 'icon-ban', () => run(() => api(`/api/settings/api-keys/${k.id}`, {}, 'DELETE')), true)}{/if}</td>
							</tr>
						{:else}<tr><td colspan="7" class="px-3 py-8 text-center text-slate-400">{t('api.noKeys')}</td></tr>{/each}
					</tbody>
				</table>
			</div>
		</section>
	{:else if tab === 'hooks'}
		<section class="space-y-3">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<p class="text-sm text-slate-500">{t('api.hooksHint')}</p>
				{#if mayEdit}<button class="rounded-lg bg-primary-600 px-3 py-2 text-sm font-medium text-white hover:bg-primary-700" onclick={newHook}>{t('api.addWebhook')}</button>{/if}
			</div>
			{#if showHookForm && mayEdit}
				<form class="space-y-3 rounded-xl border bg-white p-4" onsubmit={saveHook}>
					<label class="block text-sm">{t('api.url')}<input type="url" bind:value={url} required placeholder="https://" class="w-full rounded-lg border px-3 py-2 font-mono text-xs" /></label>
					<div class="text-sm"><span class="text-slate-500">{t('api.events')}</span>
						<div class="mt-1 grid gap-1.5 sm:grid-cols-2 lg:grid-cols-3">
							{#each EVENTS as e}<label class="flex items-start gap-2 rounded-lg border p-2 {events.includes(e.key) ? 'border-primary-500 bg-primary-50' : ''}"><input type="checkbox" class="mt-0.5" checked={events.includes(e.key)} onchange={() => (events = toggle(events, e.key))} /><span><code class="font-mono text-xs">{e.key}</code><span class="block text-xs text-slate-500">{te(e.desc)}</span></span></label>{/each}
						</div></div>
					<div class="flex gap-2"><button class="rounded-lg bg-primary-600 px-3 py-2 text-sm font-medium text-white hover:bg-primary-700">{editHook ? t('common.save') : t('api.addWebhook')}</button><button type="button" class="rounded-lg border px-3 py-2 text-sm" onclick={() => (showHookForm = false)}>{t('common.cancel')}</button></div>
				</form>
			{/if}
			<div class="overflow-x-auto rounded-xl border bg-white">
				<table class="w-full text-sm" data-nofilter>
					<thead class="bg-slate-50 text-left text-xs uppercase tracking-wide text-slate-500"><tr><th class="px-3 py-2">{t('api.url')}</th><th class="px-3 py-2">{t('api.events')}</th><th class="px-3 py-2">{t('api.status')}</th><th class="px-3 py-2"></th></tr></thead>
					<tbody>
						{#each hooks.data ?? [] as h (h.id)}
							<tr class="border-t align-top">
								<td class="px-3 py-2 font-mono text-xs break-all">{h.url}</td>
								<td class="px-3 py-2"><div class="flex flex-wrap gap-1">{#each h.events as e}<span class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px]">{e}</span>{/each}</div></td>
								<td class="px-3 py-2"><span class="rounded-full px-2 py-0.5 text-xs {h.active ? 'bg-emerald-100 text-emerald-700' : 'bg-slate-100 text-slate-500'}">{h.active ? t('api.active') : t('api.inactive')}</span></td>
								<td class="whitespace-nowrap px-3 py-2 text-right">
									{#if mayEdit}
										{@render act(t('api.test'), 'icon-flask-conical', () => run(() => api(`/api/settings/webhooks/${h.id}/test`, {})))}
											{@render act(t('common.edit'), 'icon-pencil', () => startEditHook(h))}
											{@render act(h.active ? t('cc.deactivate') : t('cc.activate'), h.active ? 'icon-power' : 'icon-circle-check', () => run(() => api(`/api/settings/webhooks/${h.id}`, { url: h.url, events: h.events, active: !h.active }, 'PUT')))}
											{@render act(t('common.delete'), 'icon-trash-2', () => run(() => api(`/api/settings/webhooks/${h.id}`, {}, 'DELETE')), true)}
										{/if}
								</td>
							</tr>
						{:else}<tr><td colspan="4" class="px-3 py-8 text-center text-slate-400">{t('api.noHooks')}</td></tr>{/each}
					</tbody>
				</table>
			</div>
			<div class="grid gap-3 lg:grid-cols-2">
				<div class="rounded-xl border bg-white p-4"><h3 class="text-sm font-semibold">{t('api.events')}</h3>
					<ul class="mt-2 divide-y text-sm">{#each EVENTS as e}<li class="flex items-center justify-between gap-3 py-1.5"><code class="font-mono text-xs">{e.key}</code><span class="text-xs text-slate-500">{te(e.desc)}</span></li>{/each}</ul></div>
				<div class="rounded-xl border bg-white p-4"><h3 class="text-sm font-semibold">{t('api.verifyTitle')}</h3><p class="mb-2 mt-1 text-xs text-slate-500">{t('api.docsHook')}</p>
					{@render langTabs(vlang, (l) => (vlang = l))}{@render code(verifySample(vlang), 'ver')}</div>
			</div>
		</section>
	{:else if tab === 'ref'}
		<section class="space-y-3">
			<div class="relative"><i class="icon-search absolute left-3 top-3 text-slate-400"></i><input type="search" bind:value={refFind} placeholder={t('api.refSearch')} class="w-full rounded-xl border bg-white py-2.5 pl-9 pr-3 text-sm" data-nofl /></div>
			<p class="text-xs text-slate-500">{t('api.docsJournal')}</p>
			<div class="divide-y overflow-hidden rounded-xl border bg-white">
				{#each refRows as e (e.method + e.path)}
					{@const id = e.method + e.path}
					<div>
						<button data-noicon class="flex w-full flex-wrap items-center gap-3 px-4 py-2.5 text-left hover:bg-slate-50" onclick={() => (refOpen = refOpen === id ? '' : id)}>
							<span class="w-14 rounded px-2 py-0.5 text-center font-mono text-xs font-semibold {mcol(e.method)}">{e.method}</span>
							<code class="font-mono text-sm">{e.path}</code>
							<span class="ml-auto rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px]">{e.scope}</span>
							<span class="w-full text-xs text-slate-500 sm:w-auto sm:flex-1 sm:text-right">{te(e.desc)}</span>
						</button>
						{#if refOpen === id}
							<div class="space-y-2 border-t bg-slate-50 p-4">
								{@render langTabs(lang, (l) => (lang = l))}
								{@render code(requestSample(lang, base, sampleKey, e.method, e.path.replace('{id}', '<uuid>').replace('{source}', 'pos').replace('{ref}', 'INV-001'), e.body ?? ''), id)}
							</div>
						{/if}
					</div>
				{:else}<p class="p-6 text-center text-sm text-slate-400">{t('api.noMatch')}</p>{/each}
			</div>
		</section>
	{:else}
		<section class="space-y-3">
			<div class="flex flex-wrap items-center gap-2">
				<div class="relative min-w-48 flex-1"><i class="icon-search absolute left-3 top-3 text-slate-400"></i><input type="search" bind:value={logFind} placeholder={t('api.logSearch')} class="w-full rounded-xl border bg-white py-2.5 pl-9 pr-3 text-sm" data-nofl /></div>
				<select bind:value={logStatus} class="rounded-xl border bg-white px-3 py-2.5 text-sm"><option value="">{t('api.allStatus')}</option>{#each [...new Set((deliveries.data ?? []).map((d) => d.status))] as s}<option value={s}>{s}</option>{/each}</select>
				<button class="rounded-xl border bg-white px-3 py-2.5 text-sm" onclick={refresh}>{t('api.refresh')}</button>
			</div>
			<div class="term overflow-x-auto rounded-xl border border-slate-700 bg-[#0b1220] font-mono text-xs text-slate-300">
				<table class="w-full" data-nofilter>
					<thead class="text-left text-slate-500"><tr><th class="px-3 py-2">{t('activity.when')}</th><th class="px-3 py-2">{t('api.events')}</th><th class="px-3 py-2">{t('api.url')}</th><th class="px-3 py-2">{t('api.status')}</th><th class="px-3 py-2">HTTP</th><th class="px-3 py-2">{t('api.attempts')}</th><th class="px-3 py-2">{t('api.error')}</th></tr></thead>
					<tbody>
						{#each logRows as d (d.id)}
							<tr class="border-t border-slate-800 hover:bg-white/5"><td class="whitespace-nowrap px-3 py-1.5 text-slate-500">{fmt(d.created_at)}</td><td class="px-3 py-1.5 text-cyan-300">{d.event}</td><td class="max-w-56 truncate px-3 py-1.5" title={hookUrl(d.endpoint_id)}>{hookUrl(d.endpoint_id)}</td>
								<td class="px-3 py-1.5"><span class="rounded px-1.5 py-0.5 {badge(d.status)}">{d.status}</span></td><td class="px-3 py-1.5 {d.last_status && d.last_status >= 400 ? 'text-rose-400' : 'text-emerald-400'}">{d.last_status ?? '—'}</td><td class="px-3 py-1.5">{d.attempts}</td><td class="px-3 py-1.5 text-rose-300">{d.last_error ?? ''}</td></tr>
						{:else}<tr><td colspan="7" class="px-3 py-8 text-center text-slate-500">-- {t('activity.empty')} --</td></tr>{/each}
					</tbody>
				</table>
			</div>
		</section>
	{/if}
</div>
