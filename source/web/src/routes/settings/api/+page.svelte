<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key as I18nKey } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type ApiKey = { id: string; name: string; key_id: string; scopes: string[]; allowed_ips: string[]; rate_per_min: number; last_used_at: string | null; revoked_at: string | null; secret?: string };
	type Hook = { id: string; url: string; events: string[]; active: boolean; secret?: string };
	type Delivery = { id: string; event: string; status: string; attempts: number; last_error: string | null; created_at: string };
	const SCOPES = ['journal:write', 'journal:read', 'master:read', 'sales:read', 'sales:write'];
	const EVENTS = ['journal.created', 'journal.posted', 'invoice.created', 'payment.received', 'period.closed'];

	const qc = useQueryClient();
	let error = $state('');
	let name = $state(''), scopes = $state<string[]>(['journal:write']), ips = $state(''), rate = $state(120);
	let url = $state(''), events = $state<string[]>(['journal.posted']);
	let shown = $state<{ what: string; id: string; secret: string } | null>(null);

	const keys = createQuery(() => ({ queryKey: ['api-keys', co.active], queryFn: () => api<ApiKey[]>('/api/settings/api-keys') }));
	const hooks = createQuery(() => ({ queryKey: ['webhooks', co.active], queryFn: () => api<Hook[]>('/api/settings/webhooks') }));
	const deliveries = createQuery(() => ({ queryKey: ['webhook-deliveries', co.active], queryFn: () => api<Delivery[]>('/api/settings/webhook-deliveries') }));
	const refresh = () => qc.invalidateQueries({ predicate: (q) => ['api-keys', 'webhooks', 'webhook-deliveries'].includes(q.queryKey[0] as string) });

	async function run(fn: () => Promise<void>) {
		error = '';
		try { await fn(); await refresh(); } catch (x) { error = errKey(x); }
	}
	const toggle = (list: string[], v: string) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
	const addKey = (ev: Event) => { ev.preventDefault(); run(async () => {
		const k = await api<ApiKey>('/api/settings/api-keys', { name, scopes, allowed_ips: ips.split('\n').map((s) => s.trim()).filter(Boolean), rate_per_min: rate });
		shown = { what: k.name, id: k.key_id, secret: k.secret ?? '' }; name = ''; ips = '';
	}); };
	const addHook = (ev: Event) => { ev.preventDefault(); run(async () => {
		const h = await api<Hook>('/api/settings/webhooks', { url, events });
		shown = { what: h.url, id: h.id, secret: h.secret ?? '' }; url = '';
	}); };
	const fmt = (s: string | null) => (s ? new Date(s).toLocaleString() : t('api.never'));
</script>

