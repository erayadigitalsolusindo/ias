<script lang="ts">
	import { onMount } from 'svelte';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey, hrBrand, loadSso } from '#lib/auth.svelte.ts';
	import { notify } from '#lib/alerts.svelte.ts';
	import { brand, loadBrand, setBrand, toImage, type Brand } from '#lib/brand.svelte.ts';
	import { perms } from '#lib/permissions.svelte.ts';
	import ImageField from '#lib/ImageField.svelte';

	type Img = 'logo' | 'favicon' | 'login_bg';
	let f = $state<Omit<Brand, Img>>({ ...brand });
	// base64; undefined = tidak diubah, '' = hapus
	let images = $state<Partial<Record<Img, string>>>({});
	let error = $state(''), busy = $state(false), ready = $state(false);
	const fill = () => { const { logo: _l, favicon: _f, login_bg: _b, ...text } = $state.snapshot(brand); f = text; images = {}; };
	onMount(async () => { await Promise.all([loadBrand(), loadSso()]); fill(); ready = true; });

	const preview = (k: Img) => (images[k] === undefined ? brand[k] : images[k] && `data:image/${k === 'login_bg' ? 'jpeg' : 'png'};base64,${images[k]}`);
	async function pick(k: Img, run: Promise<string>) {
		error = '';
		try { images[k] = await run; } catch { error = 'prof.photo.bad'; }
	}
	async function save(e: Event) {
		e.preventDefault();
		error = ''; busy = true;
		try {
			setBrand(await api<Brand>('/api/operator/brand', { ...f, ...images }, 'PUT'));
			fill();
			notify('success', t('common.saved'));
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<div>
		<h1 class="text-2xl font-semibold">{t('nav.whitelabel')}</h1>
		<p class="mt-1 text-sm text-slate-500">{t('wl.hint')}</p>
	</div>
	{#if !perms.operator}<p class="text-sm text-red-600" role="alert">{te('err.forbidden')}</p>
	{:else if ready && hrBrand()}<p class="rounded border bg-white p-4 text-sm">{t('err.BRAND_MANAGED_BY_HR')} <a href={hrBrand()} target="_top" class="font-semibold text-primary-900 underline">{t('company.hrEdit')}</a></p>
	{:else if ready}
		<form class="space-y-4" onsubmit={save}>
			<div class="grid items-start gap-4 lg:grid-cols-2">
				<div class="space-y-4">
					<section class="space-y-5 rounded border bg-white p-4">
						<h2>{t('wl.identity')}</h2>
						<label class="block text-sm">{t('wl.name')}<input bind:value={f.name} maxlength="40" class="h-10 w-full border px-3" /><span class="mt-1 block text-xs font-normal normal-case text-slate-500">{t('wl.nameHint')}</span></label>
						<ImageField label={t('wl.logo')} hint={t('wl.logoHint')} outline src={preview('logo')} onpick={(x) => pick('logo', toImage(x, 600, 240))} onremove={() => (images.logo = '')} />
						<ImageField label={t('wl.favicon')} hint={t('wl.faviconHint')} src={preview('favicon')} onpick={(x) => pick('favicon', toImage(x, 128, 128, 'png', true))} onremove={() => (images.favicon = '')} />
					</section>
					<section class="space-y-4 rounded border bg-white p-4">
						<h2>{t('wl.support')}</h2>
						<p class="text-xs text-slate-500">{t('wl.supportHint')}</p>
						<label class="block text-sm">{t('wl.whatsapp')}<input bind:value={f.whatsapp} type="tel" maxlength="20" class="h-10 w-full border px-3" /></label>
						<label class="block text-sm">{t('wl.email')}<input bind:value={f.email} type="email" maxlength="254" class="h-10 w-full border px-3" /></label>
						<label class="block text-sm">{t('wl.termsUrl')}<input bind:value={f.terms_url} type="url" maxlength="300" class="h-10 w-full border px-3" /></label>
						<label class="block text-sm">{t('wl.privacyUrl')}<input bind:value={f.privacy_url} type="url" maxlength="300" class="h-10 w-full border px-3" /></label>
					</section>
				</div>
				<div class="space-y-4">
					<section class="rounded border bg-white p-4">
						<h2>{t('wl.color')}</h2>
						<p class="mb-3 text-xs text-slate-500">{t('wl.colorHint')}</p>
						<div class="flex items-center gap-3">
							<input type="color" aria-label={t('wl.color')} value={f.color || '#2d659a'} oninput={(e) => (f.color = e.currentTarget.value)} class="h-10 w-16 cursor-pointer border p-1" />
							<span class="flex-1 text-sm tabular-nums">{f.color || t('wl.default')}</span>
							{#if f.color}<button type="button" class="rounded border px-3 py-2 text-sm hover:bg-slate-100" onclick={() => (f.color = '')}><i class="icon-rotate-ccw mr-1.5"></i>{t('wl.useDefault')}</button>{/if}
						</div>
					</section>
					<section class="space-y-4 rounded border bg-white p-4">
						<h2>{t('wl.login')}</h2>
						<p class="text-xs text-slate-500">{t('wl.loginHint')}</p>
						<label class="block text-sm">{t('wl.headline')}<input bind:value={f.headline} maxlength="100" class="h-10 w-full border px-3" /></label>
						<label class="block text-sm">{t('wl.tagline')}<textarea bind:value={f.tagline} maxlength="300" rows="3" class="w-full border px-3 py-2"></textarea></label>
						<ImageField label={t('wl.loginBg')} hint={t('wl.loginBgHint')} src={preview('login_bg')} onpick={(x) => pick('login_bg', toImage(x, 1600, 1600, 'jpeg'))} onremove={() => (images.login_bg = '')} />
						<label class="flex items-start gap-2 text-sm"><input type="checkbox" bind:checked={f.hide_sso} class="mt-0.5" /><span>{t('wl.hideSso')}<span class="block text-xs font-normal normal-case text-slate-500">{t('wl.hideSsoHint')}</span></span></label>
						<label class="flex items-start gap-2 text-sm"><input type="checkbox" bind:checked={f.hide_docs} class="mt-0.5" /><span>{t('wl.hideDocs')}</span></label>
					</section>
				</div>
			</div>
			{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
			<button disabled={busy} class="h-9 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>
		</form>
	{:else}<p>{t('common.loading')}</p>{/if}
</div>
