<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey, auth } from '#lib/auth.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';

	type Member = { account_id: string; email: string; name: string; role_id: string; role: string; platforms: string[] };
	type Invite = { id: string; email: string; role_id: string };
	type Leaf = { key: string; acts: string };
	type Group = { module: string; leaves: Leaf[] };
	type Role = { id: string; key: string; system: boolean; permissions: { module: string; action: string }[] };
	const ACT: Record<string, string> = { v: 'view', c: 'create', e: 'edit', d: 'delete', a: 'approve' };
	const ACTIONS = ['view', 'create', 'edit', 'delete', 'approve'];
	const ACT_ICON: Record<string, string> = { view: 'eye', create: 'plus', edit: 'pencil', delete: 'trash-2', approve: 'check' };

	const qc = useQueryClient();
	const members = createQuery(() => ({ queryKey: ['members', co.active], queryFn: () => api<{ members: Member[]; invitations: Invite[] }>('/api/company/members') }));
	const roles = createQuery(() => ({ queryKey: ['roles', co.active], queryFn: () => api<{ roles: Role[]; tree: Group[] }>('/api/company/roles') }));
	const tree = $derived(roles.data?.tree ?? []);
	const valid = $derived(new Set(tree.flatMap((g) => g.leaves.flatMap((l) => [...l.acts].map((c) => `${l.key}:${ACT[c]}`)))));
	const acts = (l: Leaf) => [...l.acts].map((c) => ACT[c]);

	let tab = $state<'members' | 'roles'>('members');
	let email = $state(''), inviteRole = $state(''), error = $state(''), info = $state(''), find = $state(''), roleId = $state(''), menuFind = $state('');
	let collapsed = $state<Set<string>>(new Set());
	let edits = $state<Record<string, Set<string>>>({}); // role id -> "leaf:action"
	const rolesList = $derived(roles.data?.roles ?? []);
	const cur = $derived(rolesList.find((r) => r.id === roleId) ?? rolesList[0]);
	$effect(() => { if (!inviteRole) inviteRole = rolesList.find((r) => r.key === 'viewer')?.id ?? ''; });

	const base = (r: Role) => new Set(r.permissions.map((p) => `${p.module}:${p.action}`).filter((k) => valid.has(k)));
	const sel = (r: Role) => edits[r.id] ?? base(r);
	const dirty = (r: Role) => !!edits[r.id];
	const locked = (r: Role) => r.system || !can('members.roles', 'edit');
	function setKeys(r: Role, keys: string[], on: boolean) {
		const s = new Set(sel(r));
		for (const k of keys) on ? s.add(k) : s.delete(k);
		edits[r.id] = s;
	}
	const rowKeys = (l: Leaf) => acts(l).map((a) => `${l.key}:${a}`);
	const colKeys = (g: Group, a: string) => g.leaves.filter((l) => acts(l).includes(a)).map((l) => `${l.key}:${a}`);
	const count = (r: Role) => sel(r).size;
	const total = $derived(tree.reduce((n, g) => n + g.leaves.reduce((m, l) => m + l.acts.length, 0), 0));
	const tri = (r: Role, keys: string[]) => { const s = sel(r); const n = keys.filter((k) => s.has(k)).length; return n === 0 ? 0 : n === keys.length ? 2 : 1; };

	const refresh = () => { qc.invalidateQueries({ queryKey: ['members'] }); qc.invalidateQueries({ queryKey: ['roles'] }); };
	async function run(fn: () => Promise<unknown>, msg = '') {
		error = info = '';
		try { await fn(); info = msg; refresh(); } catch (x) { error = errKey(x); }
	}
	const invite = (ev: Event) => { ev.preventDefault(); run(async () => { await api('/api/company/invitations', { email, role_id: inviteRole }); email = ''; }, 'members.invited'); };
	const save = (r: Role) => run(async () => {
		const permissions = [...sel(r)].map((k) => { const [module, action] = k.split(':'); return { module, action }; });
		await api(`/api/company/roles/${r.id}/permissions`, { permissions }, 'PUT');
		delete edits[r.id];
	}, 'matrix.saved');

	const PLATFORMS = [['desktop', 'monitor'], ['web', 'globe'], ['mobile', 'smartphone']];
	const setPlatform = (m: Member, p: string, on: boolean) => run(() => api(`/api/company/members/${m.account_id}/platforms`, { platforms: PLATFORMS.map(([k]) => k).filter((k) => (k === p ? on : m.platforms.includes(k))) }, 'PUT'), 'members.platformsSaved');

	const roleLabel = (k: string) => te(`role.${k}`);
	const memberCount = (rid: string) => members.data?.members.filter((m) => m.role_id === rid).length ?? 0;
	const initials = (m: Member) => (m.name || m.email).split(/[\s@.]+/).filter(Boolean).slice(0, 2).map((s) => s[0]).join('').toUpperCase();
	const shown = $derived((members.data?.members ?? []).filter((m) => `${m.name} ${m.email} ${m.role}`.toLowerCase().includes(find.toLowerCase())));
	const tone: Record<string, string> = { owner: 'bg-amber-100 text-amber-800', admin: 'bg-violet-100 text-violet-800', accountant: 'bg-sky-100 text-sky-800', staff: 'bg-emerald-100 text-emerald-800', viewer: 'bg-slate-100 text-slate-700' };
	const visible = (g: Group) => !menuFind || te(`mod.${g.module}`).toLowerCase().includes(menuFind.toLowerCase()) || g.leaves.some((l) => te(`perm.${l.key}`).toLowerCase().includes(menuFind.toLowerCase()));
	const toggleOpen = (m: string) => { const s = new Set(collapsed); s.has(m) ? s.delete(m) : s.add(m); collapsed = s; };
	const single = (g: Group) => g.leaves.length === 1 && g.leaves[0].key === g.module;
