<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { auth, errKey, loadMe, loadSso, ssoShown, ssoText } from '#lib/auth.svelte.ts';
	import { ask, notify } from '#lib/alerts.svelte.ts';
	import { co } from '#lib/company.svelte.ts';
	import { setViewCurrency, view, viewCodes } from '#lib/viewCurrency.svelte.ts';
	import Avatar from '#lib/Avatar.svelte';
	import AvatarCrop from '#lib/AvatarCrop.svelte';

	let error = $state(''), info = $state(''), pw = $state(''), askPw = $state(false);
	let name = $state(''), editing = $state(false), busy = $state(false);
	let picker = $state<HTMLInputElement>(), crop = $state<AvatarCrop>();
	onMount(async () => {
		const q = page.url.searchParams;
		if (q.get('linked')) info = 'prof.linkedOk';
		if (q.get('error')) error = `err.${q.get('error')}`;
		await Promise.all([loadSso(), loadMe()]);
	});
	async function run(fn: () => Promise<void>) {
		error = info = '';
		busy = true;
		try {
			await fn();
			await loadMe();
			if (window.parent !== window) (window.parent as any).__siakMe?.(); // nama/foto di bilah atas jendela induk ikut berubah
			return true;
		} catch (x) { error = errKey(x); return false; } finally { busy = false; }
	}
	const link = () => run(async () => { location.href = (await api<{ url: string }>('/api/me/eraya/link', {})).url; });
	const unlink = () => run(() => api('/api/me/eraya', undefined, 'DELETE'));
	const removePw = () => run(async () => { await api('/api/me/password', { password: pw }, 'DELETE'); pw = ''; askPw = false; });
	let pinOpen = $state(false), pinOld = $state(''), pinNew = $state(''), pinRep = $state('');
	const digits = (v: string) => v.replace(/\D/g, '').slice(0, 6);
	async function savePin(e: Event) {
		e.preventDefault();
		if (!/^\d{6}$/.test(pinNew)) return (error = 'prof.pinFormat');
		if (pinNew !== pinRep) return (error = 'prof.pinMismatch');
		if (await run(() => api('/api/me/pin', { old: pinOld, new: pinNew }, 'PUT'))) {
			pinOpen = false; pinOld = pinNew = pinRep = '';
			notify('success', t('prof.pinSaved'));
		}
	}

	async function saveIdle(action: 'lock' | 'logout', minutes: number) {
		if (await run(() => api('/api/me/idle', { action, minutes }, 'PUT'))) notify('success', t('common.saved'));
		else notify('danger', te(error));
	}

	async function saveName(e: Event) {
		e.preventDefault();
		if (await run(() => api('/api/me/', { name }, 'PATCH'))) { editing = false; notify('success', t('common.saved')); }
	}
	async function pick(e: Event & { currentTarget: HTMLInputElement }) {
		const f = e.currentTarget.files?.[0];
		e.currentTarget.value = ''; // memilih berkas yang sama lagi tetap memicu change
		if (!f) return;
		error = '';
		try { await crop!.open(f); } catch { error = 'prof.photo.bad'; }
	}
	async function savePhoto(image: string) {
		const ok = await run(() => api('/api/me/avatar', { image }, 'PUT'));
		notify(ok ? 'success' : 'danger', ok ? t('prof.photo.saved') : te(error));
		return ok;
	}
	async function removePhoto() {
		if (await ask(t('prof.photo.ask'))) await run(() => api('/api/me/avatar', undefined, 'DELETE'));
	}

	const a = $derived(auth.account);
	const eraya = $derived(ssoShown());
	const since = $derived(a ? new Intl.DateTimeFormat(i18n.locale, { day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(a.created_at)) : '');
	const checks = $derived(a ? [
		{ ok: !!a.avatar, text: t('prof.check.photo') },
		...(a.hr_managed ? [] : [{ ok: a.has_password, text: t('prof.check.password') }]),
		...(a.has_password && !a.hr_managed ? [{ ok: a.mfa_enabled, text: t('prof.check.mfa') }] : []),
		...(eraya || a.eraya_linked ? [{ ok: a.eraya_linked, text: ssoText('prof.check.eraya') }] : [])
	] : []);
	const done = $derived(checks.filter((c) => c.ok).length);
	const btn = 'rounded border px-3 py-2 text-sm hover:bg-slate-100 disabled:opacity-50';
</script>

{#snippet badge(ok: boolean, text: string)}<span class="shrink-0 rounded px-2 py-0.5 text-xs {ok ? 'bg-green-600/10 text-green-700' : 'bg-slate-100 text-slate-500'}">{text}</span>{/snippet}
{#snippet method(icon: string, title: string, hint: string, ok: boolean, state: string)}
	<div class="flex items-center gap-3">
		<span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary-100 text-lg text-primary-900"><i class="icon-{icon}" aria-hidden="true"></i></span>
		<div class="min-w-0 flex-1"><p class="text-sm font-semibold">{title}</p><p class="text-xs text-slate-500">{hint}</p></div>
		{@render badge(ok, state)}
	</div>
{/snippet}

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<h1 class="text-2xl font-semibold">{t('prof.title')}</h1>
	{#if error}<p class="text-sm text-red-600" role="alert">{ssoText(error)}</p>{/if}
	{#if info}<p class="text-sm text-green-700" role="status">{ssoText(info)}</p>{/if}

	{#if a}
		<div class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
			<div class="h-28 bg-gradient-to-br from-primary-700 to-primary-400"></div>
			<div class="flex flex-col items-center gap-4 px-6 pb-6 text-center sm:flex-row sm:items-end sm:text-left">
				<div class="relative -mt-14 shrink-0">
					<Avatar class="h-28 w-28 border-4 border-white text-3xl shadow-md" />
					<button type="button" class="absolute bottom-0 right-0 flex h-9 w-9 items-center justify-center rounded-full border-2 border-white bg-primary-700 text-[#fff] hover:bg-primary-500" title={t('prof.photo.change')} aria-label={t('prof.photo.change')} onclick={() => picker?.click()}><i class="icon-camera"></i></button>
				</div>
				<div class="min-w-0 flex-1 sm:pt-3">
					<p class="break-words text-xl font-bold">{a.name}</p>
					<p class="break-all text-sm text-slate-500">{a.email}</p>
				</div>
				<div class="flex flex-wrap justify-center gap-2">
					<button type="button" class={btn} onclick={() => picker?.click()}><i class="icon-image-up mr-1.5"></i>{t(a.avatar ? 'prof.photo.change' : 'prof.photo.add')}</button>
					{#if a.avatar}<button type="button" disabled={busy} class="{btn} text-red-600" onclick={removePhoto}><i class="icon-trash-2 mr-1.5"></i>{t('prof.photo.remove')}</button>{/if}
				</div>
				<input bind:this={picker} type="file" accept="image/*" class="hidden" onchange={pick} />
			</div>
		</div>

		<div class="grid items-start gap-4 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_20rem]">
			<div class="space-y-4">
				<section class="rounded border bg-white p-4">
					<h2>{t('prof.info')}</h2>
					<dl class="divide-y divide-slate-100 text-sm">
						<div class="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
							<dt class="w-36 text-slate-500">{t('prof.name')}</dt>
							<dd class="min-w-0 flex-1">
								{#if editing}
									<form class="flex flex-wrap gap-2" onsubmit={saveName}>
										<!-- svelte-ignore a11y_autofocus -->
										<input bind:value={name} required maxlength="120" autocomplete="name" autofocus aria-label={t('prof.name')} class="h-9 min-w-40 flex-1 border px-3" />
										<button disabled={busy || !name.trim()} class="h-9 rounded bg-orange-600 px-3 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>
										<button type="button" class="h-9 rounded border px-3 text-sm hover:bg-slate-100" onclick={() => (editing = false)}>{t('common.cancel')}</button>
									</form>
								{:else}
									<div class="flex items-center justify-between gap-3"><span class="break-words font-medium">{a.name}</span><button type="button" class="text-sm text-orange-700 hover:underline" onclick={() => { name = a.name; editing = true; }}>{t('common.edit')}</button></div>
								{/if}
							</dd>
						</div>
						<div class="flex flex-wrap items-center gap-x-4 gap-y-1 py-3"><dt class="w-36 text-slate-500">{t('prof.email')}</dt><dd class="min-w-0 flex-1 break-all font-medium">{a.email}</dd></div>
						<div class="flex flex-wrap items-center gap-x-4 gap-y-1 py-3"><dt class="w-36 text-slate-500">{t('prof.since')}</dt><dd class="min-w-0 flex-1 font-medium">{since}</dd></div>
					</dl>
				</section>

				<section class="rounded border bg-white p-4">
					<h2>{t('prof.methods')}</h2>
					<div class="divide-y divide-slate-100">
						{#if eraya || a.eraya_linked}<div class="space-y-3 py-3">
							{@render method('log-in', ssoText('prof.eraya'), ssoText('prof.erayaHint'), a.eraya_linked, t(a.eraya_linked ? 'prof.linked' : 'prof.notlinked'))}
							{#if a.hr_managed}
								<p class="text-xs text-slate-500">{t('err.managed_by_hr')}</p>
							{:else if a.eraya_linked}
								<button class={btn} disabled={busy || !a.has_password} onclick={unlink}><i class="icon-unlink mr-1.5"></i>{ssoText('prof.unlink')}</button>
								{#if !a.has_password}<p class="text-xs text-slate-500">{t('prof.setpw')}</p>{/if}
							{:else if eraya}
								<button class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700" onclick={link}><i class="icon-link mr-1.5"></i>{ssoText('prof.link')}</button>
							{/if}
						</div>{/if}
						{#if !a.hr_managed}<div class="space-y-3 py-3">
							{@render method('key-round', t('prof.password'), t('prof.passwordHint'), a.has_password, t(a.has_password ? 'prof.linked' : 'prof.notlinked'))}
							{#if a.has_password}
								{#if askPw}
									<form class="flex flex-wrap gap-2" onsubmit={(e) => { e.preventDefault(); removePw(); }}>
										<input type="password" bind:value={pw} required autocomplete="current-password" aria-label={t('prof.confirmPw')} placeholder={t('prof.confirmPw')} class="min-w-56 flex-1 rounded border px-3 py-2 text-sm" />
										<button disabled={busy} class="{btn} text-red-600"><i class="icon-unlink mr-1.5"></i>{t('prof.removepw')}</button>
										<button type="button" class={btn} onclick={() => { askPw = false; pw = ''; }}>{t('common.cancel')}</button>
									</form>
								{:else if a.eraya_linked}
									<button class={btn} onclick={() => (askPw = true)}><i class="icon-unlink mr-1.5"></i>{t('prof.removepw')}</button>
								{/if}
							{/if}
						</div>{/if}
						<div class="space-y-3 pt-3">
							{@render method('shield-check', t('sec.mfa'), a.has_password ? t('prof.mfaHint') : ssoText('sec.mfa.sso'), a.mfa_enabled, t(a.mfa_enabled ? 'sec.mfa.on' : 'sec.mfa.off'))}
							<a href="/account/security" class="inline-flex items-center rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700"><i class="icon-shield-check mr-1.5"></i>{t('prof.security')}</a>
						</div>
					</div>
				</section>
				<section class="rounded border bg-white p-4">
					<div class="space-y-3">
						{@render method('lock-keyhole', t('prof.pin'), t('prof.pinHint'), a.has_pin, t(a.has_pin ? 'prof.pinSet' : 'prof.pinUnset'))}
						{#if pinOpen}
							<form class="grid gap-2 sm:grid-cols-3" onsubmit={savePin}>
								{#if a.has_pin}<input type="password" inputmode="numeric" maxlength="6" autocomplete="off" bind:value={pinOld} oninput={() => (pinOld = digits(pinOld))} aria-label={t('prof.pinOld')} placeholder={t('prof.pinOld')} class="rounded border px-3 py-2 text-sm tracking-widest" />{/if}
								<input type="password" inputmode="numeric" maxlength="6" autocomplete="off" bind:value={pinNew} oninput={() => (pinNew = digits(pinNew))} aria-label={t('prof.pinNew')} placeholder={t('prof.pinNew')} class="rounded border px-3 py-2 text-sm tracking-widest" />
								<input type="password" inputmode="numeric" maxlength="6" autocomplete="off" bind:value={pinRep} oninput={() => (pinRep = digits(pinRep))} aria-label={t('prof.pinConfirm')} placeholder={t('prof.pinConfirm')} class="rounded border px-3 py-2 text-sm tracking-widest" />
								{#if error}<p class="text-sm text-red-600 sm:col-span-3">{te(error)}</p>{/if}
								<div class="flex gap-2 sm:col-span-3">
									<button disabled={busy} class="rounded bg-orange-600 px-3 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>
									<button type="button" class={btn} onclick={() => { pinOpen = false; pinOld = pinNew = pinRep = ''; }}>{t('common.cancel')}</button>
								</div>
							</form>
						{:else}
							<button class={btn} onclick={() => (pinOpen = true)}><i class="icon-lock-keyhole mr-1.5"></i>{t(a.has_pin ? 'prof.pinChange' : 'prof.pinCreate')}</button>
						{/if}
					</div>
				</section>
				<section class="rounded border bg-white p-4">
					<h2>{t('cur.title')}</h2>
					<p class="mb-3 text-xs text-slate-500">{t('cur.hint')}</p>
					<select class="h-9 w-72 max-w-full rounded border px-3 text-sm" aria-label={t('cur.title')} value={view.code} onchange={(e) => { setViewCurrency(e.currentTarget.value); notify('success', t('common.saved')); }}>
						{#each viewCodes as c}<option value={c}>{c} · {new Intl.DisplayNames(i18n.locale, { type: 'currency' }).of(c)}</option>{/each}
					</select>
				</section>
				<section class="rounded border bg-white p-4">
					<h2>{t('prof.idle')}</h2>
					<p class="mb-3 text-xs text-slate-500">{t('prof.idleHint')}</p>
					<label class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm"><span class="text-slate-500">{t('prof.idleAfter')}</span>
						<select class="h-9 w-40 rounded border px-3" disabled={busy} value={a.idle_minutes} onchange={(e) => saveIdle(a.idle_action, Number(e.currentTarget.value))}>
							{#each [...new Set([5, 10, 15, 30, 60, 120, 240, 480, a.idle_minutes])].sort((x, y) => x - y) as m}<option value={m}>{m} {t('prof.minutes')}</option>{/each}
						</select>
					</label>
					<div class="grid gap-2 sm:grid-cols-2" role="radiogroup" aria-label={t('prof.idle')}>
						{#each [{ v: 'lock', title: t('prof.idleLock'), hint: t('prof.idleLockHint') }, { v: 'logout', title: t('prof.idleLogout'), hint: t('prof.idleLogoutHint') }] as const as o}
							{@const on = a.idle_action === o.v}
							<button type="button" role="radio" aria-checked={on} disabled={busy} class="flex items-start gap-3 rounded-lg border p-3 text-left {on ? 'border-primary-400 bg-primary-100' : 'border-slate-200 hover:bg-primary-50'}" onclick={() => { if (!on) saveIdle(o.v, a.idle_minutes); }}>
								<i class="{on ? 'icon-circle-check text-primary-900' : 'icon-circle text-slate-400'} mt-0.5 text-base" aria-hidden="true"></i>
								<span><span class="block text-sm font-semibold">{o.title}</span><span class="block text-xs text-slate-500">{o.hint}</span></span>
							</button>
						{/each}
					</div>
					{#if a.idle_action === 'lock' && !a.has_pin}<p class="mt-3 text-xs font-medium text-amber-600"><i class="icon-triangle-alert mr-1" aria-hidden="true"></i>{t('prof.idleNoPin')}</p>{/if}
				</section>
			</div>

			<div class="space-y-4">
				<section class="rounded border bg-white p-4">
					<h2>{t('prof.complete')}</h2>
					<div class="flex items-center gap-3">
						<div class="h-2 flex-1 overflow-hidden rounded-full bg-slate-100" role="progressbar" aria-label={t('prof.complete')} aria-valuemin="0" aria-valuemax={checks.length} aria-valuenow={done}><div class="h-full rounded-full bg-primary-600 transition-[width]" style="width:{(done / checks.length) * 100}%"></div></div>
						<span class="text-sm font-semibold tabular-nums">{done}/{checks.length}</span>
					</div>
					<ul class="mt-3 space-y-2 text-sm">
						{#each checks as c}<li class="flex items-center gap-2 {c.ok ? '' : 'text-slate-500'}"><i class="{c.ok ? 'icon-circle-check text-green-700' : 'icon-circle text-slate-400'} text-base!" aria-hidden="true"></i><span class="sr-only">{t(c.ok ? 'prof.check.yes' : 'prof.check.no')}</span>{c.text}</li>{/each}
					</ul>
				</section>

				<section class="rounded border bg-white p-4">
					<h2>{t('prof.companies')} ({co.list.length})</h2>
					<ul class="-my-1 max-h-80 divide-y divide-slate-100 overflow-y-auto">
						{#each co.list as c (c.id)}
							<li class="flex items-center gap-3 py-2.5">
								<span class="flex h-9 w-12 shrink-0 items-center justify-center truncate rounded-lg bg-primary-100 px-1 text-[11px] font-bold text-primary-900">{c.code}</span>
								<div class="min-w-0 flex-1"><p class="truncate text-sm font-medium" title={c.name}>{c.name}</p><p class="text-xs text-slate-500">{te(`role.${c.role}`)}</p></div>
								{#if c.id === co.active}{@render badge(true, t('prof.active'))}{/if}
							</li>
						{:else}<li class="py-2 text-sm text-slate-500">{t('company.none')}</li>{/each}
					</ul>
				</section>
			</div>
		</div>
	{/if}
</div>

<AvatarCrop bind:this={crop} onsave={savePhoto} />
