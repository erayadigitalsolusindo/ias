<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';

	type Member = { account_id: string; email: string; name: string; role_id: string; role: string };
	type Invite = { id: string; email: string; role_id: string };
	type Role = { id: string; key: string; system: boolean; permissions: { module: string; action: string }[] };

	const qc = useQueryClient();
	const members = createQuery(() => ({ queryKey: ['members', co.active], queryFn: () => api<{ members: Member[]; invitations: Invite[] }>('/api/company/members') }));
	const roles = createQuery(() => ({ queryKey: ['roles', co.active], queryFn: () => api<{ roles: Role[]; modules: string[]; actions: string[] }>('/api/company/roles') }));

	let email = $state(''), inviteRole = $state(''), error = $state(''), info = $state('');
	$effect(() => { if (!inviteRole) inviteRole = roles.data?.roles.find((r) => r.key === 'viewer')?.id ?? ''; });
	let edits = $state<Record<string, Set<string>>>({}); // role id -> "module:action"

	const has = (r: Role, m: string, a: string) => (edits[r.id] ?? new Set(r.permissions.map((p) => `${p.module}:${p.action}`))).has(`${m}:${a}`);
	function toggle(r: Role, m: string, a: string) {
		const s = new Set(edits[r.id] ?? r.permissions.map((p) => `${p.module}:${p.action}`));
		s.has(`${m}:${a}`) ? s.delete(`${m}:${a}`) : s.add(`${m}:${a}`);
		edits[r.id] = s;
	}
	const refresh = () => { qc.invalidateQueries({ queryKey: ['members'] }); qc.invalidateQueries({ queryKey: ['roles'] }); };
	async function run(fn: () => Promise<unknown>, msg = '') {
		error = info = '';
		try { await fn(); info = msg; refresh(); } catch (x) { error = errKey(x); }
	}
	const invite = () => run(async () => { await api('/api/company/invitations', { email, role_id: inviteRole || roles.data?.roles.find((r) => r.key === 'viewer')?.id }); email = ''; }, 'members.invited');
	const save = (r: Role) => run(async () => {
		const permissions = [...(edits[r.id] ?? [])].map((k) => { const [module, action] = k.split(':'); return { module, action }; });
		await api(`/api/company/roles/${r.id}/permissions`, { permissions }, 'PUT');
		delete edits[r.id];
	}, 'matrix.saved');
</script>

<div class="mx-auto max-w-4xl space-y-8 p-8">
	<h1 class="text-2xl font-semibold">{t('members.title')}</h1>
	{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}
	{#if info}<p class="text-sm text-green-700">{te(info)}</p>{/if}

	<section>
		<h2 class="font-medium">{t('members.list')}</h2>
		<table class="mt-2 w-full text-sm"><tbody>
			{#each members.data?.members ?? [] as m (m.account_id)}
				<tr class="border-t">
					<td class="py-1">{m.name}<br /><span class="text-slate-500">{m.email}</span></td>
					<td>
						<select class="rounded border px-2 py-1" value={m.role_id} onchange={(e) => run(() => api(`/api/company/members/${m.account_id}`, { role_id: (e.target as HTMLSelectElement).value }, 'PATCH'))}>
							{#each roles.data?.roles ?? [] as r}<option value={r.id}>{te(`role.${r.key}`)}</option>{/each}
						</select>
					</td>
					<td><button class="text-red-600 hover:underline" onclick={() => run(() => api(`/api/company/members/${m.account_id}`, undefined, 'DELETE'))}>{t('members.remove')}</button></td>
				</tr>
			{/each}
		</tbody></table>
		{#if members.data?.invitations.length}
			<h3 class="mt-4 text-sm font-medium">{t('members.pending')}</h3>
			<ul class="text-sm">
				{#each members.data.invitations as i (i.id)}
					<li class="flex justify-between border-t py-1"><span>{i.email}</span>
						<button class="text-red-600 hover:underline" onclick={() => run(() => api(`/api/company/invitations/${i.id}`, undefined, 'DELETE'))}>{t('members.revoke')}</button></li>
				{/each}
			</ul>
		{/if}
	</section>

	<section class="flex gap-2">
		<input bind:value={email} type="email" placeholder={t('members.email')} class="flex-1 rounded border px-3 py-2" />
		<select bind:value={inviteRole} class="rounded border px-2">
			{#each roles.data?.roles ?? [] as r}<option value={r.id}>{te(`role.${r.key}`)}</option>{/each}
		</select>
		<button class="rounded border px-3 py-2" onclick={invite}>{t('members.invite')}</button>
	</section>

	<section>
		<h2 class="font-medium">{t('matrix.title')}</h2>
		{#each roles.data?.roles ?? [] as r (r.id)}
			<div class="mt-4 rounded border bg-white p-3">
				<div class="flex items-center justify-between">
					<strong>{te(`role.${r.key}`)}</strong>
					{#if r.system}<span class="text-xs text-slate-500">{t('matrix.locked')}</span>
					{:else if edits[r.id]}<button class="rounded border px-2 py-1 text-sm" onclick={() => save(r)}>{t('matrix.save')}</button>{/if}
				</div>
				<table class="mt-2 w-full text-center text-xs">
					<thead><tr><th></th>{#each roles.data?.actions ?? [] as a}<th>{te(`act.${a}`)}</th>{/each}</tr></thead>
					<tbody>
						{#each roles.data?.modules ?? [] as m}
							<tr class="border-t"><td class="py-1 text-left">{te(`mod.${m}`)}</td>
								{#each roles.data?.actions ?? [] as a}
									<td><input type="checkbox" checked={has(r, m, a)} disabled={r.system} onchange={() => toggle(r, m, a)} /></td>
								{/each}</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/each}
	</section>
</div>
