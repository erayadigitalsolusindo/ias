<script lang="ts">
	import { useQueryClient } from '@tanstack/svelte-query';
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { errKey } from '#lib/auth.svelte.ts';
	import { notify } from '#lib/alerts.svelte.ts';
	import { toImage } from '#lib/brand.svelte.ts';
	import { can } from '#lib/permissions.svelte.ts';
	import ImageField from '#lib/ImageField.svelte';
	import { letterheadQuery, png } from '#lib/letterhead.ts';

	const qc = useQueryClient();
	const q = letterheadQuery();
	const edit = $derived(can('company.profile', 'edit'));
	let f = $state({ address: '', contact: '', signer_name: '', signer_title: '' });
	// PNG base64; undefined = tidak diubah, '' = hapus
	let images = $state<{ logo?: string; signature?: string }>({});
	let error = $state(''), busy = $state(false), loaded = false;
	$effect(() => {
		if (!q.data || loaded) return; // pemuatan ulang di latar tidak menimpa isian yang sedang diketik
		const { logo: _l, signature: _s, ...text } = q.data;
		f = text; loaded = true;
	});
	async function pick(k: 'logo' | 'signature', file: File, w: number, h: number) {
		error = '';
		try { images[k] = await toImage(file, w, h); } catch { error = 'prof.photo.bad'; }
	}
	async function save(e: Event) {
		e.preventDefault();
		error = ''; busy = true;
		try {
			await api('/api/company/letterhead', { ...f, ...images }, 'PUT');
			await qc.invalidateQueries({ queryKey: ['letterhead'] });
			images = {};
			notify('success', t('common.saved'));
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
</script>

<form class="space-y-4 rounded border bg-white p-4" onsubmit={save}>
	<h2 class="font-semibold">{t('lh.title')}</h2>
	<p class="text-xs text-slate-500">{t('lh.hint')}</p>
	{#if q.error}<p class="text-sm text-red-600" role="alert">{te(errKey(q.error))}</p>{/if}
	<fieldset disabled={!edit || !q.data} class="grid items-start gap-6 lg:grid-cols-2">
		<div class="space-y-4">
			<ImageField label={t('lh.logo')} hint={t('lh.logoHint')} outline src={png(images.logo ?? q.data?.logo)} onpick={(x) => pick('logo', x, 600, 240)} onremove={() => (images.logo = '')} />
			<label class="block text-sm">{t('lh.address')}<textarea bind:value={f.address} maxlength="300" rows="3" class="w-full border px-3 py-2"></textarea></label>
			<label class="block text-sm">{t('lh.contact')}<input bind:value={f.contact} maxlength="150" class="h-10 w-full border px-3" /></label>
		</div>
		<div class="space-y-4">
			<ImageField label={t('lh.signature')} hint={t('lh.signatureHint')} outline src={png(images.signature ?? q.data?.signature)} onpick={(x) => pick('signature', x, 400, 160)} onremove={() => (images.signature = '')} />
			<label class="block text-sm">{t('lh.signer')}<input bind:value={f.signer_name} maxlength="100" class="h-10 w-full border px-3" /></label>
			<label class="block text-sm">{t('lh.signerTitle')}<input bind:value={f.signer_title} maxlength="100" class="h-10 w-full border px-3" /></label>
		</div>
	</fieldset>
	{#if error}<p class="text-sm text-red-600" role="alert">{te(error)}</p>{/if}
	{#if edit}<button disabled={busy || !q.data} class="h-9 rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50">{t('common.save')}</button>{/if}
</form>