</script>

<div class="mx-auto max-w-6xl space-y-4 p-4 sm:p-6">
	<div class="flex flex-wrap items-end justify-between gap-3">
		<div>
			<h1 class="text-xl font-semibold">{t('members.title')}</h1>
			<p class="text-sm text-slate-500">{t('members.hint')}</p>
		</div>
		<div class="flex gap-2 text-center text-xs">
			<div class="rounded-xl border bg-white px-4 py-2"><div class="text-lg font-semibold">{members.data?.members.length ?? 0}</div>{t('members.list')}</div>
			<div class="rounded-xl border bg-white px-4 py-2"><div class="text-lg font-semibold">{members.data?.invitations.length ?? 0}</div>{t('members.pending')}</div>
			<div class="rounded-xl border bg-white px-4 py-2"><div class="text-lg font-semibold">{rolesList.length}</div>{t('members.roles')}</div>
		</div>
	</div>

	{#if error}<p class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">{te(error)}</p>{/if}
	{#if info}<p class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-700">{te(info)}</p>{/if}

	<div class="flex gap-1 border-b text-sm">
		{#each [['members', 'members.list', 'icon-users'], ['roles', 'matrix.title', 'icon-shield-check']] as [k, label, ic]}
			<button data-noicon class="-mb-px flex items-center gap-2 border-b-2 px-4 py-2 {tab === k ? 'border-primary-600 font-medium text-primary-700' : 'border-transparent text-slate-500 hover:text-slate-800'}" onclick={() => (tab = k as typeof tab)}><i class={ic}></i>{te(label)}</button>
		{/each}
	</div>

	{#if tab === 'members'}
		<div class="grid gap-4 lg:grid-cols-[1fr_20rem]">
			<section class="rounded-xl border bg-white">
				<div class="flex items-center gap-2 border-b p-3">
					<div class="relative flex-1"><i class="icon-search absolute left-2.5 top-2.5 text-slate-400"></i>
						<input type="search" bind:value={find} placeholder={t('members.search')} class="w-full rounded-lg border py-2 pl-8 pr-2 text-sm" data-nofl /></div>
					<span class="text-xs text-slate-500">{shown.length} / {members.data?.members.length ?? 0}</span>
				</div>
				<table class="w-full text-sm" data-nofilter>
					<thead class="bg-slate-50 text-left text-xs uppercase tracking-wide text-slate-500"><tr><th class="px-3 py-2">{t('members.list')}</th><th class="px-3 py-2">{t('members.role')}</th><th class="px-3 py-2">{t('members.platforms')}</th><th class="px-3 py-2 text-right"></th></tr></thead>
					<tbody>
						{#each shown as m (m.account_id)}
							<tr class="border-t">
								<td class="px-3 py-2"><div class="flex items-center gap-3">
									<span class="grid h-9 w-9 flex-none place-items-center rounded-full bg-primary-100 text-xs font-semibold text-primary-800">{initials(m)}</span>
									<div class="min-w-0"><div class="truncate font-medium">{m.name}{#if m.email === auth.account?.email}<span class="ml-2 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-normal text-slate-500">{t('members.you')}</span>{/if}</div><div class="truncate text-xs text-slate-500">{m.email}</div></div></div></td>
								<td class="px-3 py-2">
									{#if can('members.users', 'edit')}
										<select class="rounded-lg border px-2 py-1 text-xs" value={m.role_id} onchange={(e) => run(() => api(`/api/company/members/${m.account_id}`, { role_id: (e.target as HTMLSelectElement).value }, 'PATCH'))}>
											{#each rolesList as r}<option value={r.id}>{roleLabel(r.key)}</option>{/each}
										</select>
									{:else}<span class="rounded-full px-2 py-0.5 text-xs {tone[m.role] ?? tone.viewer}">{roleLabel(m.role)}</span>{/if}
								</td>
								<td class="px-3 py-2">
									<div class="flex gap-3" title={m.role === 'owner' ? t('members.platformsOwner') : undefined}>
										{#each PLATFORMS as [p, icon] (p)}
											{@const on = m.platforms.includes(p)}
											<label class="flex items-center gap-1" title={te(`members.platform.${p}`)}>
												<input type="checkbox" checked={on} aria-label={te(`members.platform.${p}`)} disabled={m.role === 'owner' || !can('members.users', 'edit') || (on && m.platforms.length === 1)} onchange={(e) => setPlatform(m, p, e.currentTarget.checked)} />
												<i class="icon-{icon} text-slate-500" aria-hidden="true"></i>
											</label>
										{/each}
									</div>
								</td>
								<td class="px-3 py-2 text-right">{#if can('members.users', 'delete')}<button class="text-red-600 hover:underline" onclick={() => run(() => api(`/api/company/members/${m.account_id}`, undefined, 'DELETE'))}>{t('members.remove')}</button>{/if}</td>
							</tr>
						{:else}
							<tr><td colspan="4" class="px-3 py-8 text-center text-slate-400">{t('members.none')}</td></tr>
						{/each}
					</tbody>
				</table>
			</section>

			<aside class="space-y-4">
				{#if can('members.users', 'create')}
					<form class="space-y-3 rounded-xl border bg-white p-4" onsubmit={invite}>
						<h2 class="flex items-center gap-2 font-medium"><i class="icon-user-plus"></i>{t('members.invite')}</h2>
						<label class="block text-sm">{t('members.email')}<input bind:value={email} type="email" required class="w-full rounded-lg border px-3 py-2" /></label>
						<label class="block text-sm">{t('members.role')}<select bind:value={inviteRole} class="w-full rounded-lg border px-3 py-2">{#each rolesList as r}<option value={r.id}>{roleLabel(r.key)}</option>{/each}</select></label>
						<button class="w-full rounded-lg bg-primary-600 px-3 py-2 text-sm font-medium text-white hover:bg-primary-700">{t('members.invite')}</button>
					</form>
				{/if}
				<div class="rounded-xl border bg-white p-4">
					<h2 class="flex items-center gap-2 text-sm font-medium"><i class="icon-clock"></i>{t('members.pending')}</h2>
					<ul class="mt-2 divide-y text-sm">
						{#each members.data?.invitations ?? [] as i (i.id)}
							<li class="flex items-center justify-between gap-2 py-2"><div class="min-w-0"><div class="truncate">{i.email}</div><div class="text-xs text-slate-500">{roleLabel(rolesList.find((r) => r.id === i.role_id)?.key ?? 'viewer')}</div></div>
								{#if can('members.users', 'delete')}<button class="ic-btn text-red-600" title={t('members.revoke')} aria-label={t('members.revoke')} onclick={() => run(() => api(`/api/company/invitations/${i.id}`, undefined, 'DELETE'))}><i class="icon-x"></i></button>{/if}</li>
						{:else}<li class="py-3 text-center text-xs text-slate-400">{t('members.noInvites')}</li>{/each}
					</ul>
				</div>
			</aside>
		</div>
	{:else if cur}
		<div class="grid gap-4 lg:grid-cols-[15rem_1fr]">
			<nav class="space-y-2">
				{#each rolesList as r (r.id)}
					<button data-noicon class="w-full rounded-xl border bg-white p-3 text-left hover:border-primary-400 {cur.id === r.id ? 'border-primary-600 ring-1 ring-primary-600' : ''}" onclick={() => (roleId = r.id)}>
						<div class="flex items-center justify-between"><span class="font-medium">{roleLabel(r.key)}</span>{#if r.system}<i class="icon-lock text-slate-400" title={t('matrix.locked')}></i>{/if}{#if dirty(r)}<span class="h-2 w-2 rounded-full bg-amber-500" title={t('matrix.unsaved')}></span>{/if}</div>
						<div class="mt-1 flex items-center justify-between text-xs text-slate-500"><span>{memberCount(r.id)} {t('members.list').toLowerCase()}</span><span>{count(r)}/{total}</span></div>
						<div class="mt-1.5 h-1 overflow-hidden rounded bg-slate-100"><div class="h-full bg-primary-500" style="width:{Math.round((count(r) / (total || 1)) * 100)}%"></div></div>
					</button>
				{/each}
			</nav>

			<section class="rounded-xl border bg-white">
				<div class="sticky top-0 z-10 flex flex-wrap items-center gap-2 rounded-t-xl border-b bg-white p-3">
					<div><h2 class="font-semibold">{roleLabel(cur.key)}</h2><p class="text-xs text-slate-500">{te(`role.${cur.key}.desc`)}</p></div>
					<div class="relative ml-auto"><i class="icon-search absolute left-2.5 top-2.5 text-slate-400"></i><input type="search" bind:value={menuFind} placeholder={t('matrix.find')} class="rounded-lg border py-2 pl-8 pr-2 text-sm" data-nofl /></div>
					{#if cur.system}<span class="flex items-center gap-1 rounded-lg bg-slate-100 px-3 py-1.5 text-xs text-slate-600"><i class="icon-lock"></i>{t('matrix.locked')}</span>
					{:else if dirty(cur)}
						<button class="rounded-lg border px-3 py-1.5 text-sm" onclick={() => delete edits[cur.id]}>{t('matrix.reset')}</button>
						<button class="rounded-lg bg-primary-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-primary-700" onclick={() => save(cur)}>{t('matrix.save')}</button>
					{/if}
				</div>
				<div class="overflow-x-auto">
					<table class="w-full text-sm" data-nofilter>
						<thead class="bg-slate-50 text-xs text-slate-500"><tr><th class="px-3 py-2 text-left">{t('matrix.menu')}</th>{#each ACTIONS as a}<th class="w-20 px-2 py-2 text-center"><i class="icon-{ACT_ICON[a]} mr-1"></i>{te(`act.${a}`)}</th>{/each}<th class="w-16 px-2 py-2 text-center">{t('matrix.all')}</th></tr></thead>
						<tbody>
							{#each tree.filter(visible) as g (g.module)}
								{@const all = g.leaves.flatMap(rowKeys)}
								{@const gs = tri(cur, all)}
								<tr class="border-t bg-slate-50/70 font-medium">
									<td class="px-3 py-2">
										<div class="flex items-center gap-2">
											{#if !single(g)}<button class="grid h-5 w-5 place-items-center rounded hover:bg-slate-200" data-noicon aria-label={t('ui.toggle')} onclick={() => toggleOpen(g.module)}><i class="icon-chevron-down transition {collapsed.has(g.module) ? '-rotate-90' : ''}"></i></button>{:else}<span class="w-5"></span>{/if}
											{te(`mod.${g.module}`)}
											<span class="rounded-full bg-white px-2 text-[10px] font-normal text-slate-500 ring-1 ring-slate-200">{all.filter((k) => sel(cur).has(k)).length}/{all.length}</span>
										</div>
									</td>
									{#each ACTIONS as a}
										{@const ks = single(g) ? rowKeys(g.leaves[0]).filter((k) => k.endsWith(`:${a}`)) : colKeys(g, a)}
										<td class="px-2 text-center">{#if ks.length}{@const s = tri(cur, ks)}<input type="checkbox" checked={s === 2} indeterminate={s === 1} disabled={locked(cur)} onchange={() => setKeys(cur, ks, s !== 2)} />{:else}<span class="text-slate-300">–</span>{/if}</td>
									{/each}
									<td class="px-2 text-center"><input type="checkbox" checked={gs === 2} indeterminate={gs === 1} disabled={locked(cur)} onchange={() => setKeys(cur, all, gs !== 2)} /></td>
								</tr>
								{#if !single(g) && !collapsed.has(g.module)}
									{#each g.leaves as l (l.key)}
										{@const ks = rowKeys(l)}
										{@const ls = tri(cur, ks)}
										<tr class="border-t hover:bg-slate-50">
											<td class="py-1.5 pl-12 pr-3 text-slate-700">{te(`perm.${l.key}`)}</td>
											{#each ACTIONS as a}
												<td class="px-2 text-center">{#if acts(l).includes(a)}<input type="checkbox" checked={sel(cur).has(`${l.key}:${a}`)} disabled={locked(cur)} onchange={(e) => setKeys(cur, [`${l.key}:${a}`], (e.target as HTMLInputElement).checked)} />{:else}<span class="text-slate-300">–</span>{/if}</td>
											{/each}
											<td class="px-2 text-center"><input type="checkbox" checked={ls === 2} indeterminate={ls === 1} disabled={locked(cur)} onchange={() => setKeys(cur, ks, ls !== 2)} /></td>
										</tr>
									{/each}
								{/if}
							{/each}
						</tbody>
					</table>
				</div>
			</section>
		</div>
	{/if}
</div>
