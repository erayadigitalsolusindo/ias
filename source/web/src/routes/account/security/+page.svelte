<script lang="ts">
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { auth, errKey, loadMe, loadSso, ssoText } from '#lib/auth.svelte.ts';
	import { notify } from '#lib/alerts.svelte.ts';

	let setup = $state<{ secret: string; otpauth_url: string; qr: string } | null>(null);
	let code = $state(''), codes = $state<string[]>([]), copied = $state(''), busy = $state(false);
	let off = $state(false), disPw = $state(''), disCode = $state('');
	let oldPw = $state(''), newPw = $state(''), show = $state(false);
	let error = $state<{ at: 'mfa' | 'pw'; key: string } | null>(null);

	const a = $derived(auth.account);
	loadSso();
	const run = async (at: 'mfa' | 'pw', fn: () => Promise<void>) => {
		error = null; busy = true;
		try { await fn(); } catch (x) { error = { at, key: errKey(x) }; } finally { busy = false; }
	};
	const start = () => run('mfa', async () => { code = ''; setup = await api('/api/me/mfa/setup', {}); });
	const enable = (e: Event) => { e.preventDefault(); run('mfa', async () => {
		codes = (await api<{ recovery_codes: string[] }>('/api/me/mfa/enable', { code })).recovery_codes;
		setup = null; code = ''; await loadMe();
	}); };
	const closeOff = () => { off = false; disPw = disCode = ''; error = null; };
	const disable = (e: Event) => { e.preventDefault(); run('mfa', async () => { await api('/api/me/mfa/disable', { password: disPw, code: disCode }); closeOff(); await loadMe(); }); };
	const changePw = (e: Event) => { e.preventDefault(); run('pw', async () => { await api('/api/me/password', { old: oldPw, new: newPw }); oldPw = newPw = ''; show = false; notify('success', t('sec.pw.saved')); await loadMe(); }); };
	async function copy(text: string, id: string) { await navigator.clipboard?.writeText(text); copied = id; setTimeout(() => (copied = ''), 1500); }
	function download() {
		const url = URL.createObjectURL(new Blob([codes.join('\r\n')], { type: 'text/plain;charset=utf-8' }));
		Object.assign(document.createElement('a'), { href: url, download: 'ias-recovery-codes.txt' }).click();
		URL.revokeObjectURL(url);
	}
	const btn = 'inline-flex items-center rounded border px-3 py-2 text-sm hover:bg-slate-100 disabled:opacity-50';
	const main = 'inline-flex h-11 items-center justify-center rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50';
	const field = 'h-11 w-full rounded border px-3 text-sm';
</script>

