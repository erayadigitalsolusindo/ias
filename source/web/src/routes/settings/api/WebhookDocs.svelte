<script lang="ts">
	import type { Snippet } from 'svelte';
	import { i18n, t } from '#lib/i18n/index.svelte.ts';
	import { EVENT_GROUPS, HOOK_NOTES, type Text } from '#lib/apidocs.text.ts';
	import { HOOK_SAMPLE, verifySample, type Lang } from '#lib/devdocs.ts';

	let { code, langTabs }: { code: Snippet<[string, string]>; langTabs: Snippet<[Lang, (l: Lang) => void]> } = $props();
	let vlang = $state<Lang>('Node.js');
	const tx = (x: Text) => x[i18n.locale === 'id' ? 0 : 1];
</script>

<div class="grid gap-3 lg:grid-cols-2">
	<div class="rounded-xl border bg-white p-4"><h3 class="text-sm font-semibold">{t('api.events')}</h3>
		{#each EVENT_GROUPS as g}<h4 class="mt-3 text-xs font-semibold text-slate-600">{tx(g.title)}</h4>
		<ul class="divide-y text-sm">{#each g.events as e (e.key)}<li class="flex items-start justify-between gap-3 py-1.5"><code class="font-mono text-xs">{e.key}</code><span class="text-right text-xs text-slate-500">{tx(e.text)}</span></li>{/each}</ul>{/each}</div>
	<div class="space-y-3 self-start">
	<div class="rounded-xl border bg-white p-4"><h3 class="mb-2 text-sm font-semibold">{t('api.hookPayload')}</h3>
		{@render code(HOOK_SAMPLE, 'hook')}
		<ul class="mt-2 list-disc space-y-1 pl-4 text-xs text-slate-500">{#each HOOK_NOTES as n}<li>{tx(n)}</li>{/each}</ul></div>
	<div class="rounded-xl border bg-white p-4"><h3 class="text-sm font-semibold">{t('api.verifyTitle')}</h3><p class="mb-2 mt-1 text-xs text-slate-500">{t('api.docsHook')}</p>
		{@render langTabs(vlang, (l) => (vlang = l))}{@render code(verifySample(vlang), 'ver')}</div>
	</div>
</div>
