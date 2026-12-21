<script lang="ts">
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { LANGS, type Lang } from '#lib/devdocs.ts';
	import ApiReference from '../settings/api/ApiReference.svelte';
	import WebhookDocs from '../settings/api/WebhookDocs.svelte';

	// Dokumentasi publik (tanpa login): hanya teks statis, tidak memanggil API.
	const base = location.origin;
	let tab = $state<'ref' | 'hooks'>('ref');
	let lang = $state<Lang>('cURL'), copied = $state('');
	async function copy(text: string, id: string) { await navigator.clipboard?.writeText(text); copied = id; setTimeout(() => (copied = ''), 1500); }
	const TABS: [typeof tab, string, string][] = [['ref', 'api.tabRef', 'icon-book-open'], ['hooks', 'api.webhooks', 'icon-webhook']];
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

{#snippet langTabs(cur: Lang, set: (l: Lang) => void)}
	<div class="mb-2 flex flex-wrap gap-1">
		{#each LANGS as l}<button data-noicon style="text-transform:none" class="rounded-full border px-3 py-1 text-xs {cur === l ? 'border-primary-600 bg-primary-600 text-white' : 'hover:bg-slate-100'}" onclick={() => set(l)}>{l}</button>{/each}
	</div>
{/snippet}

<svelte:head><title>{te(tab === 'ref' ? 'api.tabRef' : 'api.webhooks')}</title></svelte:head>

<div class="mx-auto max-w-6xl space-y-4 p-4 sm:p-6">
	<div class="flex gap-1 overflow-x-auto border-b">
		{#each TABS as [k, label, ic]}
			<button data-noicon class="-mb-px flex items-center gap-2 whitespace-nowrap border-b-2 px-4 py-2 {tab === k ? 'border-primary-600 font-medium text-primary-700' : 'border-transparent text-slate-500 hover:text-slate-800'}" onclick={() => (tab = k)}><i class={ic}></i>{te(label)}</button>
		{/each}
	</div>
	{#if tab === 'ref'}
		<ApiReference {base} sampleKey="YOUR_KEY_ID" {lang} setLang={(l) => (lang = l)} {code} {langTabs} />
	{:else}
		<WebhookDocs {code} {langTabs} />
	{/if}
</div>
