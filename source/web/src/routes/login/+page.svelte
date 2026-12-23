<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { locales, t } from '#lib/i18n/index.svelte.ts';
	import { appName, brand } from '#lib/brand.svelte.ts';
	import { menu } from '#lib/menu.ts';
	import { notify } from '#lib/alerts.svelte.ts';
	import { enterFull } from '#lib/fullscreen.ts';
	import { auth, errKey, goHr, isHr, loadSso, login, ssoShown, ssoText } from '#lib/auth.svelte.ts';

	let email = $state(''), password = $state(''), code = $state('');
	let mfa = $state(false), error = $state(page.url.searchParams.get('error') ? `err.${page.url.searchParams.get('error')}` : ''), busy = $state(false);
	let show = $state(false);
	// Form disembunyikan sampai cara masuknya diketahui, supaya tidak berkedip sebelum pindah ke HR.
	let wait = $state(!auth.account);
	loadSso().then(() => { wait = !auth.account && goHr(page.url.searchParams); });
	const points = ['login.promo.p1', 'login.promo.p2', 'login.promo.p3', 'login.promo.p4'] as const;
	// [ikon, kiri%, atas%, ukuran px, jeda s, durasi s]
	const floats = [['calculator', 8, 12, 42, 0, 9], ['receipt', 84, 9, 36, -2, 7], ['banknote', 88, 46, 40, -4, 10], ['landmark', 5, 52, 44, -1, 8], ['chart-column', 74, 88, 36, -3, 9], ['wallet', 16, 90, 34, -5, 7], ['scale', 91, 28, 34, -2.5, 11], ['percent', 42, 93, 34, -6, 8]] as const;
	// Angka diambil dari menu dan kamus yang ada, jadi selalu sesuai isi aplikasi.
	const items = menu.flatMap((g) => g.items);
	const stats = [
		[menu.find((g) => g.label === 'nav.reports')!.items.length, 'login.promo.reports'],
		[items.filter((i) => i.href.startsWith('/tax/') || i.href === '/payroll').length, 'login.promo.tax'],
		[locales.length, 'login.promo.langs']
	] as const;
	const input = 'h-12 w-full rounded-lg bg-sunken-bordered ps-10 text-[13px] outline-none transition focus:ring-2 focus:ring-primary-400/40';
	// Foto latar ditutup warna merek supaya tulisan putih tetap terbaca.
	const photo = $derived(`linear-gradient(color-mix(in srgb, var(--color-primary-950) 60%, transparent), color-mix(in srgb, var(--color-primary-950) 85%, transparent)), url("${brand.login_bg}") center / cover`);
	const trend = 'M0 58C40 54 60 60 95 46S150 50 185 36S240 44 275 26S335 30 400 8';

	$effect(() => { if (auth.account) goto('/'); });

	async function submit(e: Event) {
		e.preventDefault();
		if (!email.trim() || !password) return (error = 'err.invalid_input');
		busy = true; error = '';
		try {
			mfa = (await login(email.trim(), password, code)).mfa;
			if (!mfa) { enterFull(); notify('success', `${t('alert.welcome')}, ${auth.account?.name ?? ''}`); }
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<svelte:head><title>{brand.name || t('login.heading')}</title></svelte:head>

{#if wait}<p class="p-8" role="status">{t('common.loading')}</p>{:else}
<div class="grid min-h-dvh lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1fr)]">
	<!-- Kiri: panel merek -->
	<section class="brand relative hidden flex-col justify-center gap-8 overflow-hidden px-12 py-10 text-[#fff]/80 lg:flex" style:background={brand.login_bg ? photo : undefined}>
		<div class="dots absolute inset-0" aria-hidden="true"></div>
		{#if !brand.login_bg}<div class="blob -left-24 -top-24 size-96 bg-primary-500/40" aria-hidden="true"></div>
		<div class="blob -bottom-24 -right-24 size-96 bg-primary-400/25" style="animation-delay:-6s" aria-hidden="true"></div>{/if}
		{#each floats as [n, l, tp, size, d, dur] (n)}<i class="icon-{n} float" style="left:{l}%;top:{tp}%;font-size:{size}px;animation-delay:{d}s;animation-duration:{dur}s" aria-hidden="true"></i>{/each}

		<div class="rise relative" style="animation-delay:.2s">
			<h2 class="mb-3 text-[clamp(1.7rem,2.8vw,2.6rem)] font-extrabold leading-[1.15] text-[#fff]">{brand.headline || t('login.promo.headline')}</h2>
			<p class="mb-7 text-[15px] leading-relaxed">{brand.tagline || t('login.promo.body')}</p>
			<div class="rounded-lg border border-[#fff]/10 bg-[#fff]/[0.06] px-5 py-4">
				<div class="flex items-center gap-2 text-[13px] font-semibold text-[#fff]"><span class="dot"></span>{t('login.promo.card')}</div>
				<svg class="my-2.5 block h-[66px] w-full" viewBox="0 0 400 66" preserveAspectRatio="none" fill="none" stroke="var(--lite)" stroke-width="2" aria-hidden="true"><path d={trend} stroke-opacity="0.3" /><path class="run" d={trend} pathLength="100" /></svg>
				<div class="grid grid-cols-3 gap-3">
					{#each stats as [n, key] (key)}<div><b class="block text-2xl tabular-nums text-[#fff]">{n}</b><span class="text-xs">{t(key)}</span></div>{/each}
				</div>
			</div>
		</div>

		<ul class="rise relative grid gap-x-6 gap-y-2.5 text-[13px] text-[#fff] xl:grid-cols-2" style="animation-delay:.4s">
			{#each points as key (key)}<li class="flex items-start gap-2"><i class="icon-circle-check mt-0.5 shrink-0 text-[15px] text-[var(--lite)]"></i>{t(key)}</li>{/each}
		</ul>
	</section>

	<!-- Kanan: form -->
	<div class="side relative flex flex-col items-center justify-center overflow-hidden px-6 pb-6 pt-20">
		<div class="blob -right-20 -top-20 size-72 bg-primary-400/15" aria-hidden="true"></div>
		<div class="blob -bottom-24 -left-24 size-80 bg-primary-400/20" style="animation-delay:-7s" aria-hidden="true"></div>
		<div class="rise relative w-full max-w-[400px]">
			<h1 class={brand.name ? 'text-center text-[26px] font-bold text-slate-900' : 'sr-only'}>{brand.name || t('login.heading')}</h1>
			<img src={brand.logo || '/logo.webp'} alt={appName()} class="logo mx-auto {brand.logo ? 'my-4 h-24 w-64 object-contain' : '-mb-1 w-44 lg:-mb-2 lg:-mt-1 lg:w-64'}" />
			<p class="text-center text-sm text-slate-500">{t('login.lead')}</p>

			{#if ssoShown()}
				<div class="mt-6 grid gap-3 {isHr() ? '' : 'sm:grid-cols-2'}">
					<a href="/auth/eraya/start" data-sveltekit-reload class="btn btn-outline h-10 w-full justify-center gap-2 !px-2 !text-[12.5px]">
						<svg viewBox="0 0 440 510" class="h-4 w-auto" aria-hidden="true"><path fill="currentColor" d="M223 0 306 52 88 180v99l302-177 49 28v52L45 406 0 380V130Z" /><path fill="#FF6900" d="m132 456 307-177v101L217 508Z" /></svg>{t(isHr() ? 'login.hr' : 'login.eraya')}
					</a>
					{#if !isHr()}<a href="/auth/eraya/start?metode=google" data-sveltekit-reload class="btn btn-outline h-10 w-full justify-center gap-2 !px-2 !text-[12.5px]">
						<svg viewBox="0 0 48 48" class="h-4 w-4" aria-hidden="true"><path fill="#EA4335" d="M24 9.5c3.5 0 6.6 1.2 9.1 3.6l6.8-6.8C35.8 2.5 30.3 0 24 0 14.6 0 6.5 5.4 2.6 13.2l7.9 6.2C12.4 13.4 17.7 9.5 24 9.5z" /><path fill="#4285F4" d="M46.5 24.5c0-1.6-.1-2.8-.4-4H24v9h12.7c-.3 2.4-1.7 4.4-3.7 5.8l7.6 5.9c4.4-4.1 5.9-9.7 5.9-16.7z" /><path fill="#FBBC05" d="M10.5 28.6A14.5 14.5 0 0 1 9.7 24c0-1.6.3-3.2.8-4.6l-7.9-6.2A24 24 0 0 0 0 24c0 3.9.9 7.6 2.6 11.2l7.9-6.6z" /><path fill="#34A853" d="M24 48c6.5 0 11.9-2.1 15.9-5.8l-7.6-5.9c-2.1 1.4-4.9 2.3-8.3 2.3-6.3 0-11.6-3.9-13.5-9.9l-7.9 6.6C6.5 42.6 14.6 48 24 48z" /></svg>{t('login.google')}
					</a>{/if}
				</div>
				<div class="flex items-center gap-3 my-6">
					<span class="flex-1 h-px bg-border-subtle"></span>
					<span class="text-[11px] font-medium text-tertiary">{t('login.or')}</span>
					<span class="flex-1 h-px bg-border-subtle"></span>
				</div>
			{/if}

			<form class="space-y-4 mt-6" onsubmit={submit} novalidate>
				{#if error}<p class="text-[12.5px] rounded-lg px-3 py-2 text-[var(--color-danger-600)] bg-[color-mix(in_oklab,var(--color-danger-500)_10%,transparent)]">{ssoText(error)}</p>{/if}

				<!-- Label mengambang memakai mekanisme global (enhance.ts floatPlaceholders): placeholder jadi label yang naik saat diisi. -->
				<div class="relative">
					<label for="email" class="sr-only">{t('login.user')}</label>
					<i class="icon-mail pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-[15px] text-tertiary"></i>
					<input id="email" type="text" bind:value={email} placeholder={t('login.user')} autocomplete="username" autocapitalize="none" spellcheck="false" class="{input} pe-3" />
				</div>

				<div>
					<div class="relative">
						<label for="password" class="sr-only">{t('login.password')}</label>
						<i class="icon-lock pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-[15px] text-tertiary"></i>
						<input id="password" type={show ? 'text' : 'password'} bind:value={password} placeholder={t('login.password')} autocomplete="current-password" class="{input} pe-10" />
						<button type="button" class="absolute end-3 top-1/2 -translate-y-1/2 text-tertiary" aria-label={t('ui.showPass')} onclick={() => (show = !show)}>
							<i class={show ? 'icon-eye-off text-[15px]' : 'icon-eye text-[15px]'}></i>
						</button>
					</div>
					<div class="mt-1.5 text-end"><a href="/forgot-password" class="text-[11.5px] font-semibold text-primary-900">{t('login.forgot')}</a></div>
				</div>

				{#if mfa}
					<div class="relative">
						<label for="code" class="sr-only">{t('login.code')}</label>
						<i class="icon-shield-check pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-[15px] text-tertiary"></i>
						<input id="code" bind:value={code} placeholder={t('login.code')} autocomplete="one-time-code" inputmode="numeric" class="{input} pe-3" />
					</div>
				{/if}

				<button type="submit" disabled={busy} class="btn btn-primary w-full justify-center !text-[13px] disabled:opacity-60">
					{t('login.submit')}<i class={busy ? 'icon-loader-circle animate-spin text-[13px]' : 'icon-arrow-right text-[13px]'}></i>
				</button>
			</form>

			<p class="text-center text-[12.5px] mt-6"><a href="/register" class="font-semibold text-primary-900">{t('login.register')}</a></p>
			{#if !brand.hide_docs}<p class="text-center text-[12px] mt-2"><a href="/docs" class="text-slate-500 hover:underline">{t('api.tabRef')}</a></p>{/if}
			{#if brand.whatsapp || brand.email || brand.terms_url || brand.privacy_url}
				<div class="mt-4 flex flex-wrap justify-center gap-x-4 gap-y-1 text-[12px] text-slate-500">
					{#if brand.whatsapp}<a href="https://wa.me/{brand.whatsapp}" target="_blank" rel="noopener" class="hover:underline"><i class="icon-message-circle mr-1"></i>{t('sup.whatsapp')}</a>{/if}
					{#if brand.email}<a href="mailto:{brand.email}" class="hover:underline"><i class="icon-mail mr-1"></i>{brand.email}</a>{/if}
					{#if brand.terms_url}<a href={brand.terms_url} target="_blank" rel="noopener" class="hover:underline">{t('sup.terms')}</a>{/if}
					{#if brand.privacy_url}<a href={brand.privacy_url} target="_blank" rel="noopener" class="hover:underline">{t('sup.privacy')}</a>{/if}
				</div>
			{/if}
		</div>
	</div>
</div>
{/if}

<style>
	/* Panel ini selalu gelap di kedua tema: primary-400/500/950 tidak dibalik mode gelap (app.css). */
	.brand { --lite: color-mix(in srgb, var(--color-primary-400) 70%, #fff); background: radial-gradient(80% 60% at 100% 0%, color-mix(in srgb, var(--color-primary-400) 30%, transparent), transparent 65%), radial-gradient(60% 50% at 0% 100%, color-mix(in srgb, var(--color-primary-500) 45%, transparent), transparent 70%), var(--color-primary-950); }
	.dots { background: radial-gradient(rgb(255 255 255 / 0.14) 1.2px, transparent 1.6px) 0 0 / 22px 22px; mask-image: radial-gradient(90% 80% at 50% 50%, #000 30%, transparent 100%); }
	.side { background: radial-gradient(circle at 1px 1px, color-mix(in srgb, var(--color-primary-400) 22%, transparent) 1px, transparent 1.4px) 0 0 / 22px 22px, linear-gradient(160deg, var(--color-primary-50), var(--color-white) 55%); }
	.blob { position: absolute; pointer-events: none; border-radius: 999px; filter: blur(64px); animation: drift 14s ease-in-out infinite alternate; }
	.float { position: absolute; pointer-events: none; color: rgb(255 255 255 / 0.1); animation: float ease-in-out infinite alternate; }
	.dot { width: 8px; height: 8px; border-radius: 99px; background: var(--lite); animation: pulse 1.8s infinite; }
	.run { stroke-dasharray: 14 86; stroke-linecap: round; animation: run 5s linear infinite; }
	.rise { animation: rise 0.7s cubic-bezier(0.2, 0.7, 0.2, 1) both; }
	@keyframes drift { to { transform: translate(50px, 40px) scale(1.15); } }
	@keyframes float { from { transform: rotate(-6deg); } to { transform: translate(10px, -22px) rotate(8deg); } }
	@keyframes pulse { 50% { opacity: 0.35; } }
	@keyframes run { from { stroke-dashoffset: 100; } to { stroke-dashoffset: 0; } }
	@keyframes rise { from { opacity: 0; transform: translateY(18px); } }
	@media (prefers-reduced-motion: reduce) { .blob, .float, .dot, .run, .rise { animation: none; } }
</style>