<div class="mx-auto max-w-4xl p-8">
	<h1 class="text-2xl font-semibold">{t('api.title')}</h1>
	<p class="mt-1 text-sm text-slate-500">{t('api.hint')}</p>
	{#if error}<p class="mt-3 text-sm text-red-600">{te(error)}</p>{/if}
	{#if shown}
		<div class="mt-4 rounded border border-amber-300 bg-amber-50 p-3 text-sm">
			<p class="font-medium">{shown.what}</p>
			<p>{t('api.secretOnce')}</p>
			{#if shown.id}<p class="mt-1">{t('api.keyId')}: <code class="font-mono">{shown.id}</code></p>{/if}
			<p>{t('api.secret')}: <code class="font-mono break-all">{shown.secret}</code></p>
			<button class="mt-2 text-orange-700 hover:underline" onclick={() => (shown = null)}>OK</button>
		</div>
	{/if}

	<h2 class="mt-8 text-lg font-semibold">{t('api.keys')}</h2>
	{#if can('settings', 'approve')}
		<form class="mt-3 grid gap-3 sm:grid-cols-2" onsubmit={addKey}>
			<label class="text-sm">{t('api.name')}<input bind:value={name} required maxlength="100" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			<label class="text-sm">{t('api.rate')}<input type="number" bind:value={rate} min="1" max="6000" class="mt-1 block w-32 rounded border px-2 py-1" /></label>
			<div class="text-sm">{t('api.scopes')}
				{#each SCOPES as sc}<label class="ml-3 inline-flex items-center gap-1"><input type="checkbox" checked={scopes.includes(sc)} onchange={() => (scopes = toggle(scopes, sc))} />{t(`api.scope.${sc}` as I18nKey)}</label>{/each}
			</div>
			<label class="text-sm sm:col-span-2">{t('api.ips')}<textarea bind:value={ips} rows="2" class="mt-1 block w-full rounded border px-2 py-1 font-mono"></textarea></label>
			<div><button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('api.create')}</button></div>
		</form>
	{/if}
	<table class="mt-4 w-full text-sm">
		<thead><tr class="text-left text-slate-500"><th>{t('api.name')}</th><th>{t('api.keyId')}</th><th>IP</th><th>{t('api.lastUsed')}</th><th></th></tr></thead>
		<tbody>
			{#each keys.data ?? [] as k (k.id)}
				<tr class="border-t {k.revoked_at ? 'text-slate-400 line-through' : ''}">
					<td class="py-1">{k.name}</td><td class="font-mono">{k.key_id}</td>
					<td>{k.allowed_ips.length ? k.allowed_ips.join(', ') : t('api.anyIp')}</td><td>{fmt(k.last_used_at)}</td>
					<td class="text-right">{#if !k.revoked_at && can('settings', 'approve')}<button class="text-red-600 hover:underline" onclick={() => run(() => api(`/api/settings/api-keys/${k.id}`, {}, 'DELETE'))}>{t('api.revoke')}</button>{:else if k.revoked_at}{t('api.revoked')}{/if}</td>
				</tr>
			{/each}
		</tbody>
	</table>

	<h2 class="mt-8 text-lg font-semibold">{t('api.webhooks')}</h2>
	{#if can('settings', 'approve')}
		<form class="mt-3 space-y-3" onsubmit={addHook}>
			<label class="block text-sm">{t('api.url')}<input type="url" bind:value={url} required placeholder="https://" class="mt-1 block w-full rounded border px-2 py-1" /></label>
			<div class="text-sm">{t('api.events')}
				{#each EVENTS as e}<label class="ml-3 inline-flex items-center gap-1"><input type="checkbox" checked={events.includes(e)} onchange={() => (events = toggle(events, e))} />{e}</label>{/each}
			</div>
			<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700">{t('api.addWebhook')}</button>
		</form>
	{/if}
	<table class="mt-4 w-full text-sm">
		<tbody>
			{#each hooks.data ?? [] as h (h.id)}
				<tr class="border-t {h.active ? '' : 'text-slate-400'}">
					<td class="py-1 font-mono">{h.url}</td><td>{h.events.join(', ')}</td>
					<td class="space-x-3 text-right">
						{#if can('settings', 'approve')}
							<button class="text-orange-700 hover:underline" onclick={() => run(() => api(`/api/settings/webhooks/${h.id}/test`, {}))}>{t('api.test')}</button>
							<button class="text-orange-700 hover:underline" onclick={() => run(() => api(`/api/settings/webhooks/${h.id}`, { url: h.url, events: h.events, active: !h.active }, 'PUT'))}>{h.active ? t('cc.deactivate') : t('cc.activate')}</button>
							<button class="text-red-600 hover:underline" onclick={() => run(() => api(`/api/settings/webhooks/${h.id}`, {}, 'DELETE'))}>{t('common.delete')}</button>
						{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>

	<h3 class="mt-6 font-medium">{t('api.deliveries')}</h3>
	<table class="mt-2 w-full text-sm">
		<thead><tr class="text-left text-slate-500"><th>{t('api.events')}</th><th>{t('api.status')}</th><th>{t('api.attempts')}</th><th></th></tr></thead>
		<tbody>
			{#each deliveries.data ?? [] as d (d.id)}
				<tr class="border-t"><td class="py-1 font-mono">{d.event}</td><td class={d.status === 'failed' ? 'text-red-600' : ''}>{d.status}</td><td>{d.attempts}</td><td class="text-slate-500">{d.last_error ?? ''}</td></tr>
			{/each}
		</tbody>
	</table>

	<h2 class="mt-8 text-lg font-semibold">{t('api.docs')}</h2>
	<div class="mt-2 space-y-2 text-sm text-slate-600">
		<p>{t('api.docsSign')}</p>
		<p>{t('api.docsJournal')}</p>
		<p>{t('api.docsHook')}</p>
	</div>
</div>