{#snippet head(icon: string, title: string, hint: string)}
	<span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-primary-100 text-xl text-primary-900"><i class="icon-{icon}" aria-hidden="true"></i></span>
	<div class="min-w-0 flex-1"><h2 class="font-bold">{title}</h2><p class="mt-0.5 text-sm text-slate-500">{hint}</p></div>
{/snippet}
{#snippet step(n: number, title: string, hint: string)}
	<span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-primary-700 text-xs font-bold text-[#fff]" aria-hidden="true">{n}</span>
	<div class="min-w-0"><p class="text-sm font-semibold">{title}</p><p class="text-xs text-slate-500">{hint}</p></div>
{/snippet}
{#snippet fail(at: 'mfa' | 'pw')}{#if error?.at === at}<p class="flex items-center gap-1.5 text-sm text-red-600" role="alert"><i class="icon-circle-alert"></i>{te(error.key)}</p>{/if}{/snippet}

<div class="flex justify-center px-4 py-6 sm:px-8">
<div class="w-full max-w-5xl space-y-5">
	<div class="relative overflow-hidden rounded-2xl bg-gradient-to-br from-primary-700 to-primary-500 p-6 text-[#fff] sm:p-8">
		<i class="icon-shield-check pointer-events-none absolute -bottom-10 right-4 text-[11rem]! leading-none! opacity-10" aria-hidden="true"></i>
		<a href="/account/profile" class="mb-3 inline-flex items-center gap-1 text-sm opacity-85 hover:underline hover:opacity-100"><i class="icon-chevron-left"></i>{t('nav.profile')}</a>
		<h1 class="text-2xl font-bold text-[#fff]!">{t('sec.title')}</h1>
		<p class="mt-1.5 max-w-xl text-sm opacity-90">{t('sec.lead')}</p>
		{#if a?.has_password}<p class="mt-4 inline-flex items-center gap-2 rounded-full bg-[#ffffff26] px-3 py-1.5 text-sm font-semibold"><i class="icon-{a.mfa_enabled ? 'shield-check' : 'shield-off'}" aria-hidden="true"></i>{t(a.mfa_enabled ? 'sec.level.on' : 'sec.level.off')}</p>{/if}
	</div>

	{#if a}
	<div class="grid grid-cols-1 items-start gap-5 lg:grid-cols-[minmax(0,1fr)_21rem]">
		<section class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
			<div class="flex flex-wrap items-start gap-3 p-5">
				{@render head('smartphone', t('sec.mfa'), a.has_password ? t(a.mfa_enabled ? 'sec.mfa.onHint' : 'sec.mfa.lead') : ssoText('sec.mfa.sso'))}
				{#if a.has_password}<span class="shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold {a.mfa_enabled ? 'bg-green-600/10 text-green-700' : 'bg-slate-100 text-slate-500'}">{t(a.mfa_enabled ? 'sec.mfa.on' : 'sec.mfa.off')}</span>{/if}
			</div>

			{#if codes.length}
				<div class="space-y-4 border-t border-slate-200 p-5">
					<div class="flex gap-3 rounded-xl bg-amber-500/10 p-4">
						<i class="icon-life-buoy text-xl! text-amber-600" aria-hidden="true"></i>
						<div><p class="text-sm font-semibold">{t('sec.codes')}</p><p class="mt-0.5 text-sm text-slate-600">{t('sec.codes.hint')}</p></div>
					</div>
					<ol class="grid grid-cols-1 gap-2 sm:grid-cols-2">
						{#each codes as c, i}<li class="flex items-center gap-3 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm"><span class="w-4 text-right text-xs text-slate-400">{i + 1}</span>{c}</li>{/each}
					</ol>
					<div class="flex flex-wrap items-center gap-2">
						<button type="button" class={btn} onclick={() => copy(codes.join('\n'), 'codes')}><i class="icon-copy mr-1.5"></i>{t(copied === 'codes' ? 'api.copied' : 'api.copy')}</button>
						<button type="button" class={btn} onclick={download}><i class="icon-download mr-1.5"></i>{t('sec.codes.download')}</button>
						<button type="button" class="{main} ml-auto" onclick={() => (codes = [])}><i class="icon-check mr-1.5"></i>{t('sec.codes.done')}</button>
					</div>
				</div>
			{:else if !a.has_password}
				<!-- Tanpa kata sandi, MFA diatur di Eraya. -->
			{:else if a.mfa_enabled}
				<div class="space-y-4 border-t border-slate-200 p-5">
					{#if off}
						<form class="space-y-4" onsubmit={disable}>
							<p class="flex gap-2.5 rounded-xl bg-red-600/10 p-4 text-sm text-red-600"><i class="icon-triangle-alert mt-0.5" aria-hidden="true"></i>{t('sec.mfa.warn')}</p>
							<div class="grid gap-4 sm:grid-cols-2">
								<label class="block text-sm">{t('login.password')}<input bind:value={disPw} type="password" required autocomplete="current-password" class={field} /></label>
								<label class="block text-sm">{t('login.code')}<input bind:value={disCode} required autocomplete="one-time-code" class={field} /></label>
							</div>
							{@render fail('mfa')}
							<div class="flex gap-2">
								<button disabled={busy} class="{btn} text-red-600"><i class="icon-shield-off mr-1.5"></i>{t('sec.mfa.disable')}</button>
								<button type="button" class={btn} onclick={closeOff}><i class="icon-x mr-1.5"></i>{t('common.cancel')}</button>
							</div>
						</form>
					{:else}
						<button type="button" class="{btn} text-red-600" onclick={() => (off = true)}><i class="icon-shield-off mr-1.5"></i>{t('sec.mfa.disable')}</button>
					{/if}
				</div>
			{:else if setup}
				<form class="space-y-6 border-t border-slate-200 p-5" onsubmit={enable}>
					<div class="flex gap-3">{@render step(1, t('sec.step1'), t('sec.step1.hint'))}</div>
					<div>
						<div class="flex gap-3">{@render step(2, t('sec.step2'), t('sec.step2.hint'))}</div>
						<div class="mt-4 flex flex-col items-center gap-5 sm:flex-row sm:pl-10">
							<!-- Latar selalu putih: kode QR gelap-di-atas-terang, juga pada mode gelap. -->
							<img src={setup.qr} alt={t('sec.step2')} width="176" height="176" class="h-44 w-44 shrink-0 rounded-xl border border-slate-200 bg-[#fff] p-2" />
							<div class="w-full min-w-0">
								<p class="text-xs text-slate-500">{t('sec.key')}</p>
								<code class="mt-2 block break-words rounded-lg bg-slate-100 p-3 text-sm font-semibold tracking-wider">{setup.secret.match(/.{1,4}/g)?.join(' ')}</code>
								<button type="button" class="{btn} mt-2" onclick={() => copy(setup!.secret, 'key')}><i class="icon-copy mr-1.5"></i>{t(copied === 'key' ? 'api.copied' : 'api.copy')}</button>
							</div>
						</div>
					</div>
					<div>
						<div class="flex gap-3">{@render step(3, t('sec.step3'), t('sec.step3.hint'))}</div>
						<div class="mt-4 space-y-3 sm:pl-10">
							<input value={code} oninput={(e) => (code = e.currentTarget.value = e.currentTarget.value.replace(/\D/g, '').slice(0, 6))} data-nofl inputmode="numeric" autocomplete="one-time-code" placeholder="000000" aria-label={t('sec.step3')} class="h-14 w-full max-w-64 rounded-xl border text-center font-mono text-2xl! font-bold tracking-[0.4em]" />
							{@render fail('mfa')}
							<div class="flex flex-wrap gap-2">
								<button disabled={busy || code.length !== 6} class={main}><i class="icon-shield-check mr-1.5"></i>{t('sec.mfa.start')}</button>
								<button type="button" class={btn} onclick={() => { setup = null; error = null; }}><i class="icon-x mr-1.5"></i>{t('common.cancel')}</button>
							</div>
						</div>
					</div>
				</form>
			{:else}
				<div class="space-y-5 border-t border-slate-200 p-5">
					<ol class="grid gap-4 sm:grid-cols-3">
						{#each [['smartphone', t('sec.step1')], ['qr-code', t('sec.step2')], ['square-asterisk', t('sec.step3')]] as [icon, text], i}
							<li class="rounded-xl border border-slate-200 bg-slate-50 p-4"><span class="flex items-center justify-between text-primary-900"><i class="icon-{icon} text-2xl!" aria-hidden="true"></i><span class="text-xs font-bold opacity-60">{i + 1}</span></span><p class="mt-3 text-sm font-semibold">{text}</p></li>
						{/each}
					</ol>
					{@render fail('mfa')}
					<button type="button" disabled={busy} class={main} onclick={start}><i class="icon-shield-check mr-1.5"></i>{t('sec.mfa.start')}</button>
				</div>
			{/if}
		</section>

		<section class="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
			{#if a.hr_managed}
			<div class="flex items-start gap-3">{@render head('key-round', t('sec.pw'), t('err.managed_by_hr'))}</div>
			{:else}
			<div class="flex items-start gap-3">{@render head('key-round', t(a.has_password ? 'sec.pw' : 'sec.pw.create'), t('sec.pw.hint'))}</div>
			<form class="mt-5 space-y-4" onsubmit={changePw}>
				<input type="text" autocomplete="username" value={a.email} class="hidden" readonly />
				{#if a.has_password}<label class="block text-sm">{t('sec.pw.old')}<input bind:value={oldPw} type={show ? 'text' : 'password'} required autocomplete="current-password" class={field} /></label>{/if}
				<label class="block text-sm">{t('reset.new')}<input bind:value={newPw} type={show ? 'text' : 'password'} required minlength="10" maxlength="128" autocomplete="new-password" class={field} /></label>
				<button type="button" class="inline-flex items-center gap-1.5 text-sm text-orange-700 hover:underline" aria-pressed={show} onclick={() => (show = !show)}><i class="icon-{show ? 'eye-off' : 'eye'}"></i>{t('ui.showPass')}</button>
				{@render fail('pw')}
				<button disabled={busy} class="{main} w-full"><i class="icon-save mr-1.5"></i>{t('sec.pw.save')}</button>
			</form>
			{/if}
		</section>
	</div>
	{/if}
</div>
</div>
