<script lang="ts">
	import { onMount } from 'svelte';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { notify } from '#lib/alerts.svelte.ts';
	import { brand, loadBrand, setBrand, toPng, type Brand } from '#lib/brand.svelte.ts';
	import { perms } from '#lib/permissions.svelte.ts';

	let name = $state(''), color = $state(''), headline = $state(''), tagline = $state('');
	// PNG base64; undefined = tidak diubah, '' = hapus
	let images = $state<{ logo?: string; favicon?: string }>({});
	let error = $state(''), busy = $state(false), ready = $state(false);
	const fill = () => { ({ name, color, headline, tagline } = brand); images = {}; };
	onMount(async () => { await loadBrand(); fill(); ready = true; });

	const kinds = [
		{ k: 'logo', w: 600, h: 240, label: 'wl.logo', hint: 'wl.logoHint' },
		{ k: 'favicon', w: 128, h: 128, label: 'wl.favicon', hint: 'wl.faviconHint' }
	] as const satisfies readonly { k: string; w: number; h: number; label: Key; hint: Key }[];
	const preview = (k: 'logo' | 'favicon') => (images[k] === undefined ? brand[k] : images[k] && `data:image/png;base64,${images[k]}`);

	async function pick(e: Event & { currentTarget: HTMLInputElement }, x: (typeof kinds)[number]) {
		const el = e.currentTarget, f = el.files?.[0];
		if (!f) return;
		error = '';
		try { images[x.k] = await toPng(f, x.w, x.h, x.k === 'favicon'); } catch { error = 'prof.photo.bad'; }
		el.value = ''; // memilih berkas yang sama lagi tetap memicu change
	}
	async function save(e: Event) {
		e.preventDefault();
		error = ''; busy = true;
		try {
			setBrand(await api<Brand>('/api/operator/brand', { name, color, headline, tagline, ...images }, 'PUT'));
			fill();
			notify('success', t('common.saved'));
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
	const btn = 'rounded border px-3 py-2 text-sm hover:bg-slate-100';
</script>

<div class="mx-auto max-w-5xl space-y-4 p-8">
	<div>
		<h1 class="text-2xl font-semibold">{t('nav.whitelabel')}</h1>
		<p class="mt-1 text-sm text-slate-500">{t('wl.hint')}</p>
	</div>
	{#if !perms.operator}<p class="text-sm text-red-600" role="alert">{te('err.forbidden')}</p>
	{:else if ready}
		<form class="space-y-4" onsubmit={save}>
			<div class="grid items-start gap-4 lg:grid-cols-2">
				<section class="space-y-5 rounded border bg-white p-4">
					<h2>{t('wl.identity')}</h2>
					<label class="block text-sm">{t('wl.name')}<input bind:value={name} maxlength="40" class="h-10 w-full border px-3" /></label>
					{#each kinds as x (x.k)}
						<div class="flex flex-wrap items-center gap-4">
							<span class="flex h-20 w-40 shrink-0 items-center justify-center rounded-lg border border-slate-200 bg-slate-50 p-2">
								{#if preview(x.k)}<img src={preview(x.k)} alt={t(x.label)} class="{x.k === 'logo' ? 'logo ' : ''}max-h-full max-w-full" />{:else}<span class="text-xs text-slate-500">{t('wl.default')}</span>{/if}
							</span>
							<div class="min-w-48 flex-1 space-y-2">
								<p class="text-sm font-semibold">{t(x.label)}</p>
								<p class="text-xs text-slate-500">{t(x.hint)}</p>
								<div class="flex flex-wrap gap-2">
									<button type="button" class={btn} onclick={(e) => e.currentTarget.parentElement?.querySelector('input')?.click()}><i class="icon-image-up mr-1.5"></i>{t('wl.upload')}</button>
									{#if preview(x.k)}<button type="button" class="{btn} text-red-600" onclick={() => (images[x.k] = '')}><i class="icon-trash-2 mr-1.5"></i>{t('common.delete')}</button>{/if}
									<input type="file" accept="image/*" class="hidden" aria-label={t(x.label)} onchange={(e) => pick(e, x)} />
								</div>
							</div>
						</div>
					{/each}
				</section>
				<div class="space-y-4">
					<section class="rounded border bg-white p-4">
						<h2>{t('wl.color')}</h2>
						<p class="mb-3 text-xs text-slate-500">{t('wl.colorHint')}</p>
						<div class="flex items-center gap-3">
							<input type="color" aria-label={t('wl.color')} value={color || '#2d659a'} oninput={(e) => (color = e.currentTarget.value)} class="h-10 w-16 cursor-pointer border p-1" />
							<span class="flex-1 text-sm tabular-nums">{color || t('wl.default')}</span>
							{#if color}<button type="button" class={btn} onclick={() => (color = '')}><i class="icon-rotate-ccw mr-1.5"></i>{t('wl.useDefault')}</button>{/if}
						</div>
					</section>
					<section class="space-y-4 rounded border bg-white p-4">
						<h2>{t('wl.login')}</h2>
						<p class="text-xs text-slate-500">{t('wl.loginHint')}</p>
						<label class="block text-sm">{t('wl.headline')}<input bind:value={headline} maxlength="100" class="h-10 w-full border px-3" /></label>
						<label class="block text-sm">{t('wl.tagline')}<textarea bind:value={tagline} maxlength="300" rows="3" class="w-full border px-3 py-2"></textarea></label>
					</section>
				</div>
			</div>
			{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
			<button disabled={busy} class="h-9 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>
		</form>
	{:else}<p>{t('common.loading')}</p>{/if}
</div>
